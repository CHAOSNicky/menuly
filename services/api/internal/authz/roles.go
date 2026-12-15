package authz

// SystemRole is a role whose capability set is defined in code and synced into
// the database by `menuly migrate up` (D-41, D-41a). Key is the stable
// identifier stored in roles.key; callers never compare it (invariant 12).
type SystemRole struct {
	Key          string
	Name         string
	Scope        string // ScopeRestaurant or ScopeInternal
	Capabilities []Capability
}

// restaurantFull is the full restaurant access of Owner and Manager, which are
// the same set by D-41 (every row of doc 04 §6.2; "Publish" is internal only).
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
	UILanguageChoose,
	QRDownload,
	MembersManage,
	BillingStatusView,
	AuditRestaurantView,
}

// menulyAdmin is the Menuly Admin column of doc 04 §6.1. The platform settings
// cell ("Templates, vocabularies, plans, platform settings") is a
// recommendation (R) and is not granted; Platform Owner holds it.
var menulyAdmin = []Capability{
	RestaurantsAccessAll,
	RestaurantsCreate,
	TenancySlugChange,
	RestaurantsDraftEdit,
	RestaurantsPriceUpdate,
	RestaurantsAvailabilityUpdate,
	RestaurantsBrandingPrepare,
	PhotographyJobWork,
	PhotographyVersionUpload,
	ContentReview,
	TranslationReview,
	ReviewRequestSend,
	ContentExternalApprovalRecord,
	TranslationApproveMenuly,
	PublishingPublish,
	PublishingRollback,
	MenuReactivate,
	BillingRecordsView,
	BillingRecordsManage,
	RightsExceptionRecord,
	AuditView,
	MembersOwnershipTransfer,
}

// SystemRoles are the seven roles seeded by the migration command (doc 04 §6).
var SystemRoles = []SystemRole{
	{Key: "owner", Name: "Owner", Scope: ScopeRestaurant, Capabilities: restaurantFull},
	{Key: "manager", Name: "Manager", Scope: ScopeRestaurant, Capabilities: restaurantFull},
	{Key: "staff", Name: "Staff", Scope: ScopeRestaurant, Capabilities: []Capability{
		DashboardView,
		CatalogAvailabilityUpdate,
		CatalogUnavailableRuleUpdate,
		CatalogPriceUpdate,
		PhotosSourceView,
		UILanguageChoose,
		QRDownload,
	}},
	{Key: "platform_owner", Name: "Platform Owner", Scope: ScopeInternal, Capabilities: append([]Capability{
		InternalUsersManage,
		AuthTOTPReset,
		PlatformSettingsManage,
	}, menulyAdmin...)},
	{Key: "menuly_admin", Name: "Menuly Admin", Scope: ScopeInternal, Capabilities: menulyAdmin},
	{Key: "photographer", Name: "Photographer", Scope: ScopeInternal, Capabilities: []Capability{
		PhotographyJobWork,
		PhotographyVersionUpload,
	}},
	{Key: "support", Name: "Support", Scope: ScopeInternal, Capabilities: []Capability{
		RestaurantsAccessAll,
		RestaurantsPriceUpdate,
		RestaurantsAvailabilityUpdate,
		BillingRecordsView,
		AuditView,
	}},
}
