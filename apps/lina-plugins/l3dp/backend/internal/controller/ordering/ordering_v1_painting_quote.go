// This file preserves the exact integer-fen quote before the service updates a locked order.

package ordering

import (
	"context"
	"encoding/json"
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/api/ordering/v1"
	"lina-plugin-l3dp/backend/internal/domain"
)

// PaintingQuote refuses fractional or coerced values even when the framework can parse them as integers.
func (c *ControllerV1) PaintingQuote(ctx context.Context, req *v1.PaintingQuoteReq) (*v1.PaintingQuoteRes, error) {
	r := g.RequestFromCtx(ctx)
	var body struct {
		AmountFen int64 `json:"amountFen"`
		Version   *int  `json:"version"`
	}
	if r == nil || json.Unmarshal(r.GetBody(), &body) != nil || body.AmountFen != req.AmountFen || body.Version == nil || *body.Version != req.Version {
		return nil, domain.Invalid()
	}
	if err := c.service.QuotePainting(ctx, req.ID, req.Version, req.AmountFen); err != nil {
		return nil, err
	}
	return &v1.PaintingQuoteRes{}, nil
}
