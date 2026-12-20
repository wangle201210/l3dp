// This file implements owner-checked pure-text message pagination and sender-scoped retries.

package support

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// senderType names the persisted identity category; callers never choose their category.
type senderType string

const (
	senderCustomer senderType = "customer"
	senderOperator senderType = "operator"
)

// validateMessage bounds text and idempotency keys independently of HTTP decoding.
func validateMessage(in MessageInput) error {
	if len(in.ClientMessageKey) == 0 || len(in.ClientMessageKey) > 64 || utf8.RuneCountInString(in.Content) > 10000 {
		return domain.Invalid()
	}
	if strings.TrimSpace(in.Content) == "" {
		return domain.Invalid()
	}
	return nil
}

// messageProjection hides the internal sender-scoped idempotency hash.
func messageProjection(r *entity.ServiceMessage) Message {
	return Message{ID: r.Id, TicketID: r.TicketId, SenderType: r.SenderType, CustomerID: r.CustomerId, OperatorID: r.OperatorId, Content: r.Content, CreatedAt: domain.Milli(r.CreatedAt)}
}

// CustomerMessages verifies ticket ownership before executing a bounded cursor query.
func (s *serviceImpl) CustomerMessages(ctx context.Context, id, beforeID int64, limit int) (MessagePage, error) {
	if _, err := s.ticket(ctx, id, false, false, false); err != nil {
		return MessagePage{}, err
	}
	page, err := s.messagePage(ctx, id, beforeID, limit)
	hideOperators(&page)
	return page, err
}

// hideOperators keeps host staff account identifiers outside the customer response while retaining sender categories.
func hideOperators(page *MessagePage) {
	for i := range page.Messages {
		page.Messages[i].OperatorID = ""
	}
}

// PlatformMessages enforces support read permission even when a caller knows a message cursor.
func (s *serviceImpl) PlatformMessages(ctx context.Context, id, beforeID int64, limit int) (MessagePage, error) {
	if _, err := s.ticket(ctx, id, true, false, false); err != nil {
		return MessagePage{}, err
	}
	return s.messagePage(ctx, id, beforeID, limit)
}

// messagePage reads limit+1 rows to identify another page without counting the entire conversation.
func (s *serviceImpl) messagePage(ctx context.Context, id, beforeID int64, limit int) (MessagePage, error) {
	if beforeID < 0 || limit < 1 || limit > 100 {
		return MessagePage{}, domain.Invalid()
	}
	m := dao.ServiceMessage.Ctx(ctx).Where(do.ServiceMessage{TicketId: id})
	if beforeID > 0 {
		m = m.WhereLT(dao.ServiceMessage.Columns().Id, beforeID)
	}
	var rows []*entity.ServiceMessage
	if err := m.OrderDesc(dao.ServiceMessage.Columns().Id).Limit(limit + 1).Scan(&rows); err != nil {
		return MessagePage{}, domain.Database(err)
	}
	page := MessagePage{Messages: make([]Message, 0, min(len(rows), limit))}
	if len(rows) > limit {
		rows = rows[:limit]
		page.NextBeforeID = rows[len(rows)-1].Id
	}
	for _, row := range rows {
		page.Messages = append(page.Messages, messageProjection(row))
	}
	return page, nil
}

// CustomerSend serializes a customer message against ticket closure and concurrent identical retries.
func (s *serviceImpl) CustomerSend(ctx context.Context, id int64, in MessageInput) (int64, error) {
	if id <= 0 {
		return 0, domain.Invalid()
	}
	if err := validateMessage(in); err != nil {
		return 0, err
	}
	customer, err := s.access.Customer(ctx)
	if err != nil {
		return 0, err
	}
	var result int64
	err = dao.ServiceTicket.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		// The activity write needs the order lock. Acquire it before the ticket,
		// just like reprint decisions and shipment updates. A plain inquiry has no order.
		key := do.ServiceTicket{Id: id, CustomerId: customer}
		link := dao.ServiceTicket.Ctx(ctx).Fields("order_id").Where(key)
		orderID, err := dao.Order.Ctx(ctx).Fields("id").Where(do.Order{CustomerId: customer}).
			WhereIn("id", link).LockUpdate().Value()
		if err != nil {
			return domain.Database(err)
		}
		var row *entity.ServiceTicket
		if err := dao.ServiceTicket.Ctx(ctx).Fields("id,customer_id,order_id,status").Where(key).LockUpdate().Scan(&row); err != nil {
			return domain.Database(err)
		}
		if row == nil || row.OrderId != orderID.Int64() {
			return domain.NotFound()
		}
		result, err = s.appendMessage(ctx, row, senderCustomer, row.CustomerId, "", in)
		return err
	})
	return result, err
}

// PlatformSend derives its operator identity from the host, never a request parameter.
func (s *serviceImpl) PlatformSend(ctx context.Context, id int64, in MessageInput) (int64, error) {
	if err := validateMessage(in); err != nil {
		return 0, err
	}
	user, err := s.access.Operator(ctx, WritePermission)
	if err != nil {
		return 0, err
	}
	var result int64
	err = dao.ServiceTicket.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		row, err := s.ticket(ctx, id, true, true, true)
		if err != nil {
			return err
		}
		result, err = s.appendMessage(ctx, row, senderOperator, 0, user, in)
		return err
	})
	return result, err
}

// messageKey scopes each retry to its authenticated sender, including the first message of a new ticket.
func messageKey(sender senderType, customer int64, operator, clientKey string) string {
	key := sha256.Sum256([]byte(string(sender) + "\x00" + strconv.FormatInt(customer, 10) + "\x00" + operator + "\x00" + clientKey))
	return hex.EncodeToString(key[:])
}

// appendMessage runs under a ticket lock and stores a hash of sender identity plus client key.
func (s *serviceImpl) appendMessage(ctx context.Context, ticket *entity.ServiceTicket, sender senderType, customer int64, operator string, in MessageInput) (int64, error) {
	encoded := messageKey(sender, customer, operator, in.ClientMessageKey)
	var existing *entity.ServiceMessage
	if err := dao.ServiceMessage.Ctx(ctx).Where(do.ServiceMessage{TicketId: ticket.Id, ClientMessageKey: encoded}).Scan(&existing); err != nil {
		return 0, domain.Database(err)
	}
	if existing != nil {
		if existing.Content != in.Content || existing.AttachmentFileId != "" {
			return 0, domain.Conflict()
		}
		return existing.Id, nil
	}
	if TicketStatus(ticket.Status) == Closed {
		return 0, domain.Conflict()
	}
	data := do.ServiceMessage{TicketId: ticket.Id, SenderType: sender, Content: in.Content, ClientMessageKey: encoded}
	if sender == senderCustomer {
		data.CustomerId = customer
	} else {
		data.OperatorId = operator
	}
	id, err := dao.ServiceMessage.Ctx(ctx).Data(data).InsertAndGetId()
	if err != nil {
		return 0, domain.Database(err)
	}
	if sender == senderCustomer {
		// Message metadata is not a workflow edit. Leave the operator's edit token intact.
		if _, err := dao.ServiceTicket.Ctx(ctx).Where(do.ServiceTicket{Id: ticket.Id}).
			FieldsEx(dao.ServiceTicket.Columns().UpdatedAt).Data(do.ServiceTicket{LastCustomerMessageId: id}).Update(); err != nil {
			return 0, domain.Database(err)
		}
	}
	if sender == senderCustomer && ticket.OrderId > 0 {
		if err := s.activity.Record(ctx, ticket.OrderId); err != nil {
			return 0, err
		}
	}
	return id, nil
}
