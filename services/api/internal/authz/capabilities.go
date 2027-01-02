// Package authz holds the capability registry and the system roles (D-07,
// D-41, D-41a). Code checks capabilities by name, never role names (doc 04 §7
// invariant 12); roles are data whose capability sets for the seven system
// roles are defined here and synced into the database by `menuly migrate up`.
package authz

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/jackc/pgx/v5"
)

// Capability is one permission, named `area.thing.action`.
type Capability string

// Scopes of a capability and of a role.
const (
	// ScopeRestaurant capabilities are the rows of doc 04 §6.2, held by
	// restaurant roles.
	ScopeRestaurant = "restaurant"
	// ScopeInternal capabilities are the rows of doc 04 §6.1, held by internal
	// roles. Internal work on a restaurant has its own capabilities, so an
	// internal route never grants through a restaurant capability.
	ScopeInternal = "internal"
)

// CapabilityInfo describes a capability and the doc 04 §6 table row that grants
// it. MatrixRow is the exact first cell of that row.
type CapabilityInfo struct {
	Name      Capability
	Scope     string
	MatrixRow string
}

// Restaurant capabilities (doc 04 §6.2): held by restaurant roles.
const (
	DashboardView                Capability = "dashboard.view"
	CatalogAvailabilityUpdate    Capability = "catalog.availability.update"
	CatalogUnavailableRuleUpdate Capability = "catalog.unavailable_rule.update"
	CatalogPriceUpdate           Capability = "catalog.price.update"
	CatalogTaxDisplayUpdate      Capability = "catalog.tax_display.update"
	CatalogVisibilityUpdate      Capability = "catalog.visibility.update"
	CatalogStructureManage       Capability = "catalog.structure.manage"
	CatalogItemCreate            Capability = "catalog.item.create"
	ContentDraftEdit             Capability = "content.draft.edit"
	ContentApprove               Capability = "content.approve"
	TranslationLanguagesSelect   Capability = "translation.languages.select"
	TranslationApprove           Capability = "translation.approve"
	BrandingDraftEdit            Capability = "branding.draft.edit"
	BrandingApprove              Capability = "branding.approve"
	PhotosSuppliedUpload         Capability = "photos.supplied.upload"
	PhotosApprove                Capability = "photos.approve"
	PhotosRightsConfirm          Capability = "photos.rights.confirm"
	ContentDietaryAttributesSet  Capability = "content.dietary_attributes.set"
	QRDownload                   Capability = "qr.download"
	MembersManage                Capability = "members.manage"
	BillingStatusView            Capability = "billing.status.view"
	AuditRestaurantView          Capability = "audit.restaurant.view"
	ProfileContactsEdit          Capability = "profile.contacts.edit"
	RoleSwitchesManage           Capability = "role_switches.manage"
	TablesManage                 Capability = "tables.manage"
	OrdersHandle                 Capability = "orders.handle"
	OrdersCancel                 Capability = "orders.cancel"
	CancelRuleManage             Capability = "orders.cancel_rule.manage"
	CounterAccessManage          Capability = "members.counter_access.manage"
	MenuImport                   Capability = "menu.import"
)

// Internal capabilities (doc 04 §6.1). A row has one capability, except the rows
// whose actions differ in who holds them or in read versus write; those have
// one per action (doc 04 §6.1, mapping paragraph).
const (
	RestaurantsAccessAll             Capability = "restaurants.access_all"
	RestaurantsCreate                Capability = "restaurants.create"
	RestaurantsProfileEdit           Capability = "restaurants.profile.edit"
	RestaurantsDraftEdit             Capability = "restaurants.draft.edit"
	RestaurantsPriceUpdate           Capability = "restaurants.price.update"
	RestaurantsAvailabilityUpdate    Capability = "restaurants.availability.update"
	RestaurantsBrandingPrepare       Capability = "restaurants.branding.prepare"
	RestaurantsUnavailableRuleUpdate Capability = "restaurants.unavailable_rule.update"
	RestaurantsVisibilityUpdate      Capability = "restaurants.visibility.update"
	RestaurantsTaxDisplayUpdate      Capability = "restaurants.tax_display.update"
	RestaurantsLanguagesSelect       Capability = "restaurants.languages.select"
	RestaurantsPhotosUpload          Capability = "restaurants.photos.upload"
	RestaurantsPhotosRightsRecord    Capability = "restaurants.photos.rights_record"
	RestaurantsMembersManage         Capability = "restaurants.members.manage"
	RestaurantsDietaryAttributesSet  Capability = "restaurants.dietary_attributes.set"
	MenuPause                        Capability = "menu.pause"
	TenancySlugChange                Capability = "tenancy.slug.change"
	InternalUsersManage              Capability = "internal.users.manage"
	AuthTOTPReset                    Capability = "auth.totp.reset"
	PlatformSettingsManage           Capability = "platform.settings.manage"
	PhotographyJobWork               Capability = "photography.job.work"
	PhotographyVersionUpload         Capability = "photography.version.upload"
	ContentReview                    Capability = "content.review"
	TranslationReview                Capability = "translation.review"
	ReviewRequestSend                Capability = "review.request.send"
	PublishingPublish                Capability = "publishing.publish"
	PublishingRollback               Capability = "publishing.rollback"
	MenuReactivate                   Capability = "menu.reactivate"
	BillingRecordsView               Capability = "billing.records.view"
	BillingRecordsManage             Capability = "billing.records.manage"
	RightsExceptionRecord            Capability = "rights.exception.record"
	AuditView                        Capability = "audit.view"
	MembersOwnershipTransfer         Capability = "members.ownership_transfer"
	RestaurantsRoleSwitchesManage    Capability = "restaurants.role_switches.manage"
	RestaurantsChangeRequestsRecord  Capability = "restaurants.change_requests.record"
	RestaurantsTablesManage          Capability = "restaurants.tables.manage"
	RestaurantsCancelRuleManage      Capability = "restaurants.cancel_rule.manage"
)

