// This file forwards one version-checked replacement policy without accepting owner metadata.

package pricing

import (
	"context"
	"encoding/json"

	"github.com/gogf/gf/v2/frame/g"
	v1 "lina-plugin-l3dp/backend/api/pricing/v1"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/pricing"
)

// policyBody distinguishes explicit zero amounts and disabled services from missing or null fields.
type policyBody struct {
	Version             *int64 `json:"version"`
	StartFeePerPieceFen *int64 `json:"startFeePerPieceFen"`
	ShippingFeeFen      *int64 `json:"shippingFeeFen"`
	ExpeditedFeeFen     *int64 `json:"expeditedFeeFen"`
	PostProcesses       []struct {
		Code          string `json:"code"`
		Name          string `json:"name"`
		UnitAmountFen *int64 `json:"unitAmountFen"`
		Enabled       *bool  `json:"enabled"`
	} `json:"postProcesses"`
}

// matches checks the complete JSON against GoFrame's projection before any coerced value can be saved.
func (b *policyBody) matches(p pricing.Policy) bool {
	if b.Version == nil || *b.Version != p.Version ||
		b.StartFeePerPieceFen == nil || *b.StartFeePerPieceFen != p.StartFeePerPieceFen ||
		b.ShippingFeeFen == nil || *b.ShippingFeeFen != p.ShippingFeeFen ||
		b.ExpeditedFeeFen == nil || *b.ExpeditedFeeFen != p.ExpeditedFeeFen ||
		b.PostProcesses == nil || len(b.PostProcesses) != len(p.PostProcesses) {
		return false
	}
	for i, item := range b.PostProcesses {
		option := p.PostProcesses[i]
		if item.Code != option.Code || item.Name != option.Name ||
			item.UnitAmountFen == nil || *item.UnitAmountFen != option.UnitAmountFen ||
			item.Enabled == nil || *item.Enabled != option.Enabled {
			return false
		}
	}
	return true
}

// Update persists one atomic policy document and returns its incremented version.
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	r := g.RequestFromCtx(ctx)
	var body policyBody
	if r == nil || json.Unmarshal(r.GetBody(), &body) != nil || !body.matches(req.Policy) {
		return nil, domain.Invalid()
	}
	out, err := c.service.Update(ctx, req.Policy)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateRes{Policy: out}, nil
}
