-- name: SlugKnown :one
-- Whether a slug belongs to a restaurant now or did before (slugs are never
-- reused, D-02). Run on the app_public pool: both tables are readable there.
SELECT COALESCE(
    EXISTS (SELECT 1 FROM restaurants r WHERE r.slug = @slug::text)
    OR EXISTS (SELECT 1 FROM restaurant_slug_history h WHERE h.slug = @slug::text),
    false)::boolean AS known;

-- name: LockRestaurantMembers :exec
-- Serializes the member changes of one restaurant until the transaction ends.
-- A row lock cannot do it alone: an invitation inserts a row. A waiting change
-- reads the rows as the earlier one left them (each statement takes a new
-- snapshot).
SELECT pg_advisory_xact_lock(hashtextextended('members:' || (@restaurant_id::uuid)::text, 0));

-- name: RestaurantRoleID :one
-- The ID of a restaurant role by its key (data: the key is an argument).
SELECT id FROM roles WHERE key = @key::text AND scope = 'restaurant';

-- name: ListMembers :many
-- The members of a restaurant that are active or invited. An invited member
-- is listed with the name the inviter typed (invited_name): the user row may
-- belong to an account of another restaurant, whose name this one must not
-- see. Once active, the user's own name is shown. A membership invited before
-- invited_name existed shows the email. can_approve is true for an active
-- account with an active membership whose role holds approve_capability
-- (content.approve), as ActiveApprover answers.
SELECT m.id, m.user_id, u.email,
       (CASE WHEN m.status = 'invited' THEN coalesce(m.invited_name, u.email::text) ELSE u.full_name END)::text AS full_name,
       ro.key AS role, m.is_owner, m.status, m.version, m.created_at,
       (m.status = 'active' AND u.status = 'active' AND EXISTS (
          SELECT 1 FROM member_capabilities rc WHERE rc.restaurant_id = m.restaurant_id AND rc.user_id = m.user_id
            AND rc.capability = @approve_capability::text))::boolean AS can_approve
FROM restaurant_memberships m
JOIN users u ON u.id = m.user_id
JOIN roles ro ON ro.id = m.role_id
WHERE m.restaurant_id = @restaurant_id AND m.status <> 'removed'
ORDER BY m.is_owner DESC, u.full_name, m.id;

-- name: MemberByID :one
SELECT m.id, m.user_id, m.is_owner, m.status, m.version, ro.key AS role
FROM restaurant_memberships m
JOIN roles ro ON ro.id = m.role_id
WHERE m.id = @id AND m.restaurant_id = @restaurant_id;

-- name: MemberByUser :one
SELECT m.id, m.is_owner, m.status
FROM restaurant_memberships m
WHERE m.restaurant_id = @restaurant_id AND m.user_id = @user_id;

-- name: UserByEmail :one
-- The email column is citext: the match ignores case.
SELECT id, kind, status FROM users WHERE email = @email;

-- name: InsertInvitedUser :exec
-- A user who has not accepted yet: no password, status 'invited'.
INSERT INTO users (id, email, full_name, kind, status, ui_locale, created_at, updated_at)
VALUES (@id, @email::text, @full_name, 'restaurant', 'invited', coalesce(sqlc.narg('ui_locale')::text, 'en'), @now, @now);

-- name: SetInvitedUserLocale :exec
-- The language picked with a new invitation of a person who has not accepted
-- yet. An accepted account keeps its own, and so does one with another
-- restaurant's invitation still open: a live token of a membership that is not
-- this restaurant's.
UPDATE users SET ui_locale = @ui_locale::text, updated_at = @now
WHERE users.id = @id AND users.kind = 'restaurant' AND users.status = 'invited'
  AND NOT EXISTS (
    SELECT 1 FROM auth_tokens t
    WHERE t.user_id = users.id AND t.purpose = 'invitation' AND t.used_at IS NULL AND t.expires_at > @now
      AND NOT EXISTS (
        SELECT 1 FROM restaurant_memberships m
        WHERE m.restaurant_id = @restaurant_id AND m.id = ANY (t.membership_ids)));

-- name: LockInviteEmail :exec
-- Serializes the first invitations of one email across restaurants and the
-- internal-user invitation (key: identity.InviteLockKey), until the
-- transaction ends. The same hash as identity's LockThrottleKey.
SELECT pg_advisory_xact_lock(hashtextextended(@key::text, 0));

-- name: InsertInvitedMembership :exec
INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status, invited_by, invited_name, created_at, updated_at)
VALUES (@id, @restaurant_id, @user_id, @role_id, false, 'invited', @invited_by, @invited_name, @now, @now);

