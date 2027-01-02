// Package httpserver builds the HTTP server for the API "serve" mode.
//
// Every route is declared through authz.Routes with its access rule. The
// Host header picks the route group of /api (httpx.GroupOf); the access
// middleware checks the session, second factor, CSRF, tenant and capability
// (doc 03 §6).
// The health paths are outside /api/*, so Caddy never routes public traffic
// to them; they are called on the instance (menuly-deploy, `menuly
// healthcheck`).
package httpserver

import (
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/billing"
	"github.com/chaosnicky/menuly/services/api/internal/branding"
	"github.com/chaosnicky/menuly/services/api/internal/catalog"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/media"
	"github.com/chaosnicky/menuly/services/api/internal/menuimport"
	"github.com/chaosnicky/menuly/services/api/internal/notify"
	"github.com/chaosnicky/menuly/services/api/internal/ordering"
	"github.com/chaosnicky/menuly/services/api/internal/photos"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/publicmenu"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
	"github.com/chaosnicky/menuly/services/api/internal/qr"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
	tenancystore "github.com/chaosnicky/menuly/services/api/internal/tenancy/store"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// Timeouts protect the server against slow clients (slowloris) and stuck handlers.
const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 15 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 60 * time.Second
	maxHeaderBytes    = 64 << 10
)

// New returns an *http.Server listening on addr.
func New(addr string, logger *slog.Logger, h *health.Health, routes Routes) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           Handler(logger, h, routes),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
}

// Routes are the handlers a mode adds to the health endpoints. A nil handler
// or table leaves its routes unmounted (the worker serves health only).
type Routes struct {
	// TLSAllowed is Caddy's on-demand TLS check, a Loopback route.
	TLSAllowed http.Handler
	// HostCheck is Caddy's forward_auth check on restaurant hosts: 200 for a
	// current slug, 301 for a retired one, 404 otherwise (D-02). A HostCheck
	// route.
	HostCheck http.Handler
	// Domain is MENULY_DOMAIN; the Host header picks the group by it.
	Domain string
	// App and Admin are the /api route tables of app.<domain> and
	// admin.<domain>, each with its access rules (doc 03 §4 item 3d).
	App, Admin *authz.Routes
	// Apex is the table of the bare domain: the QR links of tables.
	Apex *authz.Routes
	// Restaurant is the table of restaurant hosts (<slug>.<domain>): what a
	// guest at a table does.
	Restaurant *authz.Routes
	// AuthLimit is the per-IP request limit on /api/auth/*; nil: none.
	AuthLimit func(http.Handler) http.Handler
	// PublicLimit is the per-IP limit on what guests send to /api/public/*;
	// nil: none. All guests on a restaurant's Wi-Fi share one address.
	PublicLimit func(http.Handler) http.Handler
}

// Deps are what the API's routes need.
type Deps struct {
	Config   config.Config
	Pools    *db.Pools // nil: the tables are built for walking only
	Keys     identity.Keys
	Sessions *identity.Sessions
	Logger   *slog.Logger
	// AuthBucket limits /api/auth/* per client IP; nil: AuthRequestRate
	// with a burst of AuthRequestBurst.
	AuthBucket *identity.Bucket
	// PublicBucket limits what guests send to /api/public/* per client IP;
	// nil: PublicRequestRate with a burst of PublicRequestBurst.
	PublicBucket *identity.Bucket
	// PublicMenuBucket limits the reads of a public menu per client IP; nil:
	// PublicMenuReadRate with a burst of PublicMenuReadBurst.
	PublicMenuBucket *identity.Bucket
	// PublicPageBucket is the same for the first page of a restaurant host.
	PublicPageBucket *identity.Bucket
	// ReviewNotifier enqueues the emails of sent review requests and of changes
	// requested; nil: the enqueuing queue on the tenant pool, or none without
	// a database.
	ReviewNotifier content.Notifier
	// Storage is the bucket uploads go to; nil: uploads answer an error
	// (serve requires one in production).
	Storage media.Storage
	// Now is the clock of the daily page limit; nil: the wall clock. Tests set it.
	Now func() time.Time
}

// newAuthEmailQueue builds the enqueue path of the auth emails; tests
// replace it to see APIRoutes fail.
var newAuthEmailQueue = func(pool *pgxpool.Pool) (identity.EnqueueAuthEmail, error) {
	q, err := notify.NewQueue(pool)
	if err != nil {
		return nil, err
	}
	return q.Enqueue, nil
}

// newReviewQueue builds the enqueue path of the review emails; tests replace
// it to see APIRoutes fail.
var newReviewQueue = func(pool *pgxpool.Pool) (content.Notifier, error) {
	return notify.NewReviewQueue(pool)
}

