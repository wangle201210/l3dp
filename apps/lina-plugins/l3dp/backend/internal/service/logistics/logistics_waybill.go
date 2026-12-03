// This file resolves a signed carrier waybill through the existing tracking index without exposing shipment data.

package logistics

import (
	"context"
	"strings"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// ResolveWaybill refuses unknown and non-unique carrier identities; only the verified callback owner calls this seam.
func (s *serviceImpl) ResolveWaybill(ctx context.Context, trackingNo string) (int64, error) {
	if trackingNo == "" || len(trackingNo) > 64 || strings.TrimSpace(trackingNo) != trackingNo {
		return 0, domain.Invalid()
	}
	var rows []*entity.Shipment
	if err := dao.Shipment.Ctx(ctx).Fields("id").Where(do.Shipment{TrackingNo: trackingNo}).Limit(2).Scan(&rows); err != nil {
		return 0, domain.Database(err)
	}
	if len(rows) == 0 {
		return 0, domain.NotFound()
	}
	if len(rows) != 1 {
		return 0, domain.Conflict()
	}
	return rows[0].Id, nil
}