-- name: ReinviteMembership :execrows
-- Invites a removed or still invited member again, with a role. Never the Owner.
UPDATE restaurant_memberships
SET status = 'invited', role_id = @role_id, invited_by = @invited_by, invited_name = @invited_name, version = version + 1, updated_at = @now
WHERE id = @id AND restaurant_id = @restaurant_id AND NOT is_owner AND status IN ('invited', 'removed');

-- name: ExpireMembershipInvitations :exec
-- Ends the live invitation links of a membership, so only the newest works.
-- expired_at marks them as cut short, so identity.expire_invitations never
-- records them as lapsed.
UPDATE auth_tokens SET expires_at = @now, expired_at = @now
WHERE purpose = 'invitation' AND used_at IS NULL AND expires_at > @now AND @membership_id::uuid = ANY (membership_ids);

-- name: InsertInvitationToken :exec
-- An invitation token without its hash: the notify.auth_email job mints it.
INSERT INTO auth_tokens (id, user_id, purpose, membership_ids, expires_at, created_at)
VALUES (@id, @user_id, 'invitation', @membership_ids::uuid[], @expires_at, @now);

-- name: SetMemberRole :execrows
-- Changes the role of a member who is not the Owner, if the caller saw the
-- current version.
UPDATE restaurant_memberships
SET role_id = @role_id, version = version + 1, updated_at = @now
WHERE id = @id AND restaurant_id = @restaurant_id AND version = @version AND NOT is_owner AND status <> 'removed';

-- name: RemoveMember :execrows
UPDATE restaurant_memberships
SET status = 'removed', version = version + 1, updated_at = @now
WHERE id = @id AND restaurant_id = @restaurant_id AND NOT is_owner AND status <> 'removed';

-- name: CurrentOwner :one
SELECT id, user_id, version FROM restaurant_memberships
WHERE restaurant_id = @restaurant_id AND is_owner AND status = 'active';

-- name: DemoteOwner :execrows
-- The current Owner becomes the given role (a Manager), if the caller saw
-- the current version.
UPDATE restaurant_memberships
SET is_owner = false, role_id = @role_id, version = version + 1, updated_at = @now
WHERE id = @id AND restaurant_id = @restaurant_id AND is_owner AND status = 'active' AND version = @version;

-- name: PromoteToOwner :execrows
-- Only an active membership of an active restaurant user becomes the Owner's.
UPDATE restaurant_memberships m
SET is_owner = true, role_id = @role_id, version = m.version + 1, updated_at = @now
WHERE m.restaurant_id = @restaurant_id AND m.user_id = @user_id AND m.status = 'active' AND NOT m.is_owner
  AND EXISTS (SELECT 1 FROM users u WHERE u.id = m.user_id AND u.status = 'active' AND u.kind = 'restaurant');

-- name: InsertRestaurant :exec
-- A new restaurant, inside the transaction scoped to its own new ID, so the
-- tenant_isolation WITH CHECK passes. status, dashboard_access and the other
-- columns take their defaults (app_tenant has no grant on them).
INSERT INTO restaurants (id, slug, display_name, kind, assigned_to, created_by)
VALUES (@id, @slug, @display_name, @kind, @assigned_to, @created_by);

-- name: RestaurantForUpdate :one
-- The restaurant row, locked until the transaction ends.
SELECT id, slug, display_name, kind, status, dashboard_access, assigned_to, created_at, version
FROM restaurants WHERE id = @id FOR UPDATE;

-- name: UpdateRestaurantDetails :execrows
UPDATE restaurants
SET kind = @kind, assigned_to = @assigned_to, version = version + 1, updated_at = @now
WHERE id = @id AND version = @version;

-- name: UpdateRestaurantSlug :execrows
UPDATE restaurants
SET slug = @slug, version = version + 1, updated_at = @now
WHERE id = @id AND version = @version;

-- name: InsertSlugHistory :exec
-- Retires a slug for good (D-02). The trigger refuses a slug another
-- restaurant holds.
INSERT INTO restaurant_slug_history (restaurant_id, slug, retired_at)
VALUES (@restaurant_id, @slug, @retired_at);

-- name: SlugHistory :many
SELECT slug, retired_at FROM restaurant_slug_history
WHERE restaurant_id = @restaurant_id ORDER BY retired_at DESC, slug;

-- name: RestaurantDetail :one
-- The restaurant with the name of its assignee (a Menuly team member).
SELECT r.id, r.slug, r.display_name, r.kind, r.status, r.dashboard_access, r.assigned_to,
       u.full_name AS assignee_name, r.created_at, r.version
FROM restaurants r
LEFT JOIN users u ON u.id = r.assigned_to
WHERE r.id = @id;

-- name: ProfileForUpdate :one
SELECT phone, whatsapp, email, address_line1, address_line2, locality, city, pincode, maps_url, version
FROM restaurant_profiles WHERE restaurant_id = @restaurant_id FOR UPDATE;

