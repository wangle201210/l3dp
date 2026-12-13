// This file enforces completed-order customer reviews and limits platform moderation to reply/visibility.

package support

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// reviewReplyData permits explicit SQL NULL for the generated concrete pointer timestamp.
type reviewReplyData struct {
	do.OrderReview
	RepliedAt any `orm:"replied_at"`
}

// Review serializes one evaluation on its owned completed order and retains the customer's first content.
func (s *serviceImpl) Review(ctx context.Context, orderID int64, in ReviewInput) (int64, error) {
	customer, err := s.access.Customer(ctx)
	if err != nil {
		return 0, err
	}
	if orderID <= 0 || in.Score < 1 || in.Score > 5 || utf8.RuneCountInString(in.Content) > 2000 {
		return 0, domain.Invalid()
	}
	var id int64
	err = dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var order *entity.Order
		if err := dao.Order.Ctx(ctx).Where(do.Order{Id: orderID, CustomerId: customer}).LockUpdate().Scan(&order); err != nil {
			return domain.Database(err)
		}
		if order == nil {
			return domain.NotFound()
		}
		if order.Status != string(domain.Completed) {
			return domain.Conflict()
		}
		var old *entity.OrderReview
		if err := dao.OrderReview.Ctx(ctx).Where(do.OrderReview{OrderId: orderID}).Scan(&old); err != nil {
			return domain.Database(err)
		}
		if old != nil {
			if old.Score != in.Score || old.Content != in.Content {
				return domain.Conflict()
			}
			id = old.Id
			return nil
		}
		var err error
		id, err = dao.OrderReview.Ctx(ctx).Data(do.OrderReview{OrderId: orderID, CustomerId: customer, Score: in.Score, Content: in.Content, Visibility: Visible}).InsertAndGetId()
		if err != nil {
			return domain.Database(err)
		}
		return s.activity.Record(ctx, orderID)
	})
	return id, err
}

// reviewEditToken binds a platform draft to this review and its last observed moderation state.
func reviewEditToken(row *entity.OrderReview) string {
	data := fmt.Sprintf("%d:%q:%q:%q:%d:%d", row.Id, row.Visibility, row.Reply, row.RepliedBy, domain.Milli(row.RepliedAt), row.UpdatedAt.UnixNano())
	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:])
}

// reviewProjection converts timestamps without leaking generated ORM models.
func reviewProjection(row *entity.OrderReview) Review {
	return Review{EditToken: reviewEditToken(row), ID: row.Id, OrderID: row.OrderId, CustomerID: row.CustomerId, Score: row.Score, Content: row.Content, Visibility: Visibility(row.Visibility), Reply: row.Reply, RepliedBy: row.RepliedBy, RepliedAt: domain.Milli(row.RepliedAt), CreatedAt: domain.Milli(row.CreatedAt)}
}

// Reviews executes a count, bounded page and one related-order batch after official platform support authorization.
func (s *serviceImpl) Reviews(ctx context.Context, q ReviewQuery) (Page[Review], error) {
	if _, err := s.access.Operator(ctx, ReadPermission); err != nil {
		return Page[Review]{}, err
	}
	m := dao.OrderReview.Ctx(ctx)
	if no := strings.TrimSpace(q.OrderNo); no != "" {
		// One indexed subquery resolves the unique order number inside the same bounded list query.
		m = m.WhereIn(dao.OrderReview.Columns().OrderId, dao.Order.Ctx(ctx).Fields(dao.Order.Columns().Id).Where(do.Order{OrderNo: no}))
	}
	if q.CustomerID > 0 {
		m = m.Where(do.OrderReview{CustomerId: q.CustomerID})
	}
	if q.Visibility != "" {
		if q.Visibility != Visible && q.Visibility != Hidden {
			return Page[Review]{}, domain.Invalid()
		}
		m = m.Where(do.OrderReview{Visibility: q.Visibility})
	}
	var rows []*entity.OrderReview
	total, err := m.Count()
	if err != nil {
		return Page[Review]{}, domain.Database(err)
	}
	if err = m.Page(max(q.Page, 1), min(max(q.PageSize, 1), 100)).OrderDesc(dao.OrderReview.Columns().Id).Scan(&rows); err != nil {
		return Page[Review]{}, domain.Database(err)
	}
	items := make([]Review, 0, len(rows))
	links := make([]orderLink, 0, len(rows))
	for _, row := range rows {
		links = append(links, orderLink{orderID: row.OrderId, customerID: row.CustomerId})
	}
	numbers, err := relatedOrderNumbers(ctx, links)
	if err != nil {
		return Page[Review]{}, err
	}
	for _, row := range rows {
		item := reviewProjection(row)
		item.OrderNo = numbers[orderLink{orderID: row.OrderId, customerID: row.CustomerId}]
		items = append(items, item)
	}
	return Page[Review]{Items: items, Total: total}, nil
}

// Moderate updates only platform-owned reply/moderation fields under a review lock.
func (s *serviceImpl) Moderate(ctx context.Context, id int64, in ModerateInput) error {
	user, err := s.access.Operator(ctx, WritePermission)
	if err != nil {
		return err
	}
	if id <= 0 || len(in.EditToken) != sha256.Size*2 || (in.Visibility == nil && in.Reply == nil) {
		return domain.Invalid()
	}
	if in.Visibility != nil && *in.Visibility != Visible && *in.Visibility != Hidden {
		return domain.Invalid()
	}
	if in.Reply != nil && utf8.RuneCountInString(*in.Reply) > 2000 {
		return domain.Invalid()
	}
	return dao.OrderReview.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var row *entity.OrderReview
		if err := dao.OrderReview.Ctx(ctx).Where(do.OrderReview{Id: id}).LockUpdate().Scan(&row); err != nil {
			return domain.Database(err)
		}
		if row == nil {
			return domain.NotFound()
		}
		if in.EditToken != reviewEditToken(row) {
			return domain.Conflict()
		}
		var data reviewReplyData
		if in.Visibility != nil && string(*in.Visibility) != row.Visibility {
			data.Visibility = *in.Visibility
		}
		if in.Reply != nil && *in.Reply != row.Reply {
			data.Reply = *in.Reply
			if strings.TrimSpace(*in.Reply) == "" {
				data.Reply = ""
				data.RepliedBy = gdb.Raw("NULL")
				data.RepliedAt = gdb.Raw("NULL")
			} else {
				now := time.Now().UTC()
				data.RepliedBy = user
				data.RepliedAt = &now
			}
		}
		if data.Visibility == nil && data.Reply == nil {
			return nil
		}
		if _, err := dao.OrderReview.Ctx(ctx).Where(do.OrderReview{Id: id}).Data(data).Update(); err != nil {
			return domain.Database(err)
		}
		return nil
	})
}
