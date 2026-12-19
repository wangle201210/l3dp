// Package staffalert delivers four specific printing work reminders to opted-in staff.
// It consumes committed business facts only and does not own customer accounts or payments.
package staffalert

import (
	"context"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/cachecap"
	"lina-core/pkg/plugin/capability/hostconfigcap"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/integration"
)

// Kind selects the staff group and matching official-account template.
type Kind string

// These categories correspond to the l3dp_staff_alert_kind dictionary.
const (
	Painting     Kind = "painting"
	Paid         Kind = "paid"
	Consultation Kind = "consultation"
	Reprint      Kind = "reprint"
)

// Service shares one host configuration between the authorized settings page and the background job.
type Service interface {
	// Get returns the current account's staff routing settings to a platform manager only.
	Get(context.Context) (Config, error)
	// Update validates the complete document and template bindings, rejecting stale versions and unauthorized callers.
	Update(context.Context, Config) (Config, error)
	// Templates lists supported business templates from the configured service account for authorized managers.
	Templates(context.Context) ([]Template, error)
	// Dispatch is scheduler-only. It reads committed events and retries transient failures without touching source records.
	Dispatch(context.Context) error
}

// serviceImpl keeps credentials in the existing protocol client and stores no per-node routing state.
type serviceImpl struct {
	access access.Service
	config hostconfigcap.SysConfigService
	cache  cachecap.Service
	locks  lockcap.Service
	remote integration.Service
	appID  string
}

var _ Service = (*serviceImpl)(nil)

// New wires the existing platform services. Unconfigured official accounts may keep every category off.
func New(a access.Service, h hostconfigcap.Service, l lockcap.Service, cache cachecap.Service, r integration.Service, appID string) (Service, error) {
	if a == nil || h == nil || h.SysConfig() == nil || l == nil || cache == nil || r == nil {
		return nil, gerror.New("staff reminders require access, host configuration, lock and integration")
	}
	return &serviceImpl{access: a, config: h.SysConfig(), locks: l, cache: cache, remote: r, appID: appID}, nil
}
