// This file implements scoped ticket queries and transactional customer creation/operator handling.

package support

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// validStatus validates stable states even when called outside HTTP DTO validation.
func validStatus(status TicketStatus) bool {
	switch status {
	case Open, Processing, Resolved, Closed:
		return true
	}
	return false
}

// validKind validates consultation and order-related after-sales scope.
func validKind(kind Kind) bool { return kind == Consultation || kind == AfterSale }

// ticketProjection converts private persistence rows at the service boundary.
func ticketProjection(row *entity.ServiceTicket) Ticket {
	ticket := Ticket{ID: row.Id, TicketNo: row.TicketNo, CustomerID: row.CustomerId, OrderID: row.OrderId, Kind: Kind(row.Kind), Title: row.Title, Status: TicketStatus(row.Status), AssignedTo: row.AssignedTo, Resolution: row.Resolution, ResolvedAt: domain.Milli(row.ResolvedAt), ClosedAt: domain.Milli(row.ClosedAt), CreatedAt: domain.Milli(row.CreatedAt), UpdatedAt: domain.Milli(row.UpdatedAt)}
	if row.AfterSaleType != "" {
		ticket.AfterSaleType = domain.AfterSaleType(row.AfterSaleType)
		ticket.AfterSaleState = domain.AfterSaleState(row.AfterSaleState)
		// Manual closure records a resolution, unlike a carrier-confirmed delivery.
		if ticket.AfterSaleState == domain.AfterSaleDone && row.ResolvedAt != nil {
			ticket.AfterSaleState = domain.AfterSaleStopped
		}
		ticket.AfterSaleItems = json.RawMessage(row.AfterSaleItems)
	}
	return ticket
}

// CustomerTickets inserts the authenticated customer's scope before counting or paging.
func (s *serviceImpl) CustomerTickets(ctx context.Context, q Query) (Page[Ticket], error) {
	customer, err := s.access.Customer(ctx)
	if err != nil {
		return Page[Ticket]{}, err
	}
	page, err := s.tickets(ctx, dao.ServiceTicket.Ctx(ctx).Where(do.ServiceTicket{CustomerId: customer}), q, "")
	for i := range page.Items {
		page.Items[i].AssignedTo = ""
	}
	return page, err
}

// PlatformTickets authorizes whole-platform support access before evaluating filters.
func (s *serviceImpl) PlatformTickets(ctx context.Context, q Query) (Page[Ticket], error) {
	user, err := s.access.Operator(ctx, ReadPermission)
	if err != nil {
		return Page[Ticket]{}, err
	}
	return s.tickets(ctx, dao.ServiceTicket.Ctx(ctx), q, user)
}

// ticketScope keeps list and attention predicates identical. Customer scope is supplied before filtering.
func ticketScope(ctx context.Context, m *gdb.Model, q Query, platform bool) (*gdb.Model, error) {
	if platform && q.CustomerID > 0 {
		m = m.Where(do.ServiceTicket{CustomerId: q.CustomerID})
	}
	if platform && q.AssignedTo != "" {
		m = m.Where(do.ServiceTicket{AssignedTo: q.AssignedTo})
	}
	if q.Status != "" {
		if !validStatus(q.Status) {
			return nil, domain.Invalid()
		}
		m = m.Where(do.ServiceTicket{Status: q.Status})
	}
	if q.Kind != "" {
		if !validKind(q.Kind) {
			return nil, domain.Invalid()
		}
		m = m.Where(do.ServiceTicket{Kind: q.Kind})
	}
	if q.OrderID > 0 {
		m = m.Where(do.ServiceTicket{OrderId: q.OrderID})
	}
	if no := strings.TrimSpace(q.OrderNo); no != "" {
		// One indexed subquery resolves the unique order number inside the same scoped list query.
		m = m.WhereIn(dao.ServiceTicket.Columns().OrderId, dao.Order.Ctx(ctx).Fields(dao.Order.Columns().Id).Where(do.Order{OrderNo: no}))
	}
	if q.Keyword != "" {
		m = m.WhereLike(dao.ServiceTicket.Columns().Title, "%"+strings.TrimSpace(q.Keyword)+"%")
	}
	return m, nil
}