// APIRoutes returns the API's route table: the TLS check and every /api route
// of each group with its access rule. Endpoints are declared here, so the
// completeness, permission and isolation suites see each one. With a database
// it fails when the auth email queue cannot be built: the reset endpoint
// would otherwise answer 500 only for a known email, revealing which
// accounts exist.
func APIRoutes(d Deps) (Routes, error) {
	cfg := authz.Config{Keys: d.Keys, Sessions: d.Sessions, Domain: d.Config.Domain, OriginPort: d.Config.OriginPort}
	if d.Pools != nil {
		cfg.Pool = d.Pools.Tenant
	}
	bucket := d.AuthBucket
	if bucket == nil {
		bucket = identity.NewBucket(identity.AuthRequestRate, identity.AuthRequestBurst)
	}
	public := d.PublicBucket
	if public == nil {
		public = identity.NewBucket(identity.PublicRequestRate, identity.PublicRequestBurst)
	}
	routes := Routes{Domain: d.Config.Domain, AuthLimit: bucket.Middleware("/api/auth/"), PublicLimit: public.Middleware("/api/public/")}
	var enqueue identity.EnqueueAuthEmail
	if d.Pools != nil && d.Pools.Tenant != nil {
		var err error
		if enqueue, err = newAuthEmailQueue(d.Pools.Tenant); err != nil {
			return Routes{}, fmt.Errorf("auth email queue: %w", err)
		}
	}
	cfg.App = identity.AppRestaurant
	routes.App = authz.NewRoutes(authz.NewMiddleware(cfg))
	authRoutes(routes.App, cfg, enqueue)
	members := &tenancy.MemberHandlers{Members: &tenancy.Members{Pool: cfg.Pool, EnqueueAuthEmail: enqueue}, Keys: d.Keys}
	memberRoutes(routes.App, members)
	// The live menu: what a change of the menu, an approval or a Publish puts
	// out, and what the worker renders. It queues on the client of the uploads,
	// set below.
	live := &publishing.Service{Pool: cfg.Pool, Now: d.Now, Menu: catalog.Restorer{}}
	if live.Now == nil {
		live.Now = time.Now
	}
	restaurants := &tenancy.RestaurantHandlers{Restaurants: &tenancy.Restaurants{Pool: cfg.Pool, Members: members.Members, Live: live},
		Members: members.Members, Keys: d.Keys, Domain: d.Config.Domain}
	restaurantRoutes(routes.App, restaurants)
	notifier := d.ReviewNotifier
	if notifier == nil && d.Pools != nil && d.Pools.Tenant != nil {
		var err error
		if notifier, err = newReviewQueue(d.Pools.Tenant); err != nil {
			return Routes{}, fmt.Errorf("review email queue: %w", err)
		}
	}
	restaurants.Restaurants.Notifier = notifier // the Owner's email of the team's change of the contact details
	menu := &catalog.Handlers{Service: &catalog.Service{Pool: cfg.Pool, Logger: d.Logger, Notifier: notifier, Live: live}}
	catalogRoutes(routes.App, menu)
	revisions := &content.Handlers{Pool: cfg.Pool, Logger: d.Logger, Notifier: notifier, Live: live}
	contentRoutes(routes.App, revisions)
	publicationRoutes(routes.App, &publishing.Handlers{Service: live})
	translations := &translation.Handlers{Pool: cfg.Pool, Logger: d.Logger, Notifier: notifier, Live: live}
	translationRoutes(routes.App, translations)
	noticeRoutes(routes.App, &teamchange.NoticeHandlers{Pool: cfg.Pool})
	uploads := &media.Handlers{Service: &media.Service{Pool: cfg.Pool, Storage: d.Storage}}
	menuImports := &menuimport.Handlers{Service: &menuimport.Service{Pool: cfg.Pool, Storage: d.Storage, Now: d.Now, Menu: menu.Service}}
	if d.Pools != nil && d.Pools.Tenant != nil {
		var err error
		if uploads.Service.Queue, err = media.NewQueue(d.Pools.Tenant); err != nil {
			return Routes{}, fmt.Errorf("media queue: %w", err)
		}
		menuImports.Service.Queue = uploads.Service.Queue // the same insert-only client
		live.Queue = uploads.Service.Queue
	}
	photoUploadRoutes(routes.App, uploads)
	brandingUploadRoutes(routes.App, uploads)
	menuImportRoutes(routes.App, menuImports, uploads)
	pictures := &photos.Handlers{Service: &photos.Service{Pool: cfg.Pool, Storage: d.Storage, Now: d.Now, Notifier: notifier, Live: live}}
	photoRoutes(routes.App, pictures)
	brand := &branding.Handlers{Service: &branding.Service{Pool: cfg.Pool, Storage: d.Storage, Now: d.Now, Notifier: notifier,
		AfterSave: content.BrandingSaved, Live: live}}
	brandingRoutes(routes.App, brand)
	// menuimport takes the live menu of the menu service it writes with.
	if err := requireLive(map[string]livemenu.Hook{
		"catalog": menu.Service.Live, "content": revisions.Live, "translation": translations.Live, "photos": pictures.Service.Live,
		"branding": brand.Service.Live, "tenancy": restaurants.Restaurants.Live,
	}); err != nil {
		return Routes{}, err
	}
	cfg.App = identity.AppAdmin
	routes.Admin = authz.NewRoutes(authz.NewMiddleware(cfg))
	authRoutes(routes.Admin, cfg, enqueue)
	ownershipRoutes(routes.Admin, members)
	adminRestaurantRoutes(routes.Admin, restaurants)
	adminCatalogRoutes(routes.Admin, menu)
	adminPublicationRoutes(routes.Admin, &publishing.Handlers{Service: live, Notifier: notifier})
	adminUploadRoutes(routes.Admin, uploads)
	adminPhotoRoutes(routes.Admin, pictures)
	adminBrandingRoutes(routes.Admin, brand)
	adminMenuImportRoutes(routes.Admin, menuImports)
	adminContentRoutes(routes.Admin, revisions)
	reviewQueueRoutes(routes.Admin, revisions)
	adminTranslationRoutes(routes.Admin, translations)
	vocabularyRoutes(routes.Admin, translations)
	adminMemberRoutes(routes.Admin, members)
	changeRequestRoutes(routes.Admin, &teamchange.Handlers{Requests: &teamchange.Requests{Pool: cfg.Pool, Storage: d.Storage}})
	orders := &ordering.Handlers{Service: &ordering.Service{Pool: cfg.Pool, Keys: d.Keys, Domain: d.Config.Domain,
		OriginPort: d.Config.OriginPort, Now: d.Now, Logger: d.Logger, Notifier: notifier}}
	orderingRoutes(routes.App, routes.Admin, orders)
	subscriptionRoutes(routes.App, routes.Admin, &billing.Handlers{Pool: cfg.Pool, Now: live.Now})
	qrRoutes(routes.App, routes.Admin, &qr.Handlers{Pool: cfg.Pool,
		Origin: httpx.Origin(httpx.GroupApex, d.Config.Domain, d.Config.OriginPort)})
	routes.Apex = authz.NewRoutes(nil)
	redirect := &qr.Redirect{Origin: orders.Service.MenuOrigin, Logger: d.Logger}
	if d.Pools != nil {
		redirect.Public = d.Pools.Public
	}
	routes.Apex.Handle(http.MethodGet, "/q/{code}", authz.Rule{Access: authz.Public,
		Reason: "a printed QR code of a restaurant or a table; it redirects to the restaurant's host"},
		identity.NewBucket(identity.PublicMenuReadRate, identity.PublicMenuReadBurst).Limit(redirect))
	diners := authz.DinerConfig{Tenant: cfg.Pool, Domain: d.Config.Domain, OriginPort: d.Config.OriginPort}
	if d.Pools != nil {
		diners.Public = d.Pools.Public
	}
	routes.Restaurant = authz.NewDinerRoutes(diners)
	dinerRoutes(routes.Restaurant, &ordering.DinerHandlers{Service: orders.Service})
	menus := &publicmenu.Handler{}
	if d.Pools != nil {
		menus.Public = d.Pools.Public
	}
	reads := d.PublicMenuBucket
	if reads == nil {
		reads = identity.NewBucket(identity.PublicMenuReadRate, identity.PublicMenuReadBurst)
	}
	routes.Restaurant.Handle(http.MethodGet, "/api/public/menus/{slug}", authz.Rule{Access: authz.PublicMenu,
		Reason: "anyone reads the public menu of the restaurant host"}, reads.Limit(menus))
	pages := d.PublicPageBucket
	if pages == nil {
		pages = identity.NewBucket(identity.PublicMenuReadRate, identity.PublicMenuReadBurst)
	}
	routes.Restaurant.Handle(http.MethodGet, "/api/public/page", authz.Rule{Access: authz.PublicPage,
		Reason: "anyone opens the first page of the restaurant host"}, &publicmenu.Page{Public: menus.Public,
		Dir: d.Config.PublicMenuDir, Bucket: pages, Logger: d.Logger, Origin: orders.Service.MenuOrigin,
		Site: httpx.Origin(httpx.GroupApex, d.Config.Domain, d.Config.OriginPort)})
	switchRoutes(routes.App, routes.Admin, &tenancy.SwitchHandlers{Switches: &tenancy.Switches{Pool: cfg.Pool}})
	internalRoutes(routes.Admin, &identity.InternalHandlers{Users: &identity.InternalUsers{
		Pool: cfg.Pool, Sessions: cfg.Sessions, EnqueueAuthEmail: enqueue, Capability: string(authz.InternalUsersManage)}})
	if d.Pools != nil && d.Pools.Public != nil {
		routes.TLSAllowed = tenancy.NewTLSAllowed(d.Config.Domain, tenancystore.New(d.Pools.Public), d.Logger)
		routes.HostCheck = tenancy.NewHostCheck(d.Config.Domain, tenancystore.New(d.Pools.Public), d.Logger)
	}
	return routes, nil
}

// requireLive refuses a service that changes the menu and has no live menu to
// take the change into: it fails at startup, not at a request.
func requireLive(writers map[string]livemenu.Hook) error {
	for _, name := range slices.Sorted(maps.Keys(writers)) {
		if writers[name] == nil {
			return fmt.Errorf("%s: no live menu to take its changes into", name)
		}
	}
	return nil
}

// publicationRoutes declares the restaurant's own publication (D-42, D-116):
// no route of the team publishes a menu that has not been live.
func publicationRoutes(rs *authz.Routes, h *publishing.Handlers) {
	view := authz.Rule{Access: authz.Restaurant, Capability: authz.DashboardView}
	publish := authz.Rule{Access: authz.Restaurant, Capability: authz.ContentApprove}
	rs.Handle(http.MethodGet, "/api/restaurants/{rid}/publications/current", view, http.HandlerFunc(h.Current))
	rs.Handle(http.MethodGet, "/api/restaurants/{rid}/publications/preview", publish, http.HandlerFunc(h.Preview))
	rs.Handle(http.MethodPost, "/api/restaurants/{rid}/publications", publish, http.HandlerFunc(h.Publish))
}

