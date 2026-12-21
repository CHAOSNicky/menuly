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
	PhotosSourceView             Capability = "photos.source.view"
	PhotosRightsConfirm          Capability = "photos.rights.confirm"
	ContentDietaryAttributesSet  Capability = "content.dietary_attributes.set"
	QRDownload                   Capability = "qr.download"
	MembersManage                Capability = "members.manage"
	BillingStatusView            Capability = "billing.status.view"
	AuditRestaurantView          Capability = "audit.restaurant.view"
	ProfileContactsEdit          Capability = "profile.contacts.edit"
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
	RestaurantsContentApprove        Capability = "restaurants.content.approve"
	RestaurantsTranslationApprove    Capability = "restaurants.translation.approve"
	RestaurantsBrandingApprove       Capability = "restaurants.branding.approve"
	RestaurantsPhotosApprove         Capability = "restaurants.photos.approve"
	RestaurantsDietaryAttributesSet  Capability = "restaurants.dietary_attributes.set"
	RestaurantsOwnEditApprove        Capability = "restaurants.own_edit.approve"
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
	ContentExternalApprovalRecord    Capability = "content.external_approval.record"
	TranslationApproveMenuly         Capability = "translation.approve_menuly"
	PublishingPublish                Capability = "publishing.publish"
	PublishingRollback               Capability = "publishing.rollback"
	MenuReactivate                   Capability = "menu.reactivate"
	BillingRecordsView               Capability = "billing.records.view"
	BillingRecordsManage             Capability = "billing.records.manage"
	RightsExceptionRecord            Capability = "rights.exception.record"
	AuditView                        Capability = "audit.view"
	MembersOwnershipTransfer         Capability = "members.ownership_transfer"
)

