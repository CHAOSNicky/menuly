package authz

import "slices"

// SystemRole is a role whose capability set is defined in code and synced into
// the database by `menuly migrate up` (D-41, D-41a). Key is the stable
// identifier stored in roles.key; callers never compare it (invariant 12).
type SystemRole struct {
	Key          string
	Name         string
	Scope        string // ScopeRestaurant or ScopeInternal
	Capabilities []Capability
}

// restaurantFull is what a Manager holds: every row of doc 04 §6.2 but the role
// switches, which the Owner alone holds (D-41, D-115).
var restaurantFull = []Capability{
	DashboardView,
	CatalogAvailabilityUpdate,
	CatalogUnavailableRuleUpdate,
	CatalogPriceUpdate,
	CatalogTaxDisplayUpdate,
	CatalogVisibilityUpdate,
	CatalogStructureManage,
	CatalogItemCreate,
	ContentDraftEdit,
	ContentApprove,
	TranslationLanguagesSelect,
	TranslationApprove,
	BrandingDraftEdit,
	BrandingApprove,
	PhotosSuppliedUpload,
	PhotosApprove,
	PhotosSourceView,
	PhotosRightsConfirm,
	ContentDietaryAttributesSet,
	QRDownload,
	MembersManage,
	BillingStatusView,
	AuditRestaurantView,
	ProfileContactsEdit,
}

// menulyAdmin is the Menuly Admin column of doc 04 §6.1: every fast update and
// every change an Owner or Manager can make to a restaurant's details, as
// separate internal capabilities (D-101), and approvals on a restaurant's behalf with evidence (D-101).
// The platform settings cell ("Templates, vocabularies, plans, platform settings") is a
// recommendation (R) and is not granted; Platform Owner holds it.
var menulyAdmin = []Capability{
	RestaurantsAccessAll,
	RestaurantsCreate,
	RestaurantsProfileEdit,
	TenancySlugChange,
	RestaurantsDraftEdit,
	RestaurantsPriceUpdate,
	RestaurantsAvailabilityUpdate,
	RestaurantsBrandingPrepare,
	RestaurantsUnavailableRuleUpdate,
	RestaurantsVisibilityUpdate,
	RestaurantsTaxDisplayUpdate,
	RestaurantsLanguagesSelect,
	RestaurantsPhotosUpload,
	RestaurantsPhotosRightsRecord,
	RestaurantsMembersManage,
	RestaurantsContentApprove,
	RestaurantsTranslationApprove,
	RestaurantsBrandingApprove,
	RestaurantsPhotosApprove,
	RestaurantsDietaryAttributesSet,
	RestaurantsChangeRequestsRecord,
	PhotographyJobWork,
	PhotographyVersionUpload,
	ContentReview,
	TranslationReview,
	ReviewRequestSend,
	ContentExternalApprovalRecord,
	TranslationApproveMenuly,
	PublishingPublish,
	PublishingRollback,
	MenuPause,
	MenuReactivate,
	BillingRecordsView,
	BillingRecordsManage,
	RightsExceptionRecord,
	AuditView,
	MembersOwnershipTransfer,
}

// SystemRoles are the seven roles seeded by the migration command (doc 04 §6).
// Each role has its own capability slice.
var SystemRoles = []SystemRole{
	{Key: "owner", Name: "Owner", Scope: ScopeRestaurant, Capabilities: slices.Concat([]Capability{
		RoleSwitchesManage,
	}, restaurantFull)},
	{Key: "manager", Name: "Manager", Scope: ScopeRestaurant, Capabilities: slices.Clone(restaurantFull)},
	{Key: "staff", Name: "Staff", Scope: ScopeRestaurant, Capabilities: []Capability{
		DashboardView,
		CatalogAvailabilityUpdate,
		CatalogUnavailableRuleUpdate,
		CatalogPriceUpdate,
		PhotosSourceView,
		QRDownload,
	}},
	{Key: "platform_owner", Name: "Platform Owner", Scope: ScopeInternal, Capabilities: slices.Concat([]Capability{
		InternalUsersManage,
		AuthTOTPReset,
		PlatformSettingsManage,
		RestaurantsOwnEditApprove,
		RestaurantsRoleSwitchesManage,
	}, menulyAdmin)},
	{Key: "menuly_admin", Name: "Menuly Admin", Scope: ScopeInternal, Capabilities: slices.Clone(menulyAdmin)},
	{Key: "photographer", Name: "Photographer", Scope: ScopeInternal, Capabilities: []Capability{
		PhotographyJobWork,
		PhotographyVersionUpload,
	}},
	{Key: "support", Name: "Support", Scope: ScopeInternal, Capabilities: []Capability{
		RestaurantsAccessAll,
		RestaurantsPriceUpdate,
		RestaurantsAvailabilityUpdate,
		RestaurantsChangeRequestsRecord,
		BillingRecordsView,
		AuditView,
	}},
}