// rankedTickets applies the same deterministic order before paging both full rows and ID projections.
func rankedTickets(m *gdb.Model, fields, predicate string) *gdb.Model {
	return m.Fields(fields + ", CASE WHEN " + predicate + " THEN last_customer_message_id ELSE 0 END AS unread_message_id").OrderDesc("unread_message_id")
}

// tickets uses a count, bounded page and one related-order batch, with no per-row database or host calls.
func (s *serviceImpl) tickets(ctx context.Context, m *gdb.Model, q Query, user string) (Page[Ticket], error) {
	m, err := ticketScope(ctx, m, q, user != "")
	if err != nil {
		return Page[Ticket]{}, err
	}
	var rows []struct {
		entity.ServiceTicket
		UnreadMessageID int64 `orm:"unread_message_id"`
	}
	total, err := m.Count()
	if err != nil {
		return Page[Ticket]{}, domain.Database(err)
	}
	if user != "" {
		// Rank the entire filtered set before paging. Never issue a read lookup per ticket.
		predicate, err := unreadCondition(user)
		if err != nil {
			return Page[Ticket]{}, err
		}
		m = rankedTickets(m, "plugin_l3dp_service_ticket.*", predicate)
	}
	if err = m.Page(max(q.Page, 1), min(max(q.PageSize, 1), 100)).OrderDesc(dao.ServiceTicket.Columns().Id).Scan(&rows); err != nil {
		return Page[Ticket]{}, domain.Database(err)
	}
	items := make([]Ticket, 0, len(rows))
	links := make([]orderLink, 0, len(rows))
	for _, row := range rows {
		links = append(links, orderLink{orderID: row.OrderId, customerID: row.CustomerId})
	}
	numbers, err := relatedOrderNumbers(ctx, links)
	if err != nil {
		return Page[Ticket]{}, err
	}
	for _, row := range rows {
		item := ticketProjection(&row.ServiceTicket)
		item.UnreadMessageID = row.UnreadMessageID
		item.OrderNo = numbers[orderLink{orderID: row.OrderId, customerID: row.CustomerId}]
		items = append(items, item)
	}
	return Page[Ticket]{Items: items, Total: total}, nil
}

// Create validates owned order association and saves the first customer message atomically.
func (s *serviceImpl) Create(ctx context.Context, in CreateInput) (int64, error) {
	customer, err := s.access.Customer(ctx)
	if err != nil {
		return 0, err
	}
	in.Title = strings.TrimSpace(in.Title)
	if !validKind(in.Kind) || in.OrderID < 0 || in.Title == "" || utf8.RuneCountInString(in.Title) > 128 || (in.Kind == AfterSale && in.OrderID == 0) {
		return 0, domain.Invalid()
	}
	if err = validateMessage(in.MessageInput); err != nil {
		return 0, err
	}
	var id int64
	err = dao.ServiceTicket.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var order *entity.Order
		if in.OrderID > 0 {
			if err := dao.Order.Ctx(ctx).Where(do.Order{Id: in.OrderID, CustomerId: customer}).LockUpdate().Scan(&order); err != nil {
				return domain.Database(err)
			}
			if order == nil {
				return domain.NotFound()
			}
		}
		// The unique ticket number serializes concurrent retries even before a ticket ID exists.
		number := "T" + strings.ToUpper(messageKey(senderCustomer, customer, "", in.ClientMessageKey)[:32])
		data := do.ServiceTicket{TicketNo: number, CustomerId: customer, Kind: in.Kind, Title: in.Title, Status: Open}
		if in.OrderID > 0 {
			data.OrderId = in.OrderID
		}
		if in.AfterSaleType != "" || len(in.AfterSaleItems) > 0 {
			if order == nil || in.Kind != AfterSale {
				return domain.Invalid()
			}
			if err := prepareClaim(ctx, order, in, number, &data); err != nil {
				return err
			}
		}
		if _, err := dao.ServiceTicket.Ctx(ctx).Data(data).OnConflict(dao.ServiceTicket.Columns().TicketNo).InsertIgnore(); err != nil {
			return domain.Database(err)
		}
		var row *entity.ServiceTicket
		if err := dao.ServiceTicket.Ctx(ctx).Where(do.ServiceTicket{CustomerId: customer, TicketNo: number}).LockUpdate().Scan(&row); err != nil {
			return domain.Database(err)
		}
		if row == nil || row.OrderId != in.OrderID || Kind(row.Kind) != in.Kind || row.Title != in.Title || row.AfterSaleType != string(in.AfterSaleType) {
			return domain.Conflict()
		}
		if _, err := s.appendMessage(ctx, row, senderCustomer, customer, "", in.MessageInput); err != nil {
			return err
		}
		id = row.Id
		return nil
	})
	return id, err
}

