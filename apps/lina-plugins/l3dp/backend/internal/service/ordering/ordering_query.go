// This file applies route-owned data scopes and assembles order pages in bounded set queries.

package ordering

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/pricing"
)

// scope never accepts customer/shop authority from a request-supplied filter.
func (s *serviceImpl) scope(ctx context.Context, view View) (*gdb.Model, error) {
	return s.scopePermission(ctx, view, "l3dp:orders:read")
}

// scopePermission keeps platform permission selection internal while customer and merchant ownership remain mandatory.
func (s *serviceImpl) scopePermission(ctx context.Context, view View, permission string) (*gdb.Model, error) {
	m := dao.Order.Ctx(ctx)
	switch view {
	case Customer:
		id, err := s.access.Customer(ctx)
		if err != nil {
			return nil, err
		}
		return m.Where(do.Order{CustomerId: id}), nil
	case Merchant:
		id, err := s.access.Shop(ctx)
		if err != nil {
			return nil, err
		}
		return m.Where(do.Order{ShopId: id}), nil
	case Platform:
		if _, err := s.access.Operator(ctx, permission); err != nil {
			return nil, err
		}
		return m, nil
	default:
		return nil, domain.Denied()
	}
}

// project returns no request hashes, internal keys or physical object locations.
func project(r *entity.Order, view View) Order {
	receiver := json.RawMessage(r.ReceiverSnapshot)
	if view == Merchant {
		receiver = json.RawMessage(`{}`)
	}
	out := Order{ID: r.Id, OrderNo: r.OrderNo, CustomerID: r.CustomerId, ShopID: r.ShopId, FactoryID: r.FactoryId, Status: r.Status, ReviewStatus: r.ReviewStatus, ReviewNote: r.ReviewNote, GoodsAmountFen: r.GoodsAmountFen, PaidGoodsAmountFen: r.PaidGoodsAmountFen, ShippingAmountFen: r.ShippingAmountFen, RushAmountFen: r.RushAmountFen, FeesSnapshot: json.RawMessage(r.PricingSnapshot), TotalAmountFen: r.TotalAmountFen, PaidAmountFen: r.PaidAmountFen, CommissionRateBps: r.CommissionRateBps, CommissionAmountFen: r.CommissionAmountFen, Receiver: receiver, Version: r.Version, CreatedAt: domain.Milli(r.CreatedAt), PaidAt: domain.Milli(r.PaidAt), ReviewedAt: domain.Milli(r.ReviewedAt), AssignedAt: domain.Milli(r.AssignedAt), ProductionStartedAt: domain.Milli(r.ProductionStartedAt), ProductionFinishedAt: domain.Milli(r.ProductionFinishedAt), DeliveredAt: domain.Milli(r.DeliveredAt), CompletedAt: domain.Milli(r.CompletedAt), Remark: r.Remark}
	if acceptsEstimate(r.Status) {
		out.ExpectedShipAt = domain.Milli(r.ExpectedShipAt)
	}
	out.Painting = r.Painting
	out.PaintingAmountFen = r.PaintingAmountFen
	if r.Painting && view != Merchant {
		var ids []string
		if json.Unmarshal([]byte(r.PaintingFileIds), &ids) == nil {
			out.PaintingImageCount = len(ids)
		}
	}
	if r.Status == string(domain.PendingPayment) {
		out.PaymentExpiresAt = domain.PaymentDeadline(r.CreatedAt, r.PaintingQuotedAt, r.PaymentExpiresAt).UnixMilli()
	} else if r.Status == string(domain.Expired) {
		out.PaymentExpiresAt = domain.Milli(r.PaymentExpiresAt)
	}
	return out
}

// names uses two bounded queries for the whole page, including stopped historical business subjects.
func names(ctx context.Context, rows []Order) ([]Order, error) {
	shops := make([]int64, 0, len(rows))
	factories := make([]int64, 0, len(rows))
	for _, r := range rows {
		if r.ShopID > 0 {
			shops = append(shops, r.ShopID)
		}
		if r.FactoryID > 0 {
			factories = append(factories, r.FactoryID)
		}
	}
	shopNames := make(map[int64]string)
	factoryNames := make(map[int64]string)
	if len(shops) > 0 {
		var list []*entity.Shop
		if err := dao.Shop.Ctx(ctx).Unscoped().Fields("id", "name").WhereIn("id", shops).Scan(&list); err != nil {
			return nil, domain.Database(err)
		}
		for _, r := range list {
			shopNames[r.Id] = r.Name
		}
	}
	if len(factories) > 0 {
		var list []*entity.Factory
		if err := dao.Factory.Ctx(ctx).Unscoped().Fields("id", "name").WhereIn("id", factories).Scan(&list); err != nil {
			return nil, domain.Database(err)
		}
		for _, r := range list {
			factoryNames[r.Id] = r.Name
		}
	}
	for i := range rows {
		rows[i].ShopName = shopNames[rows[i].ShopID]
		rows[i].FactoryName = factoryNames[rows[i].FactoryID]
	}
	return rows, nil
}

