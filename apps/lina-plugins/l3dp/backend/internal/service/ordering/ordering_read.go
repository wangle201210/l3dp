// This file keeps per-account read cursors separate from commercial versions and applies indexed unread predicates before pagination.

package ordering

import (
	"context"
	"strconv"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// unreadPredicate uses a canonical authenticated numeric ID, never a request field or unquoted SQL input.
func (s *serviceImpl) unreadPredicate(ctx context.Context, view View) (string, error) {
	if view == Customer {
		return "", nil
	}
	user, err := s.access.User(ctx)
	if err != nil {
		return "", err
	}
	id, err := strconv.ParseInt(user, 10, 64)
	if err != nil || id <= 0 {
		return "", domain.Denied()
	}
	return "customer_activity_version > 0 AND NOT EXISTS (SELECT 1 FROM plugin_l3dp_order_read AS order_read WHERE order_read.order_id = plugin_l3dp_order.id AND order_read.user_id = '" + strconv.FormatInt(id, 10) + "' AND order_read.seen_version >= plugin_l3dp_order.customer_activity_version)", nil
}

// Unread performs one indexed existence read after route-owned authorization, without loading historical orders.
func (s *serviceImpl) Unread(ctx context.Context, view View) (bool, error) {
	if view == Customer {
		return false, domain.Denied()
	}
	m, err := s.scope(ctx, view)
	if err != nil {
		return false, err
	}
	predicate, err := s.unreadPredicate(ctx, view)
	if err != nil {
		return false, err
	}
	value, err := m.Where(predicate).Fields("id").Limit(1).Value()
	if err != nil {
		return false, domain.Database(err)
	}
	return !value.IsNil(), nil
}

// MarkRead locks the order against concurrent activity, then monotonically advances only the caller's observed cursor.
func (s *serviceImpl) MarkRead(ctx context.Context, id, observed int64, view View) error {
	if view != Platform && view != Merchant {
		return domain.Denied()
	}
	if id <= 0 || observed < 0 {
		return domain.Invalid()
	}
	return dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		m, err := s.scope(ctx, view)
		if err != nil {
			return err
		}
		user, err := s.access.User(ctx)
		if err != nil {
			return err
		}
		var order *entity.Order
		if err = m.Fields("id", "customer_activity_version").Where(do.Order{Id: id}).LockUpdate().Scan(&order); err != nil {
			return domain.Database(err)
		}
		if order == nil {
			return domain.NotFound()
		}
		if observed > order.CustomerActivityVersion {
			return domain.Invalid()
		}
		if observed == 0 {
			return nil
		}
		var cursor *entity.OrderRead
		if err = dao.OrderRead.Ctx(ctx).Where(do.OrderRead{UserId: user, OrderId: id}).Scan(&cursor); err != nil {
			return domain.Database(err)
		}
		if cursor == nil {
			if _, err = dao.OrderRead.Ctx(ctx).Data(do.OrderRead{UserId: user, OrderId: id, SeenVersion: observed}).Insert(); err != nil {
				return domain.Database(err)
			}
		} else if cursor.SeenVersion < observed {
			if _, err = dao.OrderRead.Ctx(ctx).Where(do.OrderRead{Id: cursor.Id}).Data(do.OrderRead{SeenVersion: observed}).Update(); err != nil {
				return domain.Database(err)
			}
		}
		return nil
	})
}

// projectRead decorates one authorized detail in one cursor query; H5 receives no operator metadata.
func (s *serviceImpl) projectRead(ctx context.Context, order *Order, version int64, view View) error {
	if view == Customer {
		return nil
	}
	user, err := s.access.User(ctx)
	if err != nil {
		return err
	}
	seen, err := dao.OrderRead.Ctx(ctx).Where(do.OrderRead{UserId: user, OrderId: order.ID}).Fields("seen_version").Value()
	if err != nil {
		return domain.Database(err)
	}
	unread := version > seen.Int64()
	order.HasUnread = &unread
	order.CustomerActivityVersion = &version
	return nil
}

// listRows fetches at most two indexed ID-ordered segments. Pagination applies to the complete
// unread-first result, never just a page in memory; each row's flag comes from its selected segment.
func listRows(m *gdb.Model, q Query, view View, unreadCount int64, predicate string) ([]Order, error) {
	var (
		items  = make([]Order, 0, min(max(q.PageSize, 1), 100))
		size   = min(max(q.PageSize, 1), 100)
		offset = int64(max(q.Page, 1)-1) * int64(size)
	)
	fetch := func(model *gdb.Model, skip int64, limit int, unread bool) error {
		var rows []*entity.Order
		if err := model.Offset(int(skip)).Limit(limit).OrderDesc("id").Scan(&rows); err != nil {
			return domain.Database(err)
		}
		for _, row := range rows {
			item := project(row, view)
			if view != Customer {
				flag, version := unread, row.CustomerActivityVersion
				item.HasUnread, item.CustomerActivityVersion = &flag, &version
			}
			items = append(items, item)
		}
		return nil
	}
	if view == Customer {
		if err := fetch(m, offset, size, false); err != nil {
			return nil, err
		}
		return items, nil
	}
	if offset < unreadCount {
		if err := fetch(m.Clone().Where(predicate), offset, min(size, int(unreadCount-offset)), true); err != nil {
			return nil, err
		}
	}
	if remaining := size - len(items); remaining > 0 {
		if err := fetch(m.Clone().Where("NOT ("+predicate+")"), max(offset-unreadCount, 0), remaining, false); err != nil {
			return nil, err
		}
	}
	return items, nil
}
