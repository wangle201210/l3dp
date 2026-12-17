// This file stores one JSON policy through official sys_config and protects optimistic versions with a plugin-scoped lease.

package pricing

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"time"

	"lina-core/pkg/logger"
	"lina-core/pkg/plugin/capability/hostconfigcap"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-plugin-l3dp/backend/internal/domain"
)

// Single-key persistence keeps every quotation's fee choices on one policy version.
const (
	policyKey      hostconfigcap.SysConfigKey = "l3dp.pricing"
	policyLock     string                     = "pricing-policy"
	maxPolicyBytes int                        = 65536
)

// load performs exactly one governed value read and never caches a node-local policy snapshot.
func (s *serviceImpl) load(ctx context.Context) (Policy, error) {
	result, err := s.config.BatchGet(ctx, []hostconfigcap.SysConfigKey{policyKey})
	if err != nil {
		return Policy{}, domain.Unavailable(err)
	}
	if result == nil {
		return Policy{}, domain.Unavailable(nil)
	}
	row := result.Items[policyKey]
	// Decode over defaults so existing explicitly configured prices, including zero, win.
	policy := Policy{
		ShippingFeeFen: 800, StandardFirstWeightG: 1000, StandardExtraWeightG: 1000, StandardExtraFeeFen: 200,
		ExpressFirstFeeFen: 1200, ExpressFirstWeightG: 1000, ExpressExtraWeightG: 1000, ExpressExtraFeeFen: 300,
		MinimumMaterialFen: 100, PackagingWeightG: 200, ExpeditedRateBps: 2000,
		PostProcesses: []PostProcess{
			{Code: "polish", Name: "精细打磨", RateBps: 500, Enabled: true},
			{Code: "assembly", Name: "组装费", RateBps: 1000, Enabled: true},
		},
	}
	if row == nil {
		return policy, nil
	}
	trimmed := strings.TrimSpace(row.Value)
	if len(row.Value) > maxPolicyBytes || len(trimmed) < 2 || trimmed[0] != '{' || !json.Valid([]byte(row.Value)) {
		return Policy{}, domain.Unavailable(nil)
	}
	// Replace the old fixed-fee catalog as a unit. Its amounts are not percentages.
	var stored map[string]json.RawMessage
	if err := json.Unmarshal([]byte(row.Value), &stored); err != nil {
		return Policy{}, domain.Unavailable(err)
	}
	if _, legacy := stored["expeditedFeeFen"]; legacy {
		delete(stored, "expeditedFeeFen")
		delete(stored, "postProcesses")
		raw, err := json.Marshal(stored)
		if err != nil {
			return Policy{}, domain.Unavailable(err)
		}
		trimmed = string(raw)
	}
	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&policy); err != nil {
		return Policy{}, domain.Unavailable(err)
	}
	if err := Validate(policy); err != nil {
		return Policy{}, domain.Unavailable(err)
	}
	if policy.PostProcesses == nil {
		policy.PostProcesses = []PostProcess{}
	}
	return policy, nil
}

// Get reads the complete editable policy under the dedicated management permission.
func (s *serviceImpl) Get(ctx context.Context) (Policy, error) {
	if _, err := s.access.Operator(ctx, "l3dp:pricing:read"); err != nil {
		return Policy{}, err
	}
	return s.load(ctx)
}

// GetPublic validates the actor's single-platform identity and hides disabled optional services.
func (s *serviceImpl) GetPublic(ctx context.Context) (Policy, error) {
	if _, err := s.access.User(ctx); err != nil {
		return Policy{}, err
	}
	policy, err := s.load(ctx)
	if err != nil {
		return Policy{}, err
	}
	enabled := make([]PostProcess, 0, len(policy.PostProcesses))
	for _, option := range policy.PostProcesses {
		if option.Enabled {
			enabled = append(enabled, option)
		}
	}
	policy.PostProcesses = enabled
	return policy, nil
}

// Update holds a long-enough host lease around a bounded write; the official owner publishes cache revisions after commit.
func (s *serviceImpl) Update(ctx context.Context, in Policy) (Policy, error) {
	if _, err := s.access.Operator(ctx, "l3dp:pricing:write"); err != nil {
		return Policy{}, err
	}
	if err := Validate(in); err != nil {
		return Policy{}, err
	}
	lock, err := s.locks.Acquire(ctx, lockcap.AcquireInput{Name: policyLock, Lease: time.Minute})
	if err != nil {
		return Policy{}, domain.Unavailable(err)
	}
	if lock == nil || !lock.Acquired || lock.Ticket == "" {
		return Policy{}, domain.Conflict()
	}
	defer func() {
		if err := s.locks.Release(ctx, lockcap.ReleaseInput{Name: policyLock, Ticket: lock.Ticket}); err != nil {
			logger.Warningf(ctx, "l3dp release pricing policy lock failed: %v", err)
		}
	}()
	writeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	current, err := s.load(writeCtx)
	if err != nil {
		return Policy{}, err
	}
	if current.Version != in.Version || current.Version == math.MaxInt64 {
		return Policy{}, domain.Conflict()
	}
	in.Version = current.Version + 1
	if in.PostProcesses == nil {
		in.PostProcesses = []PostProcess{}
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return Policy{}, domain.Invalid()
	}
	manageable := false
	if err := s.config.SetValue(writeCtx, policyKey, string(raw), &hostconfigcap.SetSysConfigValueOptions{SystemManageable: &manageable}); err != nil {
		return Policy{}, domain.Unavailable(err)
	}
	return in, nil
}