// adminPublicationRoutes declares the team's versions of a restaurant's live
// menu and going back to one (D-197).
func adminPublicationRoutes(rs *authz.Routes, h *publishing.Handlers) {
	rollback := authz.Rule{Access: authz.InternalRestaurant, Capability: authz.PublishingRollback}
	rs.Handle(http.MethodGet, "/api/admin/restaurants/{rid}/publications/current", rollback, http.HandlerFunc(h.Current))
	rs.Handle(http.MethodGet, "/api/admin/restaurants/{rid}/publications", rollback, http.HandlerFunc(h.Versions))
	rs.Handle(http.MethodGet, "/api/admin/restaurants/{rid}/publications/{no}/preview", rollback,
		http.HandlerFunc(h.VersionPreview))
	rs.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/publications/{no}/restore", rollback, http.HandlerFunc(h.Restore))
}

// qrRoutes declares the restaurant's printed code (D-03) of both dashboards.
func qrRoutes(app, admin *authz.Routes, h *qr.Handlers) {
	for path, fn := range map[string]http.HandlerFunc{"/qr": h.Link, "/qr/image": h.Image} {
		app.Handle(http.MethodGet, "/api/restaurants/{rid}"+path,
			authz.Rule{Access: authz.Restaurant, Capability: authz.QRDownload}, fn)
		admin.Handle(http.MethodGet, "/api/admin/restaurants/{rid}"+path,
			authz.Rule{Access: authz.InternalRestaurant, Capability: authz.RestaurantsAccessAll}, fn)
	}
}

// orderingRoutes declares the tables and the ordering settings (D-121, D-122,
// D-126) of both dashboards.
func orderingRoutes(app, admin *authz.Routes, h *ordering.Handlers) {
	restaurant := func(c authz.Capability) authz.Rule { return authz.Rule{Access: authz.Restaurant, Capability: c} }
	internal := func(c authz.Capability) authz.Rule {
		return authz.Rule{Access: authz.InternalRestaurant, Capability: c}
	}
	type route struct {
		method, path string
		app, admin   authz.Capability
		h            http.HandlerFunc
	}
	for _, r := range []route{
		{http.MethodGet, "/tables", authz.TablesManage, authz.RestaurantsTablesManage, h.Tables},
		{http.MethodPost, "/tables", authz.TablesManage, authz.RestaurantsTablesManage, h.CreateTables},
		{http.MethodPatch, "/tables/{tid}", authz.TablesManage, authz.RestaurantsTablesManage, h.RenameTable},
		{http.MethodDelete, "/tables/{tid}", authz.TablesManage, authz.RestaurantsTablesManage, h.RemoveTable},
		{http.MethodGet, "/tables/{tid}/qr", authz.QRDownload, authz.RestaurantsTablesManage, h.TableQR},
		{http.MethodGet, "/ordering-settings", authz.TablesManage, authz.RestaurantsTablesManage, h.Settings},
		{http.MethodPut, "/ordering-settings", authz.TablesManage, authz.RestaurantsTablesManage, h.SetOrdering},
		{http.MethodPut, "/ordering-settings/cancel-rule", authz.CancelRuleManage, authz.RestaurantsCancelRuleManage, h.SetCancelRule},
		{http.MethodPut, "/ordering-settings/kitchen-locale", authz.TablesManage, authz.RestaurantsTablesManage, h.SetKitchenLocale},
	} {
		app.Handle(r.method, "/api/restaurants/{rid}"+r.path, restaurant(r.app), r.h)
		admin.Handle(r.method, "/api/admin/restaurants/{rid}"+r.path, internal(r.admin), r.h)
	}
	// Serving guests: the restaurant's own people, in its dashboard only.
	handle := restaurant(authz.OrdersHandle)
	// finish is a route that only ends what is open: a paused restaurant whose
	// dashboard is read-only keeps it (D-04).
	finish := handle
	finish.WhileReadOnly = true
	for path, fn := range map[string]http.HandlerFunc{
		"/orders":                       h.PlaceOrder,
		"/tables/{tid}/pin":             h.EnterPIN,
		"/tables/{tid}/clear-waiting":   h.ClearWaiting(),
		"/tables/{tid}/on-my-way":       h.OnMyWay(),
		"/tables/{tid}/remove-phones":   h.RemoveAllPhones(),
		"/table-phones/{pid}/make-main": h.MakeMain(),
		"/table-phones/{pid}/remove":    h.RemovePhone(),
	} {
		app.Handle(http.MethodPost, "/api/restaurants/{rid}"+path, handle, fn)
	}
	app.Handle(http.MethodPost, "/api/restaurants/{rid}/tables/{tid}/close", finish, h.CloseTable())
	for _, r := range []struct {
		method, path string
		rule         authz.Rule
		h            http.HandlerFunc
	}{
		{http.MethodGet, "/orders/live", handle, h.Live},
		{http.MethodGet, "/orders/menu", handle, h.OrderMenu},
		{http.MethodGet, "/kitchen/live", handle, h.Kitchen},
		{http.MethodPost, "/kitchen/orders/{oid}/mark", finish, h.MarkDishes},
		{http.MethodPost, "/kitchen/orders/{oid}/seen", finish, h.SeenCancelled},
		{http.MethodPost, "/orders/{oid}/confirm", finish, h.Confirm()},
		{http.MethodPut, "/orders/{oid}/served", finish, h.SetServed},
		{http.MethodPut, "/orders/{oid}/lines/{lid}/takeaway", handle, h.SetTakeaway},
		{http.MethodPost, "/orders/{oid}/lines/{lid}/cancel", finish, h.CancelLine},
		{http.MethodPost, "/waiter-calls/{cid}/on-my-way", finish, h.AnswerCall()},
	} {
		app.Handle(r.method, "/api/restaurants/{rid}"+r.path, r.rule, r.h)
	}
}

// subscriptionRoutes declares the trial and subscription of both dashboards, and
// Menuly's pause (D-04, D-31, D-198).
func subscriptionRoutes(app, admin *authz.Routes, h *billing.Handlers) {
	app.Handle(http.MethodGet, "/api/restaurants/{rid}/subscription",
		authz.Rule{Access: authz.Restaurant, Capability: authz.BillingStatusView}, http.HandlerFunc(h.Get))
	rule := func(c authz.Capability) authz.Rule {
		return authz.Rule{Access: authz.InternalRestaurant, Capability: c}
	}
	const base = "/api/admin/restaurants/{rid}"
	admin.Handle(http.MethodGet, base+"/subscription", rule(authz.BillingRecordsView), http.HandlerFunc(h.Get))
	admin.Handle(http.MethodPut, base+"/subscription", rule(authz.BillingRecordsManage), http.HandlerFunc(h.PutPaidUntil))
	admin.Handle(http.MethodPut, base+"/subscription/trial-end", rule(authz.BillingRecordsManage),
		http.HandlerFunc(h.PutTrialEnd))
	admin.Handle(http.MethodPost, base+"/churn", rule(authz.BillingRecordsManage), http.HandlerFunc(h.Churn))
	admin.Handle(http.MethodPost, base+"/menu-pause", rule(authz.MenuPause), http.HandlerFunc(h.Pause))
	admin.Handle(http.MethodPost, base+"/menu-resume", rule(authz.MenuReactivate), http.HandlerFunc(h.Resume))
}

// dinerRoutes declares what a guest at a table does on the restaurant's host
// (D-124, D-126).
func dinerRoutes(rs *authz.Routes, h *ordering.DinerHandlers) {
	guest := func(method, path, reason string, fn http.HandlerFunc) {
		rs.Handle(method, "/api/public"+path, authz.Rule{Access: authz.Diner, Reason: reason}, fn)
	}
	guest(http.MethodGet, "/tables/{code}", "a guest reads the table whose QR code they scanned", h.Table)
	guest(http.MethodPost, "/orders", "a guest orders at a table; a new phone waits for a PIN or a Yes", h.Order)
	guest(http.MethodPost, "/waiter-calls", "a connected phone calls the waiter, by its key", h.CallWaiter)
	guest(http.MethodGet, "/table-phones/me", "a guest's phone reads its own state, by its key", h.Me)
	guest(http.MethodPost, "/table-phones/me/call-staff", "a waiting phone calls the staff", h.CallStaff)
	guest(http.MethodPost, "/table-phones/{pid}/answer", "the main phone lets another in or not, by its key", h.Answer)
	guest(http.MethodPost, "/table-phones/{pid}/make-main", "the main phone hands over, by its key", h.HandOver)
}