// A capability is renamed in two releases: the release that adds the new name
// keeps the old one, and the next release removes it. `menuly migrate up`
// replaces the stored capabilities of system roles, so a one-step rename would
// leave a release that is switched back to (D-75) without its stored rows.
//
// registry lists every capability with its doc 04 §6 row. Row texts are the
// first cells of the tables; TestEveryCapabilityHasMatrixRow checks them.
var registry = []CapabilityInfo{
	{Name: DashboardView, Scope: ScopeRestaurant, MatrixRow: "View dashboard, menu, preview"},
	{Name: CatalogAvailabilityUpdate, Scope: ScopeRestaurant, MatrixRow: "Mark dishes sold out (update availability)"},
	{Name: CatalogUnavailableRuleUpdate, Scope: ScopeRestaurant, MatrixRow: "Unavailable display rule (fast update, D-44)"},
	{Name: CatalogPriceUpdate, Scope: ScopeRestaurant, MatrixRow: "Change prices (price entries and price on request)"},
	{Name: CatalogTaxDisplayUpdate, Scope: ScopeRestaurant, MatrixRow: "Tax display setting, the restaurant's unavailable default and showing the menu in search engines (fast update, D-34, D-44, D-107)"},
	{Name: CatalogVisibilityUpdate, Scope: ScopeRestaurant, MatrixRow: "Hide or show categories and items already in the published baseline (fast update, D-44, D-106; emergency path D-94)"},
	{Name: CatalogStructureManage, Scope: ScopeRestaurant, MatrixRow: "Reorder items/categories, manage categories"},
	{Name: CatalogItemCreate, Scope: ScopeRestaurant, MatrixRow: "Create items (structure)"},
	{Name: ContentDraftEdit, Scope: ScopeRestaurant, MatrixRow: "Edit the menu, offers included (D-20), with one Save and no review by Menuly (D-116)"},
	{Name: ContentApprove, Scope: ScopeRestaurant, MatrixRow: "Approve the menu the team prepared; save an edit as approved (D-116, D-143)"},
	{Name: TranslationLanguagesSelect, Scope: ScopeRestaurant, MatrixRow: "Pick the menu languages (D-120)"},
	{Name: TranslationApprove, Scope: ScopeRestaurant, MatrixRow: "Write and confirm the translations in the picked languages (D-120, D-161)"},
	{Name: BrandingDraftEdit, Scope: ScopeRestaurant, MatrixRow: "Edit branding drafts"},
	{Name: BrandingApprove, Scope: ScopeRestaurant, MatrixRow: "Approve branding"},
	{Name: PhotosSuppliedUpload, Scope: ScopeRestaurant, MatrixRow: "Upload restaurant-supplied photos"},
	{Name: PhotosApprove, Scope: ScopeRestaurant, MatrixRow: "Approve photos, including AI-generated images (D-99)"},
	{Name: PhotosRightsConfirm, Scope: ScopeRestaurant, MatrixRow: "Confirm that the restaurant may use its photos, with one tick (D-22, D-183)"},
	{Name: ContentDietaryAttributesSet, Scope: ScopeRestaurant, MatrixRow: `Confirm dietary and allergen details, "Jain-friendly" and "Vegan" included (D-16, D-117)`},
	{Name: QRDownload, Scope: ScopeRestaurant, MatrixRow: "Download QR"},
	{Name: MembersManage, Scope: ScopeRestaurant, MatrixRow: "Manage members (invite, change roles, remove; never the Owner, D-41)"},
	{Name: BillingStatusView, Scope: ScopeRestaurant, MatrixRow: "View trial/subscription status"},
	{Name: AuditRestaurantView, Scope: ScopeRestaurant, MatrixRow: "View restaurant audit history"},
	{Name: ProfileContactsEdit, Scope: ScopeRestaurant, MatrixRow: "Edit contact details, address and maps link (basic fields, D-44)"},
	{Name: RoleSwitchesManage, Scope: ScopeRestaurant, MatrixRow: "Role switches (D-115)"},
	{Name: TablesManage, Scope: ScopeRestaurant, MatrixRow: "Tables and their QR codes, ordering on or off, where orders go, the kitchen's language (D-121, D-122, D-128)"},
	{Name: OrdersHandle, Scope: ScopeRestaurant, MatrixRow: "Enter a table PIN, choose or remove phones; take and confirm orders, takeaway included; mark dishes on the kitchen screen; answer calls (D-170, D-171, D-196)"},
	{Name: OrdersCancel, Scope: ScopeRestaurant, MatrixRow: "Cancel an ordered item (D-126)"},
	{Name: CancelRuleManage, Scope: ScopeRestaurant, MatrixRow: "The cancel setting (D-126)"},
	{Name: CounterAccessManage, Scope: ScopeRestaurant, MatrixRow: "Give or take Counter access (D-176)"},
	{Name: MenuImport, Scope: ScopeRestaurant, MatrixRow: "Upload a menu and publish it (D-116)"},

	{Name: RestaurantsAccessAll, Scope: ScopeInternal, MatrixRow: "Access all restaurants (D-08)"},
	{Name: RestaurantsCreate, Scope: ScopeInternal, MatrixRow: "Create restaurants, set their kind (D-105) and assignee (D-40, **[R]**), invite owners"},
	{Name: TenancySlugChange, Scope: ScopeInternal, MatrixRow: "Create and change slugs (D-02)"},
	{Name: RestaurantsProfileEdit, Scope: ScopeInternal, MatrixRow: "Edit a restaurant's contact details, address and maps link (basic fields, D-44, D-101)"},
	{Name: InternalUsersManage, Scope: ScopeInternal, MatrixRow: "Manage internal users, roles, 2FA resets and recovery (D-50)"},
	{Name: AuthTOTPReset, Scope: ScopeInternal, MatrixRow: "Manage internal users, roles, 2FA resets and recovery (D-50)"},
	{Name: RestaurantsDraftEdit, Scope: ScopeInternal, MatrixRow: "Edit the menu: prepare it at onboarding; after onboarding with proof (D-143, D-144)"},
	{Name: RestaurantsPriceUpdate, Scope: ScopeInternal, MatrixRow: "Change prices and availability; after onboarding with proof (D-144)"},
	{Name: RestaurantsAvailabilityUpdate, Scope: ScopeInternal, MatrixRow: "Change prices and availability; after onboarding with proof (D-144)"},
	{Name: RestaurantsBrandingPrepare, Scope: ScopeInternal, MatrixRow: "Prepare branding drafts"},
	{Name: RestaurantsUnavailableRuleUpdate, Scope: ScopeInternal, MatrixRow: "Fast updates on a restaurant: unavailable display rule (including hide), item and category visibility, tax display, showing the menu in search engines (D-34, D-44, D-101, D-106)"},
	{Name: RestaurantsVisibilityUpdate, Scope: ScopeInternal, MatrixRow: "Fast updates on a restaurant: unavailable display rule (including hide), item and category visibility, tax display, showing the menu in search engines (D-34, D-44, D-101, D-106)"},
	{Name: RestaurantsTaxDisplayUpdate, Scope: ScopeInternal, MatrixRow: "Fast updates on a restaurant: unavailable display rule (including hide), item and category visibility, tax display, showing the menu in search engines (D-34, D-44, D-101, D-106)"},
	{Name: RestaurantsMembersManage, Scope: ScopeInternal, MatrixRow: "Manage a restaurant's members (invite, change roles, remove; never the Owner, D-41, D-101)"},
	{Name: RestaurantsDietaryAttributesSet, Scope: ScopeInternal, MatrixRow: "Record an Owner's or Manager's dietary or allergen confirmation given by phone or WhatsApp (D-117)"},
	{Name: RestaurantsLanguagesSelect, Scope: ScopeInternal, MatrixRow: "Set the menu languages: at onboarding, later with proof (D-101 (c), D-144)"},
	{Name: RestaurantsPhotosUpload, Scope: ScopeInternal, MatrixRow: "Upload restaurant-supplied photos and AI-generated images, and record the restaurant's rights confirmation (D-22, D-99, D-101, D-183)"},
	{Name: RestaurantsPhotosRightsRecord, Scope: ScopeInternal, MatrixRow: "Upload restaurant-supplied photos and AI-generated images, and record the restaurant's rights confirmation (D-22, D-99, D-101, D-183)"},
	{Name: PlatformSettingsManage, Scope: ScopeInternal, MatrixRow: "Templates, vocabularies, plans, platform settings"},
	{Name: PhotographyJobWork, Scope: ScopeInternal, MatrixRow: "Photography jobs (next phase, D-182)"},
	{Name: PhotographyVersionUpload, Scope: ScopeInternal, MatrixRow: "Photography jobs (next phase, D-182)"},
	{Name: ContentReview, Scope: ScopeInternal, MatrixRow: "Review content and translations (D-41)"},
	{Name: TranslationReview, Scope: ScopeInternal, MatrixRow: "Review content and translations (D-41)"},
	{Name: ReviewRequestSend, Scope: ScopeInternal, MatrixRow: "Send the prepared menu for the Owner's or a Manager's approval (D-143)"},
	{Name: PublishingPublish, Scope: ScopeInternal, MatrixRow: "**Publish / roll back** — only approved content; the team rolls back with proof (D-13, D-41, D-144)"},
	{Name: PublishingRollback, Scope: ScopeInternal, MatrixRow: "**Publish / roll back** — only approved content; the team rolls back with proof (D-13, D-41, D-144)"},
	{Name: MenuPause, Scope: ScopeInternal, MatrixRow: "Pause and reactivate a menu (D-04, D-101)"},
	{Name: MenuReactivate, Scope: ScopeInternal, MatrixRow: "Pause and reactivate a menu (D-04, D-101)"},
	{Name: BillingRecordsView, Scope: ScopeInternal, MatrixRow: "Trial dates, service, payment and rights records (D-22, D-39)"},
	{Name: BillingRecordsManage, Scope: ScopeInternal, MatrixRow: "Trial dates, service, payment and rights records (D-22, D-39)"},
	{Name: RightsExceptionRecord, Scope: ScopeInternal, MatrixRow: "Record a founder-approved D-22 exception"},
	{Name: AuditView, Scope: ScopeInternal, MatrixRow: "View audit log"},
	{Name: MembersOwnershipTransfer, Scope: ScopeInternal, MatrixRow: "Transfer restaurant ownership, with evidence (D-41)"},
	{Name: RestaurantsRoleSwitchesManage, Scope: ScopeInternal, MatrixRow: "Role switches of a restaurant (D-115)"},
	{Name: RestaurantsChangeRequestsRecord, Scope: ScopeInternal, MatrixRow: "Record the restaurant's request for a change, with proof (D-144)"},
	{Name: RestaurantsTablesManage, Scope: ScopeInternal, MatrixRow: "Set up a restaurant's tables, ordering on or off, where orders go and the kitchen's language; after onboarding with proof (D-121, D-122, D-144, D-196)"},
	{Name: RestaurantsCancelRuleManage, Scope: ScopeInternal, MatrixRow: "A restaurant's cancel setting, at onboarding only (D-126)"},
}

