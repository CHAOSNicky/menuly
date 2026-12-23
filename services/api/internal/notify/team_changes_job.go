package notify

// The email that tells the Owner what the Menuly team changed (D-144): at most
// one for each restaurant and 10 minutes, sent a minute after they end. It
// names dishes and kinds of change and links the dashboard; it holds no price,
// no note and nobody who asked.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/notify/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// TeamChangesEmailKind is the job kind of the team changes email.
const TeamChangesEmailKind = "notify.team_changes_email"

const (
	// teamChangesWindow is the time whose changes share one email.
	teamChangesWindow = 10 * time.Minute
	// teamChangesDelay is how long after its window the email is sent, so that
	// a change still being saved at the window's end is in it.
	teamChangesDelay = time.Minute
	// teamChangesLines is the most lines one email holds.
	teamChangesLines = 20
)

// TeamChangesEmailArgs names a restaurant and the start of a window in which
// the team changed something.
type TeamChangesEmailArgs struct {
	RestaurantID uuid.UUID `json:"restaurant_id"`
	Window       time.Time `json:"window"`
}

// Kind is the River job kind.
func (TeamChangesEmailArgs) Kind() string { return TeamChangesEmailKind }

// InsertOpts makes the job unique by its args, one per restaurant and window,
// and due after the window.
func (a TeamChangesEmailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}, ScheduledAt: a.Window.Add(teamChangesWindow + teamChangesDelay)}
}

// TeamChanged enqueues the email of the window of at in tx, the transaction of
// the change. It implements teamchange.Notifier.
func (q *ReviewQueue) TeamChanged(ctx context.Context, tx pgx.Tx, rid uuid.UUID, at time.Time) error {
	args := TeamChangesEmailArgs{RestaurantID: rid, Window: at.UTC().Truncate(teamChangesWindow)}
	if _, err := q.client.InsertTx(ctx, tx, args, nil); err != nil {
		return fmt.Errorf("enqueue %s: %w", TeamChangesEmailKind, err)
	}
	return nil
}

// TeamChangesEmailWorker runs notify.team_changes_email.
type TeamChangesEmailWorker struct {
	river.WorkerDefaults[TeamChangesEmailArgs]
	ReviewMailer
}

// Work emails the restaurant's active Owner every change nobody was told about
// and marks them told. The changes stay locked while the email is sent, so two
// runs cannot both send them; a failed send leaves them for the retry.
func (w *TeamChangesEmailWorker) Work(ctx context.Context, job *river.Job[TeamChangesEmailArgs]) error {
	a := job.Args
	if a.RestaurantID == uuid.Nil || a.Window.IsZero() {
		return river.JobCancel(jobs.Coded("invalid_args", errors.New("restaurant_id or window is missing")))
	}
	log := w.Logger.With(slog.String("kind", TeamChangesEmailKind), slog.String("restaurant_id", a.RestaurantID.String()))
	var skip, sent string
	err := db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		changes, err := q.UnsentTeamChanges(ctx, a.RestaurantID)
		if err != nil {
			return jobs.Coded("prepare_failed", fmt.Errorf("load changes: %w", err))
		}
		if len(changes) == 0 {
			skip = "nothing_new"
			return nil
		}
		owner, err := q.TeamChangesEmailTarget(ctx, a.RestaurantID)
		if errors.Is(err, pgx.ErrNoRows) {
			skip = "no_active_owner"
			return nil
		}
		if err != nil {
			return jobs.Coded("prepare_failed", fmt.Errorf("load owner: %w", err))
		}
		link := httpx.Origin(httpx.GroupApp, w.Domain, w.OriginPort) + "/r/" + a.RestaurantID.String()
		msg, err := composeTeamChanges(owner.UiLocale, owner.Email, link, owner.DisplayName, changes)
		if err != nil {
			return jobs.Coded("prepare_failed", err)
		}
		providerID, err := w.Sender.Send(ctx, msg)
		if err != nil {
			return jobs.Coded("send_failed", err)
		}
		// A retry after a failed record may send twice, as the other emails do.
		told := make([]uuid.UUID, len(changes))
		for i, c := range changes {
			told[i] = c.ID
		}
		if err := q.MarkTeamChangesEmailed(ctx, store.MarkTeamChangesEmailedParams{
			Now: pgtype.Timestamptz{Time: time.Now(), Valid: true}, RestaurantID: a.RestaurantID, Ids: told,
		}); err != nil {
			return jobs.Coded("record_failed", fmt.Errorf("mark changes sent: %w", err))
		}
		if _, err := audit.Record(ctx, tx, audit.Event{Name: "email.sent", TargetType: "user", TargetID: owner.UserID,
			Payload: map[string]any{"template": TemplateTeamChanges, "provider_message_id": providerID}}); err != nil {
			return jobs.Coded("record_failed", err)
		}
		sent = owner.UserID.String()
		return nil
	})
	if err != nil {
		return err
	}
	if skip != "" {
		log.InfoContext(ctx, "team changes email skipped", slog.String("reason", skip))
		return nil
	}
	log.InfoContext(ctx, "team changes email sent", slog.String("user_id", sent))
	return nil
}

// composeTeamChanges builds the email in the reader's language: one line for
// each subject and kind of change, in the order they were first made.
func composeTeamChanges(locale, to, link, restaurantName string, changes []store.UnsentTeamChangesRow) (Message, error) {
	type key struct {
		subject string
		id      uuid.UUID
		kind    string
	}
	seen := map[key]bool{}
	var lines []changeLine
	for _, c := range changes {
		k := key{c.SubjectType, c.SubjectID, c.Kind}
		if !seen[k] {
			seen[k] = true
			lines = append(lines, changeLine{Name: c.Name, Kind: c.Kind})
		}
	}
	data := newTemplateData(link)
	data.RestaurantName = restaurantName
	data.Changes = lines[:min(len(lines), teamChangesLines)]
	data.More = len(lines) - len(data.Changes)
	subject, body, err := render(TemplateTeamChanges+"."+emailLocale(locale), data)
	return Message{To: to, Subject: subject, Text: body}, err
}
