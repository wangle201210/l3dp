// This file implements the Assign route through the shared business service.

package ordering

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
)

// Assign preserves typed responses and route-owned data scope.
func (c *ControllerV1) Assign(ctx context.Context, req *v1.AssignReq) (*v1.AssignRes, error) {
	if err := c.service.Assign(ctx, req.ID, req.Version, req.FactoryID, req.Note); err != nil {
		return nil, err
	}
	return &v1.AssignRes{}, nil
}
