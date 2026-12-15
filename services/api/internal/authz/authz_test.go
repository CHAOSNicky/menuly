package authz_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
)

func role(t *testing.T, key string) authz.SystemRole {
	t.Helper()
	for _, r := range authz.SystemRoles {
		if r.Key == key {
			return r
		}
	}
	t.Fatalf("no system role %q", key)
	return authz.SystemRole{}
}

func names(caps []authz.Capability) []string {
	out := make([]string, len(caps))
	for i, c := range caps {
		out[i] = string(c)
	}
	slices.Sort(out)
	return out
}

func TestSystemRolesAreTheSeven(t *testing.T) {
	var keys []string
	for _, r := range authz.SystemRoles {
		keys = append(keys, r.Key)
		if r.Name == "" || (r.Scope != "restaurant" && r.Scope != "internal") {
			t.Errorf("role %q: name %q scope %q", r.Key, r.Name, r.Scope)
		}
		for _, c := range r.Capabilities {
			if !authz.Known(string(c)) {
				t.Errorf("role %q holds unregistered capability %q", r.Key, c)
			}
		}
	}
	slices.Sort(keys)
	want := []string{"manager", "menuly_admin", "owner", "photographer", "platform_owner", "staff", "support"}
	if !slices.Equal(keys, want) {
		t.Fatalf("roles = %v, want %v", keys, want)
	}
}

// Invariant 17 (D-41): Staff change prices, availability and the unavailable
// display rule, and nothing that publishes, approves or edits governed content.
func TestStaffWriteCapabilities(t *testing.T) {
	want := names([]authz.Capability{
		authz.CatalogPriceUpdate, authz.CatalogAvailabilityUpdate, authz.CatalogUnavailableRuleUpdate,
		// Read-only and personal settings in the Staff column of doc 04 §6.2.
		authz.DashboardView, authz.PhotosSourceView, authz.UILanguageChoose, authz.QRDownload,
	})
	if got := names(role(t, "staff").Capabilities); !slices.Equal(got, want) {
		t.Fatalf("staff = %v, want %v", got, want)
	}
}

// Invariant 17: no Photographer or Support capability publishes, approves,
// edits governed content or (Photographer) changes prices.
func TestPhotographerAndSupportNeverPublishOrApprove(t *testing.T) {
	forbidden := []authz.Capability{
		authz.PublishingPublish, authz.PublishingRollback,
		authz.ContentApprove, authz.ContentDraftEdit, authz.ContentExternalApprovalRecord,
		authz.ContentReview, authz.TranslationApprove, authz.TranslationApproveMenuly,
		authz.BrandingApprove, authz.PhotosApprove, authz.CatalogStructureManage, authz.CatalogItemCreate, authz.RestaurantsDraftEdit, authz.RestaurantsBrandingPrepare,
		authz.MembersManage, authz.MembersOwnershipTransfer,
	}
	for _, key := range []string{"photographer", "support"} {
		for _, c := range forbidden {
			if slices.Contains(role(t, key).Capabilities, c) {
				t.Errorf("%s holds %s", key, c)
			}
		}
	}
	for _, c := range []authz.Capability{authz.RestaurantsPriceUpdate, authz.RestaurantsAvailabilityUpdate} {
		if slices.Contains(role(t, "photographer").Capabilities, c) {
			t.Errorf("photographer holds %s", c)
		}
		if !slices.Contains(role(t, "support").Capabilities, c) {
			t.Errorf("support lacks %s (on a restaurant's request)", c)
		}
	}
}

// D-41: Owner and Manager hold the same full restaurant access.
func TestOwnerAndManagerSame(t *testing.T) {
	o, m := names(role(t, "owner").Capabilities), names(role(t, "manager").Capabilities)
	if !slices.Equal(o, m) {
		t.Fatalf("owner %v != manager %v", o, m)
	}
	if len(o) == 0 {
		t.Fatal("owner has no capabilities")
	}
}

