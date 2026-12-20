// This file indexes customer activity per ticket and advances per-operator read positions without modifying workflow state.

package support

import (
	"context"
	"strconv"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// unreadCondition uses only the host's canonical numeric ID in the shared projection and predicate.
func unreadCondition(user string) (string, error) {
	id, err := strconv.ParseInt(user, 10, 64)
	if err != nil || id <= 0 {
		return "", domain.Denied()
	}
	return "last_customer_message_id > 0 AND NOT EXISTS (SELECT 1 FROM plugin_l3dp_ticket_read AS seen WHERE seen.ticket_id = plugin_l3dp_service_ticket.id AND seen.user_id = '" + strconv.FormatInt(id, 10) + "' AND seen.seen_message_id >= plugin_l3dp_service_ticket.last_customer_message_id)", nil
}

// UnreadTicket keeps the navigation lookup indexed and fetches all visible unread positions in one batch.
func (s *serviceImpl) UnreadTicket(ctx context.Context, q Query) (AttentionSummary, error) {
	var out AttentionSummary
	user, err := s.access.Operator(ctx, ReadPermission)
	if err != nil {
		return out, err
	}
	if q.PageSize < 0 || q.PageSize > 100 || (q.PageSize > 0 && (q.Page < 1 || q.Page > int(^uint(0)>>1)/q.PageSize)) {
		return out, domain.Invalid()
	}
	predicate, err := unreadCondition(user)
	if err != nil {
		return out, err
	}
	var row *entity.ServiceTicket
	cols := dao.ServiceTicket.Columns()
	query := dao.ServiceTicket.Ctx(ctx).Fields(cols.Id, cols.LastCustomerMessageId).Where(predicate)
	if err = query.OrderDesc(cols.LastCustomerMessageId).Limit(1).Scan(&row); err != nil {
		return out, domain.Database(err)
	}
	if row != nil {
		out.Attention = Attention{TicketID: row.Id, MessageID: row.LastCustomerMessageId}
	}
	if q.PageSize == 0 {
		return out, nil
	}
	scope, err := ticketScope(ctx, dao.ServiceTicket.Ctx(ctx), q, true)
	if err != nil {
		return AttentionSummary{}, err
	}
	var matches []struct {
		ID              int64
		UnreadMessageID int64 `orm:"unread_message_id"`
		Total           int
	}
	// One ID-only page, no conversations, order joins or per-ticket lookups.
	if err = rankedTickets(scope, "id, COUNT(*) OVER() AS total", predicate).OrderDesc(cols.Id).Page(q.Page, q.PageSize).Scan(&matches); err != nil {
		return AttentionSummary{}, domain.Database(err)
	}
	out.Unread = make(map[int64]int64)
	out.PageIDs = make([]int64, 0, len(matches))
	for _, m := range matches {
		out.Total = m.Total
		out.PageIDs = append(out.PageIDs, m.ID)
		if m.UnreadMessageID > 0 {
			out.Unread[m.ID] = m.UnreadMessageID
		}
	}
	if len(matches) == 0 && q.Page > 1 {
		// A filter edit can remove the last row on a later page.
		if out.Total, err = scope.Count(); err != nil {
			return AttentionSummary{}, domain.Database(err)
		}
	}
	return out, nil
}

// MarkTicketRead serializes with customer sends. Old acknowledgements can never hide a later message.
func (s *serviceImpl) MarkTicketRead(ctx context.Context, ticketID, messageID int64) error {
	if ticketID <= 0 || messageID <= 0 {
		return domain.Invalid()
	}
	user, err := s.access.Operator(ctx, ReadPermission)
	if err != nil {
		return err
	}
	return dao.ServiceTicket.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var ticket *entity.ServiceTicket
		if err := dao.ServiceTicket.Ctx(ctx).Fields("id", "last_customer_message_id").Where(do.ServiceTicket{Id: ticketID}).LockUpdate().Scan(&ticket); err != nil {
			return domain.Database(err)
		}
		if ticket == nil {
			return domain.NotFound()
		}
		if messageID > ticket.LastCustomerMessageId {
			return domain.Invalid()
		}
		if messageID != ticket.LastCustomerMessageId {
			// A newer customer message arrived between the read and acknowledgement.
			match, err := dao.ServiceMessage.Ctx(ctx).Where(do.ServiceMessage{Id: messageID, TicketId: ticketID, SenderType: senderCustomer}).Fields("id").Value()
			if err != nil {
				return domain.Database(err)
			}
			if match.IsNil() {
				return domain.Invalid()
			}
		}
		key := do.TicketRead{TicketId: ticketID, UserId: user}
		current, err := dao.TicketRead.Ctx(ctx).Where(key).Fields(dao.TicketRead.Columns().SeenMessageId).Value()
		if err != nil {
			return domain.Database(err)
		}
		if current.IsNil() {
			key.SeenMessageId = messageID
			_, err = dao.TicketRead.Ctx(ctx).Data(key).Insert()
		} else if current.Int64() < messageID {
			_, err = dao.TicketRead.Ctx(ctx).Where(key).Data(do.TicketRead{SeenMessageId: messageID}).Update()
		}
		if err != nil {
			return domain.Database(err)
		}
		return nil
	})
}