// ticket authorizes the requested surface and restricts the query before loading a row.
func (s *serviceImpl) ticket(ctx context.Context, id int64, platform bool, write bool, lock bool) (*entity.ServiceTicket, error) {
	if id <= 0 {
		return nil, domain.Invalid()
	}
	m := dao.ServiceTicket.Ctx(ctx).Where(do.ServiceTicket{Id: id})
	if platform {
		permission := ReadPermission
		if write {
			permission = WritePermission
		}
		if _, err := s.access.Operator(ctx, permission); err != nil {
			return nil, err
		}
	} else {
		customer, err := s.access.Customer(ctx)
		if err != nil {
			return nil, err
		}
		m = m.Where(do.ServiceTicket{CustomerId: customer})
	}
	if lock {
		m = m.LockUpdate()
	}
	var row *entity.ServiceTicket
	if err := m.Scan(&row); err != nil {
		return nil, domain.Database(err)
	}
	if row == nil {
		return nil, domain.NotFound()
	}
	return row, nil
}

// CustomerTicket uses the same owned scope as message reads and returns only a bounded initial page.
func (s *serviceImpl) CustomerTicket(ctx context.Context, id int64) (Detail, error) {
	return s.detail(ctx, id, false)
}

// PlatformTicket exposes ticket business content only to authorized support operators.
func (s *serviceImpl) PlatformTicket(ctx context.Context, id int64) (Detail, error) {
	return s.detail(ctx, id, true)
}

// reprintRevision only queries a single authorized detail. A carrier recheck can
// increment the row version even if neither the parcel nor its state has changed.
func (s *serviceImpl) reprintRevision(ctx context.Context, ticket Ticket, platform bool) (string, error) {
	if ticket.AfterSaleType != domain.AfterSaleReprint || ticket.OrderNo == "" ||
		(ticket.AfterSaleState != domain.AfterSaleReady && ticket.AfterSaleState != domain.AfterSaleDone && ticket.AfterSaleState != domain.AfterSaleStopped) {
		return "", nil
	}
	if platform {
		if _, err := s.access.Operator(ctx, "l3dp:orders:read"); err != nil {
			if bizerr.Is(err, domain.CodeDenied) {
				return "", nil
			}
			return "", err
		}
	}
	var parcel *entity.Shipment
	err := dao.Shipment.Ctx(ctx).Fields("id,status").Where(do.Shipment{OrderId: ticket.OrderID, TicketId: ticket.ID}).
		OrderDesc("id").Limit(1).Scan(&parcel)
	if err != nil {
		return "", domain.Database(err)
	}
	if parcel == nil {
		return "", nil
	}
	return fmt.Sprintf("%d:%s", parcel.Id, parcel.Status), nil
}