// Doc 04 §6.1: only Menuly Admin and Platform Owner publish; the Menuly Admin
// platform-settings cell (R) is not granted.
func TestInternalRoleBoundaries(t *testing.T) {
	has := func(key string, c authz.Capability) bool { return slices.Contains(role(t, key).Capabilities, c) }
	for _, k := range []string{"platform_owner", "menuly_admin"} {
		if !has(k, authz.PublishingPublish) || !has(k, authz.MembersOwnershipTransfer) {
			t.Errorf("%s lacks publish or ownership transfer", k)
		}
	}
	if !has("platform_owner", authz.PlatformSettingsManage) || has("menuly_admin", authz.PlatformSettingsManage) {
		t.Error("platform.settings.manage belongs to platform_owner only")
	}
	for _, c := range []authz.Capability{authz.InternalUsersManage, authz.AuthTOTPReset} {
		if !has("platform_owner", c) || has("menuly_admin", c) || has("support", c) || has("photographer", c) {
			t.Errorf("%s belongs to platform_owner only", c)
		}
	}
}

func TestPhotographerLacksAccessAll(t *testing.T) {
	for _, k := range []string{"platform_owner", "menuly_admin", "support"} {
		if !slices.Contains(role(t, k).Capabilities, authz.RestaurantsAccessAll) {
			t.Errorf("%s lacks restaurants.access_all", k)
		}
	}
	if slices.Contains(role(t, "photographer").Capabilities, authz.RestaurantsAccessAll) {
		t.Error("photographer holds restaurants.access_all")
	}
}

func TestRegistryHasNoDuplicatesAndCoversEveryRoleCapability(t *testing.T) {
	seen := map[authz.Capability]bool{}
	for _, c := range authz.All() {
		if seen[c.Name] {
			t.Errorf("duplicate capability %s", c.Name)
		}
		seen[c.Name] = true
		if c.Scope != "restaurant" && c.Scope != "internal" {
			t.Errorf("%s: scope %q", c.Name, c.Scope)
		}
	}
	for _, r := range authz.SystemRoles {
		for _, c := range r.Capabilities {
			if !seen[c] {
				t.Errorf("%s: %s not registered", r.Key, c)
			}
		}
	}
}

// fakeRows serves one text column.
type fakeRows struct {
	pgx.Rows
	vals []string
	i    int
}

func (f *fakeRows) Next() bool { f.i++; return f.i <= len(f.vals) }
func (f *fakeRows) Scan(dest ...any) error {
	*(dest[0].(*string)) = f.vals[f.i-1]
	return nil
}
func (f *fakeRows) Err() error { return nil }
func (f *fakeRows) Close()     {}

type fakeQuerier struct {
	vals []string
	err  error
}

func (f fakeQuerier) Query(context.Context, string, ...any) (pgx.Rows, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &fakeRows{vals: f.vals}, nil
}

func TestUnknownStoredCapabilityIsLoggedAndIgnored(t *testing.T) {
	q := fakeQuerier{vals: []string{"catalog.price.update", "future.thing.do", "members.manage", "another.new.one"}}
	unknown, err := authz.CheckStored(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"another.new.one", "future.thing.do"}; !slices.Equal(unknown, want) {
		t.Fatalf("unknown = %v, want %v", unknown, want)
	}
	if authz.Known("future.thing.do") {
		t.Error("an unknown capability is known")
	}

	var buf bytes.Buffer
	authz.LogUnknown(slog.New(slog.NewTextHandler(&buf, nil)), unknown)
	out := buf.String()
	for _, n := range unknown {
		if !strings.Contains(out, "capability="+n) {
			t.Errorf("log lacks %s: %s", n, out)
		}
	}
	if strings.Count(out, "alert=unknown-capability") != len(unknown) {
		t.Errorf("want one alert per capability: %s", out)
	}
}

func TestCheckStoredAllKnownAndQueryError(t *testing.T) {
	unknown, err := authz.CheckStored(context.Background(), fakeQuerier{vals: []string{"members.manage"}})
	if err != nil || len(unknown) != 0 {
		t.Fatalf("unknown=%v err=%v", unknown, err)
	}
	if _, err := authz.CheckStored(context.Background(), fakeQuerier{err: errors.New("boom")}); err == nil {
		t.Fatal("query error not returned")
	}
}
