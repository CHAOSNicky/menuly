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
		authz.DashboardView, authz.QRDownload,
	})
	if got := names(inUse(role(t, "staff").Capabilities)); !slices.Equal(got, want) {
		t.Fatalf("staff = %v, want %v", got, want)
	}
}

// Invariant 17: the Photographer never publishes, approves, edits governed
// content or changes prices. The set is exact, so a capability added later is
// not granted by accident.
func TestPhotographerNeverPublishesOrApproves(t *testing.T) {
	want := names([]authz.Capability{authz.PhotographyJobWork, authz.PhotographyVersionUpload})
	if got := names(role(t, "photographer").Capabilities); !slices.Equal(got, want) {
		t.Fatalf("photographer = %v, want %v", got, want)
	}
}

// D-41a, D-144: Support changes prices and availability, records the request
// that allows it, and reads. Nothing else.
func TestSupportOnlyPriceAvailabilityAndRequests(t *testing.T) {
	want := names([]authz.Capability{
		authz.RestaurantsAccessAll, authz.RestaurantsPriceUpdate, authz.RestaurantsAvailabilityUpdate,
		authz.RestaurantsChangeRequestsRecord, authz.BillingRecordsView, authz.AuditView,
	})
	if got := names(role(t, "support").Capabilities); !slices.Equal(got, want) {
		t.Fatalf("support = %v, want %v", got, want)
	}
}

// inUse drops the retired capabilities, which are stored but open nothing.
func inUse(caps []authz.Capability) []authz.Capability {
	return slices.DeleteFunc(slices.Clone(caps), func(c authz.Capability) bool { _, ok := retiredAndHolders[c]; return ok })
}

func internalCaps() []authz.Capability {
	var out []authz.Capability
	for _, c := range authz.All() {
		if c.Scope == authz.ScopeInternal {
			out = append(out, c.Name)
		}
	}
	return out
}

// D-41a: the Platform Owner holds every internal capability.
func TestPlatformOwnerHoldsEveryInternalCapability(t *testing.T) {
	if got, want := names(role(t, "platform_owner").Capabilities), names(internalCaps()); !slices.Equal(got, want) {
		t.Fatalf("platform_owner = %v, want %v", got, want)
	}
}

// D-101: Menuly Admin holds every fast update on a restaurant and the
// changes an Owner or Manager can make, and no restaurant-scope capability.
func TestMenulyAdminFastUpdates(t *testing.T) {
	admin := role(t, "menuly_admin").Capabilities
	for _, c := range []authz.Capability{
		authz.RestaurantsPriceUpdate, authz.RestaurantsAvailabilityUpdate, authz.RestaurantsUnavailableRuleUpdate,
		authz.RestaurantsVisibilityUpdate, authz.RestaurantsTaxDisplayUpdate, authz.RestaurantsDraftEdit,
		authz.RestaurantsBrandingPrepare, authz.RestaurantsLanguagesSelect, authz.RestaurantsPhotosUpload,
		authz.RestaurantsPhotosRightsRecord, authz.RestaurantsMembersManage, authz.MenuPause, authz.MenuReactivate,
	} {
		if !slices.Contains(admin, c) {
			t.Errorf("menuly_admin lacks %s", c)
		}
	}
	for _, c := range admin {
		for _, info := range authz.All() {
			if info.Name == c && info.Scope != authz.ScopeInternal {
				t.Errorf("menuly_admin holds restaurant-scope %s", c)
			}
		}
	}
	for _, c := range []authz.Capability{authz.InternalUsersManage, authz.AuthTOTPReset, authz.PlatformSettingsManage} {
		if slices.Contains(admin, c) {
			t.Errorf("menuly_admin holds %s", c)
		}
	}
}

// Only restaurant roles hold restaurant-scope capabilities; only internal
// roles hold internal ones.
func TestRolesHoldCapabilitiesOfTheirScope(t *testing.T) {
	scope := map[authz.Capability]string{}
	for _, c := range authz.All() {
		scope[c.Name] = c.Scope
	}
	for _, r := range authz.SystemRoles {
		for _, c := range r.Capabilities {
			if scope[c] != r.Scope {
				t.Errorf("%s (%s) holds %s (%s)", r.Key, r.Scope, c, scope[c])
			}
		}
	}
}