// switchRoutes declares the role switches (D-115): the Owner's in the
// restaurant dashboard, a Platform Owner's in the admin dashboard.
func switchRoutes(app, admin *authz.Routes, h *tenancy.SwitchHandlers) {
	owner := authz.Rule{Access: authz.Restaurant, Capability: authz.RoleSwitchesManage}
	app.Handle(http.MethodGet, "/api/restaurants/{rid}/role-switches", owner, http.HandlerFunc(h.List))
	app.Handle(http.MethodPut, "/api/restaurants/{rid}/role-switches/{key}", owner, http.HandlerFunc(h.Set))
	platform := authz.Rule{Access: authz.InternalRestaurant, Capability: authz.RestaurantsRoleSwitchesManage}
	admin.Handle(http.MethodGet, "/api/admin/restaurants/{rid}/role-switches", platform, http.HandlerFunc(h.List))
	admin.Handle(http.MethodPut, "/api/admin/restaurants/{rid}/role-switches/{key}", platform, http.HandlerFunc(h.Set))
}

// changeRequestRoutes declares the record of a restaurant's request for a
// change (D-144), which the team needs after onboarding, and its screenshot.
func changeRequestRoutes(admin *authz.Routes, h *teamchange.Handlers) {
	record := authz.Rule{Access: authz.InternalRestaurant, Capability: authz.RestaurantsChangeRequestsRecord}
	admin.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/change-requests", record, http.HandlerFunc(h.Record))
	admin.Handle(http.MethodGet, "/api/admin/restaurants/{rid}/change-requests/current", record, http.HandlerFunc(h.Current))
	admin.Handle(http.MethodGet, "/api/admin/restaurants/{rid}/change-requests/{id}/screenshot/image", record,
		http.HandlerFunc(h.Screenshot))
}

// noticeRoutes declares the Owner's list of the changes the team made (D-144).
func noticeRoutes(rs *authz.Routes, h *teamchange.NoticeHandlers) {
	view := authz.Rule{Access: authz.Restaurant, Capability: authz.AuditRestaurantView}
	rs.Handle(http.MethodGet, "/api/restaurants/{rid}/notices", view, http.HandlerFunc(h.List))
}

// memberRoutes declares the member endpoints of the restaurant dashboard.
func memberRoutes(rs *authz.Routes, h *tenancy.MemberHandlers) {
	manage := authz.Rule{Access: authz.Restaurant, Capability: authz.MembersManage}
	rs.Handle(http.MethodGet, "/api/restaurants/{rid}/members", manage, http.HandlerFunc(h.List))
	rs.Handle(http.MethodPost, "/api/restaurants/{rid}/members", manage, http.HandlerFunc(h.Invite))
	rs.Handle(http.MethodPatch, "/api/restaurants/{rid}/members/{mid}", manage, http.HandlerFunc(h.ChangeRole))
	rs.Handle(http.MethodDelete, "/api/restaurants/{rid}/members/{mid}", manage, http.HandlerFunc(h.Remove))
	counter := authz.Rule{Access: authz.Restaurant, Capability: authz.CounterAccessManage}
	rs.Handle(http.MethodGet, "/api/restaurants/{rid}/counter-access", counter, http.HandlerFunc(h.CounterAccess))
	rs.Handle(http.MethodPut, "/api/restaurants/{rid}/counter-access/{mid}", counter, http.HandlerFunc(h.SetCounterAccess))
}

// restaurantRoutes declares the restaurant endpoints of the restaurant
// dashboard: the restaurant the user has open and its contact details, which
// Owner and Manager change (D-44 basic fields, D-105).
func restaurantRoutes(rs *authz.Routes, h *tenancy.RestaurantHandlers) {
	view := authz.Rule{Access: authz.Restaurant, Capability: authz.DashboardView}
	rs.Handle(http.MethodGet, "/api/restaurants/{rid}", view, http.HandlerFunc(h.Restaurant))
	rs.Handle(http.MethodGet, "/api/restaurants/{rid}/profile", view, http.HandlerFunc(h.Profile))
	rs.Handle(http.MethodPut, "/api/restaurants/{rid}/profile",
		authz.Rule{Access: authz.Restaurant, Capability: authz.ProfileContactsEdit}, http.HandlerFunc(h.UpdateProfile))
}

// adminRestaurantRoutes declares the restaurant endpoints of the admin
// dashboard. Create, details, contacts and slug each have their own
// capability (doc 04 §6.1); reading follows restaurants.access_all and the
// internal access mode (D-08).
func adminRestaurantRoutes(rs *authz.Routes, h *tenancy.RestaurantHandlers) {
	read := authz.Rule{Access: authz.Internal, Capability: authz.RestaurantsAccessAll}
	readOne := authz.Rule{Access: authz.InternalRestaurant, Capability: authz.RestaurantsAccessAll}
	rs.Handle(http.MethodGet, "/api/admin/restaurants", read, http.HandlerFunc(h.List))
	// The handler checks tenancy.slug.change too: creating sets the first slug.
	rs.Handle(http.MethodPost, "/api/admin/restaurants",
		authz.Rule{Access: authz.Internal, Capability: authz.RestaurantsCreate}, http.HandlerFunc(h.Create))
	rs.Handle(http.MethodGet, "/api/admin/assignees", read, http.HandlerFunc(h.Assignees))
	rs.Handle(http.MethodGet, "/api/admin/restaurants/{rid}", readOne, http.HandlerFunc(h.Get))
	rs.Handle(http.MethodPatch, "/api/admin/restaurants/{rid}",
		authz.Rule{Access: authz.InternalRestaurant, Capability: authz.RestaurantsCreate}, http.HandlerFunc(h.UpdateDetails))
	rs.Handle(http.MethodGet, "/api/admin/restaurants/{rid}/profile", readOne, http.HandlerFunc(h.Profile))
	rs.Handle(http.MethodPut, "/api/admin/restaurants/{rid}/profile",
		authz.Rule{Access: authz.InternalRestaurant, Capability: authz.RestaurantsProfileEdit}, http.HandlerFunc(h.UpdateProfile))
	rs.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/owner-invitation",
		authz.Rule{Access: authz.InternalRestaurant, Capability: authz.RestaurantsCreate}, http.HandlerFunc(h.InviteOwner))
	rs.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/slug",
		authz.Rule{Access: authz.InternalRestaurant, Capability: authz.TenancySlugChange}, http.HandlerFunc(h.ChangeSlug))
}

// uploadRoutes declares the three endpoints of the upload path base: sign a
// form, say the file is uploaded and read the result of its check. h takes the
// path's purposes (media.Handlers.For).
func uploadRoutes(rs *authz.Routes, base string, rule authz.Rule, h *media.Handlers) {
	rs.Handle(http.MethodPost, base, rule, http.HandlerFunc(h.Request))
	rs.Handle(http.MethodPost, base+"/{aid}/complete", rule, http.HandlerFunc(h.Complete))
	rs.Handle(http.MethodGet, base+"/{aid}", rule, http.HandlerFunc(h.Get))
}

// photoUploadRoutes declares the upload of dish photos in the restaurant
// dashboard.
func photoUploadRoutes(rs *authz.Routes, h *media.Handlers) {
	uploadRoutes(rs, "/api/restaurants/{rid}/photos/uploads",
		authz.Rule{Access: authz.Restaurant, Capability: authz.PhotosSuppliedUpload}, h.For(media.PurposeDishPhoto))
}