// customerUsernames resolves only the current platform page through the host's data scope.
func (s *serviceImpl) customerUsernames(ctx context.Context, rows []Order) error {
	if len(rows) == 0 {
		return nil
	}
	var (
		ids       = make([]int64, len(rows))
		customers []entity.Customer
		cols      = dao.Customer.Columns()
	)
	for i, row := range rows {
		ids[i] = row.CustomerID
	}
	if err := dao.Customer.Ctx(ctx).Fields(cols.Id, cols.HostUserId).WhereIn(cols.Id, ids).Scan(&customers); err != nil {
		return domain.Database(err)
	}
	if len(customers) == 0 {
		return nil
	}
	accounts := make(map[int64]usercap.UserID, len(customers))
	users := make([]usercap.UserID, 0, len(customers))
	for _, c := range customers {
		accounts[c.Id] = usercap.UserID(c.HostUserId)
		users = append(users, accounts[c.Id])
	}
	profiles, err := s.users.BatchGet(ctx, users)
	if err != nil || profiles == nil {
		return err
	}
	for i := range rows {
		if profile := profiles.Items[accounts[rows[i].CustomerID]]; profile != nil {
			rows[i].CustomerUsername = profile.Username
		}
	}
	return nil
}

// List pushes all authorization, filtering, ordering and pagination into database queries.
func (s *serviceImpl) List(ctx context.Context, q Query, view View) (Page, error) {
	if view == Customer {
		return s.list(ctx, q, view)
	}
	var page Page
	// One read snapshot keeps both indexed segments and status counts consistent
	// when another tab marks an order read between queries. No transaction handle is queried directly.
	err := dao.Order.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequired, Isolation: sql.LevelRepeatableRead, ReadOnly: true}, func(ctx context.Context, _ gdb.TX) error {
		var err error
		page, err = s.list(ctx, q, view)
		return err
	})
	return page, err
}

// list assembles one role's authorized page; operator callers provide a consistent read-only transaction.
func (s *serviceImpl) list(ctx context.Context, q Query, view View) (Page, error) {
	if err := validateQuery(q); err != nil {
		return Page{}, err
	}
	base, err := s.scope(ctx, view)
	if err != nil {
		return Page{}, err
	}
	base = filterOrders(ctx, base, q, false)
	predicate, err := s.unreadPredicate(ctx, view)
	if err != nil {
		return Page{}, err
	}
	counts, total, unreadCounts, err := countStatuses(base, predicate)
	if err != nil {
		return Page{}, err
	}
	selectedTotal := total
	var selectedUnread int64
	for _, count := range unreadCounts {
		selectedUnread += count
	}
	var hasUnread *bool
	if view != Customer {
		unread := selectedUnread > 0
		hasUnread = &unread
	}
	if q.Status != "" {
		selectedTotal = 0
		selectedUnread = unreadCounts[q.Status]
		for _, bucket := range counts {
			if bucket.Status == q.Status {
				selectedTotal = bucket.Count
				break
			}
		}
	}
	m := base.Clone()
	if q.Status != "" {
		m = m.Where(do.Order{Status: q.Status})
	}
	items, err := listRows(m, q, view, selectedUnread, predicate)
	if err != nil {
		return Page{}, err
	}
	items, err = names(ctx, items)
	if err != nil {
		return Page{}, err
	}
	if view == Platform {
		if err := s.customerUsernames(ctx, items); err != nil {
			return Page{}, err
		}
	}
	items, err = productionSummaries(ctx, items)
	if err != nil {
		return Page{}, err
	}
	return Page{HasUnread: hasUnread, Items: items, Total: int(selectedTotal), StatusCounts: counts, FilteredTotal: total}, nil
}

