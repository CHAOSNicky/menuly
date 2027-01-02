package audit

import (
	"encoding/json"
	"maps"
	"slices"
)

// diffCountsSchema is the diff_counts of the publication events: how much of
// the live menu a version changes, or would.
const diffCountsSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["items_added", "items_changed", "items_removed", "photos_changed", "categories_added",
    "categories_changed", "categories_removed", "branding_changed", "translations_changed"],
  "properties": {
    "items_added": {"type": "integer", "minimum": 0},
    "items_changed": {"type": "integer", "minimum": 0},
    "items_removed": {"type": "integer", "minimum": 0},
    "photos_changed": {"type": "integer", "minimum": 0},
    "categories_added": {"type": "integer", "minimum": 0},
    "categories_changed": {"type": "integer", "minimum": 0},
    "categories_removed": {"type": "integer", "minimum": 0},
    "branding_changed": {"type": "boolean"},
    "translations_changed": {"type": "boolean"}
  }
}`

// definitions lists every registered event. Schemas are closed objects:
// a field that is not declared here cannot reach the audit log (doc 09 §4.1).
var definitions = []Definition{
	{
		// doc 09 §4.10, F4: one event per deploy. deployed_by is a source
		// label; GitHub's deployment history records who approved.
		Name: "release.deployed", Class: ClassAudit, Platform: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["git_sha", "environment", "migration_version", "deployed_by"],
  "properties": {
    "git_sha": {"type": "string", "pattern": "^[0-9a-f]{40}$"},
    "environment": {"enum": ["local", "test", "production"]},
    "migration_version": {"type": "integer", "minimum": 0},
    "deployed_by": {"enum": ["deploy-workflow", "instance-rebuild"]}
  }
}`,
	},
	{
		// doc 09 §4.10: class B, logged by the job error handler.
		Name: "job.failed", Class: ClassLog, Version: 1,
		Schema: jobEventSchema,
	},
	{
		Name: "job.discarded", Class: ClassLog, Version: 1,
		Schema: jobEventSchema,
	},
	{
		// doc 09 §4.4: a platform event for an internal user; one tenant
		// event per restaurant with an active membership for a restaurant
		// user. session_id_hash is the keyed hash of the session ID.
		Name: "auth.login_succeeded", Class: ClassAudit, EitherScope: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["app", "session_id_hash"],
  "properties": {
    "app": {"enum": ["admin", "restaurant"]},
    "session_id_hash": {"type": "string", "pattern": "^[0-9a-f]{64}$"}
  }
}`,
	},
	{
		// doc 09 §4.4: class B, logged with client_ip by the login handler.
		// wrong_app: a user of the other dashboard; access_closed: every
		// restaurant of the user has closed dashboard access.
		Name: "auth.login_failed", Class: ClassLog, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["reason", "email_hash"],
  "properties": {
    "reason": {"enum": ["bad_password", "unknown_user", "throttled", "disabled", "wrong_app", "access_closed"]},
    "email_hash": {"type": "string", "pattern": "^[0-9a-f]{64}$"}
  }
}`,
	},
	{
		// doc 09 §4.4: scoped like auth.login_succeeded.
		Name: "auth.session_revoked", Class: ClassAudit, EitherScope: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["reason"],
  "properties": {
    "reason": {"enum": ["logout", "user_disabled", "totp_reset"]}
  }
}`,
	},
	{
		// doc 09 §4.4: the user changed their password with the current one;
		// every other session of the user is revoked. Scoped like
		// auth.login_succeeded.
		Name: "auth.password_changed", Class: ClassAudit, EitherScope: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "properties": {}
}`,
	},
	{
		// doc 09 §4.4: a confirmed TOTP enrolment (D-09, D-36); every other
		// session of the user is revoked. Scoped like auth.login_succeeded;
		// role is the internal user's first role, or the membership's role
		// of each tenant event (null for a restaurant user with no active
		// membership).
		Name: "auth.totp_enrolled", Class: ClassAudit, EitherScope: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["user_kind", "role"],
  "properties": {
    "user_kind": {"enum": ["internal", "restaurant"]},
    "role": {"type": ["string", "null"], "maxLength": 100}
  }
}`,
	},
	{
		// doc 09 §4.4: class B, logged with client_ip by the TOTP handlers. A
		// failure counts towards the account's limit (D-100).
		Name: "auth.totp_failed", Class: ClassLog, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["user_id", "reason"],
  "properties": {
    "user_id": {"type": "string", "format": "uuid"},
    "reason": {"enum": ["bad_code", "bad_recovery_code", "throttled"]}
  }
}`,
	},
	{
		// doc 09 §4.4: a recovery code completed a login; it cannot be used
		// again.
		Name: "auth.recovery_code_used", Class: ClassAudit, Platform: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["remaining_codes"],
  "properties": {
    "remaining_codes": {"type": "integer", "minimum": 0, "maximum": 10}
  }
}`,
	},
	{
		// doc 09 §4.9: a Platform Owner approved a fixed public word (D-114). A
		// platform event; the label is never in it.
		Name: "vocabulary.label_approved", Class: ClassAudit, Platform: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["kind", "code", "locale", "text_changed"],
  "properties": {
    "kind": {"enum": ["dietary", "allergen", "price_label", "taste_tag", "featured_type", "dietary_attribute", "cooking_request"]},
    "code": {"type": "string", "pattern": "^[a-z_]{1,40}$"},
    "locale": {"enum": ["kn", "hi", "ta"]},
    "text_changed": {"type": "boolean"}
  }
}`,
	},
	{
		// doc 09 §4.4: the worker sent the email of an auth token
		// (notify.auth_email) or one of its other email jobs; a platform event
		// of the system. review_requested is in old rows only.
		Name: "email.sent", Class: ClassAudit, Platform: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["template", "provider_message_id"],
  "properties": {
    "template": {"enum": ["invitation", "password_reset", "review_requested", "changes_requested", "translation_changes_requested",
      "menu_approval", "menu_sent_back", "team_changes", "owner_notice"]},
    "provider_message_id": {"type": "string", "minLength": 1, "maxLength": 256}
  }
}`,
	},
	{
		// doc 09 §4.4: class A for an active user of the app, scoped like
		// auth.login_succeeded, without reason; otherwise a class B log line
		// with client_ip and the reason no email is sent.
		Name: "auth.password_reset_requested", Class: ClassAudit, EitherScope: true, AlsoLogged: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["email_hash"],
  "properties": {
    "email_hash": {"type": "string", "pattern": "^[0-9a-f]{64}$"},
    "reason": {"enum": ["unknown_user", "wrong_app", "disabled", "invited", "reset_limited"]},
    "user_id": {"type": "string", "format": "uuid"}
  }
}`,
	},
	{
		// doc 09 §4.4: a reset link set a new password; every session of the
		// user is revoked. Scoped like auth.login_succeeded.
		Name: "auth.password_reset_completed", Class: ClassAudit, EitherScope: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "properties": {}
}`,
	},
	{
		// doc 09 §4.4: a Manager or Owner invited a member (D-41), a restaurant
		// event; a Platform Owner invited an internal user, a platform event.
		// invited_role is the role key, expires_at the end of the link,
		// invitation_id the auth_tokens row of the invitation.
		Name: "user.invited", Class: ClassAudit, EitherScope: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["invited_role", "expires_at", "invitation_id"],
  "properties": {
    "invited_role": {"type": "string", "maxLength": 100},
    "expires_at": {"type": "string", "format": "date-time"},
    "invitation_id": {"type": "string", "format": "uuid"}
  }
}`,
	},
	{
		// doc 09 §4.4: class B. A restaurant invitation was answered as a
		// success but suppressed: the email belongs to an internal or a
		// disabled user. No email is logged, only its hash.
		Name: "user.invite_suppressed", Class: ClassLog, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["reason", "email_hash"],
  "properties": {
    "reason": {"enum": ["invite_suppressed"]},
    "email_hash": {"type": "string", "pattern": "^[0-9a-f]{64}$"}
  }
}`,
	},
	{
		// doc 09 §4.4: the invitee opened the link; one event per restaurant
		// whose invited membership became active, one platform event for an
		// internal user.
		Name: "user.invitation_accepted", Class: ClassAudit, EitherScope: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["invitation_id", "seconds_since_invite"],
  "properties": {
    "invitation_id": {"type": "string", "format": "uuid"},
    "seconds_since_invite": {"type": "integer", "minimum": 0}
  }
}`,
	},
	{
		// doc 09 §4.4: an invitation link passed its expiry unused; recorded
		// once per token by the daily job identity.expire_invitations, as the
		// system. A restaurant event for each restaurant of the invited
		// memberships, a platform event for an internal user's invitation.
		Name: "user.invitation_expired", Class: ClassAudit, EitherScope: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["invitation_id"],
  "properties": {
    "invitation_id": {"type": "string", "format": "uuid"}
  }
}`,
	},
	{
		// doc 09 §4.4: an internal user's first access to a restaurant in a
		// session (once per session and restaurant); a restaurant event.
		// reason is a short note a caller may give, at most 500 characters.
		Name: "internal.restaurant_accessed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "reason": {"type": "string", "minLength": 1, "maxLength": 500}
  }
}`,
	},
	{
		// doc 09 §4.4: a restaurant was created by the Menuly team (D-105).
		Name: "restaurant.created", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["slug", "kind"],
  "properties": {
    "slug": {"type": "string", "minLength": 3, "maxLength": 40},
    "kind": {"enum": ["pilot", "test", "demo", "internal"]}
  }
}`,
	},
	{
		// doc 09 §4.3, §4.4: the restaurant's kind changed (D-105).
		Name: "restaurant.kind_changed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["from", "to"],
  "properties": {
    "from": {"enum": ["pilot", "test", "demo", "internal"]},
    "to": {"enum": ["pilot", "test", "demo", "internal"]}
  }
}`,
	},
	{
		// doc 09 §4.4: the slug changed; the old one redirects for good (D-02).
		Name: "restaurant.slug_changed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["from", "to"],
  "properties": {
    "from": {"type": "string", "minLength": 3, "maxLength": 40},
    "to": {"type": "string", "minLength": 3, "maxLength": 40}
  }
}`,
	},
	{
		// doc 09 §4.4: the Menuly team member who owns the account changed
		// (D-40); user IDs, or null for none.
		Name: "restaurant.assignee_changed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["from", "to"],
  "properties": {
    "from": {"type": ["string", "null"], "format": "uuid"},
    "to": {"type": ["string", "null"], "format": "uuid"}
  }
}`,
	},
	{
		// doc 09 §4.4: contact details changed. Field names only: no value
		// reaches the audit log (doc 03 §10).
		Name: "profile.updated", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["fields_changed"],
  "properties": {
    "fields_changed": {
      "type": "array",
      "minItems": 1,
      "uniqueItems": true,
      "items": {"enum": ["phone", "whatsapp", "email", "address_line1", "address_line2", "locality", "city", "pincode", "maps_url"]}
    }
  }
}`,
	},
	{
		// doc 09 §4.8: class B, logged by the host check for a restaurant
		// host no restaurant ever had (a mistyped slug). host_label is the
		// slug, truncated.
		Name: "public.host_not_found", Class: ClassLog, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["host_label", "status"],
  "properties": {
    "host_label": {"type": "string", "maxLength": 63},
    "status": {"type": "integer"}
  }
}`,
	},
	{
		// doc 09 §4.8: class B, a printed code was scanned. Never the code: a
		// table's code opens that table.
		Name: "public.qr_redirected", Class: ClassLog, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["kind", "restaurant_id", "restaurant_status", "status"],
  "properties": {
    "kind": {"enum": ["restaurant", "table"]},
    "restaurant_id": ` + uuidSchema + `,
    "restaurant_status": {"enum": ["onboarding", "active", "paused", "churned"]},
    "status": {"type": "integer"}
  }
}`,
	},
	{
		// doc 09 §4.4: a member's role changed; never the Owner's (D-41).
		Name: "membership.role_changed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["from", "to"],
  "properties": {
    "from": {"type": "string", "maxLength": 100},
    "to": {"type": "string", "maxLength": 100}
  }
}`,
	},
	{
		// doc 09 §4.5: the team recorded the restaurant's request for a change
		// (D-144). Who asked and the note are never here.
		Name: "change_request.recorded", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["asked_via", "has_screenshot"],
  "properties": {
    "asked_via": {"enum": ["phone", "whatsapp", "email", "in_person"]},
    "has_screenshot": {"type": "boolean"}
  }
}`,
	},
	{
		// doc 09 §4.4: the Owner or a Platform Owner turned a role switch off
		// or on (D-115).
		Name: "restaurant.role_switch_changed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["switch_key", "from", "to"],
  "properties": {
    "switch_key": {"type": "string", "maxLength": 60},
    "from": {"type": "boolean"},
    "to": {"type": "boolean"}
  }
}`,
	},
	{
		// doc 09 §4.4: a member was removed; never the Owner (D-41).
		Name: "membership.removed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["membership_id"],
  "properties": {
    "membership_id": {"type": "string", "format": "uuid"}
  }
}`,
	},
	{
		// doc 09 §4.4: a Platform Owner or Menuly Admin moved the Owner role
		// to another active member, with evidence (D-41, D-101); the former
		// Owner became a Manager. The evidence is a short statement of how
		// the restaurant agreed.
		Name: "membership.ownership_transferred", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["from_user_id", "to_user_id", "evidence"],
  "properties": {
    "from_user_id": {"type": "string", "format": "uuid"},
    "to_user_id": {"type": "string", "format": "uuid"},
    "evidence": {"type": "string", "minLength": 1, "maxLength": 2000}
  }
}`,
	},
	{
		// doc 09 §4.4: a Platform Owner changed an internal user's roles; from
		// and to are role keys. A platform event.
		Name: "user.internal_roles_changed", Class: ClassAudit, Platform: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["from", "to"],
  "properties": {
    "from": {"type": "array", "maxItems": 20, "items": {"type": "string", "maxLength": 100}},
    "to": {"type": "array", "maxItems": 20, "items": {"type": "string", "maxLength": 100}}
  }
}`,
	},
	{
		// doc 09 §4.4: a Platform Owner disabled an internal user; every
		// session of the user is revoked. A platform event.
		Name: "user.disabled", Class: ClassAudit, Platform: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "properties": {}
}`,
	},
	{
		// doc 09 §4.4: a user's second factor and recovery codes were removed
		// after an out-of-band identity check; every session of the user is
		// revoked and the next login enrols a new factor. reset_by is the
		// Platform Owner's user ID, or break_glass for the command of the
		// recovery procedure (D-50). A platform event.
		Name: "auth.totp_reset", Class: ClassAudit, Platform: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["reset_by", "verification_method"],
  "properties": {
    "reset_by": {"type": "string", "pattern": "^(break_glass|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$"},
    "verification_method": {"enum": ["video_call", "in_person", "phone_known_number", "break_glass"]}
  }
}`,
	},
	{
		// doc 09 §4.4: the break-glass procedure was used (D-50); the same
		// operation also has a GitHub issue. operator is the issue label
		// issue-<n>, never a name. The target is the user whose factor is reset.
		// A platform event.
		Name: "auth.break_glass_used", Class: ClassAudit, Platform: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["operator", "reason"],
  "properties": {
    "operator": {"type": "string", "pattern": "^issue-[1-9][0-9]{0,8}$"},
    "reason": {"type": "string", "minLength": 1, "maxLength": 500}
  }
}`,
	},
	{
		// doc 09 §4.5: a category was added. The target is the category.
		Name: "category.created", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["fields_changed"],
  "properties": {
    "fields_changed": {"type": "array", "minItems": 1, "uniqueItems": true, "items": {"enum": ["name"]}}
  }
}`,
	},
	{
		// doc 09 §4.5: a category's name or its visibility (a fast-update
		// field, D-44, D-106) changed. Field names only.
		Name: "category.updated", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["fields_changed"],
  "properties": {
    "fields_changed": {"type": "array", "minItems": 1, "uniqueItems": true, "items": {"enum": ["name", "visibility"]}}
  }
}`,
	},
	{
		// doc 09 §4.5: a category was archived; fields_changed is empty.
		Name: "category.archived", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["fields_changed"],
  "properties": {
    "fields_changed": {"type": "array", "maxItems": 0}
  }
}`,
	},
	{
		// An archived category came back with an earlier version of the live menu
		// (D-197).
		Name: "category.restored", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["fields_changed"],
  "properties": {
    "fields_changed": {"type": "array", "maxItems": 0}
  }
}`,
	},
	{
		// doc 09 §4.5: the categories were put in a new order; moved_count is
		// the number of categories whose position changed. The target is the menu.
		Name: "category.reordered", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["moved_count"],
  "properties": {
    "moved_count": {"type": "integer", "minimum": 1}
  }
}`,
	},
	{
		// doc 09 §4.5: class B, logged when a save carries a version that is
		// no longer the row's (FR-4.12). Nothing is overwritten.
		Name: "edit.conflict_detected", Class: ClassLog, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["target_type", "target_id", "expected_version", "actual_version"],
  "properties": {
    "target_type": {"enum": ["category", "item", "revision", "restaurant", "review_request", "translation"]},
    "target_id": {"type": "string", "format": "uuid"},
    "expected_version": {"type": "integer"},
    "actual_version": {"type": "integer"}
  }
}`,
	},
	{
		// doc 09 §4.5: class B, logged when a save fails validation. Field
		// names and codes only, never a value.
		Name: "edit.validation_failed", Class: ClassLog, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["target_type", "field_errors"],
  "properties": {
    "target_type": {"enum": ["category", "item", "revision", "restaurant", "review_request", "translation", "vocabulary"]},
    "field_errors": {
      "type": "array",
      "items": {
        "type": "object",
        "additionalProperties": false,
        "required": ["field", "code"],
        "properties": {"field": {"type": "string", "maxLength": 100}, "code": {"type": "string", "maxLength": 100}}
      }
    }
  }
}`,
	},
	{
		// doc 09 §4.5: an item was added with its first price entries and
		// draft. The target is the item. Creating prices is not a price
		// change, so there is no item.prices_updated for it.
		Name: "item.created", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["category_id", "price_mode", "created_via"],
  "properties": {
    "category_id": {"type": "string", "format": "uuid"},
    "price_mode": {"enum": ["listed", "on_request"]},
    "created_via": {"enum": ["manual", "import"]}
  }
}`,
	},
	{
		// doc 09 §4.5: an item's category, position or visibility changed
		// (D-44). One event per item.
		Name: "item.structure_updated", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["changes"],
  "properties": {
    "changes": {"type": "array", "minItems": 1, "uniqueItems": true, "items": {"enum": ["category", "order", "visibility"]}}
  }
}`,
	},
	{
		// doc 09 §4.5: an item was archived (FR-4.13).
		Name: "item.archived", Class: ClassAudit, Version: 1,
		Schema: `{"type": "object", "additionalProperties": false, "properties": {}}`,
	},
	{
		// An archived item came back with an earlier version of the live menu
		// (D-197).
		Name: "item.restored", Class: ClassAudit, Version: 1,
		Schema: `{"type": "object", "additionalProperties": false, "properties": {}}`,
	},
	{
		// doc 09 §4.5: a revision of an item's governed content was created
		// as a draft. provenance names, for each field present, who entered it.
		Name: "revision.created", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["revision_no", "based_on_revision_id", "fields_present", "provenance"],
  "properties": {
    "revision_no": {"type": "integer", "minimum": 1},
    "based_on_revision_id": {"type": ["string", "null"], "format": "uuid"},
    "fields_present": {"type": "array", "minItems": 1, "uniqueItems": true, "items": {"enum": ["name_en", "description_en", "ingredients_en", "portion_en", "dietary_class", "jain_friendly", "vegan", "allergen_state", "allergen_codes", "offers", "offer_valid_from", "offer_valid_to", "cook_minutes", "spice_level", "serves_min", "serves_max", "calories_kcal", "highlight", "pairs_with"]}},
    "provenance": {
      "type": "object",
      "propertyNames": {"enum": ["name_en", "description_en", "ingredients_en", "portion_en", "dietary_class", "jain_friendly", "vegan", "allergen_state", "allergen_codes", "offers", "offer_valid_from", "offer_valid_to", "cook_minutes", "spice_level", "serves_min", "serves_max", "calories_kcal", "highlight", "pairs_with"]},
      "additionalProperties": {"enum": ["team_entered", "restaurant_provided", "ai_extracted"]}
    }
  }
}`,
	},
	{
		// doc 09 §4.5: an explicit save of a draft; save_seq is the draft's
		// version after the save. Field names only, never a value.
		Name: "revision.saved", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["save_seq", "fields_changed"],
  "properties": {
    "save_seq": {"type": "integer", "minimum": 2},
    "fields_changed": {"type": "array", "minItems": 1, "uniqueItems": true, "items": {"enum": ["name_en", "description_en", "ingredients_en", "portion_en", "dietary_class", "jain_friendly", "vegan", "allergen_state", "allergen_codes", "offers", "offer_valid_from", "offer_valid_to", "cook_minutes", "spice_level", "serves_min", "serves_max", "calories_kcal", "highlight", "pairs_with"]}}
  }
}`,
	},
	{
		// doc 09 §4.5: a draft's allergen state or codes were set or changed
		// (D-16). Only the state and the number of codes are recorded.
		Name: "revision.allergen_state_set", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["state", "codes_count"],
  "properties": {
    "state": {"enum": ["contains", "none_confirmed", "not_provided"]},
    "codes_count": {"type": "integer", "minimum": 0, "maximum": 9}
  }
}`,
	},
	{
		// doc 09 §4.5: a revision of an item's governed content changed state
		// (submit, internal review, return, send, approve, supersede, request
		// changes, withdraw). comment_present says whether a comment came with
		// the move; the comment itself is never recorded.
		Name: "revision.state_changed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["from", "to", "comment_present"],
  "properties": {
    "from": {"enum": ["draft", "internal_review", "awaiting_approval", "changes_requested", "approved", "superseded", "discarded"]},
    "to": {"enum": ["draft", "internal_review", "awaiting_approval", "changes_requested", "approved", "superseded", "discarded"]},
    "comment_present": {"type": "boolean"}
  }
}`,
	},
	{
		// doc 09 §4.6: an approval of an item revision, a photo or a translation (D-11, D-12, D-101,
		// D-108 to D-110). The evidence note is never recorded here; the
		// approvals row holds it. review_request_id and seconds_since_sent are
		// null outside a review request; evidence_method and agreed_by_user_id
		// are null without evidence; evidence_asset_id is null, as a screenshot is
		// reached through change_request_id.
		Name: "approval.recorded", Class: ClassAudit, Version: 2,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["approval_id", "target_type", "target_id", "target_content_sha256", "approver_user_id", "approver_capacity", "channel", "approved_at",
               "recorded_by_user_id", "evidence_asset_id", "evidence_method", "agreed_by_user_id", "review_request_id", "seconds_since_sent",
               "change_request_id"],
  "properties": {
    "approval_id": {"type": "string", "format": "uuid"},
    "target_type": {"enum": ["item_revision", "photo_version", "branding_revision", "item_translation", "text_translation"]},
    "target_id": {"type": "string", "format": "uuid"},
    "target_content_sha256": {"type": "string", "pattern": "^[0-9a-f]{64}$"},
    "approver_user_id": {"type": "string", "format": "uuid"},
    "approver_capacity": {"enum": ["restaurant_approver", "menuly_language_approver", "menuly_on_behalf", "platform_owner_own_edit", "menuly_on_request"]},
    "channel": {"enum": ["in_app_save_and_approve", "in_app_review", "external_recorded", "internal_on_behalf"]},
    "approved_at": {"type": "string", "format": "date-time"},
    "recorded_by_user_id": {"type": ["string", "null"], "format": "uuid"},
    "evidence_asset_id": {"type": "null"},
    "evidence_method": {"enum": ["whatsapp", "phone", "in_person", "email", null]},
    "agreed_by_user_id": {"type": ["string", "null"], "format": "uuid"},
    "review_request_id": {"type": ["string", "null"], "format": "uuid"},
    "seconds_since_sent": {"type": ["integer", "null"], "minimum": 0},
    "change_request_id": {"type": ["string", "null"], "format": "uuid"}
  }
}`,
	},
	{
		// doc 09 §4.6: the restaurant confirmed a version's diet and allergen details (D-117);
		// recorded_by is the team member who wrote down a confirmation given by phone or
		// WhatsApp. The details themselves are never recorded.
		Name: "item.dietary_confirmed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["revision_id", "via", "confirmed_by", "recorded_by"],
  "properties": {
    "revision_id": {"type": "string", "format": "uuid"},
    "via": {"enum": ["app", "phone", "whatsapp"]},
    "confirmed_by": {"type": "string", "format": "uuid"},
    "recorded_by": {"type": ["string", "null"], "format": "uuid"}
  }
}`,
	},
	{
		// doc 09 §4.6: changes were requested on an item revision, a photo or a translation. Outside a
		// review request review_request_id and seconds_since_sent are null. A
		// decision on the restaurant's behalf (on_behalf) names how the
		// restaurant asked (evidence_method) and who (agreed_by_user_id); the
		// comment and the evidence note are never recorded.
		Name: "review.changes_requested", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["review_request_id", "target_type", "target_id", "seconds_since_sent", "on_behalf", "evidence_method", "agreed_by_user_id"],
  "properties": {
    "review_request_id": {"type": ["string", "null"], "format": "uuid"},
    "target_type": {"enum": ["item_revision", "photo_version", "branding_revision", "item_translation", "text_translation"]},
    "target_id": {"type": "string", "format": "uuid"},
    "seconds_since_sent": {"type": ["integer", "null"], "minimum": 0},
    "on_behalf": {"type": "boolean"},
    "evidence_method": {"enum": ["whatsapp", "phone", "in_person", "email", null]},
    "agreed_by_user_id": {"type": ["string", "null"], "format": "uuid"}
  }
}`,
	},
	{
		// doc 09 §4.6: the team sent the whole menu for the restaurant's approval
		// (D-143); counts only.
		Name: "onboarding.sent", Class: ClassAudit, Version: 2,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["revision_count", "translation_count", "unchecked_translation_count", "photo_count"],
  "properties": {
    "revision_count": {"type": "integer", "minimum": 0},
    "translation_count": {"type": "integer", "minimum": 0},
    "unchecked_translation_count": {"type": "integer", "minimum": 0},
    "photo_count": {"type": "integer", "minimum": 0},
    "branding_count": {"type": "integer", "minimum": 0, "maximum": 1}
  }
}`,
	},
	{
		// doc 09 §4.6: an Owner or a Manager approved the whole menu, which ends
		// onboarding.
		Name: "onboarding.approved", Class: ClassAudit, Version: 2,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["revision_count", "translation_count", "dietary_confirmed_count", "seconds_since_sent", "photo_count"],
  "properties": {
    "revision_count": {"type": "integer", "minimum": 0},
    "translation_count": {"type": "integer", "minimum": 0},
    "dietary_confirmed_count": {"type": "integer", "minimum": 0},
    "seconds_since_sent": {"type": "integer", "minimum": 0},
    "photo_count": {"type": "integer", "minimum": 0},
    "branding_count": {"type": "integer", "minimum": 0, "maximum": 1}
  }
}`,
	},
	{
		// doc 09 §4.6: an Owner or a Manager sent the menu back; never the
		// comments.
		Name: "onboarding.changes_requested", Class: ClassAudit, Version: 2,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["revision_count", "translation_count", "seconds_since_sent", "photo_count"],
  "properties": {
    "revision_count": {"type": "integer", "minimum": 0},
    "translation_count": {"type": "integer", "minimum": 0},
    "seconds_since_sent": {"type": "integer", "minimum": 0},
    "photo_count": {"type": "integer", "minimum": 0},
    "branding_count": {"type": "integer", "minimum": 0, "maximum": 1}
  }
}`,
	},
	{
		// doc 09 §4.6: the team created a review request (D-40). target_types
		// counts the targets by type.
		Name: "review_request.created", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["target_count", "target_types"],
  "properties": {
    "target_count": {"type": "integer", "minimum": 1, "maximum": 300},
    "target_types": {
      "type": "object",
      "propertyNames": {"enum": ["item_revision", "photo_version", "branding_revision", "item_translation", "text_translation"]},
      "additionalProperties": {"type": "integer", "minimum": 1}
    }
  }
}`,
	},
	{
		// doc 09 §4.6: the team sent a review request to the restaurant.
		Name: "review_request.sent", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["target_count", "notify_channel"],
  "properties": {
    "target_count": {"type": "integer", "minimum": 1, "maximum": 300},
    "notify_channel": {"enum": ["email"]}
  }
}`,
	},
	{
		// doc 09 §4.6: a restaurant user with content.approve opened a sent or
		// closed review request for the first time (first_view is true: later
		// opens are not recorded).
		Name: "review_request.viewed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["first_view", "seconds_since_sent"],
  "properties": {
    "first_view": {"type": "boolean"},
    "seconds_since_sent": {"type": ["integer", "null"], "minimum": 0}
  }
}`,
	},
	{
		// doc 09 §4.6: the Menuly team member who follows up a review request
		// changed (D-40); user IDs, or null for none.
		Name: "review_request.assignee_changed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["from", "to"],
  "properties": {
    "from": {"type": ["string", "null"], "format": "uuid"},
    "to": {"type": ["string", "null"], "format": "uuid"}
  }
}`,
	},
	{
		// doc 09 §4.6: a review request ended: every target decided or set
		// aside because its item was archived (completed, or
		// partially_completed when some got changes requested), or the team
		// cancelled it. The counts are those at the end; duration_s runs from
		// the send, null for a request cancelled before it was sent.
		Name: "review_request.closed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["state", "approved_count", "changes_requested_count", "pending_count", "archived_count", "duration_s"],
  "properties": {
    "state": {"enum": ["completed", "partially_completed", "cancelled"]},
    "approved_count": {"type": "integer", "minimum": 0},
    "changes_requested_count": {"type": "integer", "minimum": 0},
    "pending_count": {"type": "integer", "minimum": 0},
    "archived_count": {"type": "integer", "minimum": 0},
    "duration_s": {"type": ["integer", "null"], "minimum": 0}
  }
}`,
	},
	{
		// doc 09 §4.5: an item's price mode or price entries changed (a
		// fast-update field). before and after list the entries as
		// {label, amount_paise}; label is the standard label's code or the
		// custom text, null for an unlabelled single entry.
		Name: "item.prices_updated", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["before", "after", "price_mode_before", "price_mode_after", "in_published_baseline"],
  "properties": {
    "before": {"$ref": "#/$defs/entries"},
    "after": {"$ref": "#/$defs/entries"},
    "price_mode_before": {"enum": ["listed", "on_request"]},
    "price_mode_after": {"enum": ["listed", "on_request"]},
    "in_published_baseline": {"type": "boolean"}
  },
  "$defs": {
    "entries": {
      "type": "array",
      "maxItems": 6,
      "items": {
        "type": "object",
        "additionalProperties": false,
        "required": ["label", "amount_paise"],
        "properties": {"label": {"type": ["string", "null"], "maxLength": 30}, "amount_paise": {"type": "integer", "minimum": 1}}
      }
    }
  }
}`,
	},
	{
		// doc 09 §4.5: an item's availability or its unavailable display
		// rule changed (a rule change has from equal to to). unavailable_display
		// is the item's own rule, null for the restaurant's default.
		Name: "item.availability_updated", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["from", "to", "unavailable_display", "in_published_baseline"],
  "properties": {
    "from": {"enum": ["available", "unavailable"]},
    "to": {"enum": ["available", "unavailable"]},
    "unavailable_display": {"enum": ["hide", "show_as_unavailable", null]},
    "in_published_baseline": {"type": "boolean"}
  }
}`,
	},
	{
		// doc 09 §4.5: how prices show tax changed (a fast-update field).
		Name: "restaurant.tax_display_changed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["from", "to"],
  "properties": {
    "from": {"enum": ["inclusive", "exclusive", "not_specified"]},
    "to": {"enum": ["inclusive", "exclusive", "not_specified"]}
  }
}`,
	},
	{
		// doc 09 §4.5: whether search engines may list the menu (D-34).
		Name: "restaurant.search_indexing_changed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["from", "to"],
  "properties": {
    "from": {"enum": ["on", "off"]},
    "to": {"enum": ["on", "off"]}
  }
}`,
	},
	{
		// doc 09 §4.5: the restaurant's default for unavailable items changed.
		Name: "restaurant.unavailable_default_changed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["from", "to"],
  "properties": {
    "from": {"enum": ["hide", "show_as_unavailable"]},
    "to": {"enum": ["hide", "show_as_unavailable"]}
  }
}`,
	},
	{
		// doc 09 §4.9: the languages the menu shows changed (D-120).
		Name: "restaurant.languages_changed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["from", "to"],
  "properties": {
    "from": {"type": "array", "items": {"enum": ["en", "kn", "hi", "ta"]}},
    "to": {"type": "array", "items": {"enum": ["en", "kn", "hi", "ta"]}}
  }
}`,
	},
	{
		// doc 09 §4.9: a translation was written; from is null. The text is never
		// recorded.
		Name: "translation.created", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["locale", "subject_type", "origin", "from", "to"],
  "properties": {
    "locale": {"enum": ["kn", "hi", "ta"]},
    "subject_type": {"enum": ["item", "category_name", "price_label_custom", "restaurant"]},
    "origin": {"enum": ["human", "ai_draft"]},
    "from": {"type": "null"},
    "to": {"enum": ["draft", "checked", "awaiting_approval", "changes_requested", "approved", "outdated", "superseded", "discarded"]}
  }
}`,
	},
	{
		// doc 09 §4.9: a translation was checked, approved, superseded, discarded or
		// returned to draft.
		Name: "translation.state_changed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["locale", "subject_type", "origin", "from", "to"],
  "properties": {
    "locale": {"enum": ["kn", "hi", "ta"]},
    "subject_type": {"enum": ["item", "category_name", "price_label_custom", "restaurant"]},
    "origin": {"enum": ["human", "ai_draft"]},
    "from": {"enum": ["draft", "checked", "awaiting_approval", "changes_requested", "approved", "outdated", "superseded", "discarded"]},
    "to": {"enum": ["draft", "checked", "awaiting_approval", "changes_requested", "approved", "outdated", "superseded", "discarded"]}
  }
}`,
	},
	{
		// doc 09 §4.9: an English change made an approved translation outdated.
		Name: "translation.marked_outdated", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["locale", "subject_type", "source_revision_id"],
  "properties": {
    "locale": {"enum": ["kn", "hi", "ta"]},
    "subject_type": {"enum": ["item", "category_name", "price_label_custom", "restaurant"]},
    "source_revision_id": {"type": ["string", "null"], "format": "uuid"}
  }
}`,
	},
	{
		// doc 09 §4.7: the team asked to upload a file. The target is the upload.
		Name: "media.upload_requested", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["purpose", "declared_bytes"],
  "properties": {
    "purpose": {"enum": ["menu_source", "menu_source_own", "dish_photo", "change_request_proof", "logo", "cover"]},
    "declared_bytes": {"type": "integer", "minimum": 1}
  }
}`,
	},
	{
		// doc 09 §4.7: the worker accepted an upload. The target is the upload.
		Name: "media.upload_validated", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["asset_id", "detected_type", "bytes", "width", "height", "megapixels", "sha256_prefix"],
  "properties": {
    "asset_id": {"type": "string", "format": "uuid"},
    "detected_type": {"enum": ["image/jpeg", "image/png", "image/webp", "application/pdf"]},
    "bytes": {"type": "integer", "minimum": 1},
    "width": {"type": "integer", "minimum": 1},
    "height": {"type": "integer", "minimum": 1},
    "megapixels": {"type": "number", "minimum": 0},
    "sha256_prefix": {"type": "string", "pattern": "^[0-9a-f]{12}$"}
  }
}`,
	},
	{
		// doc 09 §4.7: class B, a refused upload.
		Name: "media.upload_rejected", Class: ClassLog, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["reason", "detected_type", "bytes", "megapixels"],
  "properties": {
    "restaurant_id": {"type": "string", "format": "uuid"},
    "reason": {"enum": ["too_large", "wrong_type", "heic_not_supported", "too_many_pixels", "too_many_pages", "password_protected", "unreadable"]},
    "detected_type": {"enum": ["", "image/jpeg", "image/png", "image/webp", "image/heic", "application/pdf"]},
    "bytes": {"type": "integer", "minimum": 0},
    "megapixels": {"type": "number", "minimum": 0}
  }
}`,
	},
	{
		// doc 09 §4.9: the small pictures of a dish photo were made. The target
		// is the upload.
		Name: "media.renditions_generated", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["asset_id", "formats", "widths", "ms"],
  "properties": {
    "asset_id": {"type": "string", "format": "uuid"},
    "formats": {"type": "array", "minItems": 1, "items": {"enum": ["webp", "jpeg"]}},
    "widths": {"type": "array", "minItems": 1, "items": {"type": "integer", "minimum": 1}},
    "ms": {"type": "integer", "minimum": 0}
  }
}`,
	},
	{
		// doc 09 §4.9: a new version of a dish's photo. The target is the version.
		Name: "photo_version.created", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["version_no", "source", "source_asset_id", "edited_asset_id"],
  "properties": {
    "version_no": {"type": "integer", "minimum": 1},
    "source": {"enum": ["restaurant_original", "ai_generated"]},
    "source_asset_id": {"type": "string", "format": "uuid"},
    "edited_asset_id": {"type": ["string", "null"], "format": "uuid"}
  }
}`,
	},
	{
		// doc 09 §4.9: the integrity check of a version, point by point. The
		// target is the version.
		Name: "photo_version.integrity_checklist_completed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["checklist"],
  "properties": {
    "checklist": {"type": "object", "minProperties": 1, "additionalProperties": {"type": "boolean"}}
  }
}`,
	},
	{
		// doc 09 §4.9: a dish's photo was removed; its files are kept. The
		// target is the version the dish showed.
		Name: "photo_version.removed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["item_id"],
  "properties": {
    "item_id": {"type": "string", "format": "uuid"}
  }
}`,
	},
	{
		// doc 09 §4.4: a version of the branding was saved. The target is the
		// version; fields_changed names what differs from the one shown before,
		// with no text of it.
		Name: "branding_revision.created", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["revision_no", "fields_changed"],
  "properties": {
    "revision_no": {"type": "integer", "minimum": 1},
    "fields_changed": {"type": "array", "uniqueItems": true, "items": {"enum": ["display_name", "slogan", "description", "template", "main_colour", "accent_colour", "effects", "logo", "cover", "google_rating", "google_reviews"]}}
  }
}`,
	},
	{
		Name: "branding_revision.state_changed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["from", "to"],
  "properties": {
    "from": {"enum": ["waiting", "changes_requested", "approved"]},
    "to": {"enum": ["changes_requested", "approved", "superseded"]}
  }
}`,
	},
	{
		// doc 09 §4.9: a printed menu is to be read. The target is the import.
		Name: "import.created", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["files", "pages", "locales"],
  "properties": {
    "files": {"type": "integer", "minimum": 1},
    "pages": {"type": "integer", "minimum": 1, "maximum": 30},
    "locales": {"type": "array", "items": {"enum": ["en", "kn", "hi", "ta"]}},
    "side": {"enum": ["team", "restaurant"]}
  }
}`,
	},
	{
		// doc 09 §4.9: reading ended with at least one page read.
		Name: "import.extraction_completed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["pages", "pages_failed", "rows"],
  "properties": {
    "pages": {"type": "integer", "minimum": 1},
    "pages_failed": {"type": "integer", "minimum": 0},
    "rows": {"type": "integer", "minimum": 0}
  }
}`,
	},
	{
		// doc 09 §4.9: reading ended with no page read.
		Name: "import.extraction_failed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["pages", "pages_failed"],
  "properties": {
    "pages": {"type": "integer", "minimum": 1},
    "pages_failed": {"type": "integer", "minimum": 1}
  }
}`,
	},
	{
		// doc 09 §4.9: a person accepted or rejected a row of an import. The
		// target is the row; corrected says they changed what was read (ME-4).
		Name: "import.row_reviewed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["kind", "decision", "corrected", "added"],
  "properties": {
    "kind": {"enum": ["category", "item"]},
    "decision": {"enum": ["accepted", "rejected"]},
    "corrected": {"type": "boolean"},
    "added": {"type": "boolean"}
  }
}`,
	},
	{
		// doc 09 §4.9: the checked rows of an import were added to the menu, once.
		// The target is the import; counts only.
		Name: "import.applied", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["categories", "items", "translations", "not_added"],
  "properties": {
    "categories": {"type": "integer", "minimum": 0},
    "items": {"type": "integer", "minimum": 0},
    "translations": {"type": "integer", "minimum": 0},
    "not_added": {"type": "integer", "minimum": 0},
    "side": {"enum": ["team", "restaurant"]}
  }
}`,
	},
	{
		// doc 09 §4.9: one call to the AI provider ended. The target is the run;
		// never the text read.
		Name: "ai_run.completed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["provider", "model", "prompt_version", "latency_ms"],
  "properties": {
    "provider": {"type": "string", "maxLength": 50},
    "model": {"type": "string", "maxLength": 50},
    "prompt_version": {"type": "string", "maxLength": 50},
    "pages": {"type": "integer", "minimum": 0},
    "latency_ms": {"type": "integer", "minimum": 0},
    "input_tokens": {"type": "integer", "minimum": 0},
    "output_tokens": {"type": "integer", "minimum": 0},
    "cost_estimate_paise": {"type": "integer", "minimum": 0},
    "error_code": {"type": "string", "maxLength": 100}
  }
}`,
	},
	// Tables and ordering (doc 09 §4, D-121 to D-126, D-170, D-171). Payloads
	// hold IDs, counts, amounts in paise and codes only.
	// The restaurant's code was saved as a file (doc 09 §4.8).
	ordered("qr.downloaded", `{"format": {"enum": ["png", "svg"]}}`),
	ordered("table.created", `{"table_id": `+uuidSchema+`}`),
	ordered("table.renamed", `{"table_id": `+uuidSchema+`}`),
	ordered("table.removed", `{"table_id": `+uuidSchema+`}`),
	ordered("ordering_settings.changed", `{"ordering_on": {"type": "boolean"}, "order_route": {"enum": ["staff_first", "kitchen"]}}`),
	ordered("member.counter_access_changed", `{"membership_id": `+uuidSchema+`, "from": {"type": "boolean"}, "to": {"type": "boolean"}}`),
	ordered("cancel_rule.changed", `{"from": {"enum": ["staff", "managers", "until_cooking"]}, "to": {"enum": ["staff", "managers", "until_cooking"]}}`),
	ordered("kitchen_locale.changed", `{"from": {"enum": ["en", "kn", "hi", "ta"]}, "to": {"enum": ["en", "kn", "hi", "ta"]}}`),
	ordered("table_phone.expired", `{"table_id": `+uuidSchema+`}`),
	ordered("order.served_changed", `{"is_served": {"type": "boolean"}}`),
	ordered("order_line.takeaway_changed", `{"order_id": `+uuidSchema+`, "takeaway_quantity": {"type": "integer", "minimum": 0}}`),
	ordered("waiter_call.made", `{"table_id": `+uuidSchema+`}`),
	ordered("waiter_call.answered", `{"table_id": `+uuidSchema+`}`),
	ordered("table_phone.connected", `{"table_id": `+uuidSchema+`, "via": {"enum": ["pin", "main_phone"]}}`),
	ordered("table_phone.refused", `{"table_id": `+uuidSchema+`}`),
	ordered("table_phone.removed", `{"table_id": `+uuidSchema+`}`),
	ordered("table_phone.waiting_cleared", `{"table_id": `+uuidSchema+`, "phone_count": {"type": "integer", "minimum": 1}}`),
	ordered("table_pin.locked", `{"table_id": `+uuidSchema+`}`),
	ordered("table_visit.opened", `{"table_id": `+uuidSchema+`}`),
	ordered("table_visit.closed", `{"table_id": `+uuidSchema+`}`),
	ordered("order.kitchen_marked", `{"from": {"enum": ["in_kitchen", "being_made", "ready"]},
		"to": {"enum": ["in_kitchen", "being_made", "ready"]},
		"line_ids": {"type": "array", "items": `+uuidSchema+`, "minItems": 1, "maxItems": 200}}`),
	ordered("order.confirmed", `{"source": {"type": "string", "maxLength": 20}}`),
	{Name: "order.placed", Version: 1, Class: ClassAudit, Schema: `{"type": "object", "additionalProperties": false,
		"required": ["source", "line_count", "total_paise"], "properties": {"source": {"type": "string", "maxLength": 20},
		"table_id": ` + uuidSchema + `, "line_count": {"type": "integer", "minimum": 1}, "total_paise": {"type": "integer", "minimum": 1}}}`},
	ordered("table_phone.main_changed", `{"table_id": `+uuidSchema+`}`),
	ordered("order_line.cancelled", `{"order_id": `+uuidSchema+`, "reason_code": {"enum": ["sold_out", "ordered_by_mistake", "changed_mind", "other", "no_pin", "refused", "turned_away", "ordering_off"]}}`),
	{
		// doc 09 §4.7: the menu a first publication would put live was looked at.
		Name: "publication.preview_generated", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["diff_counts"],
  "properties": {
    "diff_counts": ` + diffCountsSchema + `
  }
}`,
	},
	{
		// doc 09 §4.7: a new version of the live menu. diff_counts counts what
		// it changed; no text of the menu.
		Name: "publication.activated", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["version_no", "kind", "published_by", "restored_from", "change_request_id", "items_in_baseline", "diff_counts"],
  "properties": {
    "version_no": {"type": "integer", "minimum": 1},
    "kind": {"enum": ["first", "save", "restore"]},
    "published_by": {"type": "string", "format": "uuid"},
    "restored_from": {"type": ["integer", "null"], "minimum": 1},
    "change_request_id": {"type": ["string", "null"], "format": "uuid"},
    "items_in_baseline": {"type": "integer", "minimum": 0},
    "diff_counts": ` + diffCountsSchema + `
  }
}`,
	},
	{
		// doc 09 §4.7: the worker made a new public menu. lag_ms counts from the
		// change that asked, source_event_id, whose row names the person (PB-8).
		Name: "public_snapshot.rendered", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["version_no", "trigger", "snapshot_sha256", "snapshot_bytes", "public_item_count", "build_ms", "lag_ms",
    "source_event_id"],
  "properties": {
    "version_no": {"type": "integer", "minimum": 1},
    "trigger": {"enum": ["publish", "change", "restore", "scheduled"]},
    "snapshot_sha256": {"type": "string", "pattern": "^[0-9a-f]{64}$"},
    "snapshot_bytes": {"type": "integer", "minimum": 1},
    "public_item_count": {"type": "integer", "minimum": 0},
    "build_ms": {"type": "integer", "minimum": 0},
    "lag_ms": {"type": ["integer", "null"], "minimum": 0},
    "source_event_id": {"type": ["string", "null"], "format": "uuid"}
  }
}`,
	},
	{
		// doc 09 §4.7: the public menu would be the same as the live one.
		Name: "public_snapshot.skipped_no_change", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["snapshot_sha256", "source_event_id"],
  "properties": {
    "snapshot_sha256": {"type": "string", "pattern": "^[0-9a-f]{64}$"},
    "source_event_id": {"type": ["string", "null"], "format": "uuid"}
  }
}`,
	},
	{
		// doc 09 §4.7: one attempt at a public menu failed; the live one stays.
		// Also logged, with restaurant_id, for the menu-consistency alert.
		Name: "publication.failed", Class: ClassAudit, AlsoLogged: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["stage", "error_code", "attempt"],
  "properties": {
    "version_no": {"type": ["integer", "null"], "minimum": 1},
    "stage": {"enum": ["copy_images", "build", "validate", "write"]},
    "error_code": {"type": "string", "maxLength": 100},
    "attempt": {"type": "integer", "minimum": 1},
    "restaurant_id": {"type": "string", "format": "uuid"}
  }
}`,
	},
	{
		// doc 09 §4.7: an offer of a dish of the live menu started or ended.
		Name: "offer.window_changed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["item_id", "change"],
  "properties": {
    "item_id": ` + uuidSchema + `,
    "change": {"enum": ["started", "expired"]}
  }
}`,
	},
	publicFiles("media.renditions_released"),
	publicFiles("media.renditions_removed"),
	{
		// doc 09 §4.7: a pause began. by says which: Menuly's own, with its
		// internal reason, or the end of the trial or subscription.
		Name: "menu.paused", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["by"],
  "properties": {
    "by": {"enum": ["menuly", "trial", "subscription"]},
    "reason": {"type": "string", "minLength": 1, "maxLength": 500}
  }
}`,
	},
	{
		// doc 09 §4.7: that pause ended. The menu is live again only when no
		// other one is left.
		Name: "menu.resumed", Class: ClassAudit, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["by"],
  "properties": {"by": {"enum": ["menuly", "trial", "subscription"]}}
}`,
	},
	ordered("trial.started", `{"first_published_at": {"type": "string", "format": "date-time"},
		"trial_days": {"type": "integer", "minimum": 1}, "trial_ends_at": {"type": "string", "format": "date-time"}}`),
	ordered("trial.end_moved", `{"ends_at": {"type": "string", "format": "date-time"}}`),
	// doc 09 §4.7: the trial's end paused the menu.
	ordered("trial.expired", `{"trial_ends_at": {"type": "string", "format": "date-time"},
		"recovery_ends_at": {"type": "string", "format": "date-time"}}`),
	ordered("trial.recovery_period_ended", `{"recovery_ends_at": {"type": "string", "format": "date-time"},
		"subscription_state": {"enum": ["trialing", "trial_ended", "active", "grace", "lapsed"]},
		"sessions_revoked": {"type": "integer", "minimum": 0}}`),
	ordered("trial.reminder_sent", `{"days_before_end": {"enum": [7, 3, 1]}, "channel": {"const": "email"}}`),
	ordered("subscription.grace_started", `{"grace_ends_at": {"type": "string", "format": "date-time"}}`),
	ordered("subscription.grace_ended", `{"grace_ends_at": {"type": "string", "format": "date-time"}}`),
	ordered("subscription.recorded", `{"paid_until": {"type": "string", "format": "date"}}`),
	ordered("restaurant.churned", `{"reason": {"type": "string", "minLength": 1, "maxLength": 500}}`),
	{
		// doc 09 §4.7: a recorded payment brought back a restaurant that had left.
		Name: "restaurant.reactivated", Class: ClassAudit, Version: 1,
		Schema: `{"type": "object", "additionalProperties": false, "properties": {}}`,
	},
}