// brandingUploadRoutes declares the upload of the logo and the cover in the
// restaurant dashboard.
func brandingUploadRoutes(rs *authz.Routes, h *media.Handlers) {
	uploadRoutes(rs, "/api/restaurants/{rid}/branding/uploads",
		authz.Rule{Access: authz.Restaurant, Capability: authz.BrandingDraftEdit}, h.For(media.PurposeLogo, media.PurposeCover))
}

// photoRoutes declares the Photos page's Save and the private picture links of
// the restaurant dashboard. Saving needs photos.approve here and, in the
// handler, every photo capability (photos.MayAdd); whoever edits the menu may
// look (D-184).
func photoRoutes(rs *authz.Routes, h *photos.Handlers) {
	rule := func(c authz.Capability) authz.Rule { return authz.Rule{Access: authz.Restaurant, Capability: c} }
	rs.Handle(http.MethodPost, "/api/restaurants/{rid}/photos", rule(authz.PhotosApprove), http.HandlerFunc(h.Save))
	rs.Handle(http.MethodGet, "/api/restaurants/{rid}/photo-versions/{pid}/image", rule(authz.ContentDraftEdit),
		http.HandlerFunc(h.Image))
	// The pictures of the preview, which Staff see too (doc 04 §6).
	rs.Handle(http.MethodGet, "/api/restaurants/{rid}/branding/preview/photos/{pid}/image", rule(authz.DashboardView),
		http.HandlerFunc(h.Image))
}

// adminPhotoRoutes declares the same for the Menuly team.
func adminPhotoRoutes(rs *authz.Routes, h *photos.Handlers) {
	rule := func(c authz.Capability) authz.Rule {
		return authz.Rule{Access: authz.InternalRestaurant, Capability: c}
	}
	rs.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/photos", rule(authz.RestaurantsPhotosUpload), http.HandlerFunc(h.Save))
	rs.Handle(http.MethodGet, "/api/admin/restaurants/{rid}/photo-versions/{pid}/image", rule(authz.RestaurantsAccessAll),
		http.HandlerFunc(h.Image))
	rs.Handle(http.MethodGet, "/api/admin/restaurants/{rid}/branding/preview/photos/{pid}/image", rule(authz.RestaurantsAccessAll),
		http.HandlerFunc(h.Image))
}

// brandingRoutes declares the branding of the restaurant dashboard. Whoever may
// edit it reads it, with the restaurant's comment; the preview is for whoever may
// open the dashboard. Saving needs branding.draft.edit here and, in the handler,
// branding.approve.
func brandingRoutes(rs *authz.Routes, h *branding.Handlers) {
	rule := func(c authz.Capability) authz.Rule { return authz.Rule{Access: authz.Restaurant, Capability: c} }
	const base = "/api/restaurants/{rid}/branding"
	rs.Handle(http.MethodGet, base, rule(authz.BrandingDraftEdit), http.HandlerFunc(h.Get))
	rs.Handle(http.MethodPut, base, rule(authz.BrandingDraftEdit), http.HandlerFunc(h.Put))
	rs.Handle(http.MethodGet, base+"/pictures/{aid}/image", rule(authz.DashboardView), http.HandlerFunc(h.Picture))
}

// adminBrandingRoutes declares the same for the Menuly team.
func adminBrandingRoutes(rs *authz.Routes, h *branding.Handlers) {
	rule := func(c authz.Capability) authz.Rule {
		return authz.Rule{Access: authz.InternalRestaurant, Capability: c}
	}
	const base = "/api/admin/restaurants/{rid}/branding"
	rs.Handle(http.MethodGet, base, rule(authz.RestaurantsBrandingPrepare), http.HandlerFunc(h.Get))
	rs.Handle(http.MethodPut, base, rule(authz.RestaurantsBrandingPrepare), http.HandlerFunc(h.Put))
	rs.Handle(http.MethodGet, base+"/pictures/{aid}/image", rule(authz.RestaurantsAccessAll), http.HandlerFunc(h.Picture))
}

// adminUploadRoutes declares the upload endpoints of the admin dashboard: the
// team uploads a restaurant's printed menu (D-137) under the capability that
// edits its drafts, its dish photos, its logo and cover, and the screenshot of
// its request for a change (D-144).
func adminUploadRoutes(rs *authz.Routes, h *media.Handlers) {
	rule := func(c authz.Capability) authz.Rule {
		return authz.Rule{Access: authz.InternalRestaurant, Capability: c}
	}
	const base = "/api/admin/restaurants/{rid}"
	uploadRoutes(rs, base+"/uploads", rule(authz.RestaurantsDraftEdit), h.For(media.PurposeMenuSource))
	uploadRoutes(rs, base+"/photos/uploads", rule(authz.RestaurantsPhotosUpload), h.For(media.PurposeDishPhoto))
	uploadRoutes(rs, base+"/branding/uploads", rule(authz.RestaurantsBrandingPrepare),
		h.For(media.PurposeLogo, media.PurposeCover))
	uploadRoutes(rs, base+"/change-requests/uploads", rule(authz.RestaurantsChangeRequestsRecord),
		h.For(media.PurposeChangeProof))
}

// adminMenuImportRoutes declares the menu upload of the admin dashboard: the
// uploaded pages are read and checked before anything reaches the menu (D-137).
func adminMenuImportRoutes(rs *authz.Routes, h *menuimport.Handlers) {
	edit := authz.Rule{Access: authz.InternalRestaurant, Capability: authz.RestaurantsDraftEdit}
	const base = "/api/admin/restaurants/{rid}/menu-imports"
	checkRoutes(rs, base, edit, h)
	rs.Handle(http.MethodPost, base+"/{mid}/apply", edit, http.HandlerFunc(h.Apply))
}

// menuImportRoutes declares the restaurant's own menu upload (D-116), files
// included: the Owner and Managers upload and check it.
func menuImportRoutes(rs *authz.Routes, h *menuimport.Handlers, files *media.Handlers) {
	own := authz.Rule{Access: authz.Restaurant, Capability: authz.MenuImport}
	const base = "/api/restaurants/{rid}/menu-imports"
	uploadRoutes(rs, "/api/restaurants/{rid}/menu-import-files", own, files.For(media.PurposeMenuSourceOwn))
	checkRoutes(rs, base, own, h)
	rs.Handle(http.MethodGet, base+"/{mid}/preview", own, http.HandlerFunc(h.Preview))
	rs.Handle(http.MethodPost, base+"/{mid}/apply", own, http.HandlerFunc(h.Apply))
}

// checkRoutes declares what both sides do with an upload of their own.
func checkRoutes(rs *authz.Routes, base string, rule authz.Rule, h *menuimport.Handlers) {
	rs.Handle(http.MethodPost, base, rule, http.HandlerFunc(h.Start))
	rs.Handle(http.MethodGet, base, rule, http.HandlerFunc(h.List))
	rs.Handle(http.MethodGet, base+"/estimate", rule, http.HandlerFunc(h.Estimate))
	rs.Handle(http.MethodGet, base+"/{mid}", rule, http.HandlerFunc(h.Get))
	rs.Handle(http.MethodPost, base+"/{mid}/retry", rule, http.HandlerFunc(h.Retry))
	rs.Handle(http.MethodPost, base+"/{mid}/discard", rule, http.HandlerFunc(h.Discard))
	rs.Handle(http.MethodPost, base+"/{mid}/rows", rule, http.HandlerFunc(h.AddRow))
	rs.Handle(http.MethodPatch, base+"/{mid}/rows/{row}", rule, http.HandlerFunc(h.EditRow))
	rs.Handle(http.MethodGet, base+"/{mid}/translation-estimate", rule, http.HandlerFunc(h.TranslationEstimate))
	rs.Handle(http.MethodPost, base+"/{mid}/translate", rule, http.HandlerFunc(h.Translate))
}

