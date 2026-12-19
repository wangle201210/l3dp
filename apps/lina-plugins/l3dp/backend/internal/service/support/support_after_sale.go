// This file reserves damaged quantities for a free reprint under the original order lock.
// A conversation without a typed remedy never touches a payment or a production reservation.

package support

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// claimSnapshot retains the original model, material and reprint quantity for both parties.
type claimSnapshot struct {
	ClaimLine
	ModelID       int64  `json:"modelId"`
	MaterialName  string `json:"materialName"`
	ModelFilename string `json:"modelFilename"`
}

// prepareClaim runs after the customer order lock, so retries cannot reserve pieces twice.
func prepareClaim(ctx context.Context, order *entity.Order, in CreateInput, number string, data *do.ServiceTicket) error {
	if in.AfterSaleType != domain.AfterSaleReprint || len(in.AfterSaleItems) == 0 || len(in.AfterSaleItems) > 100 {
		return domain.Invalid()
	}
	var previous *entity.ServiceTicket
	if err := dao.ServiceTicket.Ctx(ctx).Where(do.ServiceTicket{TicketNo: number, CustomerId: order.CustomerId}).Scan(&previous); err != nil {
		return domain.Database(err)
	}
	if previous != nil {
		var lines []claimSnapshot
		if previous.OrderId != order.Id || previous.AfterSaleType != string(in.AfterSaleType) || json.Unmarshal([]byte(previous.AfterSaleItems), &lines) != nil || len(lines) != len(in.AfterSaleItems) {
			return domain.Conflict()
		}
		for i, line := range lines {
			if line.ClaimLine != in.AfterSaleItems[i] {
				return domain.Conflict()
			}
		}
		return nil
	}
	now := time.Now()
	if order.DeliveredAt == nil || order.DeliveredAt.After(now) || !now.Before(domain.AfterSaleDeadline(order.Status, order.DeliveredAt)) || order.ReviewStatus != string(domain.ReviewApproved) || order.SettlementId != 0 {
		return domain.Conflict()
	}
	reserved, err := dao.SettlementItem.Ctx(ctx).Where(do.SettlementItem{OrderId: order.Id}).Exist()
	if err != nil {
		return domain.Database(err)
	}
	if reserved {
		return domain.Conflict()
	}
	active, err := dao.ServiceTicket.Ctx(ctx).Where(do.ServiceTicket{OrderId: order.Id}).WhereIn("after_sale_state", domain.ActiveClaims()).Exist()
	if err != nil {
		return domain.Database(err)
	}
	if active {
		return domain.Conflict()
	}
	lines, err := claimLines(ctx, order, in)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(lines)
	if err != nil {
		return domain.Invalid()
	}
	data.AfterSaleType = in.AfterSaleType
	data.AfterSaleState = domain.AfterSalePending
	data.AfterSaleItems = string(raw)
	return changeQuantities(ctx, order.Id, lines, true)
}

// claimLines loads only the selected order lines and their owned model names in one projection.
func claimLines(ctx context.Context, order *entity.Order, in CreateInput) ([]claimSnapshot, error) {
	var (
		ids        = make([]int64, 0, len(in.AfterSaleItems))
		quantities = make(map[int64]int, len(in.AfterSaleItems))
		rows       []struct {
			ID                int64
			ModelID           int64
			Quantity          int
			AfterSaleQuantity int
			MaterialSnapshot  string
			SourceFilename    string
			ArchivedAt        *time.Time
		}
	)
	for _, item := range in.AfterSaleItems {
		if item.OrderItemID <= 0 || item.Quantity < 1 || quantities[item.OrderItemID] != 0 {
			return nil, domain.Invalid()
		}
		quantities[item.OrderItemID] = item.Quantity
		ids = append(ids, item.OrderItemID)
	}
	if err := dao.OrderItem.Ctx(ctx).As("i").InnerJoin(dao.Model.Table()+" m", "m.id = i.model_id").
		Fields("i.id,i.model_id,i.quantity,i.after_sale_quantity,i.material_snapshot,m.source_filename,m.archived_at").
		Where("i.order_id", order.Id).Where("m.customer_id", order.CustomerId).WhereIn("i.id", ids).Scan(&rows); err != nil {
		return nil, domain.Database(err)
	}
	if len(rows) != len(ids) {
		return nil, domain.Invalid()
	}
	snapshots := make(map[int64]claimSnapshot, len(rows))
	for _, row := range rows {
		quantity := quantities[row.ID]
		if quantity > row.Quantity-row.AfterSaleQuantity || row.ArchivedAt == nil {
			return nil, domain.Conflict()
		}
		var material struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal([]byte(row.MaterialSnapshot), &material); err != nil {
			return nil, domain.Database(err)
		}
		snapshots[row.ID] = claimSnapshot{ClaimLine: ClaimLine{OrderItemID: row.ID, Quantity: quantity}, ModelID: row.ModelID, MaterialName: material.Name, ModelFilename: row.SourceFilename}
	}
	lines := make([]claimSnapshot, 0, len(ids))
	for _, id := range ids {
		lines = append(lines, snapshots[id])
	}
	return lines, nil
}

