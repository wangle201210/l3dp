// This file verifies that an explicit integer was submitted before clearing or setting an estimate.

package ordering

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/api/ordering/v1"
	"lina-plugin-l3dp/backend/internal/domain"
)

// ExpectedShipment rejects missing, null or coerced values. Zero is a deliberate clear action.
func (c *ControllerV1) ExpectedShipment(ctx context.Context, req *v1.ExpectedShipmentReq) (*v1.ExpectedShipmentRes, error) {
	r := g.RequestFromCtx(ctx)
	// GoFrame merges query and body fields over route parameters. Only the path may identify the order.
	if r == nil || req.ID <= 0 || r.GetRouter("id", "").String() != strconv.FormatInt(req.ID, 10) {
		return nil, domain.Invalid()
	}
	var body struct {
		Version        *int   `json:"version"`
		ExpectedShipAt *int64 `json:"expectedShipAt"`
	}
	if json.Unmarshal(r.GetBody(), &body) != nil || body.Version == nil || *body.Version != req.Version || body.ExpectedShipAt == nil || *body.ExpectedShipAt != req.ExpectedShipAt {
		return nil, domain.Invalid()
	}
	if err := c.service.SetExpectedShipment(ctx, req.ID, req.Version, req.ExpectedShipAt); err != nil {
		return nil, err
	}
	return &v1.ExpectedShipmentRes{}, nil
}