// Roles do not share backing arrays: changing one cannot change another.
func TestSystemRolesDoNotShareCapabilitySlices(t *testing.T) {
	for i, a := range authz.SystemRoles {
		for _, b := range authz.SystemRoles[i+1:] {
			if len(a.Capabilities) > 0 && len(b.Capabilities) > 0 && &a.Capabilities[0] == &b.Capabilities[0] {
				t.Errorf("%s and %s share a slice", a.Key, b.Key)
			}
		}
	}
}

// D-41, D-115: a Manager has everything an Owner has except the role switches.
func TestManagerIsOwnerWithoutRoleSwitches(t *testing.T) {
	owner, manager := role(t, "owner").Capabilities, role(t, "manager").Capabilities
	if len(manager) == 0 {
		t.Fatal("manager has no capabilities")
	}
	if slices.Contains(manager, authz.RoleSwitchesManage) {
		t.Error("a Manager holds the role switches")
	}
	got, want := names(owner), names(append(slices.Clone(manager), authz.RoleSwitchesManage))
	if !slices.Equal(got, want) {
		t.Fatalf("owner %v, want the Manager's set and %s", got, authz.RoleSwitchesManage)
	}
}

// D-115: in the team, only the Platform Owner changes a restaurant's switches.
func TestRoleSwitchCapabilities(t *testing.T) {
	for _, r := range authz.SystemRoles {
		if has := slices.Contains(r.Capabilities, authz.RestaurantsRoleSwitchesManage); has != (r.Key == "platform_owner") {
			t.Errorf("%s holds %s: %t", r.Key, authz.RestaurantsRoleSwitchesManage, has)
		}
	}
}

// D-117: nobody in the team confirms dietary or allergen details in their own
// name; the team only records an Owner's or Manager's confirmation.
func TestNobodyInternalConfirmsDietaryInOwnName(t *testing.T) {
	for _, r := range authz.SystemRoles {
		if r.Scope == authz.ScopeInternal && slices.Contains(r.Capabilities, authz.ContentDietaryAttributesSet) {
			t.Errorf("%s holds %s", r.Key, authz.ContentDietaryAttributesSet)
		}
	}
}

// retiredAndHolders are the capabilities of the approval flow that ends with
// D-116 and D-143, each with the roles that hold it. They stay stored for one
// release, so that a switched-back release still works (D-75).
var retiredAndHolders = map[authz.Capability][]string{
	authz.RestaurantsContentApprove:     {"platform_owner", "menuly_admin"},
	authz.RestaurantsTranslationApprove: {"platform_owner", "menuly_admin"},
	authz.RestaurantsBrandingApprove:    {"platform_owner", "menuly_admin"},
	authz.RestaurantsPhotosApprove:      {"platform_owner", "menuly_admin"},
	authz.RestaurantsOwnEditApprove:     {"platform_owner"},
	authz.ContentExternalApprovalRecord: {"platform_owner", "menuly_admin"},
	authz.TranslationApproveMenuly:      {"platform_owner", "menuly_admin"},
	authz.PhotosSourceView:              {"owner", "manager", "staff"},
}

// routesRemovedLater still use a retired capability until their handlers go in
// Tasks 6 to 8 of Roles and one Save.
var routesRemovedLater = []string{
	"POST /api/admin/restaurants/{rid}/revisions/{rev}/approve-on-behalf",
	"POST /api/admin/restaurants/{rid}/revisions/{rev}/request-changes",
	"POST /api/admin/restaurants/{rid}/revisions/{rev}/external-approvals",
	"POST /api/admin/restaurants/{rid}/review-requests/{id}/decisions",
	"POST /api/admin/restaurants/{rid}/review-requests/{id}/external-approvals",
	"POST /api/admin/restaurants/{rid}/translations/{locale}/approve",
	"POST /api/admin/restaurants/{rid}/translations/{locale}/approve-own",
}