// changeQuantities issues one bounded update. Only canonical numeric IDs and counts form the CASE expression.
func changeQuantities(ctx context.Context, orderID int64, lines []claimSnapshot, reserve bool) error {
	if len(lines) == 0 || len(lines) > 100 {
		return domain.Invalid()
	}
	ids := make([]int64, 0, len(lines))
	var expr strings.Builder
	expr.WriteString("after_sale_quantity + CASE id")
	for _, line := range lines {
		if line.OrderItemID <= 0 || line.Quantity <= 0 {
			return domain.Invalid()
		}
		ids = append(ids, line.OrderItemID)
		expr.WriteString(" WHEN " + strconv.FormatInt(line.OrderItemID, 10) + " THEN ")
		if !reserve {
			expr.WriteString("-")
		}
		expr.WriteString(strconv.Itoa(line.Quantity))
	}
	expr.WriteString(" ELSE 0 END")
	n, err := dao.OrderItem.Ctx(ctx).Where(do.OrderItem{OrderId: orderID}).WhereIn("id", ids).Data(do.OrderItem{AfterSaleQuantity: gdb.Raw(expr.String())}).UpdateAndGetAffected()
	if err != nil {
		return domain.Database(err)
	}
	if n != int64(len(lines)) {
		return domain.Conflict()
	}
	return nil
}

// Decide locks order before ticket, matching shipment updates. Expiry limits new requests only.
func (s *serviceImpl) Decide(ctx context.Context, id int64, in Decision) error {
	in.Resolution = strings.TrimSpace(in.Resolution)
	if id <= 0 || len(in.EditToken) != 64 || utf8.RuneCountInString(in.Resolution) > 1000 || (in.State == domain.AfterSaleRejected && in.Resolution == "") {
		return domain.Invalid()
	}
	actor, err := s.access.Operator(ctx, WritePermission)
	if err != nil {
		return err
	}
	var original *entity.ServiceTicket
	if err = dao.ServiceTicket.Ctx(ctx).Fields("order_id,after_sale_type").Where(do.ServiceTicket{Id: id}).Scan(&original); err != nil {
		return domain.Database(err)
	}
	if original == nil || original.AfterSaleType != string(domain.AfterSaleReprint) {
		return domain.NotFound()
	}
	return dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var order *entity.Order
		if err := dao.Order.Ctx(ctx).Where(do.Order{Id: original.OrderId}).LockUpdate().Scan(&order); err != nil {
			return domain.Database(err)
		}
		if order == nil || order.SettlementId != 0 || domain.AfterSaleDeadline(order.Status, order.DeliveredAt).IsZero() {
			return domain.Conflict()
		}
		var ticket *entity.ServiceTicket
		if err := dao.ServiceTicket.Ctx(ctx).Where(do.ServiceTicket{Id: id, OrderId: order.Id, CustomerId: order.CustomerId, AfterSaleType: original.AfterSaleType}).LockUpdate().Scan(&ticket); err != nil {
			return domain.Database(err)
		}
		if ticket == nil || ticketEditToken(ticket) != in.EditToken {
			return domain.Conflict()
		}
		return applyDecision(ctx, order, ticket, in, actor)
	})
}

// applyDecision only runs inside the order and ticket locks; the generic ticket editor cannot call it.
func applyDecision(ctx context.Context, order *entity.Order, ticket *entity.ServiceTicket, in Decision, actor string) error {
	data := do.ServiceTicket{AfterSaleState: in.State, ApprovedBy: actor, Resolution: in.Resolution}
	if in.State == domain.AfterSaleReady {
		if ticket.AfterSaleType != string(domain.AfterSaleReprint) || ticket.AfterSaleState != string(domain.AfterSaleApproved) {
			return domain.Conflict()
		}
		data.ApprovedBy = nil
		data.Resolution = nil
	} else {
		if ticket.AfterSaleState != string(domain.AfterSalePending) {
			return domain.Conflict()
		}
		switch in.State {
		case domain.AfterSaleApproved:
			data.Status = Processing
		case domain.AfterSaleRejected:
			var lines []claimSnapshot
			if json.Unmarshal([]byte(ticket.AfterSaleItems), &lines) != nil {
				return domain.Invalid()
			}
			if err := changeQuantities(ctx, order.Id, lines, false); err != nil {
				return err
			}
			now := time.Now().UTC()
			data.ClosedAt = &now
			data.Status = Closed
		default:
			return domain.Invalid()
		}
	}
	if _, err := dao.ServiceTicket.Ctx(ctx).Where(do.ServiceTicket{Id: ticket.Id}).Data(data).Update(); err != nil {
		return domain.Database(err)
	}
	return nil
}
