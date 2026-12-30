// Package billing keeps the trial and the subscription of a restaurant: when
// its menu pauses, how long its dashboard stays, Menuly's own pause and
// leaving Menuly (D-04, D-31, D-198). It is the only code that writes a
// restaurant's status and dashboard access after its first publication.
package billing

import "time"

// The states of a subscription.
const (
	stateTrialing   = "trialing"
	stateTrialEnded = "trial_ended"
	stateActive     = "active"
	stateGrace      = "grace"
	stateLapsed     = "lapsed"
)

// The status, dashboard access and reason of a restaurant.
const (
	statusActive  = "active"
	statusPaused  = "paused"
	statusChurned = "churned"

	accessFull     = "full"
	accessReadOnly = "read_only"
	accessNone     = "none"

	reasonTrialEnded    = "trial_ended"
	reasonPaidLapse     = "paid_lapse"
	reasonRecoveryEnded = "recovery_ended"
	reasonChurned       = "churned"
)

const (
	trialDays    = 30
	trialLength  = trialDays * 24 * time.Hour
	graceDays    = 7  // after the last day paid for (D-04)
	recoveryDays = 30 // of a paused restaurant's read-only dashboard (D-04)
	pauseHour    = 5  // at a restaurant that takes orders, never during service
)

// The dates a person reads and the 05:00 rule are India's. A fixed offset
// equals Asia/Kolkata and needs no zone database.
var india = time.FixedZone("IST", 5*3600+30*60)

// Facts are what a restaurant's standing is worked out from. Of PaidUntil only
// the date counts: it is a day of India.
type Facts struct {
	FirstPublishedAt, TrialEndsAt time.Time
	PaidUntil                     *time.Time
	TakesOrders                   bool
	PausedAt, MenulyPausedAt      *time.Time // PausedAt: when the automatic pause took effect
	PlannedAt                     *time.Time // the time of the pause as last stored
	ChurnedAt                     *time.Time
}

// Standing is where a restaurant stands. PausesAt is when the automatic pause
// comes or came; PausedAt and AccessEndsAt are set once it took effect.
type Standing struct {
	Status, Access, AccessReason, State string
	PausesAt, PausedAt, AccessEndsAt    *time.Time
}

// Work is the rule (doc 05 §3.10). Two facts pause a menu: Menuly's own pause,
// and the end of the trial or subscription.
func Work(f Facts, now time.Time) Standing {
	ends, state := covered(f, now)
	pauses := ends
	if f.TakesOrders {
		pauses = nextMorning(ends)
	}
	s := Standing{Status: statusActive, Access: accessFull, State: state, PausesAt: &pauses}
	// A pause that took effect stays, whatever orders are switched to later.
	if taken := f.PausedAt; !ends.After(now) && (taken != nil || !pauses.After(now)) {
		switch {
		case taken != nil:
			pauses = *taken
		case f.ChurnedAt == nil && f.PlannedAt != nil && f.PlannedAt.After(pauses):
			// Orders were switched off after the pause was planned for a later
			// 05:00: the menu was live until now.
			pauses = now
		}
		closes := pauses.Add(recoveryDays * 24 * time.Hour)
		s.Status, s.Access, s.AccessReason = statusPaused, accessReadOnly, reasonTrialEnded
		s.PausesAt, s.PausedAt, s.AccessEndsAt = &pauses, &pauses, &closes
		if state == stateLapsed {
			s.AccessReason = reasonPaidLapse
		}
		if !closes.After(now) {
			s.Access, s.AccessReason = accessNone, reasonRecoveryEnded
		}
	}
	if f.MenulyPausedAt != nil {
		s.Status = statusPaused
	}
	if f.ChurnedAt != nil {
		s.Status, s.Access, s.AccessReason = statusChurned, accessNone, reasonChurned
		// No pause begins or ends at a restaurant that left: one taken before
		// is kept, and its end is told when the restaurant comes back.
		s.PausedAt, s.AccessEndsAt = f.PausedAt, nil
		if f.PausedAt != nil {
			closes := f.PausedAt.Add(recoveryDays * 24 * time.Hour)
			s.PausesAt, s.AccessEndsAt = f.PausedAt, &closes
		}
	}
	return s
}

// covered is when what the restaurant has ends, the trial or the paid time with
// its extra days, whichever is later, and the state at now.
func covered(f Facts, now time.Time) (time.Time, string) {
	ends := f.TrialEndsAt
	trial := stateTrialEnded
	if now.Before(ends) {
		trial = stateTrialing
	}
	if f.PaidUntil == nil {
		return ends, trial
	}
	paid := paidEnd(*f.PaidUntil)
	extra := graceEnd(*f.PaidUntil)
	if extra.After(ends) {
		ends = extra
	}
	switch {
	case now.Before(paid):
		return ends, stateActive
	case f.TrialEndsAt.After(extra):
		// A test restaurant's trial moved past the paid time: the later end,
		// the trial's, is the cause.
		return ends, trial
	case now.Before(extra):
		return ends, stateGrace
	}
	return ends, stateLapsed
}

// paidEnd is the end of the day paidUntil in India.
func paidEnd(paidUntil time.Time) time.Time {
	y, m, d := paidUntil.Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, india)
}

// graceEnd is the end of the extra days after paidUntil.
func graceEnd(paidUntil time.Time) time.Time { return paidEnd(paidUntil).AddDate(0, 0, graceDays) }

// nextMorning is the first 05:00 of India at or after t.
func nextMorning(t time.Time) time.Time {
	y, m, d := t.In(india).Date()
	at := time.Date(y, m, d, pauseHour, 0, 0, 0, india)
	if at.Before(t) {
		at = at.AddDate(0, 0, 1)
	}
	return at
}
