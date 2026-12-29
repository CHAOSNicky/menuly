package billing

// The reminders to the Owner about the trial and the subscription (D-199): which
// one the facts of a restaurant call for on a day. No database.

import "time"

// The kinds of a notice to the Owner (owner_notices.kind).
const (
	noticeTrial7        = "trial_7"
	noticeTrial3        = "trial_3"
	noticeTrial1        = "trial_1"
	noticeTrialPaused   = "trial_paused"
	noticeGraceStarted  = "grace_started"
	noticeGraceLast     = "grace_last"
	noticeLapsePaused   = "lapse_paused"
	noticeAccess7       = "access_7"
	noticeMenulyPaused  = "menuly_paused"
	noticeMenulyResumed = "menuly_resumed"
)

// accessNotice is how many days before the dashboard closes the Owner is told.
const accessNotice = 7

// trialReminders are the reminders before a trial's pause, the earliest first.
var trialReminders = []struct {
	kind string
	days int // before the day of the pause
}{{noticeTrial7, 7}, {noticeTrial3, 3}, {noticeTrial1, 1}}

// reminder is one notice the facts call for. Its days are dates of India, held
// at midnight UTC.
type reminder struct {
	kind string
	due  time.Time // the first day it may be sent
	on   time.Time // the day of the pause or closing it is about
	date time.Time // the day its text names
}

// NoticeEmail is what the email of a notice says beside its kind.
type NoticeEmail struct {
	Date time.Time // the date its text names
	// PausedByMenuly: a reminder of a coming end while Menuly's pause is on,
	// which has a text of its own.
	PausedByMenuly bool
}

// email is what n says, from the facts at the time it is sent. A date after
// "until" is the last full day: what ends, ends early on the day it is about.
func (n reminder) email(f Facts) NoticeEmail {
	e := NoticeEmail{Date: n.date}
	if f.MenulyPausedAt == nil {
		return e
	}
	switch n.kind {
	case noticeTrial7, noticeTrial3, noticeTrial1:
		// The trial's own end: at a restaurant that takes orders it is the day
		// before the pause.
		return NoticeEmail{Date: dayIn(f.TrialEndsAt), PausedByMenuly: true}
	case noticeGraceStarted, noticeGraceLast:
		e.PausedByMenuly = true
	}
	return e
}

// reminders returns the reminder that the facts call for at now, nil for none,
// and the earlier ones that it replaces.
func reminders(f Facts, now time.Time) (*reminder, []reminder) {
	s := Work(f, now)
	today := dayIn(now)
	var all []reminder // in the order they fall due
	switch {
	case f.ChurnedAt != nil || s.Access == accessNone:
	case s.PausedAt != nil:
		kind := noticeTrialPaused
		if s.State == stateLapsed {
			kind = noticeLapsePaused
		}
		paused, closes := dayIn(*s.PausedAt), dayIn(*s.AccessEndsAt)
		all = []reminder{{kind, paused, paused, closes.AddDate(0, 0, -1)},
			{noticeAccess7, closes.AddDate(0, 0, -accessNotice), closes, closes}}
	case f.PaidUntil != nil && graceEnd(*f.PaidUntil).After(f.TrialEndsAt):
		// The paid time, not the trial, ends in the pause.
		paid, pauses := day(*f.PaidUntil), dayIn(*s.PausesAt)
		last := pauses.AddDate(0, 0, -1) // the last full day of the extra days
		// Neither is true on the day of the pause.
		if today.After(paid) && today.Before(pauses) {
			all = []reminder{{noticeGraceStarted, paid.AddDate(0, 0, 1), pauses, last},
				{noticeGraceLast, last, pauses, paid}}
		}
	default:
		pauses := dayIn(*s.PausesAt)
		for _, r := range trialReminders {
			all = append(all, reminder{r.kind, pauses.AddDate(0, 0, -r.days), pauses, pauses})
		}
	}
	for i := len(all) - 1; i >= 0; i-- {
		if !all[i].due.After(today) {
			return &all[i], all[:i]
		}
	}
	return nil, nil
}

// dayIn is the date of t in India.
func dayIn(t time.Time) time.Time { return day(t.In(india)) }