-- name: GetProfile :one
SELECT phone, whatsapp, email, address_line1, address_line2, locality, city, pincode, maps_url, version
FROM restaurant_profiles WHERE restaurant_id = @restaurant_id;

-- name: InsertProfile :execrows
-- The first save of a restaurant's profile; 0 rows when one exists already (a
-- save that raced this one).
INSERT INTO restaurant_profiles (restaurant_id, phone, whatsapp, email, address_line1, address_line2, locality, city, pincode, maps_url, updated_at)
VALUES (@restaurant_id, @phone, @whatsapp, @email, @address_line1, @address_line2, @locality, @city, @pincode, @maps_url, @now)
ON CONFLICT (restaurant_id) DO NOTHING;

-- name: UpdateProfile :execrows
UPDATE restaurant_profiles
SET phone = @phone, whatsapp = @whatsapp, email = @email, address_line1 = @address_line1, address_line2 = @address_line2,
    locality = @locality, city = @city, pincode = @pincode, maps_url = @maps_url, version = version + 1, updated_at = @now
WHERE restaurant_id = @restaurant_id AND version = @version;

-- name: InternalAccessMode :one
SELECT internal_access_mode FROM platform_settings;

-- name: AssigneeEligible :one
-- Whether the user is an active internal user who holds the capability
-- (restaurants.access_all) through one of their roles (D-40).
SELECT EXISTS (
  SELECT 1 FROM users u
  JOIN internal_role_assignments a ON a.user_id = u.id
  JOIN role_capabilities rc ON rc.role_id = a.role_id
  WHERE u.id = @user_id AND u.kind = 'internal' AND u.status = 'active' AND rc.capability = @capability::text
)::boolean AS eligible;

-- name: ListAssignees :many
SELECT u.id, u.full_name FROM users u
WHERE u.kind = 'internal' AND u.status = 'active'
  AND EXISTS (SELECT 1 FROM internal_role_assignments a
              JOIN role_capabilities rc ON rc.role_id = a.role_id
              WHERE a.user_id = u.id AND rc.capability = @capability::text)
ORDER BY u.full_name, u.id;

-- name: ListRestaurants :many
-- One page for the Menuly team, newest first, ties by ID. The rows are those
-- the transaction's access mode shows (internal_read, D-08). assignee_filter
-- is empty (any), 'none' or 'id'; q is a lower-cased text with its wildcards
-- escaped; the cursor is the last row of the page before.
SELECT r.id, r.display_name, r.slug, r.kind, r.status, r.dashboard_access, r.assigned_to, r.created_at
FROM restaurants r
WHERE (@kind::text = '' OR r.kind = @kind::text)
  AND (@assignee_filter::text = ''
       OR (@assignee_filter::text = 'none' AND r.assigned_to IS NULL)
       OR (@assignee_filter::text = 'id' AND r.assigned_to = @assignee_id::uuid))
  AND (@q::text = '' OR lower(r.display_name) LIKE '%' || @q::text || '%' OR r.slug LIKE '%' || @q::text || '%')
  AND (NOT @has_cursor::boolean OR r.created_at < @cursor_at::timestamptz
       OR (r.created_at = @cursor_at::timestamptz AND r.id > @cursor_id::uuid))
ORDER BY r.created_at DESC, r.id
LIMIT @page_size::int;

-- name: CurrentSlugFor :one
-- The current slug of the restaurant that holds or held the slug: the slug
-- itself when it is current, the restaurant's current one when it is retired
-- (D-02); no row when no restaurant ever had it. Run on the app_public pool:
-- both tables are readable there.
SELECT r.slug FROM restaurants r WHERE r.slug = @slug::text
UNION ALL
SELECT r.slug FROM restaurant_slug_history h JOIN restaurants r ON r.id = h.restaurant_id WHERE h.slug = @slug::text
LIMIT 1;

-- name: PendingOwnerInvitations :many
-- The invited Owner memberships of a restaurant (at most one is kept pending).
SELECT id, user_id FROM restaurant_memberships
WHERE restaurant_id = @restaurant_id AND is_owner AND status = 'invited';

-- name: RemovePendingOwner :execrows
-- Replaces a pending Owner invitation: the membership is removed and loses
-- its Owner flag.
UPDATE restaurant_memberships
SET status = 'removed', is_owner = false, version = version + 1, updated_at = @now
WHERE id = @id AND restaurant_id = @restaurant_id AND is_owner AND status = 'invited';

-- name: InsertInvitedOwnerMembership :exec
INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status, invited_by, invited_name, created_at, updated_at)
VALUES (@id, @restaurant_id, @user_id, @role_id, true, 'invited', @invited_by, @invited_name, @now, @now);

