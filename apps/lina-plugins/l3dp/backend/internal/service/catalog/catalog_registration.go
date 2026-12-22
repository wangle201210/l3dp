// This file distinguishes an authenticated WeChat account from explicit printing registration without duplicating host identity or profile fields.

package catalog

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// Registration exposes only the caller's confirmation and permanent attribution; nickname remains the official self-profile resource.
type Registration struct {
	CustomerID   int64 `json:"customerId" dc:"当前客户业务主键，首次访问尚无业务档案时为0" eg:"1"`
	RegisteredAt int64 `json:"registeredAt" dc:"确认注册时刻，Unix timestamp in milliseconds；0表示尚未确认，不得上传模型或下单" eg:"1795996800000"`
	ShopID       int64 `json:"shopId" dc:"注册前首次有效扫码绑定的商户主键；0表示未绑定，注册确认后固定为平台直客" eg:"1"`
	BoundAt      int64 `json:"boundAt" dc:"首次绑定时刻，Unix timestamp in milliseconds；未绑定为0" eg:"1795996800000"`
}

// registrationProjection does not expose private operator remarks or host account IDs.
func registrationProjection(row *entity.Customer) Registration {
	if row == nil {
		return Registration{}
	}
	return Registration{CustomerID: row.Id, RegisteredAt: domain.Milli(row.RegisteredAt), ShopID: row.ShopId, BoundAt: domain.Milli(row.BoundAt)}
}

// Registration is a pure current-user read, including before the first scan or confirmation.
func (s *serviceImpl) Registration(ctx context.Context) (Registration, error) {
	u, err := s.access.User(ctx)
	if err != nil {
		return Registration{}, err
	}
	var row *entity.Customer
	if err := dao.Customer.Ctx(ctx).Where(do.Customer{HostUserId: u}).Scan(&row); err != nil {
		return Registration{}, domain.Database(err)
	}
	return registrationProjection(row), nil
}

// RegisterCustomer freezes the current shop or direct attribution and replays the original confirmation timestamp.
func (s *serviceImpl) RegisterCustomer(ctx context.Context) (Registration, error) {
	id, err := s.access.Customer(ctx)
	if err != nil {
		return Registration{}, err
	}
	var out Registration
	err = dao.Customer.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var row *entity.Customer
		if err := dao.Customer.Ctx(ctx).Where(do.Customer{Id: id}).LockUpdate().Scan(&row); err != nil {
			return domain.Database(err)
		}
		if row == nil {
			return domain.NotFound()
		}
		if row.RegisteredAt == nil {
			now := time.Now().UTC()
			if _, err := dao.Customer.Ctx(ctx).Where(do.Customer{Id: id}).Data(do.Customer{RegisteredAt: &now}).Update(); err != nil {
				return domain.Database(err)
			}
			row.RegisteredAt = &now
		}
		out = registrationProjection(row)
		return nil
	})
	return out, err
}
