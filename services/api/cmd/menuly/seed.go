package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
)

const seedUsage = "usage: menuly seed e2e"

// seedPassword is the password of every seeded user. It is a placeholder for
// local and test databases only; the command is refused anywhere else.
//
//nolint:gosec // G101: a placeholder password for local and test databases, public by design.
const seedPassword = "CHANGE_ME_E2E_PASSWORD"

var errSeedRefused = errors.New("seed refused: MENULY_ENV must be local or test")

type seedRestaurant struct {
	slug, name string
	retired    []string // slugs the restaurant held before (the host check redirects them)
	assignee   string   // email of the internal user it is assigned to (D-40); empty for none
	menu       []seedCategory
}

// seedCategory, seedItem and seedEntry describe a seeded menu (T7): every item
// gets one open draft entered by the Menuly Admin, so the dashboards show
// "Draft, not yet approved" and the quick screen has prices to edit.
type seedCategory struct {
	name  string
	items []seedItem
}

type seedItem struct {
	name      string
	onRequest bool
	entries   []seedEntry
	content   content.ItemContent
}

type seedEntry struct {
	label string // a price label code; empty for an unlabelled entry
	paise int64
}

// seedMenuAuthor is the internal user who "entered" the seeded drafts.
const seedMenuAuthor = "admin@example.test"

type seedUser struct {
	email, name string
	role        string // a system role key
	restaurant  string // slug for a restaurant user; empty for an internal user
	owner       bool   // the restaurant's owner membership
}

var seedRestaurants = []seedRestaurant{
	{slug: "e2e-cafe", name: "E2E Cafe", assignee: "admin@example.test", menu: []seedCategory{
		{name: "Breakfast", items: []seedItem{
			{name: "Masala Dosa", entries: []seedEntry{{"half", 6000}, {"full", 10000}},
				content: content.ItemContent{NameEN: "Masala Dosa", DietaryClass: "veg", AllergenState: content.AllergenContains, AllergenCodes: []string{"milk"}}},
			{name: "Chef's Special", onRequest: true,
				content: content.ItemContent{NameEN: "Chef's Special", AllergenState: content.AllergenNotProvided}},
		}},
		{name: "Beverages", items: []seedItem{
			{name: "Filter Coffee", entries: []seedEntry{{"", 3000}},
				content: content.ItemContent{NameEN: "Filter Coffee", AllergenState: content.AllergenNoneConfirmed}},
		}},
	}},
	{slug: "e2e-bistro", name: "E2E Bistro", retired: []string{"e2e-bistro-old"}},
}

// seedUsers: two Platform Owners satisfy D-50. Internal users get no second
// factor; they enrol on first login.
var seedUsers = []seedUser{
	{"owner@example.test", "Test Owner", "owner", "e2e-cafe", true},
	{"manager@example.test", "Test Manager", "manager", "e2e-cafe", false},
	{"staff@example.test", "Test Staff", "staff", "e2e-cafe", false},
	{"other-owner@example.test", "Other Owner", "owner", "e2e-bistro", true},
	{"platform-owner@example.test", "Platform Owner One", "platform_owner", "", false},
	{"platform-owner-2@example.test", "Platform Owner Two", "platform_owner", "", false},
	{"admin@example.test", "Menuly Admin", "menuly_admin", "", false},
	{"photographer@example.test", "Test Photographer", "photographer", "", false},
	{"support@example.test", "Test Support", "support", "", false},
}

