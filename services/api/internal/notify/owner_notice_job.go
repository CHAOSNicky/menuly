package notify

// The email of a notice to the Owner about the trial, the subscription or
// Menuly's own pause (D-198, D-199). It holds no price and no plan name, and
// links the dashboard.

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
	"github.com/chaosnicky/menuly/services/api/internal/billing"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/notify/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// OwnerNoticeEmailWorker runs notify.owner_notice.
type OwnerNoticeEmailWorker struct {
	river.WorkerDefaults[billing.OwnerNoticeArgs]
	ReviewMailer
	Now func() time.Time
}

// Work emails the restaurant's active Owner one notice, if it is still true and
// was not sent, and no newer one says the same. The notice stays locked while
// the email is sent, so two runs cannot both send it; a failed send leaves it
// for the retry. Without an active Owner it stays unsent.
func (w *OwnerNoticeEmailWorker) Work(ctx context.Context, job *river.Job[billing.OwnerNoticeArgs]) error {
	a := job.Args
	if a.RestaurantID == uuid.Nil || a.NoticeID == uuid.Nil {
		return river.JobCancel(jobs.Coded("invalid_args", errors.New("restaurant_id or notice_id is missing")))
	}
	log := w.Logger.With(slog.String("kind", billing.OwnerNoticeKind), slog.String("restaurant_id", a.RestaurantID.String()))
	now := w.Now()
	stamped := pgtype.Timestamptz{Time: now, Valid: true}
	var skip, sent string
	err := db.InTx(ctx, w.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		notice, err := q.LockOwnerNotice(ctx, store.LockOwnerNoticeParams{RestaurantID: a.RestaurantID, ID: a.NoticeID})
		if errors.Is(err, pgx.ErrNoRows) {
			skip = "unknown_notice"
			return nil
		}
		if err != nil {
			return jobs.Coded("prepare_failed", fmt.Errorf("load the notice: %w", err))
		}
		if notice.EmailedAt.Valid || notice.SkippedAt.Valid {
			skip = "done_already"
			return nil
		}
		email, wanted, err := billing.StillWanted(ctx, tx, a.RestaurantID, notice.Kind, notice.EventOn.Time, now)
		if err != nil {
			return jobs.Coded("prepare_failed", err)
		}
		if !wanted || notice.Overtaken {
			skip = "overtaken"
			if err := q.SkipOwnerNotice(ctx, store.SkipOwnerNoticeParams{Now: stamped,
				RestaurantID: a.RestaurantID, ID: a.NoticeID}); err != nil {
				return jobs.Coded("record_failed", fmt.Errorf("skip the notice: %w", err))
			}
			return nil
		}
		owner, err := q.OwnerEmailTarget(ctx, a.RestaurantID)
		if errors.Is(err, pgx.ErrNoRows) {
			skip = "no_active_owner"
			return nil
		}
		if err != nil {
			return jobs.Coded("prepare_failed", fmt.Errorf("load owner: %w", err))
		}
		link := httpx.Origin(httpx.GroupApp, w.Domain, w.OriginPort) + "/r/" + a.RestaurantID.String()
		msg, err := composeOwnerNotice(owner.UiLocale, owner.Email, link, owner.DisplayName, notice.Kind, email)
		if err != nil {
			return jobs.Coded("prepare_failed", err)
		}
		providerID, err := w.Sender.Send(ctx, msg)
		if err != nil {
			return jobs.Coded("send_failed", err)
		}
		// A retry after a failed record may send twice, as the other emails do.
		if err := q.MarkOwnerNoticeEmailed(ctx, store.MarkOwnerNoticeEmailedParams{Now: stamped,
			RestaurantID: a.RestaurantID, ID: a.NoticeID}); err != nil {
			return jobs.Coded("record_failed", fmt.Errorf("mark the notice sent: %w", err))
		}
		if err := recordOwnerNotice(ctx, tx, a.RestaurantID, owner.UserID, notice.Kind, providerID); err != nil {
			return jobs.Coded("record_failed", err)
		}
		sent = owner.UserID.String()
		return nil
	})
	if err != nil {
		return err
	}
	if skip != "" {
		log.InfoContext(ctx, "owner notice skipped", slog.String("reason", skip))
		return nil
	}
	log.InfoContext(ctx, "owner notice sent", slog.String("user_id", sent))
	return nil
}

// recordOwnerNotice writes the events of a sent notice.
func recordOwnerNotice(ctx context.Context, tx pgx.Tx, rid, user uuid.UUID, kind, providerID string) error {
	if _, err := audit.Record(ctx, tx, audit.Event{Name: "email.sent", TargetType: "user", TargetID: user,
		Payload: map[string]any{"template": TemplateOwnerNotice, "provider_message_id": providerID}}); err != nil {
		return err
	}
	days, ok := billing.TrialDaysBefore(kind)
	if !ok {
		return nil
	}
	_, err := audit.Record(ctx, tx, audit.Event{Name: "trial.reminder_sent", RestaurantID: rid, TargetType: "restaurant",
		TargetID: rid, Payload: map[string]any{"days_before_end": days, "channel": "email"}})
	return err
}

// composeOwnerNotice builds the email of a notice of kind in the reader's
// language, naming the date as that language writes it.
func composeOwnerNotice(locale, to, link, restaurantName, kind string, email billing.NoticeEmail) (Message, error) {
	locale = emailLocale(locale)
	data := newTemplateData(link)
	data.RestaurantName, data.Kind, data.Date = restaurantName, kind, emailDate(locale, email.Date)
	data.PausedByMenuly = email.PausedByMenuly
	subject, body, err := render(TemplateOwnerNotice+"."+locale, data)
	return Message{To: to, Subject: subject, Text: body}, err
}

// monthNames are the months in the languages of the emails, as CLDR names them.
var monthNames = map[string][12]string{
	"en": {"January", "February", "March", "April", "May", "June", "July", "August", "September", "October",
		"November", "December"},
	"kn": {"ಜನವರಿ", "ಫೆಬ್ರವರಿ", "ಮಾರ್ಚ್", "ಏಪ್ರಿಲ್", "ಮೇ", "ಜೂನ್", "ಜುಲೈ", "ಆಗಸ್ಟ್", "ಸೆಪ್ಟೆಂಬರ್", "ಅಕ್ಟೋಬರ್",
		"ನವೆಂಬರ್", "ಡಿಸೆಂಬರ್"},
	"hi": {"जनवरी", "फ़रवरी", "मार्च", "अप्रैल", "मई", "जून", "जुलाई", "अगस्त", "सितंबर", "अक्टूबर", "नवंबर",
		"दिसंबर"},
	"ta": {"ஜனவரி", "பிப்ரவரி", "மார்ச்", "ஏப்ரல்", "மே", "ஜூன்", "ஜூலை", "ஆகஸ்ட்", "செப்டம்பர்", "அக்டோபர்",
		"நவம்பர்", "டிசம்பர்"},
}

// emailDate writes the date of d in the long form of the language.
func emailDate(locale string, d time.Time) string {
	year, month, day := d.Date()
	name := monthNames[locale][month-1]
	switch locale {
	case "kn":
		return fmt.Sprintf("%s %d, %d", name, day, year)
	case "ta":
		return fmt.Sprintf("%d %s, %d", day, name, year)
	}
	return fmt.Sprintf("%d %s %d", day, name, year)
}