// catalogRoutes declares the menu endpoints of the restaurant dashboard
// (T7). The structure routes (categories, items, order) need
// catalog.structure.manage; hiding or showing a category is a fast update
// held by the Owner and Managers (D-44, D-106). Reading the menu follows
// dashboard.view, so Staff read it for the quick screen.
func catalogRoutes(rs *authz.Routes, h *catalog.Handlers) {
	rule := func(c authz.Capability) authz.Rule { return authz.Rule{Access: authz.Restaurant, Capability: c} }
	structure := rule(authz.CatalogStructureManage)
	rs.Handle(http.MethodGet, "/api/restaurants/{rid}/menu", rule(authz.DashboardView), http.HandlerFunc(h.Menu))
	dietary := rule(authz.ContentDietaryAttributesSet)
	rs.Handle(http.MethodGet, "/api/restaurants/{rid}/dietary-confirmations", dietary, http.HandlerFunc(h.WaitingDietary))
	rs.Handle(http.MethodPost, "/api/restaurants/{rid}/dietary-confirmations", dietary, http.HandlerFunc(h.ConfirmDietary))
	rs.Handle(http.MethodPost, "/api/restaurants/{rid}/categories", structure, http.HandlerFunc(h.CreateCategory))
	rs.Handle(http.MethodPut, "/api/restaurants/{rid}/categories/order", structure, http.HandlerFunc(h.ReorderCategories))
	rs.Handle(http.MethodPatch, "/api/restaurants/{rid}/categories/{cid}", structure, http.HandlerFunc(h.RenameCategory))
	rs.Handle(http.MethodPost, "/api/restaurants/{rid}/categories/{cid}/archive", structure, http.HandlerFunc(h.ArchiveCategory))
	rs.Handle(http.MethodPut, "/api/restaurants/{rid}/categories/{cid}/visibility", rule(authz.CatalogVisibilityUpdate),
		http.HandlerFunc(h.SetCategoryVisibility))
	rs.Handle(http.MethodPost, "/api/restaurants/{rid}/items", rule(authz.CatalogItemCreate), http.HandlerFunc(h.CreateItem))
	rs.Handle(http.MethodPatch, "/api/restaurants/{rid}/items/{iid}", structure, http.HandlerFunc(h.MoveItem))
	rs.Handle(http.MethodPut, "/api/restaurants/{rid}/categories/{cid}/items/order", structure, http.HandlerFunc(h.ReorderItems))
	rs.Handle(http.MethodPost, "/api/restaurants/{rid}/items/{iid}/archive", structure, http.HandlerFunc(h.ArchiveItem))
	rs.Handle(http.MethodPost, "/api/restaurants/{rid}/items/{iid}/revisions", rule(authz.ContentDraftEdit), http.HandlerFunc(h.SaveDraft))
	rs.Handle(http.MethodPut, "/api/restaurants/{rid}/items/{iid}/prices", rule(authz.CatalogPriceUpdate), http.HandlerFunc(h.UpdatePrices))
	rs.Handle(http.MethodPatch, "/api/restaurants/{rid}/items/{iid}/availability", rule(authz.CatalogAvailabilityUpdate), h.SetAvailability())
	rs.Handle(http.MethodPut, "/api/restaurants/{rid}/items/{iid}/unavailable-display", rule(authz.CatalogUnavailableRuleUpdate),
		http.HandlerFunc(h.SetUnavailableDisplay))
	rs.Handle(http.MethodPut, "/api/restaurants/{rid}/items/{iid}/visibility", rule(authz.CatalogVisibilityUpdate), h.SetItemVisibility())
	rs.Handle(http.MethodPut, "/api/restaurants/{rid}/menu-settings/tax-display", rule(authz.CatalogTaxDisplayUpdate), h.SetTaxDisplay())
	rs.Handle(http.MethodPut, "/api/restaurants/{rid}/menu-settings/unavailable-default", rule(authz.CatalogTaxDisplayUpdate), h.SetUnavailableDefault())
	rs.Handle(http.MethodPut, "/api/restaurants/{rid}/menu-settings/search-indexing", rule(authz.CatalogTaxDisplayUpdate), h.SetSearchIndexing())
}

// adminCatalogRoutes declares the same menu endpoints for the Menuly team:
// each under the matching restaurants.* capability, on a restaurant the
// user's access mode shows (D-08, D-101).
func adminCatalogRoutes(rs *authz.Routes, h *catalog.Handlers) {
	rule := func(c authz.Capability) authz.Rule {
		return authz.Rule{Access: authz.InternalRestaurant, Capability: c}
	}
	structure := rule(authz.RestaurantsDraftEdit)
	rs.Handle(http.MethodGet, "/api/admin/restaurants/{rid}/menu", rule(authz.RestaurantsAccessAll), http.HandlerFunc(h.Menu))
	dietary := rule(authz.RestaurantsDietaryAttributesSet)
	rs.Handle(http.MethodGet, "/api/admin/restaurants/{rid}/dietary-confirmations", dietary, http.HandlerFunc(h.WaitingDietary))
	rs.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/dietary-confirmations", dietary, http.HandlerFunc(h.ConfirmDietary))
	rs.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/categories", structure, http.HandlerFunc(h.CreateCategory))
	rs.Handle(http.MethodPut, "/api/admin/restaurants/{rid}/categories/order", structure, http.HandlerFunc(h.ReorderCategories))
	rs.Handle(http.MethodPatch, "/api/admin/restaurants/{rid}/categories/{cid}", structure, http.HandlerFunc(h.RenameCategory))
	rs.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/categories/{cid}/archive", structure, http.HandlerFunc(h.ArchiveCategory))
	rs.Handle(http.MethodPut, "/api/admin/restaurants/{rid}/categories/{cid}/visibility", rule(authz.RestaurantsVisibilityUpdate),
		http.HandlerFunc(h.SetCategoryVisibility))
	rs.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/items", structure, http.HandlerFunc(h.CreateItem))
	rs.Handle(http.MethodPatch, "/api/admin/restaurants/{rid}/items/{iid}", structure, http.HandlerFunc(h.MoveItem))
	rs.Handle(http.MethodPut, "/api/admin/restaurants/{rid}/categories/{cid}/items/order", structure, http.HandlerFunc(h.ReorderItems))
	rs.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/items/{iid}/archive", structure, http.HandlerFunc(h.ArchiveItem))
	rs.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/items/{iid}/revisions", structure, http.HandlerFunc(h.SaveDraft))
	rs.Handle(http.MethodPut, "/api/admin/restaurants/{rid}/items/{iid}/prices", rule(authz.RestaurantsPriceUpdate), http.HandlerFunc(h.UpdatePrices))
	rs.Handle(http.MethodPatch, "/api/admin/restaurants/{rid}/items/{iid}/availability", rule(authz.RestaurantsAvailabilityUpdate), h.SetAvailability())
	rs.Handle(http.MethodPut, "/api/admin/restaurants/{rid}/items/{iid}/unavailable-display", rule(authz.RestaurantsUnavailableRuleUpdate),
		http.HandlerFunc(h.SetUnavailableDisplay))
	rs.Handle(http.MethodPut, "/api/admin/restaurants/{rid}/items/{iid}/visibility", rule(authz.RestaurantsVisibilityUpdate), h.SetItemVisibility())
	rs.Handle(http.MethodPut, "/api/admin/restaurants/{rid}/menu-settings/tax-display", rule(authz.RestaurantsTaxDisplayUpdate), h.SetTaxDisplay())
	rs.Handle(http.MethodPut, "/api/admin/restaurants/{rid}/menu-settings/unavailable-default", rule(authz.RestaurantsTaxDisplayUpdate), h.SetUnavailableDefault())
	rs.Handle(http.MethodPut, "/api/admin/restaurants/{rid}/menu-settings/search-indexing", rule(authz.RestaurantsTaxDisplayUpdate), h.SetSearchIndexing())
}

