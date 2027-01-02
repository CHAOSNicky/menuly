package audit

import (
	"sort"
	"testing"
)

// TestRegistryIsValid is the CI event-registry check.
func TestRegistryIsValid(t *testing.T) {
	if err := Validate(Definitions()); err != nil {
		t.Fatal(err)
	}
}

// TestRegisteredEvents lists every registered event with its class (F1).
func TestRegisteredEvents(t *testing.T) {
	want := map[string]Class{
		"release.deployed": ClassAudit,
		"job.failed":       ClassLog,
		"job.discarded":    ClassLog,
		// T5 Task 8 (doc 09 §4.4)
		"auth.login_succeeded":  ClassAudit,
		"auth.login_failed":     ClassLog,
		"auth.session_revoked":  ClassAudit,
		"auth.password_changed": ClassAudit,
		// T5 Task 9 (doc 09 §4.4)
		"auth.totp_enrolled":      ClassAudit,
		"auth.totp_failed":        ClassLog,
		"auth.recovery_code_used": ClassAudit,
		// T5 Task 10 (doc 09 §4.4)
		"email.sent":                    ClassAudit,
		"auth.password_reset_requested": ClassAudit,
		"auth.password_reset_completed": ClassAudit,
		// T5 Task 12 (doc 09 §4.4)
		"user.invited":                     ClassAudit,
		"user.invitation_accepted":         ClassAudit,
		"membership.role_changed":          ClassAudit,
		"restaurant.role_switch_changed":   ClassAudit,
		"change_request.recorded":          ClassAudit,
		"membership.removed":               ClassAudit,
		"membership.ownership_transferred": ClassAudit,
		// T5 Task 13 (doc 09 §4.4)
		"user.internal_roles_changed": ClassAudit,
		"user.disabled":               ClassAudit,
		"auth.totp_reset":             ClassAudit,
		"auth.break_glass_used":       ClassAudit,
		// T5 Task 14 (doc 09 §4.4)
		"user.invitation_expired":      ClassAudit,
		"user.invite_suppressed":       ClassLog,
		"internal.restaurant_accessed": ClassAudit,
		// T6 Task 4 (doc 09 §4.4)
		"restaurant.created":          ClassAudit,
		"restaurant.kind_changed":     ClassAudit,
		"restaurant.slug_changed":     ClassAudit,
		"restaurant.assignee_changed": ClassAudit,
		"profile.updated":             ClassAudit,
		// T6 Task 5 (doc 09 §4.8)
		"public.host_not_found": ClassLog,
		"public.qr_redirected":  ClassLog,
		// T7 Task 3 (doc 09 §4.5)
		"category.created":       ClassAudit,
		"category.updated":       ClassAudit,
		"category.archived":      ClassAudit,
		"category.restored":      ClassAudit,
		"category.reordered":     ClassAudit,
		"edit.conflict_detected": ClassLog,
		"edit.validation_failed": ClassLog,
		// T7 Task 4 (doc 09 §4.5)
		"item.created":                ClassAudit,
		"item.structure_updated":      ClassAudit,
		"item.archived":               ClassAudit,
		"item.restored":               ClassAudit,
		"revision.created":            ClassAudit,
		"revision.saved":              ClassAudit,
		"revision.allergen_state_set": ClassAudit,
		// T8 Task 3 (doc 09 §4.5, §4.6)
		"revision.state_changed":   ClassAudit,
		"approval.recorded":        ClassAudit,
		"item.dietary_confirmed":   ClassAudit,
		"review.changes_requested": ClassAudit,
		// T8 Task 5 (doc 09 §4.6)
		"onboarding.sent":                 ClassAudit,
		"onboarding.approved":             ClassAudit,
		"onboarding.changes_requested":    ClassAudit,
		"review_request.created":          ClassAudit,
		"review_request.sent":             ClassAudit,
		"review_request.viewed":           ClassAudit,
		"review_request.assignee_changed": ClassAudit,
		"review_request.closed":           ClassAudit,
		// T7 Task 5 (doc 09 §4.5)
		"item.prices_updated":                    ClassAudit,
		"item.availability_updated":              ClassAudit,
		"restaurant.tax_display_changed":         ClassAudit,
		"restaurant.unavailable_default_changed": ClassAudit,
		// D-120 (doc 09 §4.9)
		"restaurant.languages_changed": ClassAudit,
		// T8a Task 4 (doc 09 §4.9)
		"translation.created":       ClassAudit,
		"translation.state_changed": ClassAudit,
		// T8a Task 5 (doc 09 §4.9)
		"translation.marked_outdated": ClassAudit,
		// T8a Task 8 (doc 09 §4.9)
		"vocabulary.label_approved": ClassAudit,
		// AI menu reader (doc 09 §4.7)
		"media.upload_requested":     ClassAudit,
		"media.upload_validated":     ClassAudit,
		"media.upload_rejected":      ClassLog,
		"media.renditions_generated": ClassAudit,
		// Photos (doc 09 §4.9)
		"branding_revision.created":                   ClassAudit,
		"branding_revision.state_changed":             ClassAudit,
		"photo_version.created":                       ClassAudit,
		"photo_version.integrity_checklist_completed": ClassAudit,
		"photo_version.removed":                       ClassAudit,
		// AI menu reader (doc 09 §4.9)
		"import.created":              ClassAudit,
		"import.extraction_completed": ClassAudit,
		"import.extraction_failed":    ClassAudit,
		"ai_run.completed":            ClassAudit,
		"import.row_reviewed":         ClassAudit,
		"import.applied":              ClassAudit,
		// Tables and ordering (doc 09 §4)
		"restaurant.search_indexing_changed": ClassAudit,
		"qr.downloaded":                      ClassAudit,
		"table.created":                      ClassAudit,
		"table.renamed":                      ClassAudit,
		"table.removed":                      ClassAudit,
		"ordering_settings.changed":          ClassAudit,
		"cancel_rule.changed":                ClassAudit,
		"kitchen_locale.changed":             ClassAudit,
		"table_phone.expired":                ClassAudit,
		"table_phone.main_changed":           ClassAudit,
		"order_line.cancelled":               ClassAudit,
		"table_phone.connected":              ClassAudit,
		"table_phone.refused":                ClassAudit,
		"table_phone.removed":                ClassAudit,
		"table_phone.waiting_cleared":        ClassAudit,
		"table_pin.locked":                   ClassAudit,
		"table_visit.opened":                 ClassAudit,
		"table_visit.closed":                 ClassAudit,
		"order.placed":                       ClassAudit,
		"order.confirmed":                    ClassAudit,
		"order.served_changed":               ClassAudit,
		"order.kitchen_marked":               ClassAudit,
		"order_line.takeaway_changed":        ClassAudit,
		"waiter_call.made":                   ClassAudit,
		"waiter_call.answered":               ClassAudit,
		// Counter access (D-176)
		"member.counter_access_changed": ClassAudit,
		// Publishing (doc 09 §4.7)
		"publication.activated":             ClassAudit,
		"publication.failed":                ClassAudit,
		"publication.preview_generated":     ClassAudit,
		"public_snapshot.rendered":          ClassAudit,
		"public_snapshot.skipped_no_change": ClassAudit,
		"offer.window_changed":              ClassAudit,
		"media.renditions_released":         ClassAudit,
		"media.renditions_removed":          ClassAudit,
		"menu.paused":                       ClassAudit,
		"menu.resumed":                      ClassAudit,
		"trial.started":                     ClassAudit,
		"trial.end_moved":                   ClassAudit,
		"trial.expired":                     ClassAudit,
		"trial.recovery_period_ended":       ClassAudit,
		"trial.reminder_sent":               ClassAudit,
		"subscription.grace_started":        ClassAudit,
		"subscription.grace_ended":          ClassAudit,
		"subscription.recorded":             ClassAudit,
		"restaurant.churned":                ClassAudit,
		"restaurant.reactivated":            ClassAudit,
	}
	got := map[string]Class{}
	var names []string
	for _, d := range Definitions() {
		got[d.Name] = d.Class
		names = append(names, d.Name)
		if d.Version < 1 || d.Schema == "" {
			t.Errorf("%s: version %d, schema empty = %v", d.Name, d.Version, d.Schema == "")
		}
	}
	sort.Strings(names)
	t.Logf("registered: %v", names)
	if len(got) != len(want) {
		t.Fatalf("registered %v, want %v", got, want)
	}
	for n, c := range want {
		if got[n] != c {
			t.Errorf("%s: class %q, want %q", n, got[n], c)
		}
	}
	for _, d := range Definitions() {
		if d.Name == "release.deployed" && !d.Platform {
			t.Error("release.deployed must be a platform event")
		}
	}
}

