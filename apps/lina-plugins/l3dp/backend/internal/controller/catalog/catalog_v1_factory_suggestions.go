// This file serves a bounded advisory factory shortlist without changing order assignment.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
)

// FactorySuggestions delegates both permission checks and immutable process matching to catalog.
func (c *ControllerV1) FactorySuggestions(ctx context.Context, req *v1.FactorySuggestionsReq) (*v1.FactorySuggestionsRes, error) {
	out, err := c.service.SuggestFactories(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return &v1.FactorySuggestionsRes{FactorySuggestions: out}, nil
}