// contentRoutes declares the revision workflow endpoints of the restaurant
// dashboard: the restaurant's users withdraw drafts (content.draft.edit) and
// the Owner and Managers decide the review requests (content.approve). A Save
// is the item's revisions route (catalog). Approval never publishes.
func contentRoutes(rs *authz.Routes, h *content.Handlers) {
	rule := func(c authz.Capability) authz.Rule { return authz.Rule{Access: authz.Restaurant, Capability: c} }
	rs.Handle(http.MethodPost, "/api/restaurants/{rid}/revisions/{rev}/withdraw", rule(authz.ContentDraftEdit), http.HandlerFunc(h.Withdraw))
	// The onboarding approval: the Owner and Managers read the whole menu and
	// approve it or send it back.
	rs.Handle(http.MethodGet, "/api/restaurants/{rid}/branding/preview", rule(authz.DashboardView), http.HandlerFunc(h.Preview))
	rs.Handle(http.MethodGet, "/api/restaurants/{rid}/onboarding-approvals/current", rule(authz.ContentApprove), http.HandlerFunc(h.CurrentOnboarding))
	rs.Handle(http.MethodPost, "/api/restaurants/{rid}/onboarding-approvals/{id}/approve", rule(authz.ContentApprove), http.HandlerFunc(h.ApproveOnboarding))
	rs.Handle(http.MethodPost, "/api/restaurants/{rid}/onboarding-approvals/{id}/request-changes", rule(authz.ContentApprove),
		http.HandlerFunc(h.RequestOnboardingChanges))
	// Review requests of the previous release: the Owner and Managers read the sent
	// and closed ones and decide their targets.
	rs.Handle(http.MethodGet, "/api/restaurants/{rid}/review-requests", rule(authz.ContentApprove), http.HandlerFunc(h.ListReviews))
	rs.Handle(http.MethodGet, "/api/restaurants/{rid}/review-requests/{id}", rule(authz.ContentApprove), http.HandlerFunc(h.GetReview))
	rs.Handle(http.MethodPost, "/api/restaurants/{rid}/review-requests/{id}/decisions", rule(authz.ContentApprove), http.HandlerFunc(h.DecideReview))
}

// adminContentRoutes declares the revision workflow endpoints of the admin
// dashboard: the team withdraws drafts and builds and follows the review
// requests (doc 04 §6.1, D-101).
func adminContentRoutes(rs *authz.Routes, h *content.Handlers) {
	rule := func(c authz.Capability) authz.Rule {
		return authz.Rule{Access: authz.InternalRestaurant, Capability: c}
	}
	edit := rule(authz.RestaurantsDraftEdit)
	rs.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/revisions/{rev}/withdraw", edit, http.HandlerFunc(h.Withdraw))
	// The onboarding approval (D-143): the team sends the whole menu, cancels and
	// assigns it. No internal role decides it.
	read, send := rule(authz.RestaurantsAccessAll), rule(authz.ReviewRequestSend)
	rs.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/onboarding-approvals", send, http.HandlerFunc(h.SendOnboarding))
	rs.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/onboarding-approvals/{id}/cancel", send, http.HandlerFunc(h.CancelOnboarding))
	rs.Handle(http.MethodPut, "/api/admin/restaurants/{rid}/onboarding-approvals/{id}/assignee", send, http.HandlerFunc(h.AssignOnboarding))
	rs.Handle(http.MethodGet, "/api/admin/restaurants/{rid}/branding/preview", read, http.HandlerFunc(h.Preview))
	rs.Handle(http.MethodGet, "/api/admin/restaurants/{rid}/onboarding-approvals/current", read, http.HandlerFunc(h.CurrentOnboarding))
	// Review requests of the previous release: read and cancelled only.
	rs.Handle(http.MethodGet, "/api/admin/restaurants/{rid}/review-requests", read, http.HandlerFunc(h.ListReviews))
	rs.Handle(http.MethodGet, "/api/admin/restaurants/{rid}/review-requests/{id}", read, http.HandlerFunc(h.GetReview))
	rs.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/review-requests/{id}/cancel", send, http.HandlerFunc(h.CancelReview))
}

// reviewQueueRoutes declares the review routes that span restaurants (T8): the
// queue of the Menuly team (content.review) and the people a request can be
// assigned to (review.request.send). They carry no restaurant: the queue
// reads through the user's internal access mode (D-08).
func reviewQueueRoutes(rs *authz.Routes, h *content.Handlers) {
	rs.Handle(http.MethodGet, "/api/admin/review-requests", authz.Rule{Access: authz.Internal, Capability: authz.ContentReview}, http.HandlerFunc(h.ReviewQueue))
	rs.Handle(http.MethodGet, "/api/admin/review-assignees", authz.Rule{Access: authz.Internal, Capability: authz.ReviewRequestSend}, http.HandlerFunc(h.ReviewAssignees))
}

// translationRoutes declares the language endpoints of the restaurant
// dashboard: the Owner and Managers pick the languages the menu shows (D-120).
func translationRoutes(rs *authz.Routes, h *translation.Handlers) {
	selectLanguages := authz.Rule{Access: authz.Restaurant, Capability: authz.TranslationLanguagesSelect}
	rs.Handle(http.MethodGet, "/api/restaurants/{rid}/languages", selectLanguages, http.HandlerFunc(h.Languages))
	rs.Handle(http.MethodPut, "/api/restaurants/{rid}/languages", selectLanguages, http.HandlerFunc(h.SetEnabled))
	// The restaurant writes its own translations (D-202).
	translate := authz.Rule{Access: authz.Restaurant, Capability: authz.TranslationApprove}
	sheet := "/api/restaurants/{rid}/translations/{locale}"
	rs.Handle(http.MethodGet, sheet, translate, http.HandlerFunc(h.Sheet))
	rs.Handle(http.MethodPut, sheet, translate, http.HandlerFunc(h.Save))
	rs.Handle(http.MethodPost, sheet+"/check", translate, http.HandlerFunc(h.Check))
	rs.Handle(http.MethodPost, sheet+"/discard", translate, http.HandlerFunc(h.Discard))
	rs.Handle(http.MethodPost, sheet+"/confirm", translate, http.HandlerFunc(h.Confirm))
}

// vocabularyRoutes declares the endpoints of the platform's fixed public words
// (D-114): no restaurant, Platform Owner only.
func vocabularyRoutes(rs *authz.Routes, h *translation.Handlers) {
	manage := authz.Rule{Access: authz.Internal, Capability: authz.PlatformSettingsManage}
	rs.Handle(http.MethodGet, "/api/admin/vocabulary", manage, http.HandlerFunc(h.ListVocabulary))
	rs.Handle(http.MethodPost, "/api/admin/vocabulary/{locale}/approve", manage, http.HandlerFunc(h.ApproveVocabularyLabels))
}

// adminTranslationRoutes declares the translation endpoints of the admin
// dashboard: the team reads the languages of a restaurant it sees, picks them
// (D-101), and drafts and checks translations (D-64, D-144, D-161).
func adminTranslationRoutes(rs *authz.Routes, h *translation.Handlers) {
	rule := func(c authz.Capability) authz.Rule {
		return authz.Rule{Access: authz.InternalRestaurant, Capability: c}
	}
	rs.Handle(http.MethodGet, "/api/admin/restaurants/{rid}/languages", rule(authz.RestaurantsAccessAll), http.HandlerFunc(h.Languages))
	rs.Handle(http.MethodPut, "/api/admin/restaurants/{rid}/languages", rule(authz.RestaurantsLanguagesSelect), http.HandlerFunc(h.SetEnabled))
	sheet := "/api/admin/restaurants/{rid}/translations/{locale}"
	rs.Handle(http.MethodGet, sheet, rule(authz.TranslationReview), http.HandlerFunc(h.Sheet))
	rs.Handle(http.MethodPut, sheet, rule(authz.TranslationReview), http.HandlerFunc(h.Save))
	rs.Handle(http.MethodPost, sheet+"/check", rule(authz.TranslationReview), http.HandlerFunc(h.Check))
	rs.Handle(http.MethodPost, sheet+"/discard", rule(authz.TranslationReview), http.HandlerFunc(h.Discard))
	rs.Handle(http.MethodPost, sheet+"/confirm", rule(authz.TranslationReview), http.HandlerFunc(h.Confirm))
}

