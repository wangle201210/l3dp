// This file delegates Quote to the model domain with typed request boundaries.

package modeling

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/modeling/v1"
	"lina-plugin-l3dp/backend/internal/domain"
	service "lina-plugin-l3dp/backend/internal/service/modeling"
)

// Quote preserves authenticated ownership and returns a stable API projection.
func (c *ControllerV1) Quote(ctx context.Context, req *v1.QuoteReq) (*v1.QuoteRes, error) {
	if len(req.ModelIDs) != len(req.MaterialIDs) || len(req.ModelIDs) != len(req.Quantities) {
		return nil, domain.Invalid()
	}
	inputs := make([]service.QuoteItemInput, len(req.ModelIDs))
	for i := range inputs {
		inputs[i] = service.QuoteItemInput{ModelID: req.ModelIDs[i], MaterialID: req.MaterialIDs[i], Quantity: req.Quantities[i], PostProcessCodes: req.PostProcessCodes}
	}
	out, err := c.service.Quote(ctx, inputs, req.Expedited)
	if err != nil {
		return nil, err
	}
	return &v1.QuoteRes{Quotation: out}, nil
}