// publicFiles is an event of doc 09 §4.7 about the public files of pictures: how
// many were made or removed.
func publicFiles(name string) Definition {
	return Definition{Name: name, Class: ClassAudit, Version: 1, Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["count"],
  "properties": {"count": {"type": "integer", "minimum": 1}}
}`}
}

const uuidSchema = `{"type": "string", "pattern": "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$"}`

// ordered is an audit event whose payload is a closed object with every one of
// the properties.
func ordered(name, properties string) Definition {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(properties), &fields); err != nil {
		panic("audit: " + name + ": " + err.Error())
	}
	// Built by the encoder, never by joining text (CodeQL: unsafe quoting).
	schema, err := json.Marshal(map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             slices.Sorted(maps.Keys(fields)),
		"properties":           fields,
	})
	if err != nil {
		panic("audit: " + name + ": " + err.Error())
	}
	return Definition{Name: name, Class: ClassAudit, Version: 1, Schema: string(schema)}
}

// jobEventSchema is the payload of job.failed and job.discarded. The job's
// arguments are never part of it: they may hold identifiers only, and the
// error text may hold personal data.
const jobEventSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["kind", "attempt", "error_code"],
  "properties": {
    "kind": {"type": "string", "maxLength": 100},
    "attempt": {"type": "integer", "minimum": 1},
    "error_code": {"type": "string", "maxLength": 100},
    "restaurant_id": {"type": ["string", "null"], "format": "uuid"}
  }
}`