// A capability is renamed in two releases: the release that adds the new name
// keeps the old one, and the next release removes it. `menuly migrate up`
// replaces the stored capabilities of system roles, so a one-step rename would
// leave a release that is switched back to (D-75) without its stored rows.
//
// registry lists every capability with its doc 04 §6 row. Row texts are the
// first cells of the tables; TestEveryCapabilityHasMatrixRow checks them.
var registry = []CapabilityInfo{
	{DashboardView, ScopeRestaurant, "View dashboard, menu, preview"},
	{CatalogAvailabilityUpdate, ScopeRestaurant, "Update availability"},
	{CatalogUnavailableRuleUpdate, ScopeRestaurant, "Unavailable display rule (fast update, D-44)"},
	{CatalogPriceUpdate, ScopeRestaurant, "Update price entries and price on request"},
	{CatalogTaxDisplayUpdate, ScopeRestaurant, "Tax display setting and the restaurant's unavailable default (fast update, D-44, D-107)"},
	{CatalogVisibilityUpdate, ScopeRestaurant, "Hide or show categories and items already in the published baseline (fast update, D-44, D-106; emergency path D-94)"},
	{CatalogStructureManage, ScopeRestaurant, "Reorder items/categories, manage categories"},
	{CatalogItemCreate, ScopeRestaurant, "Create items (structure)"},
	{ContentDraftEdit, ScopeRestaurant, `Edit governed content (incl. offers, D-20): "Save as Draft" / submit for approval`},
	{ContentApprove, ScopeRestaurant, `"Save Changes & Approve"; approve/request changes on reviews`},
	{TranslationLanguagesSelect, ScopeRestaurant, "Select the languages the restaurant will approve (D-51)"},
	{TranslationApprove, ScopeRestaurant, "Approve translations in restaurant-selected languages"},
	{BrandingDraftEdit, ScopeRestaurant, "Edit branding drafts"},
	{BrandingApprove, ScopeRestaurant, "Approve branding"},
	{PhotosSuppliedUpload, ScopeRestaurant, "Upload restaurant-supplied photos"},
	{PhotosApprove, ScopeRestaurant, "Approve photos, including AI-generated images (D-99)"},
	{PhotosSourceView, ScopeRestaurant, `See photo source tags, the "AI image" badge and the list of items without an original photo (D-99)`},
	{PhotosRightsConfirm, ScopeRestaurant, "Confirm usage rights for restaurant-supplied photos, with evidence (D-22)"},
	{ContentDietaryAttributesSet, ScopeRestaurant, `Set "Jain-friendly" / "Vegan" attributes (approval of governed content, D-16)`},
	{QRDownload, ScopeRestaurant, "Download QR"},
	{MembersManage, ScopeRestaurant, "Manage members (invite, change roles, remove; never the Owner, D-41)"},
	{BillingStatusView, ScopeRestaurant, "View trial/subscription status"},
	{AuditRestaurantView, ScopeRestaurant, "View restaurant audit history"},
	{ProfileContactsEdit, ScopeRestaurant, "Edit contact details, address and maps link (basic fields, D-44)"},

	{RestaurantsAccessAll, ScopeInternal, "Access all restaurants (D-08)"},
	{RestaurantsCreate, ScopeInternal, "Create restaurants, set their kind (D-105) and assignee (D-40, **[R]**), invite owners"},
	{TenancySlugChange, ScopeInternal, "Create and change slugs (D-02)"},
	{RestaurantsProfileEdit, ScopeInternal, "Edit a restaurant's contact details, address and maps link (basic fields, D-44, D-101)"},
	{InternalUsersManage, ScopeInternal, "Manage internal users, roles, 2FA resets and recovery (D-50)"},
	{AuthTOTPReset, ScopeInternal, "Manage internal users, roles, 2FA resets and recovery (D-50)"},
	{RestaurantsDraftEdit, ScopeInternal, "Edit item drafts, categories, structure"},
	{RestaurantsPriceUpdate, ScopeInternal, "Update prices/availability on a restaurant's request (audited)"},
	{RestaurantsAvailabilityUpdate, ScopeInternal, "Update prices/availability on a restaurant's request (audited)"},
	{RestaurantsBrandingPrepare, ScopeInternal, "Prepare branding drafts"},
	{RestaurantsUnavailableRuleUpdate, ScopeInternal, "Fast updates on a restaurant: unavailable display rule (including hide), item and category visibility, tax display (D-44, D-101, D-106)"},
	{RestaurantsVisibilityUpdate, ScopeInternal, "Fast updates on a restaurant: unavailable display rule (including hide), item and category visibility, tax display (D-44, D-101, D-106)"},
	{RestaurantsTaxDisplayUpdate, ScopeInternal, "Fast updates on a restaurant: unavailable display rule (including hide), item and category visibility, tax display (D-44, D-101, D-106)"},
	{RestaurantsMembersManage, ScopeInternal, "Manage a restaurant's members (invite, change roles, remove; never the Owner, D-41, D-101)"},
	{RestaurantsContentApprove, ScopeInternal, "Approve governed content on a restaurant's behalf, including dietary and allergen data, and approve or request changes on reviews, with evidence (D-101)"},
	{RestaurantsTranslationApprove, ScopeInternal, "Approve translations in restaurant-selected languages on a restaurant's behalf, with evidence (D-101)"},
	{RestaurantsBrandingApprove, ScopeInternal, "Approve branding on a restaurant's behalf, with evidence (D-101)"},
	{RestaurantsPhotosApprove, ScopeInternal, "Approve photos, including AI-generated images, on a restaurant's behalf, with evidence (D-101)"},
	{RestaurantsDietaryAttributesSet, ScopeInternal, "Set \"Jain-friendly\" / \"Vegan\" attributes on a restaurant's behalf, with evidence (D-101)"},
	{RestaurantsOwnEditApprove, ScopeInternal, "Approve their own edit without a separate approval; dietary and allergen data with evidence (D-101 (h), D-109)"},
	{RestaurantsLanguagesSelect, ScopeInternal, "Select the languages the restaurant will approve, on its behalf (D-51, D-101)"},
	{RestaurantsPhotosUpload, ScopeInternal, "Upload restaurant-supplied photos and record usage-rights evidence on a restaurant's behalf (D-22, D-101)"},
	{RestaurantsPhotosRightsRecord, ScopeInternal, "Upload restaurant-supplied photos and record usage-rights evidence on a restaurant's behalf (D-22, D-101)"},
	{PlatformSettingsManage, ScopeInternal, "Templates, vocabularies, plans, platform settings"},
	{PhotographyJobWork, ScopeInternal, "Photography jobs; upload sources, edited versions and AI-generated images (D-99); integrity checklist"},
	{PhotographyVersionUpload, ScopeInternal, "Photography jobs; upload sources, edited versions and AI-generated images (D-99); integrity checklist"},
	{ContentReview, ScopeInternal, "Review content and translations (D-41)"},
	{TranslationReview, ScopeInternal, "Review content and translations (D-41)"},
	{ReviewRequestSend, ScopeInternal, "Create/send review requests"},
	{ContentExternalApprovalRecord, ScopeInternal, "Record external Owner or Manager approvals with evidence (D-12)"},
	{TranslationApproveMenuly, ScopeInternal, "Approve translations in languages the restaurant did not select (D-51)"},
	{PublishingPublish, ScopeInternal, "**Publish / roll back** — only approved content (D-13, D-41, D-101)"},
	{PublishingRollback, ScopeInternal, "**Publish / roll back** — only approved content (D-13, D-41, D-101)"},
	{MenuPause, ScopeInternal, "Pause and reactivate a menu (D-04, D-101)"},
	{MenuReactivate, ScopeInternal, "Pause and reactivate a menu (D-04, D-101)"},
	{BillingRecordsView, ScopeInternal, "Trial dates, service, payment and rights records (D-22, D-39)"},
	{BillingRecordsManage, ScopeInternal, "Trial dates, service, payment and rights records (D-22, D-39)"},
	{RightsExceptionRecord, ScopeInternal, "Record a founder-approved D-22 exception"},
	{AuditView, ScopeInternal, "View audit log"},
	{MembersOwnershipTransfer, ScopeInternal, "Transfer restaurant ownership, with evidence (D-41)"},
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