func TestValidateRejectsBadSchema(t *testing.T) {
	cases := map[string]Definition{
		"draft 2020-12 compile error": {Name: "a.b", Class: ClassAudit, Version: 1,
			Schema: `{"type":"object","additionalProperties":false,"properties":{"x":{"type":"nonsense"}}}`},
		"version 0":           {Name: "a.b", Class: ClassAudit, Version: 0, Schema: closedSchema},
		"also logged class B": {Name: "a.b", Class: ClassLog, AlsoLogged: true, Version: 1, Schema: closedSchema},
	}
	for name, d := range cases {
		t.Run(name, func(t *testing.T) {
			if Validate([]Definition{d}) == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

const closedSchema = `{"type":"object","additionalProperties":false,"properties":{"x":{"type":"string"}}}`

func TestValidateAcceptsWellFormedEvent(t *testing.T) {
	err := Validate([]Definition{{Name: "publication.activated", Class: ClassAudit, Version: 1, Schema: closedSchema}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestValidateRejects(t *testing.T) {
	cases := map[string][]Definition{
		"bad name":        {{Name: "PublicationActivated", Class: ClassAudit, Version: 1, Schema: closedSchema}},
		"single segment":  {{Name: "publication", Class: ClassAudit, Version: 1, Schema: closedSchema}},
		"duplicate":       {{Name: "a.b", Class: ClassAudit, Version: 1, Schema: closedSchema}, {Name: "a.b", Class: ClassLog, Version: 1, Schema: closedSchema}},
		"bad class":       {{Name: "a.b", Class: "C", Version: 1, Schema: closedSchema}},
		"invalid json":    {{Name: "a.b", Class: ClassAudit, Version: 1, Schema: `{`}},
		"not object":      {{Name: "a.b", Class: ClassAudit, Version: 1, Schema: `{"type":"string"}`}},
		"open schema":     {{Name: "a.b", Class: ClassAudit, Version: 1, Schema: `{"type":"object","properties":{}}`}},
		"no properties":   {{Name: "a.b", Class: ClassAudit, Version: 1, Schema: `{"type":"object","additionalProperties":false}`}},
		"explicitly open": {{Name: "a.b", Class: ClassAudit, Version: 1, Schema: `{"type":"object","additionalProperties":true,"properties":{}}`}},
	}
	for name, defs := range cases {
		t.Run(name, func(t *testing.T) {
			if Validate(defs) == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
