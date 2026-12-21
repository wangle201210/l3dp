// Package backend registers the l3dp source plugin through the official host lifecycle and route seams.
package backend

import (
	"context"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"lina-core/pkg/plugin/pluginhost"
	assets "lina-plugin-l3dp"
	managerctrl "lina-plugin-l3dp/backend/internal/controller/accountmanager"
	catalogctrl "lina-plugin-l3dp/backend/internal/controller/catalog"
	financectrl "lina-plugin-l3dp/backend/internal/controller/finance"
	h5ctrl "lina-plugin-l3dp/backend/internal/controller/h5"
	insightctrl "lina-plugin-l3dp/backend/internal/controller/insight"
	logisticsctrl "lina-plugin-l3dp/backend/internal/controller/logistics"
	modelctrl "lina-plugin-l3dp/backend/internal/controller/modeling"
	orderctrl "lina-plugin-l3dp/backend/internal/controller/ordering"
	paymentctrl "lina-plugin-l3dp/backend/internal/controller/payment"
	pricingctrl "lina-plugin-l3dp/backend/internal/controller/pricing"
	alertctrl "lina-plugin-l3dp/backend/internal/controller/staffalert"
	supportctrl "lina-plugin-l3dp/backend/internal/controller/support"
	waybillctrl "lina-plugin-l3dp/backend/internal/controller/waybills"
	loginctrl "lina-plugin-l3dp/backend/internal/controller/wxauth"
	"lina-plugin-l3dp/backend/internal/pluginruntime"
	"lina-plugin-l3dp/backend/internal/service/cron"
	"lina-plugin-l3dp/backend/internal/service/wxauth"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
)

// pluginID identifies all source-owned routes, manifests and permissions.
const pluginID = "l3dp"

// init performs only static declaration; runtime dependencies are constructed by host callbacks.
func init() {
	p := pluginhost.NewDeclarations(pluginID)
	menuFilter := &navigationMenuFilter{}
	p.Assets().UseEmbeddedFiles(assets.EmbeddedFiles)
	if err := p.Providers().ProvideExternalIdentity(wxauth.Provider); err != nil {
		panic(err)
	}
	extidcap.RegisterProviderDescriptor(extidcap.ProviderDescriptor{ID: wxauth.Provider, DisplayName: "微信公众号", PluginID: pluginID, Capabilities: extidcap.ProviderCapabilities{Login: true, Bind: true, Avatar: true}, Protocols: []string{"wechat-oauth"}})
	if err := p.HTTP().RegisterRoutes(pluginhost.ExtensionPointHTTPRouteRegister, pluginhost.CallbackExecutionModeBlocking, func(ctx context.Context, registrar pluginhost.HTTPRegistrar) error {
		return registerRoutes(ctx, registrar, menuFilter)
	}); err != nil {
		panic(err)
	}
	if err := p.Access().RegisterMenuFilter(pluginhost.ExtensionPointMenuFilter, pluginhost.CallbackExecutionModeBlocking, menuFilter.keep); err != nil {
		panic(err)
	}
	if err := p.Jobs().RegisterJobs(pluginhost.ExtensionPointJobsRegister, pluginhost.CallbackExecutionModeBlocking, registerJobs); err != nil {
		panic(err)
	}
	if err := pluginhost.RegisterSourcePlugin(p); err != nil {
		panic(err)
	}
}

// registerRoutes reuses host auth, tenancy and permission middleware for every customer and operator endpoint.
func registerRoutes(ctx context.Context, r pluginhost.HTTPRegistrar, menuFilter *navigationMenuFilter) error {
	var (
		host       = r.Services()
		routes     = r.Routes()
		middleware = routes.Middlewares()
	)
	app, err := pluginruntime.Resolve(ctx, host)
	if err != nil {
		return err
	}
	alerts, err := alertctrl.NewV1(app.Alerts)
	if err != nil {
		return err
	}
	manager, err := managerctrl.NewV1(app.Manager)
	if err != nil {
		return err
	}
	controller, err := catalogctrl.NewV1(app.Catalog, app.Codes, app.Login)
	if err != nil {
		return err
	}
	models, err := modelctrl.NewV1(app.Models)
	if err != nil {
		return err
	}
	orders, err := orderctrl.NewV1(app.Orders, app.Storage, app.Painting)
	if err != nil {
		return err
	}
	finance, err := financectrl.NewV1(app.Finance)
	if err != nil {
		return err
	}
	payments, err := paymentctrl.NewV1(app.Payment, app.Orders)
	if err != nil {
		return err
	}
	logistics, err := logisticsctrl.NewV1(app.Logistics)
	if err != nil {
		return err
	}
	waybills, err := waybillctrl.NewV1(app.Waybills)
	if err != nil {
		return err
	}
	support, err := supportctrl.NewV1(app.Support)
	if err != nil {
		return err
	}
	login, err := loginctrl.NewV1(app.Login)
	if err != nil {
		return err
	}
	prices, err := pricingctrl.NewV1(app.Pricing)
	if err != nil {
		return err
	}
	insights, err := insightctrl.NewV1(app.Insight)
	if err != nil {
		return err
	}
	landing, err := h5ctrl.NewV1(assets.EmbeddedFiles, app.SiteURL)
	if err != nil {
		return err
	}
	routes.Group(routes.APIPrefix(), func(g pluginhost.RouteGroup) {
		g.Group("/", func(public pluginhost.RouteGroup) {
			public.Middleware(middleware.HandlerResponse(), middleware.Ctx())
			public.Bind(landing)
		})
		g.Group("/api/v1", func(g pluginhost.RouteGroup) {
			g.Middleware(middleware.NeverDoneCtx(), middleware.HandlerResponse(), middleware.CORS(), middleware.RequestBodyLimit(), middleware.Ctx())
			g.Bind(login)
			g.Group("/", func(protected pluginhost.RouteGroup) {
				protected.Middleware(middleware.Auth(), middleware.Tenancy(), middleware.Permission())
				protected.Bind(alerts, manager, controller, models, orders, finance, payments, logistics, waybills, support, insights, prices)
			})
		})
	})
	registerProtocolRoutes(routes, app.Protocol, app.Payment, app.Logistics, app.Waybills)
	if err := routes.Err(); err != nil {
		return err
	}
	return menuFilter.bind(app.Access, host.Plugins())
}

// registerJobs constructs the registration component at startup using the same graph as HTTP routes.
func registerJobs(ctx context.Context, r pluginhost.JobsRegistrar) error {
	app, err := pluginruntime.Resolve(ctx, r.Services())
	if err != nil {
		return err
	}
	jobs, err := cron.New(r, app.Models, app.Payment, app.Logistics, app.Finance, app.Alerts)
	if err != nil {
		return err
	}
	return jobs.Start(ctx)
}
