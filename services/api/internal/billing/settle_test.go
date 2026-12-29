package billing_test

import (
	"testing"
	"time"

	"github.com/chaosnicky/menuly/services/api/internal/billing"
)

var india = time.FixedZone("IST", 5*3600+30*60)

// at is a time of India.
func at(month time.Month, day, hour, minute int) time.Time {
	return time.Date(2026, month, day, hour, minute, 0, 0, india)
}

func date(month time.Month, day int) *time.Time {
	d := time.Date(2026, month, day, 0, 0, 0, 0, time.UTC)
	return &d
}

func moment(t time.Time) *time.Time { return &t }

func same(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

func TestWork(t *testing.T) {
	// Published on 1 January at noon: the trial ends on 31 January at noon.
	end := at(1, 31, 12, 0)
	trial := billing.Facts{FirstPublishedAt: at(1, 1, 12, 0), TrialEndsAt: end}
	with := func(change func(*billing.Facts)) billing.Facts {
		f := trial
		change(&f)
		return f
	}
	orders := with(func(f *billing.Facts) { f.TakesOrders = true })
	ending := func(hour, minute int, takesOrders bool) billing.Facts {
		return with(func(f *billing.Facts) { f.TrialEndsAt, f.TakesOrders = at(1, 31, hour, minute), takesOrders })
	}
	// Paid until 1 March: that day ends at midnight, and 7 days follow.
	paid := with(func(f *billing.Facts) { f.PaidUntil = date(3, 1) })
	paidOrders := with(func(f *billing.Facts) { f.PaidUntil, f.TakesOrders = date(3, 1), true })
	menuly := with(func(f *billing.Facts) { f.MenulyPausedAt = moment(at(1, 10, 9, 0)) })

	full := func(state string, pauses time.Time) billing.Standing {
		return billing.Standing{Status: "active", Access: "full", State: state, PausesAt: &pauses}
	}
	paused := func(state, reason, access string, since time.Time) billing.Standing {
		closes := since.Add(30 * 24 * time.Hour)
		return billing.Standing{Status: "paused", Access: access, AccessReason: reason, State: state,
			PausesAt: &since, PausedAt: &since, AccessEndsAt: &closes}
	}
	gone := end.Add(30 * 24 * time.Hour)

	for _, c := range []struct {
		name string
		f    billing.Facts
		now  time.Time
		want billing.Standing
	}{
		{"trial day 29", trial, end.Add(-24 * time.Hour), full("trialing", end)},
		{"trial day 30", trial, end, paused("trial_ended", "trial_ended", "read_only", end)},
		{"the last moment of the recovery", trial, gone.Add(-time.Second), paused("trial_ended", "trial_ended", "read_only", end)},
		{"trial day 60", trial, gone, paused("trial_ended", "recovery_ended", "none", end)},

		{"takes orders, the trial has ended", orders, end, full("trial_ended", at(2, 1, 5, 0))},
		{"takes orders, before 05:00", orders, at(2, 1, 4, 59), full("trial_ended", at(2, 1, 5, 0))},
		{"takes orders, at 05:00", orders, at(2, 1, 5, 0), paused("trial_ended", "trial_ended", "read_only", at(2, 1, 5, 0))},
		{"ends at 04:59 with orders", ending(4, 59, true), at(1, 31, 4, 59), full("trial_ended", at(1, 31, 5, 0))},
		{"ends at 04:59 with orders, at 05:00", ending(4, 59, true), at(1, 31, 5, 0),
			paused("trial_ended", "trial_ended", "read_only", at(1, 31, 5, 0))},
		{"ends at 04:59 without orders", ending(4, 59, false), at(1, 31, 4, 59),
			paused("trial_ended", "trial_ended", "read_only", at(1, 31, 4, 59))},
		{"ends at 05:00 with orders", ending(5, 0, true), at(1, 31, 5, 0),
			paused("trial_ended", "trial_ended", "read_only", at(1, 31, 5, 0))},
		{"ends at 05:01 with orders", ending(5, 1, true), at(1, 31, 5, 1), full("trial_ended", at(2, 1, 5, 0))},
		{"a pause taken stays when orders are switched on", with(func(f *billing.Facts) {
			f.TakesOrders, f.PausedAt = true, &end
		}), end.Add(time.Hour), paused("trial_ended", "trial_ended", "read_only", end)},

		{"paid", paid, at(2, 15, 9, 0), full("active", at(3, 9, 0, 0))},
		{"paid, the last minute of the day", paid, at(3, 1, 23, 59), full("active", at(3, 9, 0, 0))},
		{"the first extra day", paid, at(3, 2, 0, 0), full("grace", at(3, 9, 0, 0))},
		{"extra day 7", paid, at(3, 8, 23, 59), full("grace", at(3, 9, 0, 0))},
		{"extra day 8", paid, at(3, 9, 0, 0), paused("lapsed", "paid_lapse", "read_only", at(3, 9, 0, 0))},
		{"extra day 8 with orders", paidOrders, at(3, 9, 0, 0), full("lapsed", at(3, 9, 5, 0))},
		{"extra day 8 with orders, at 05:00", paidOrders, at(3, 9, 5, 0),
			paused("lapsed", "paid_lapse", "read_only", at(3, 9, 5, 0))},
		{"lapsed, the recovery is over", paid, at(4, 8, 0, 0), paused("lapsed", "recovery_ended", "none", at(3, 9, 0, 0))},

		{"Menuly paused during the trial", menuly, at(1, 10, 9, 0),
			billing.Standing{Status: "paused", Access: "full", State: "trialing", PausesAt: &end}},
		{"Menuly paused, then the trial ended", menuly, end.Add(time.Hour),
			paused("trial_ended", "trial_ended", "read_only", end)},
		{"Menuly paused after the trial ended", with(func(f *billing.Facts) { f.MenulyPausedAt = moment(end.Add(time.Hour)) }),
			end.Add(2 * time.Hour), paused("trial_ended", "trial_ended", "read_only", end)},
		{"Menuly paused a paid restaurant", with(func(f *billing.Facts) {
			f.PaidUntil, f.MenulyPausedAt = date(3, 1), moment(at(2, 1, 9, 0))
		}), at(2, 15, 9, 0), billing.Standing{Status: "paused", Access: "full", State: "active", PausesAt: moment(at(3, 9, 0, 0))}},

		{"churned", with(func(f *billing.Facts) { f.ChurnedAt = moment(at(1, 5, 9, 0)) }), at(1, 6, 9, 0),
			billing.Standing{Status: "churned", Access: "none", AccessReason: "churned", State: "trialing", PausesAt: &end}},
		{"churned, then the trial ended: no pause is taken", with(func(f *billing.Facts) { f.ChurnedAt = moment(at(1, 5, 9, 0)) }),
			end.Add(time.Hour),
			billing.Standing{Status: "churned", Access: "none", AccessReason: "churned", State: "trial_ended", PausesAt: &end}},
		{"churned after the pause: it is kept", with(func(f *billing.Facts) {
			f.PausedAt, f.ChurnedAt = &end, moment(end.Add(time.Hour))
		}), end.Add(2 * time.Hour), billing.Standing{Status: "churned", Access: "none", AccessReason: "churned",
			State: "trial_ended", PausesAt: &end, PausedAt: &end, AccessEndsAt: &gone}},
		{"churned, its trial moved ahead: the pause is kept", with(func(f *billing.Facts) {
			f.TrialEndsAt, f.PausedAt, f.ChurnedAt = at(6, 1, 12, 0), &end, moment(end.Add(time.Hour))
		}), end.Add(2 * time.Hour), billing.Standing{Status: "churned", Access: "none", AccessReason: "churned",
			State: "trialing", PausesAt: &end, PausedAt: &end, AccessEndsAt: &gone}},

		// Orders switched off after the trial's end, before 05:00: the menu was
		// live until now, so the pause starts now.
		{"orders switched off before the planned pause", with(func(f *billing.Facts) { f.PlannedAt = moment(at(2, 1, 5, 0)) }),
			at(1, 31, 21, 0), paused("trial_ended", "trial_ended", "read_only", at(1, 31, 21, 0))},
		{"orders switched off, settled after the planned time", with(func(f *billing.Facts) { f.PlannedAt = moment(at(2, 1, 5, 0)) }),
			at(2, 1, 9, 0), paused("trial_ended", "trial_ended", "read_only", at(2, 1, 9, 0))},
		{"a late settle of the planned time", with(func(f *billing.Facts) { f.PlannedAt = &end }),
			end.Add(time.Hour), paused("trial_ended", "trial_ended", "read_only", end)},

		// A date recorded in each state opens the restaurant again.
		{"paid during the trial", paid, at(1, 15, 9, 0), full("active", at(3, 9, 0, 0))},
		{"paid after the trial's pause", with(func(f *billing.Facts) { f.PaidUntil, f.PausedAt = date(3, 1), &end }),
			at(2, 2, 9, 0), full("active", at(3, 9, 0, 0))},
		{"paid after the recovery", with(func(f *billing.Facts) { f.PaidUntil, f.PausedAt = date(4, 30), &end }),
			at(3, 15, 9, 0), full("active", at(5, 8, 0, 0))},
		{"paid in the extra days", with(func(f *billing.Facts) { f.PaidUntil = date(4, 1) }), at(3, 5, 9, 0),
			full("active", at(4, 9, 0, 0))},
		{"paid after the lapse", with(func(f *billing.Facts) {
			f.PaidUntil, f.PausedAt = date(4, 1), moment(at(3, 9, 0, 0))
		}), at(3, 20, 9, 0), full("active", at(4, 9, 0, 0))},
		// Paid for less than the trial gives: the trial still counts.
		{"a trial longer than the date paid", with(func(f *billing.Facts) {
			f.TrialEndsAt, f.PaidUntil = at(6, 1, 12, 0), date(2, 1)
		}), at(3, 1, 9, 0), full("trialing", at(6, 1, 12, 0))},
		// The later end is the cause: no extra days and no lapse before it.
		{"in the extra days of a shorter paid time", with(func(f *billing.Facts) {
			f.TrialEndsAt, f.PaidUntil = at(6, 1, 12, 0), date(2, 1)
		}), at(2, 5, 9, 0), full("trialing", at(6, 1, 12, 0))},
		{"a trial longer than the date paid, over", with(func(f *billing.Facts) {
			f.TrialEndsAt, f.PaidUntil = at(6, 1, 12, 0), date(2, 1)
		}), at(6, 2, 9, 0), paused("trial_ended", "trial_ended", "read_only", at(6, 1, 12, 0))},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := billing.Work(c.f, c.now)
			if got.Status != c.want.Status || got.Access != c.want.Access || got.AccessReason != c.want.AccessReason ||
				got.State != c.want.State {
				t.Errorf("got %s/%s/%q/%s, want %s/%s/%q/%s", got.Status, got.Access, got.AccessReason, got.State,
					c.want.Status, c.want.Access, c.want.AccessReason, c.want.State)
			}
			for _, x := range []struct {
				name      string
				got, want *time.Time
			}{
				{"pauses", got.PausesAt, c.want.PausesAt},
				{"paused", got.PausedAt, c.want.PausedAt},
				{"access ends", got.AccessEndsAt, c.want.AccessEndsAt},
			} {
				if !same(x.got, x.want) {
					t.Errorf("%s at %v, want %v", x.name, x.got, x.want)
				}
			}
		})
	}
}