// adminMemberRoutes declares the member endpoints of the admin dashboard: the
// Platform Owner and Menuly Admin manage a restaurant's members (D-101 (e)),
// by the same handlers as the Owner and Managers; the Owner changes only by
// ownership transfer. Support and Photographer hold no such capability.
func adminMemberRoutes(rs *authz.Routes, h *tenancy.MemberHandlers) {
	manage := authz.Rule{Access: authz.InternalRestaurant, Capability: authz.RestaurantsMembersManage}
	rs.Handle(http.MethodGet, "/api/admin/restaurants/{rid}/members", manage, http.HandlerFunc(h.List))
	rs.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/members", manage, http.HandlerFunc(h.Invite))
	rs.Handle(http.MethodPatch, "/api/admin/restaurants/{rid}/members/{mid}", manage, http.HandlerFunc(h.ChangeRole))
	rs.Handle(http.MethodDelete, "/api/admin/restaurants/{rid}/members/{mid}", manage, http.HandlerFunc(h.Remove))
}

// ownershipRoutes declares the ownership transfer of the admin dashboard: an
// internal user who reaches the restaurant (D-08) and holds
// members.ownership_transfer.
func ownershipRoutes(rs *authz.Routes, h *tenancy.MemberHandlers) {
	rs.Handle(http.MethodPost, "/api/admin/restaurants/{rid}/ownership-transfer",
		authz.Rule{Access: authz.InternalRestaurant, Capability: authz.MembersOwnershipTransfer}, http.HandlerFunc(h.TransferOwnership))
}

// internalRoutes declares the internal-user endpoints of the admin dashboard,
// held by the Platform Owner only (doc 04 §6.1, D-50).
func internalRoutes(rs *authz.Routes, h *identity.InternalHandlers) {
	manage := authz.Rule{Access: authz.Internal, Capability: authz.InternalUsersManage}
	rs.Handle(http.MethodGet, "/api/admin/internal-users", manage, http.HandlerFunc(h.List))
	rs.Handle(http.MethodPost, "/api/admin/internal-users", manage, http.HandlerFunc(h.Invite))
	rs.Handle(http.MethodPut, "/api/admin/internal-users/{id}/roles", manage, http.HandlerFunc(h.SetRoles))
	rs.Handle(http.MethodPost, "/api/admin/internal-users/{id}/disable", manage, http.HandlerFunc(h.Disable))
	rs.Handle(http.MethodPost, "/api/admin/users/{id}/totp-reset",
		authz.Rule{Access: authz.Internal, Capability: authz.AuthTOTPReset}, http.HandlerFunc(h.ResetTOTP))
}

// authRoutes declares the /api/auth/* endpoints of one group.
func authRoutes(rs *authz.Routes, cfg authz.Config, enqueue identity.EnqueueAuthEmail) {
	a := &identity.AuthHandlers{App: cfg.App, Pool: cfg.Pool, Keys: cfg.Keys, Sessions: cfg.Sessions, KnownCapability: authz.Known,
		EnqueueAuthEmail: enqueue}
	rs.Handle(http.MethodPost, "/api/auth/login", authz.Rule{Access: authz.Public,
		Reason: "login: no session exists yet"}, http.HandlerFunc(a.Login))
	rs.Handle(http.MethodPost, "/api/auth/logout", authz.Rule{Access: authz.PreMFA,
		Reason: "a session waiting for its second factor can end itself"}, http.HandlerFunc(a.Logout))
	rs.Handle(http.MethodGet, "/api/auth/session", authz.Rule{Access: authz.PreMFA,
		Reason: "the dashboard reads whether the session waits for its second factor"}, http.HandlerFunc(a.Session))
	rs.Handle(http.MethodPost, "/api/auth/password", authz.Rule{Access: authz.Session,
		Reason: "a user changes their own password: no capability applies"}, http.HandlerFunc(a.ChangePassword))
	rs.Handle(http.MethodPost, "/api/auth/password-reset", authz.Rule{Access: authz.Public,
		Reason: "password reset request: the user cannot log in"}, http.HandlerFunc(a.RequestPasswordReset))
	rs.Handle(http.MethodPost, "/api/auth/invitations/accept", authz.Rule{Access: authz.Public,
		Reason: "invitation: the emailed token, not a session, authorises it"}, http.HandlerFunc(a.AcceptInvitation))
	rs.Handle(http.MethodPost, "/api/auth/password-reset/complete", authz.Rule{Access: authz.Public,
		Reason: "password reset: the emailed token, not a session, authorises it"}, http.HandlerFunc(a.CompletePasswordReset))
	rs.Handle(http.MethodPut, "/api/auth/me/ui-locale", authz.Rule{Access: authz.Session,
		Reason: "a user sets their own language: no capability applies"}, http.HandlerFunc(a.SetUILocale))
	rs.Handle(http.MethodPost, "/api/auth/totp/verify", authz.Rule{Access: authz.PreMFA,
		Reason: "the second factor completes a session waiting for it"}, http.HandlerFunc(a.Verify))
	// Internal users enrol before their session is complete (D-09);
	// restaurant users enrol optionally from a complete session (D-36).
	enrol := authz.Rule{Access: authz.Session, Reason: "a user enrols their own second factor: no capability applies"}
	if cfg.App == identity.AppAdmin {
		enrol = authz.Rule{Access: authz.PreMFA, Reason: "an internal user without a factor enrols one at the first login (D-09)"}
	}
	rs.Handle(http.MethodPost, "/api/auth/totp/enrolment", enrol, http.HandlerFunc(a.StartEnrolment))
	rs.Handle(http.MethodPost, "/api/auth/totp/enrolment/confirm", enrol, http.HandlerFunc(a.ConfirmEnrolment))
}

// Handler returns the root handler with baseline security headers applied.
func Handler(logger *slog.Logger, h *health.Health, routes Routes) http.Handler {
	return securityHeaders(Router(logger, h, routes))
}

// Router returns the router: the host-independent routes (health, the TLS
// check) and the /api tables of each group, every one declared with an access
// rule. A path outside the request's group is a 404.
func Router(logger *slog.Logger, h *health.Health, routes Routes) chi.Router {
	r := httpx.NewRouter(logger)
	if routes.AuthLimit != nil {
		r.Use(routes.AuthLimit)
	}
	if routes.PublicLimit != nil {
		r.Use(routes.PublicLimit)
	}
	ops := authz.NewRoutes(nil).WithDomain(routes.Domain)
	ops.Handle(http.MethodGet, "/health/live", authz.Rule{Access: authz.Public,
		Reason: "liveness probe; outside /api, so Caddy never proxies it"}, http.HandlerFunc(h.Live))
	ops.Handle(http.MethodGet, "/health/ready", authz.Rule{Access: authz.Public,
		Reason: "readiness probe; outside /api, so Caddy never proxies it"}, http.HandlerFunc(h.Ready))
	if routes.TLSAllowed != nil {
		ops.Handle(http.MethodGet, "/internal/tls/allowed", authz.Rule{Access: authz.Loopback,
			Reason: "Caddy's on-demand TLS check, called on the instance"}, routes.TLSAllowed)
	}
	if routes.HostCheck != nil {
		ops.Handle(http.MethodGet, "/internal/host-check", authz.Rule{Access: authz.HostCheck,
			Reason: "Caddy's forward_auth on restaurant hosts, called on the instance with the visitor's Host"}, routes.HostCheck)
	}
	ops.Mount(r)
	authz.MountGroups(r, routes.Domain, map[httpx.Group]*authz.Routes{
		httpx.GroupApp:   routes.App,
		httpx.GroupAdmin: routes.Admin,
		httpx.GroupApex:  routes.Apex,

		httpx.GroupRestaurantHost: routes.Restaurant,
	})
	return r
}

// securityHeaders sets headers that apply to every API response.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}