-- name: ReinviteOwnerMembership :execrows
-- Invites a removed or still invited member as the Owner. An active member is
-- never changed here.
UPDATE restaurant_memberships
SET status = 'invited', role_id = @role_id, is_owner = true, invited_by = @invited_by, invited_name = @invited_name,
    version = version + 1, updated_at = @now
WHERE id = @id AND restaurant_id = @restaurant_id AND status IN ('invited', 'removed');

-- name: GetMenuSettings :one
-- The restaurant's menu settings (doc 05 §3.2) and the version that guards them.
SELECT tax_display, unavailable_default, search_indexable, version FROM restaurants WHERE id = @id;

-- name: MenuSettingsForUpdate :one
-- The restaurant's menu settings, locked until the transaction ends.
SELECT tax_display, unavailable_default, search_indexable, version FROM restaurants WHERE id = @id FOR NO KEY UPDATE;

-- name: SetTaxDisplay :exec
UPDATE restaurants SET tax_display = @tax_display, version = version + 1, updated_at = now() WHERE id = @id;

-- name: SetUnavailableDefault :exec
UPDATE restaurants SET unavailable_default = @unavailable_default, version = version + 1, updated_at = now() WHERE id = @id;

-- name: SetSearchIndexable :exec
UPDATE restaurants SET search_indexable = @search_indexable, version = version + 1, updated_at = now() WHERE id = @id;

-- name: ActiveApprover :one
-- Whether the user has an active account and an active membership of the
-- restaurant whose role holds the capability (content.approve, D-11, D-12).
SELECT EXISTS (
  SELECT 1 FROM restaurant_memberships m
  JOIN users u ON u.id = m.user_id
  JOIN member_capabilities rc ON rc.restaurant_id = m.restaurant_id AND rc.user_id = m.user_id
  WHERE m.restaurant_id = @restaurant_id AND m.user_id = @user_id AND m.status = 'active'
    AND u.status = 'active' AND rc.capability = @capability::text
)::boolean AS approver;

-- name: ActiveApprovers :many
-- The users with an active account and an active membership of the restaurant
-- whose role holds the capability (content.approve: the Owner and every active
-- Manager, D-35).
SELECT DISTINCT m.user_id FROM restaurant_memberships m
JOIN users u ON u.id = m.user_id
JOIN member_capabilities rc ON rc.restaurant_id = m.restaurant_id AND rc.user_id = m.user_id
WHERE m.restaurant_id = @restaurant_id AND m.status = 'active' AND u.status = 'active'
  AND rc.capability = @capability::text
ORDER BY m.user_id;

-- name: InternalNames :many
-- The names of internal users (an internal user's name is shown to the team only).
SELECT id, full_name FROM users WHERE kind = 'internal' AND id = ANY (@ids::uuid[]);

-- name: RestaurantNames :many
-- The display names of the restaurants the transaction sees (internal_read).
SELECT id, display_name FROM restaurants WHERE id = ANY (@ids::uuid[]);

-- name: LockRestaurant :one
-- The restaurant row, locked first by a change that two people could make at once.
SELECT id FROM restaurants WHERE id = @id FOR NO KEY UPDATE;

-- name: RoleSwitchSettings :many
-- The restaurant's stored switches; a switch without a row has its default.
SELECT switch_key, is_on FROM restaurant_role_switches WHERE restaurant_id = @restaurant_id;

-- name: SetRoleSwitch :exec
INSERT INTO restaurant_role_switches (restaurant_id, switch_key, is_on, changed_by, changed_at)
VALUES (@restaurant_id, @switch_key, @is_on, @changed_by, @changed_at)
ON CONFLICT (restaurant_id, switch_key)
DO UPDATE SET is_on = EXCLUDED.is_on, changed_by = EXCLUDED.changed_by, changed_at = EXCLUDED.changed_at;

-- name: StaffForCounterAccess :many
-- The Staff members who can be given Counter access (D-176).
SELECT m.id, m.counter_access FROM restaurant_memberships m
JOIN roles ro ON ro.id = m.role_id AND ro.scope = 'restaurant' AND ro.key = @role_key::text
WHERE m.restaurant_id = @restaurant_id AND m.status <> 'removed'
ORDER BY m.id;

-- name: CounterAccessForUpdate :one
SELECT m.counter_access, ro.key AS role_key FROM restaurant_memberships m
JOIN roles ro ON ro.id = m.role_id AND ro.scope = 'restaurant'
WHERE m.restaurant_id = @restaurant_id AND m.id = @id AND m.status <> 'removed'
FOR UPDATE OF m;

-- name: SetCounterAccess :exec
UPDATE restaurant_memberships
SET counter_access = @is_on,
    counter_access_by = CASE WHEN @is_on THEN @actor::uuid END,
    counter_access_at = CASE WHEN @is_on THEN @at::timestamptz END
WHERE restaurant_id = @restaurant_id AND id = @id;