// detail assembles a ticket and up to 50 messages in a fixed number of database queries.
func (s *serviceImpl) detail(ctx context.Context, id int64, platform bool) (Detail, error) {
	row, err := s.ticket(ctx, id, platform, false, false)
	if err != nil {
		return Detail{}, err
	}
	page, err := s.messagePage(ctx, id, 0, 50)
	if err != nil {
		return Detail{}, err
	}
	ticket := ticketProjection(row)
	numbers, err := relatedOrderNumbers(ctx, []orderLink{{orderID: row.OrderId, customerID: row.CustomerId}})
	if err != nil {
		return Detail{}, err
	}
	ticket.OrderNo = numbers[orderLink{orderID: row.OrderId, customerID: row.CustomerId}]
	ticket.ReprintShipmentRevision, err = s.reprintRevision(ctx, ticket, platform)
	if err != nil {
		return Detail{}, err
	}
	out := Detail{Ticket: ticket, MessagePage: page}
	if platform {
		out.EditToken = ticketEditToken(row)
		if row.LastCustomerMessageId > 0 {
			user, err := s.access.User(ctx)
			if err != nil {
				return Detail{}, err
			}
			seen, err := dao.TicketRead.Ctx(ctx).Where(do.TicketRead{TicketId: id, UserId: user}).Fields(dao.TicketRead.Columns().SeenMessageId).Value()
			if err != nil {
				return Detail{}, domain.Database(err)
			}
			if seen.Int64() < row.LastCustomerMessageId {
				out.Ticket.UnreadMessageID = row.LastCustomerMessageId
				// A read cursor cannot skip an earlier page of unread messages.
				first, err := dao.ServiceMessage.Ctx(ctx).Fields("id").Where(do.ServiceMessage{TicketId: id, SenderType: senderCustomer}).
					WhereGT("id", seen.Int64()).WhereLTE("id", row.LastCustomerMessageId).OrderAsc("id").Limit(1).Value()
				if err != nil {
					return Detail{}, domain.Database(err)
				}
				out.FirstUnreadMessageID = first.Int64()
			}
		}
	} else {
		out.Ticket.AssignedTo = ""
		hideOperators(&out.MessagePage)
	}
	return out, nil
}

// ticketEditToken includes every editable field even when writes share a timestamp.
// Messages are append-only and do not invalidate a workflow draft.
func ticketEditToken(row *entity.ServiceTicket) string {
	data := fmt.Sprintf("%d:%q:%q:%q:%d", row.Id, row.Status, row.AssignedTo, row.Resolution, row.UpdatedAt.UnixNano()) + ":" + row.AfterSaleState
	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:])
}

// Update applies workflow and visible-user assignment changes without touching any financial record.
func (s *serviceImpl) Update(ctx context.Context, id int64, in UpdateInput) error {
	if in.Status == nil && in.AssignedTo == nil && in.Resolution == nil {
		return domain.Invalid()
	}
	if _, err := s.access.Operator(ctx, WritePermission); err != nil {
		return err
	}
	if len(in.EditToken) != sha256.Size*2 {
		return domain.Invalid()
	}
	if in.Status != nil && !validStatus(*in.Status) {
		return domain.Invalid()
	}
	if in.Resolution != nil && utf8.RuneCountInString(*in.Resolution) > 10000 {
		return domain.Invalid()
	}
	if in.AssignedTo != nil && *in.AssignedTo != "" {
		if len(*in.AssignedTo) > 64 {
			return domain.Invalid()
		}
		if err := s.users.EnsureVisible(ctx, []usercap.UserID{usercap.UserID(*in.AssignedTo)}); err != nil {
			return err
		}
	}
	return dao.ServiceTicket.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		row, err := s.ticket(ctx, id, true, true, true)
		if err != nil {
			return err
		}
		if row.AfterSaleType != "" || in.EditToken != ticketEditToken(row) {
			return domain.Conflict()
		}
		status := TicketStatus(row.Status)
		if in.Status != nil {
			status = *in.Status
		}
		if TicketStatus(row.Status) == Closed && status != Closed {
			return domain.Conflict()
		}
		resolution := row.Resolution
		if in.Resolution != nil {
			resolution = strings.TrimSpace(*in.Resolution)
		}
		if (status == Resolved || status == Closed) && resolution == "" {
			return domain.Invalid()
		}
		data := do.ServiceTicket{Status: status, Resolution: resolution}
		if in.AssignedTo != nil {
			data.AssignedTo = *in.AssignedTo
		}
		now := time.Now().UTC()
		if status == Resolved && row.Status != string(Resolved) {
			data.ResolvedAt = &now
		}
		if status == Closed && row.Status != string(Closed) {
			data.ClosedAt = &now
		}
		if _, err = dao.ServiceTicket.Ctx(ctx).Where(do.ServiceTicket{Id: id}).Data(data).Update(); err != nil {
			return domain.Database(err)
		}
		return nil
	})
}
