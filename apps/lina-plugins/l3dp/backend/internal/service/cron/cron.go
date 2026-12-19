// Package cron registers printing jobs with the official scheduler; business services retain all persisted state and recovery rules.
package cron

import (
	"context"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/pluginhost"
	"lina-plugin-l3dp/backend/internal/service/finance"
	"lina-plugin-l3dp/backend/internal/service/logistics"
	"lina-plugin-l3dp/backend/internal/service/modeling"
	"lina-plugin-l3dp/backend/internal/service/payment"
	"lina-plugin-l3dp/backend/internal/service/staffalert"
)

// Service owns registration only; scheduling, primary-node coordination and execution logs stay host-owned.
type Service interface {
	// Start registers bounded recovery and retryable closed-week reconciliation, returning registration failures to startup.
	Start(context.Context) error
}

// serviceImpl shares the exact business services already used by HTTP routes and the host-owned registrar.
type serviceImpl struct {
	jobs      pluginhost.JobsRegistrar
	models    modeling.Service
	payments  payment.Service
	shipments logistics.Service
	finance   finance.Service
	alerts    staffalert.Service
}

var _ Service = (*serviceImpl)(nil)

// New accepts startup-owned dependencies; the finance owner retains the authoritative business timezone.
func New(j pluginhost.JobsRegistrar, m modeling.Service, p payment.Service, l logistics.Service, f finance.Service, alerts staffalert.Service) (Service, error) {
	if j == nil || m == nil || p == nil || l == nil || f == nil || alerts == nil {
		return nil, gerror.New("printing jobs require the host registrar and shared business services")
	}
	return &serviceImpl{jobs: j, models: m, payments: p, shipments: l, finance: f, alerts: alerts}, nil
}