func TestRetiredCapabilityHasNoRowAndNoRoute(t *testing.T) {
	retired := map[authz.Capability]bool{}
	for _, c := range authz.All() {
		if !c.Retired {
			continue
		}
		retired[c.Name] = true
		if c.MatrixRow != "" {
			t.Errorf("retired %s has the row %q", c.Name, c.MatrixRow)
		}
	}
	if len(retired) != len(retiredAndHolders) {
		t.Errorf("%d retired capabilities, want %d", len(retired), len(retiredAndHolders))
	}
	for c := range retiredAndHolders {
		if !retired[c] {
			t.Errorf("%s is not retired", c)
		}
	}
	routes := realRoutes(t)
	var used []string
	for _, group := range []map[string]authz.Rule{routes.App.Rules(), routes.Admin.Rules()} {
		for route, rule := range group {
			if retired[rule.Capability] {
				used = append(used, route)
			}
		}
	}
	slices.Sort(used)
	want := slices.Sorted(slices.Values(routesRemovedLater))
	if !slices.Equal(used, want) {
		t.Fatalf("routes on a retired capability = %v, want %v", used, want)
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

// approveOnBehalf are the internal capabilities that approve on a restaurant's
// behalf, with evidence (D-101). Only the Platform Owner and Menuly Admin hold
// them (invariant 17: Photographer and Support hold none).
var approveOnBehalf = []authz.Capability{
	authz.RestaurantsContentApprove, authz.RestaurantsTranslationApprove, authz.RestaurantsBrandingApprove,
	authz.RestaurantsPhotosApprove, authz.RestaurantsDietaryAttributesSet,
}

func TestApproveOnBehalfOnlyForPlatformOwnerAndMenulyAdmin(t *testing.T) {
	for _, key := range []string{"platform_owner", "menuly_admin"} {
		for _, c := range approveOnBehalf {
			if !slices.Contains(role(t, key).Capabilities, c) {
				t.Errorf("%s lacks %s", key, c)
			}
		}
	}
	for _, r := range authz.SystemRoles {
		if r.Key == "platform_owner" || r.Key == "menuly_admin" {
			continue
		}
		for _, c := range r.Capabilities {
			if slices.Contains(approveOnBehalf, c) {
				t.Errorf("%s holds %s", r.Key, c)
			}
		}
	}
	// Every internal capability that approves is listed above.
	for _, c := range internalCaps() {
		n := string(c)
		if (strings.Contains(n, "approve") || strings.Contains(n, "dietary")) && !slices.Contains(approveOnBehalf, c) &&
			c != authz.TranslationApproveMenuly && c != authz.ContentExternalApprovalRecord && c != authz.RestaurantsOwnEditApprove {
			t.Errorf("approve capability %s is not in the on-behalf list", c)
		}
	}
}

// Contact details (D-44 basic fields, D-105): Owner and Manager edit their own
// restaurant's; on the team's side only the Platform Owner and Menuly Admin do.
func TestContactCapabilities(t *testing.T) {
	for _, key := range []string{"owner", "manager"} {
		if !slices.Contains(role(t, key).Capabilities, authz.ProfileContactsEdit) {
			t.Errorf("%s lacks %s", key, authz.ProfileContactsEdit)
		}
	}
	for _, key := range []string{"platform_owner", "menuly_admin"} {
		if !slices.Contains(role(t, key).Capabilities, authz.RestaurantsProfileEdit) {
			t.Errorf("%s lacks %s", key, authz.RestaurantsProfileEdit)
		}
	}
	for _, key := range []string{"staff", "photographer", "support"} {
		for _, c := range role(t, key).Capabilities {
			if c == authz.ProfileContactsEdit || c == authz.RestaurantsProfileEdit {
				t.Errorf("%s holds %s", key, c)
			}
		}
	}
}

// D-101 (h), D-109: approving their own edit without a separate approval is the
// Platform Owner's alone; a Menuly Admin never approves their own edit.
func TestOwnEditApproveIsPlatformOwnerOnly(t *testing.T) {
	for _, r := range authz.SystemRoles {
		has := slices.Contains(r.Capabilities, authz.RestaurantsOwnEditApprove)
		if has != (r.Key == "platform_owner") {
			t.Errorf("%s holds %s: %t", r.Key, authz.RestaurantsOwnEditApprove, has)
		}
	}
	for _, c := range authz.All() {
		if c.Name == authz.RestaurantsOwnEditApprove && c.Scope != authz.ScopeInternal {
			t.Errorf("%s is %s scope, want internal", c.Name, c.Scope)
		}
	}
}

// D-115: a switch only turns off what its role holds.
func TestEverySwitchCapabilityIsHeldByItsRole(t *testing.T) {
	if len(authz.Switches) != 7 {
		t.Fatalf("%d switches, want the seven of D-115", len(authz.Switches))
	}
	for _, s := range authz.Switches {
		if s.Available != (len(s.Capabilities) > 0) {
			t.Errorf("%s: available %t with %d capabilities", s.Key, s.Available, len(s.Capabilities))
		}
		held := role(t, s.Role).Capabilities
		for _, c := range s.Capabilities {
			if !slices.Contains(held, c) {
				t.Errorf("%s: %s does not hold %s", s.Key, s.Role, c)
			}
		}
	}
}