// All returns every registered capability.
func All() []CapabilityInfo { return slices.Clone(registry) }

// Known reports whether name is a registered capability. A stored capability
// that is not known grants nothing.
func Known(name string) bool {
	return slices.ContainsFunc(registry, func(c CapabilityInfo) bool { return string(c.Name) == name })
}

// Querier is the part of a pgx pool or transaction that CheckStored uses.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// CheckStored returns, sorted, the capability names stored in role_capabilities
// that this release does not know (for example after a switch back to an older
// release, D-75). They grant nothing; the caller logs them with LogUnknown and
// goes on starting.
func CheckStored(ctx context.Context, q Querier) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT DISTINCT capability FROM role_capabilities ORDER BY capability`)
	if err != nil {
		return nil, fmt.Errorf("read stored capabilities: %w", err)
	}
	defer rows.Close()
	var unknown []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("read stored capabilities: %w", err)
		}
		if !Known(name) {
			unknown = append(unknown, name)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read stored capabilities: %w", err)
	}
	slices.Sort(unknown)
	return unknown, nil
}

// LogUnknown logs each unknown stored capability as an alert.
func LogUnknown(logger *slog.Logger, unknown []string) {
	for _, name := range unknown {
		logger.Warn("stored capability is not in this release's registry; it grants nothing",
			"alert", "unknown-capability", "capability", name)
	}
}
