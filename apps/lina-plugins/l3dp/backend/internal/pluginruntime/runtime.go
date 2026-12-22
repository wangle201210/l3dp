// Package pluginruntime assembles one shared graph from official startup capabilities for routes and jobs.
package pluginruntime

import (
	"context"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"lina-plugin-l3dp/backend/internal/service/painting"
	"sync"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability"
	"lina-core/pkg/plugin/capability/plugincap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/accountmanager"
	"lina-plugin-l3dp/backend/internal/service/catalog"
	"lina-plugin-l3dp/backend/internal/service/finance"
	"lina-plugin-l3dp/backend/internal/service/insight"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/logistics"
	"lina-plugin-l3dp/backend/internal/service/modeling"
	"lina-plugin-l3dp/backend/internal/service/ordering"
	"lina-plugin-l3dp/backend/internal/service/payment"
	"lina-plugin-l3dp/backend/internal/service/pricing"
	"lina-plugin-l3dp/backend/internal/service/shopcode"
	"lina-plugin-l3dp/backend/internal/service/staffalert"
	"lina-plugin-l3dp/backend/internal/service/support"
	"lina-plugin-l3dp/backend/internal/service/waybills"
	"lina-plugin-l3dp/backend/internal/service/wxauth"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
)

// Runtime is an assembly-only service graph; business constructors still receive individual explicit dependencies.
type Runtime struct {
	SiteURL   string
	Manager   accountmanager.Service
	Alerts    staffalert.Service
	Access    access.Service
	Storage   storagecap.Service
	Catalog   catalog.Service
	Models    modeling.Service
	Orders    ordering.Service
	Painting  painting.Service
	Finance   finance.Service
	Payment   payment.Service
	Logistics logistics.Service
	Support   support.Service
	Codes     shopcode.Service
	Login     wxauth.Service
	Protocol  integration.Service
	Insight   insight.Service
	Pricing   pricing.Service
	Waybills  waybills.Service
}

var (
	mu     sync.Mutex
	shared *Runtime
)

// Resolve constructs once from the plugin-scoped host directory and shares the same owners with all route/job callbacks.
func Resolve(ctx context.Context, h capability.Services) (*Runtime, error) {
	mu.Lock()
	defer mu.Unlock()
	if shared != nil {
		return shared, nil
	}
	if err := validateHost(h); err != nil {
		return nil, err
	}
	cfg := h.Plugins().Config()
	if cfg == nil {
		return nil, gerror.New("l3dp requires plugin runtime configuration")
	}
	protocolConfig, err := readProtocol(ctx, h.Plugins().Config())
	if err != nil {
		return nil, err
	}
	remote, err := integration.New(protocolConfig, nil, h.Cache(), h.Lock())
	if err != nil {
		return nil, err
	}
	a, err := access.New(h.BizCtx(), h.Auth().Authz())
	if err != nil {
		return nil, err
	}
	alerts, err := staffalert.New(a, h.HostConfig(), h.Lock(), h.Cache(), remote, protocolConfig.Wechat.AppID)
	if err != nil {
		return nil, err
	}
	manager, err := accountmanager.New(a, h.HostConfig(), h.Lock(), h.Storage())
	if err != nil {
		return nil, err
	}
	c, err := catalog.New(a, h.Users(), h.Files())
	if err != nil {
		return nil, err
	}
	modelConfig, err := readModel(ctx, h.Plugins().Config())
	if err != nil {
		return nil, err
	}
	prices, err := pricing.New(a, h.HostConfig(), h.Lock())
	if err != nil {
		return nil, err
	}
	m, err := modeling.New(a, h.Files(), h.Storage(), prices, modelConfig)
	if err != nil {
		return nil, err
	}
	activity := orderactivity.New()
	f, err := finance.New(a)
	if err != nil {
		return nil, err
	}
	ids, err := extidcap.ResolveService(h.Users())
	if err != nil {
		return nil, err
	}
	var paymentConfig payment.Config
	if err = cfg.Scan(ctx, "payment", &paymentConfig); err != nil {
		return nil, err
	}
	p, err := payment.New(a, remote, activity, paymentConfig)
	if err != nil {
		return nil, err
	}
	pictures, err := painting.New(a, h.Storage())
	if err != nil {
		return nil, err
	}
	o, err := ordering.New(a, m, activity, p, h.Users(), pictures)
	if err != nil {
		return nil, err
	}
	l, err := logistics.New(a, o, remote)
	if err != nil {
		return nil, err
	}
	labels, err := waybills.New(l, h.Storage(), h.Lock())
	if err != nil {
		return nil, err
	}
	s, err := support.New(a, h.Users(), activity)
	if err != nil {
		return nil, err
	}
	siteURL, err := cfg.String(ctx, "h5.siteUrl", "")
	if err != nil {
		return nil, err
	}
	q, err := shopcode.New(a, h.Files(), h.Storage(), shopcode.Config{SiteURL: siteURL})
	if err != nil {
		return nil, err
	}
	w, err := wxauth.New(remote, ids, h.Auth().ExternalLogin(), h.Plugins(), extidcap.BoundHandoffService(), a, h.Sessions(), h.Lock(), h.Users(), h.BizCtx(), h.Auth().Authz(), wxauth.Config{AppID: protocolConfig.Wechat.AppID, AppSecret: protocolConfig.Wechat.AppSecret, SiteURL: siteURL})
	if err != nil {
		return nil, err
	}
	dashboard, err := insight.New(a)
	if err != nil {
		return nil, err
	}
	shared = &Runtime{SiteURL: siteURL, Alerts: alerts, Manager: manager, Access: a, Pricing: prices, Insight: dashboard, Storage: h.Storage(), Catalog: c, Models: m, Orders: o, Painting: pictures, Finance: f, Payment: p, Logistics: l, Waybills: labels, Support: s, Codes: q, Login: w, Protocol: remote}
	return shared, nil
}

// validateHost checks the startup capability graph before Resolve constructs any business service.
func validateHost(h capability.Services) error {
	if h == nil || h.BizCtx() == nil || h.Auth() == nil || h.Auth().Authz() == nil || h.Auth().ExternalLogin() == nil || h.Users() == nil || h.Files() == nil || h.Storage() == nil || h.Cache() == nil || h.Lock() == nil || h.Plugins() == nil {
		return gerror.New("l3dp requires official context, authorization, external login, users, files, storage, cache, lock and plugin governance")
	}
	return nil
}

// readProtocol reads deployment values through the official plugin config owner.
func readProtocol(ctx context.Context, cfg plugincap.ConfigService) (integration.Config, error) {
	var c integration.Config
	if err := cfg.Scan(ctx, "integration", &c); err != nil {
		return c, err
	}
	timeout, err := cfg.Duration(ctx, "integration.timeout", 15*time.Second)
	c.Timeout = timeout
	return c, err
}

// readModel separates resource-budget configuration from runtime business construction.
func readModel(ctx context.Context, cfg plugincap.ConfigService) (modeling.Config, error) {
	var c modeling.Config
	if err := cfg.Scan(ctx, "model", &c); err != nil {
		return c, err
	}
	timeout, err := cfg.Duration(ctx, "model.parseTimeout", 2*time.Minute)
	c.ParseTimeout = timeout
	return c, err
}