// Get uses fixed queries for one order, lines and a limited latest event history.
func (s *serviceImpl) Get(ctx context.Context, id int64, view View) (Detail, error) {
	m, err := s.scope(ctx, view)
	if err != nil {
		return Detail{}, err
	}
	var row *entity.Order
	if err = m.Where(do.Order{Id: id}).Scan(&row); err != nil {
		return Detail{}, domain.Database(err)
	}
	if row == nil {
		return Detail{}, domain.NotFound()
	}
	order := project(row, view)
	if err = s.projectRead(ctx, &order, row.CustomerActivityVersion, view); err != nil {
		return Detail{}, err
	}
	list, err := names(ctx, []Order{order})
	if err != nil {
		return Detail{}, err
	}
	var rows []*entity.OrderItem
	if err = dao.OrderItem.Ctx(ctx).Where(do.OrderItem{OrderId: id}).OrderAsc("id").Limit(100).Scan(&rows); err != nil {
		return Detail{}, domain.Database(err)
	}
	items := make([]Item, 0, len(rows))
	// Resolve filenames once, scoped by the authorized customer, including for historical line snapshots.
	modelsByID := make(map[int64]entity.Model)
	if view == Customer && len(rows) != 0 {
		ids := make([]int64, 0, len(rows))
		for _, line := range rows {
			ids = append(ids, line.ModelId)
		}
		var models []entity.Model
		if err := dao.Model.Ctx(ctx).Fields("id,source_filename,archived_at").Where(do.Model{CustomerId: row.CustomerId}).WhereIn("id", ids).Scan(&models); err != nil {
			return Detail{}, domain.Database(err)
		}
		for _, model := range models {
			modelsByID[model.Id] = model
		}
	}
	for _, r := range rows {
		var fees struct {
			PostProcesses []pricing.SelectedProcess `json:"postProcesses"`
		}
		if err = json.Unmarshal([]byte(r.PricingSnapshot), &fees); err != nil {
			return Detail{}, domain.Database(err)
		}
		if fees.PostProcesses == nil {
			fees.PostProcesses = []pricing.SelectedProcess{}
		}
		available := 0
		if view == Customer {
			available = r.Quantity - r.AfterSaleQuantity
		}
		model := modelsByID[r.ModelId]
		items = append(items, Item{AvailableQuantity: available, ReprintAvailable: model.ArchivedAt != nil, ID: r.Id, ModelID: r.ModelId, ModelFilename: model.SourceFilename, MaterialID: r.MaterialId, Quantity: r.Quantity, EstimatedWeightG: r.EstimatedWeightG, UnitAmountFen: r.UnitAmountFen, GoodsAmountFen: r.GoodsAmountFen, Material: json.RawMessage(r.MaterialSnapshot), PrintSpec: json.RawMessage(r.PrintSpec), PostProcesses: fees.PostProcesses})
	}
	var log []*entity.OrderEvent
	timeline := dao.OrderEvent.Ctx(ctx).Fields("event_type,from_status,to_status,actor_type,note,created_at").Where(do.OrderEvent{OrderId: id})
	if view != Platform {
		// Keep reconciliation, attention and superseded shipment estimates private before selecting the latest public events.
		timeline = timeline.WhereNotIn("event_type", []domain.EventType{domain.EventRefundAttention, domain.EventRefundReconciled, domain.EventExpectedShipment})
	}
	if err = timeline.OrderDesc("id").Limit(100).Scan(&log); err != nil {
		return Detail{}, domain.Database(err)
	}
	events := make([]Event, 0, len(log))
	for _, r := range log {
		note := r.Note
		switch view {
		case Merchant:
			note = ""
		case Customer:
			note = customerNote(r)
		}
		events = append(events, Event{Type: r.EventType, FromStatus: r.FromStatus, ToStatus: r.ToStatus, Note: note, CreatedAt: domain.Milli(r.CreatedAt)})
	}
	list, err = summarizeLines(list, rows)
	if err != nil {
		return Detail{}, err
	}
	// The review's unique order_id gives one bounded existence query after order authorization.
	// Keep this detail projection local to avoid a reverse dependency on support workflows.
	hasReview, err := dao.OrderReview.Ctx(ctx).Where(do.OrderReview{OrderId: id}).Exist()
	if err != nil {
		return Detail{}, domain.Database(err)
	}
	var appID string
	if view == Customer && row.Status == string(domain.PendingPayment) {
		appID = s.payments.JSAPIAppID(ctx)
	}
	out := Detail{JSAPIAppID: appID, Order: list[0], Items: items, Events: events, HasReview: hasReview}
	if deadline := domain.AfterSaleDeadline(row.Status, row.DeliveredAt); view == Customer && !deadline.IsZero() && row.SettlementId == 0 {
		out.AfterSaleDeadline = deadline.UnixMilli()
		ticket, err := dao.ServiceTicket.Ctx(ctx).Fields("id").Where(do.ServiceTicket{CustomerId: row.CustomerId, OrderId: id}).WhereIn("after_sale_state", domain.ActiveClaims()).Value()
		if err != nil {
			return Detail{}, domain.Database(err)
		}
		out.AfterSaleTicketID = ticket.Int64()
	}
	return out, nil
}

// customerNote keeps text the customer wrote and the platform's review explanation; assignment, refund-operations,
// reconciliation and system notes are internal coordination and never reach the customer timeline.
func customerNote(r *entity.OrderEvent) string {
	switch {
	case r.ActorType == string(domain.ActorCustomer):
		return r.Note
	case r.ActorType == string(domain.ActorOperator) && (r.EventType == string(domain.EventReviewApproved) || r.EventType == string(domain.EventReviewRejected)):
		return r.Note
	default:
		return ""
	}
}
