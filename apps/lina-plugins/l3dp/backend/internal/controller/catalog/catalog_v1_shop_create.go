// This file delegates ShopCreate to the shared catalog service.

package catalog

import (
	"context"
	"encoding/json"

	"github.com/gogf/gf/v2/frame/g"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/catalog"
)

// ShopCreate returns a validated API projection without exposing persistence models.
func (c *ControllerV1) ShopCreate(ctx context.Context, req *v1.ShopCreateReq) (*v1.ShopCreateRes, error) {
	if err := bindShopTerms(ctx, &req.ShopInput, true); err != nil {
		return nil, err
	}
	id, err := c.service.SaveShop(ctx, 0, req.ShopInput)
	if err != nil {
		return nil, err
	}
	return &v1.ShopCreateRes{ID: id}, nil
}

// bindShopTerms reads the original JSON because GoFrame converts malformed numbers to integers.
// Initialize only creation defaults before decoding. An explicit null clears the pointer and fails.
func bindShopTerms(ctx context.Context, input *catalog.ShopInput, creating bool) error {
	var terms struct {
		CommissionRateBps *int `json:"commissionRateBps"`
		Version           *int `json:"version"`
	}
	if creating {
		terms.CommissionRateBps = new(1000)
		terms.Version = new(0)
	}
	r := g.RequestFromCtx(ctx)
	if r == nil || json.Unmarshal(r.GetBody(), &terms) != nil || terms.CommissionRateBps == nil || terms.Version == nil {
		return domain.Invalid()
	}
	input.CommissionRateBps, input.Version = *terms.CommissionRateBps, *terms.Version
	return nil
}