// seed runs `menuly seed e2e`: fixed data for integration tests and the
// Playwright journeys. It is refused unless MENULY_ENV is local or test, before
// any database connection. It opens app_platform, creates only what is missing
// (a second run changes nothing) and records no domain events: the rows are
// fixtures, and an event such as user.invited would describe an invitation that
// never happened. It prints the seeded slugs and emails (placeholders), never a
// password, hash or token.
func seed(ctx context.Context, cfg config.Config, args []string, out io.Writer) error {
	if len(args) != 1 || args[0] != "e2e" {
		return usageError(seedUsage)
	}
	if cfg.Env != config.EnvLocal && cfg.Env != config.EnvTest {
		return errSeedRefused
	}
	if err := cfg.RequireDatabase(); err != nil {
		return err
	}
	pools, err := db.Open(ctx, cfg, db.Sizes{Platform: 2})
	if err != nil {
		return err
	}
	defer pools.Close()

	ctx = audit.WithSource(ctx, "cli")
	err = db.InTx(ctx, pools.Platform, func(tx pgx.Tx) error {
		rids := map[string]uuid.UUID{}
		for _, r := range seedRestaurants {
			id, err := seedRestaurantRow(ctx, tx, r)
			if err != nil {
				return err
			}
			rids[r.slug] = id
		}
		for _, u := range seedUsers {
			if err := seedUserRow(ctx, tx, u, rids[u.restaurant]); err != nil {
				return err
			}
		}
		for _, r := range seedRestaurants {
			if err := seedRestaurantDetails(ctx, tx, r, rids[r.slug]); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	for _, r := range seedRestaurants {
		if _, err := fmt.Fprintf(out, "restaurant %s\n", r.slug); err != nil {
			return err
		}
	}
	for _, u := range seedUsers {
		if _, err := fmt.Fprintf(out, "user %s %s\n", u.email, u.role); err != nil {
			return err
		}
	}
	return nil
}

// seedRestaurantRow creates the test restaurant when its slug is free and
// returns its ID.
func seedRestaurantRow(ctx context.Context, tx pgx.Tx, r seedRestaurant) (uuid.UUID, error) {
	var id uuid.UUID
	var kind string
	err := tx.QueryRow(ctx, `SELECT id, kind FROM restaurants WHERE slug = $1`, r.slug).Scan(&id, &kind)
	if err == nil {
		if kind != "test" {
			return uuid.Nil, fmt.Errorf("seed restaurant %s exists with kind %q, want \"test\": remove it or use another database", r.slug, kind)
		}
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("find restaurant: %w", err)
	}
	id = ids.New()
	if _, err := tx.Exec(ctx, `INSERT INTO restaurants (id, slug, display_name, kind, status) VALUES ($1, $2, $3, 'test', 'active')`,
		id, r.slug, r.name); err != nil {
		return uuid.Nil, fmt.Errorf("insert restaurant: %w", err)
	}
	return id, nil
}

// seedRestaurantDetails adds what the dashboards and the host check read: the
// retired slugs, the assignee (only while none is set) and an empty profile.
// Each is created only when missing, so a second run changes nothing.
func seedRestaurantDetails(ctx context.Context, tx pgx.Tx, r seedRestaurant, rid uuid.UUID) error {
	for _, old := range r.retired {
		if _, err := tx.Exec(ctx, `INSERT INTO restaurant_slug_history (restaurant_id, slug) VALUES ($1, $2) ON CONFLICT DO NOTHING`, rid, old); err != nil {
			return fmt.Errorf("insert retired slug %s: %w", old, err)
		}
	}
	if r.assignee != "" {
		if _, err := tx.Exec(ctx, `UPDATE restaurants SET assigned_to = u.id FROM users u
			WHERE restaurants.id = $1 AND restaurants.assigned_to IS NULL AND u.email = $2 AND u.kind = 'internal'`, rid, r.assignee); err != nil {
			return fmt.Errorf("assign restaurant: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO restaurant_profiles (restaurant_id) VALUES ($1) ON CONFLICT DO NOTHING`, rid); err != nil {
		return fmt.Errorf("insert profile: %w", err)
	}
	return seedMenu(ctx, tx, r, rid)
}

// seedMenu creates the restaurant's menu, categories, items, price entries and
// one draft per item, only while the restaurant has no menu: a second run, or a
// menu someone has since edited, is left alone. An item and its entries are
// inserted in one transaction because the price rule is checked at commit.
func seedMenu(ctx context.Context, tx pgx.Tx, r seedRestaurant, rid uuid.UUID) error {
	if len(r.menu) == 0 {
		return nil
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM menus WHERE restaurant_id = $1)`, rid).Scan(&exists); err != nil {
		return fmt.Errorf("find menu: %w", err)
	}
	if exists {
		return nil
	}
	var author uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE email = $1 AND kind = 'internal'`, seedMenuAuthor).Scan(&author); err != nil {
		return fmt.Errorf("find the seed menu author: %w", err)
	}
	menu := ids.New()
	if _, err := tx.Exec(ctx, `INSERT INTO menus (id, restaurant_id) VALUES ($1, $2)`, menu, rid); err != nil {
		return fmt.Errorf("insert menu: %w", err)
	}
	for ci, c := range r.menu {
		cat := ids.New()
		if _, err := tx.Exec(ctx, `INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order) VALUES ($1, $2, $3, $4, $5)`,
			cat, rid, menu, c.name, ci); err != nil {
			return fmt.Errorf("insert category %s: %w", c.name, err)
		}
		for ii, it := range c.items {
			if err := seedItemRow(ctx, tx, rid, cat, ii, it, author); err != nil {
				return fmt.Errorf("seed item %s: %w", it.name, err)
			}
		}
	}
	return nil
}

func seedItemRow(ctx context.Context, tx pgx.Tx, rid, cat uuid.UUID, order int, it seedItem, author uuid.UUID) error {
	mode := "listed"
	if it.onRequest {
		mode = "on_request"
	}
	item := ids.New()
	if _, err := tx.Exec(ctx, `INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode) VALUES ($1, $2, $3, $4, $5)`,
		item, rid, cat, order, mode); err != nil {
		return err
	}
	for i, e := range it.entries {
		var label any
		if e.label != "" {
			label = e.label
		}
		if _, err := tx.Exec(ctx, `INSERT INTO menu_item_price_entries (id, restaurant_id, item_id, label_code, amount_paise, sort_order)
			VALUES ($1, $2, $3, $4, $5, $6)`, ids.New(), rid, item, label, e.paise, i); err != nil {
			return err
		}
	}
	c, err := content.Validate(it.content)
	if err != nil {
		return err
	}
	hash := content.Hash(c)
	// Provenance: the fields present, entered by the Menuly team (D-10).
	prov := map[string]string{"name_en": content.ProvenanceTeam, "allergen_state": content.ProvenanceTeam}
	if c.DietaryClass != "" {
		prov["dietary_class"] = content.ProvenanceTeam
	}
	if len(c.AllergenCodes) > 0 {
		prov["allergen_codes"] = content.ProvenanceTeam
	}
	rawProv, err := json.Marshal(prov)
	if err != nil {
		return err
	}
	var dietary any
	if c.DietaryClass != "" {
		dietary = c.DietaryClass
	}
	codes := c.AllergenCodes
	if codes == nil {
		codes = []string{}
	}
	_, err = tx.Exec(ctx, `INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, ingredients_en, dietary_class,
		jain_friendly, vegan, allergen_state, allergen_codes, provenance, content_sha256, created_by, editors)
		VALUES ($1, $2, $3, 1, $4, '{}', $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		ids.New(), rid, item, c.NameEN, dietary, c.JainFriendly, c.Vegan, c.AllergenState, codes, rawProv, hash[:], author, []uuid.UUID{author})
	return err
}

// seedUserRow creates an active user with the placeholder password and the
// role (a membership, or an internal role assignment) when the email is new.
// An existing user is left untouched.
func seedUserRow(ctx context.Context, tx pgx.Tx, u seedUser, rid uuid.UUID) error {
	kind := "internal"
	if u.restaurant != "" {
		kind = "restaurant"
	}
	var uid uuid.UUID
	var status, existingKind string
	var hasPassword bool
	err := tx.QueryRow(ctx, `SELECT id, status, kind, password_hash IS NOT NULL FROM users WHERE email = $1`, u.email).Scan(&uid, &status, &existingKind, &hasPassword)
	switch {
	case err == nil && (status != "active" || !hasPassword || existingKind != kind):
		return fmt.Errorf("seed user %s exists as a %s user with status %q (password set: %t), want an active %s user with a password: remove it or use another database",
			u.email, existingKind, status, hasPassword, kind)
	case errors.Is(err, pgx.ErrNoRows):
		hash, err := identity.HashPassword(ctx, seedPassword)
		if err != nil {
			return err
		}
		uid = ids.New()
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, email, email_verified_at, password_hash, full_name, kind, status)
			VALUES ($1, $2, now(), $3, $4, $5, 'active')`, uid, u.email, hash, u.name, kind); err != nil {
			return fmt.Errorf("insert user: %w", err)
		}
	case err != nil:
		return fmt.Errorf("find user: %w", err)
	}

	if kind == "internal" {
		if _, err := tx.Exec(ctx, `INSERT INTO internal_role_assignments (user_id, role_id)
			SELECT $1, id FROM roles WHERE key = $2 AND scope = 'internal' ON CONFLICT DO NOTHING`, uid, u.role); err != nil {
			return fmt.Errorf("assign role: %w", err)
		}
		return assertSeeded(ctx, tx, `SELECT count(*) FROM internal_role_assignments a JOIN roles r ON r.id = a.role_id WHERE a.user_id = $1 AND r.key = $2`, uid, u.role)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status)
		SELECT $1, $2, $3, id, $4, 'active' FROM roles WHERE key = $5 AND scope = 'restaurant' ON CONFLICT (restaurant_id, user_id) DO NOTHING`,
		ids.New(), rid, uid, u.owner, u.role); err != nil {
		return fmt.Errorf("insert membership: %w", err)
	}
	return assertSeeded(ctx, tx, `SELECT count(*) FROM restaurant_memberships m JOIN roles r ON r.id = m.role_id WHERE m.user_id = $1 AND r.key = $2`, uid, u.role)
}

// assertSeeded fails when the user does not hold exactly the seeded role: the
// system roles are missing (menuly migrate up syncs them), or an existing user
// holds another role.
func assertSeeded(ctx context.Context, tx pgx.Tx, sql string, uid uuid.UUID, role string) error {
	var n int
	if err := tx.QueryRow(ctx, sql, uid, role).Scan(&n); err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("role %q is not assigned to the seed user: run `menuly migrate up` first to sync the system roles, or remove the existing user's other role", role)
	}
	return nil
}
