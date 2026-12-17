// This file atomically freezes a recomputed commodity quote, delivery address and permanent commission attribution.

package ordering

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"lina-plugin-l3dp/backend/internal/service/painting"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/bizerr"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/modeling"
)

// Place trusts only owned model/address records and fresh server pricing, not client snapshots or arbitrary fees.
func (s *serviceImpl) Place(ctx context.Context, in PlaceInput) (Order, error) {
	cid, err := s.access.RegisteredCustomer(ctx)
	if err != nil {
		return Order{}, err
	}
	hash, err := s.placeHash(ctx, in)
	if err != nil {
		return Order{}, err
	}
	var id int64
	err = dao.Customer.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var customer *entity.Customer
		if err := dao.Customer.Ctx(ctx).Where(do.Customer{Id: cid}).LockUpdate().Scan(&customer); err != nil {
			return domain.Database(err)
		}
		if customer == nil {
			return domain.NotFound()
		}
		var prior *entity.Order
		if err := dao.Order.Ctx(ctx).Where(do.Order{CustomerId: cid, IdempotencyKey: in.IdempotencyKey}).Scan(&prior); err != nil {
			return domain.Database(err)
		}
		if prior != nil {
			if prior.RequestHash != hash {
				return domain.Conflict()
			}
			id = prior.Id
			return nil
		}
		var address *entity.Address
		// Absent, deleted and other customers' addresses all require a new selection.
		if err := dao.Address.Ctx(ctx).Where(do.Address{Id: in.AddressID, CustomerId: cid}).LockUpdate().Scan(&address); err != nil {
			return domain.Database(err)
		}
		if address == nil ||
			!domain.ValidSFAddress(address.ReceiverName, address.ReceiverPhone, address.Province, address.City, address.District, address.Address) ||
			in.AddressDigest != domain.AddressDigest(address.ReceiverName, address.ReceiverPhone, address.Province, address.City, address.District, address.Address) {
			return bizerr.NewCode(CodeAddressChanged)
		}
		selected := make([]modeling.QuoteItemInput, 0, len(in.Items))
		for _, v := range in.Items {
			selected = append(selected, modeling.QuoteItemInput{ModelID: v.ModelID, MaterialID: v.MaterialID, Quantity: v.Quantity, PostProcessCodes: v.PostProcessCodes})
		}
		quote, err := s.models.QuoteForOrder(ctx, selected, in.Expedited, in.ShippingProduct)
		if err != nil {
			return err
		}
		if err := confirmQuote(quote, in); err != nil {
			return err
		}
		receiver, err := json.Marshal(struct {
			Name     string `json:"name"`
			Phone    string `json:"phone"`
			Province string `json:"province"`
			City     string `json:"city"`
			District string `json:"district"`
			Address  string `json:"address"`
		}{address.ReceiverName, address.ReceiverPhone, address.Province, address.City, address.District, address.Address})
		if err != nil {
			return domain.Invalid()
		}
		var shopID any
		rate := 0
		if customer.ShopId > 0 {
			var shop *entity.Shop
			if err := dao.Shop.Ctx(ctx).Unscoped().Where(do.Shop{Id: customer.ShopId}).Scan(&shop); err != nil {
				return domain.Database(err)
			}
			if shop == nil {
				return domain.NotFound()
			}
			shopID = shop.Id
			rate = shop.CommissionRateBps
		}
		number, err := domain.Number("O")
		if err != nil {
			return err
		}
		status := domain.PendingPayment
		if in.Painting {
			status = domain.PendingPainting
		}
		data := do.Order{Painting: in.Painting, OrderNo: number, CustomerId: cid, ShopId: shopID, Status: status, ReviewStatus: domain.ReviewPending, ReceiverSnapshot: string(receiver), GoodsAmountFen: quote.GoodsAmountFen, ShippingAmountFen: quote.ShippingAmountFen, RushAmountFen: quote.RushAmountFen, PricingSnapshot: string(quote.PricingSnapshot), TotalAmountFen: quote.TotalAmountFen, CommissionRateBps: rate, IdempotencyKey: in.IdempotencyKey, RequestHash: hash, Remark: strings.TrimSpace(in.Remark)}
		if !in.Painting {
			expiry := time.Now().UTC().Add(domain.PaymentWindow)
			data.PaymentExpiresAt = &expiry
		} else if len(in.PaintingFileIDs) > 0 {
			ids, err := json.Marshal(in.PaintingFileIDs)
			if err != nil {
				return domain.Invalid()
			}
			data.PaintingFileIds = string(ids)
		}
		id, err = dao.Order.Ctx(ctx).Data(data).InsertAndGetId()
		if err != nil {
			return domain.Database(err)
		}
		batch := make([]do.OrderItem, 0, len(quote.Items))
		for _, q := range quote.Items {
			process, err := snapshotProcess(q.MaterialSnapshot)
			if err != nil {
				return err
			}
			batch = append(batch, do.OrderItem{OrderId: id, ModelId: q.ModelID, MaterialId: q.MaterialID, ProcessCode: process, MaterialSnapshot: string(q.MaterialSnapshot), Quantity: q.Quantity, PrintSpec: string(q.PrintSpec), EstimatedWeightG: q.EstimatedWeightG, UnitAmountFen: q.UnitAmountFen, GoodsAmountFen: q.GoodsAmountFen, PricingSnapshot: string(q.PricingSnapshot)})
		}
		if _, err = dao.OrderItem.Ctx(ctx).Data(batch).Insert(); err != nil {
			return domain.Database(err)
		}
		event := do.OrderEvent{OrderId: id, EventKey: "created", EventType: domain.EventCreated, ToStatus: status, Note: in.Remark}
		if err = appendEvent(ctx, event, cid, ""); err != nil {
			return err
		}
		return s.activity.Record(ctx, id)
	})
	if err != nil {
		return Order{}, err
	}
	detail, err := s.Get(ctx, id, Customer)
	if err != nil {
		return Order{}, err
	}
	return detail.Order, nil
}

// snapshotProcess indexes only the server quotation's immutable material snapshot, never client request fields or later live catalog values.
func snapshotProcess(raw json.RawMessage) (string, error) {
	var material struct {
		ProcessCode string `json:"processCode"`
	}
	if err := json.Unmarshal(raw, &material); err != nil {
		return "", domain.Invalid()
	}
	if len(material.ProcessCode) > 32 {
		return "", domain.Invalid()
	}
	return material.ProcessCode, nil
}

// confirmQuote independently guards source quota and exact line/total confirmation before any commercial snapshot is stored.
func confirmQuote(quote modeling.Quotation, in PlaceInput) error {
	if quote.SourceSizeBytes <= 0 || quote.SourceSizeBytes > modeling.MaxSourceBytes {
		return domain.Invalid()
	}
	if quote.TotalAmountFen <= 0 || !json.Valid(quote.PricingSnapshot) {
		return domain.Invalid()
	}
	if in.QuoteDigest == "" || quote.QuoteDigest != in.QuoteDigest {
		return domain.Conflict()
	}
	if len(quote.Items) != len(in.Items) || quote.GoodsAmountFen != in.GoodsAmountFen || quote.ShippingAmountFen != in.ShippingAmountFen || quote.RushAmountFen != in.RushAmountFen || quote.TotalAmountFen != in.TotalAmountFen {
		return domain.Conflict()
	}
	for i, q := range quote.Items {
		if q.UnitAmountFen != in.Items[i].UnitAmountFen || q.GoodsAmountFen != in.Items[i].GoodsAmountFen {
			return domain.Conflict()
		}
	}
	return nil
}

// appendEvent is the single local business-history write used inside the owner's transaction.
func appendEvent(ctx context.Context, event do.OrderEvent, customerID int64, operator string) error {
	event.ActorType = domain.ActorSystem
	if customerID > 0 {
		event.ActorType = domain.ActorCustomer
		event.CustomerId = customerID
	} else if operator != "" {
		event.ActorType = domain.ActorOperator
		event.OperatorId = operator
	}
	_, err := dao.OrderEvent.Ctx(ctx).Data(event).Insert()
	if err != nil {
		return domain.Database(err)
	}
	return nil
}

// placeHash verifies the bounded submission and private references before taking the customer lock.
func (s *serviceImpl) placeHash(ctx context.Context, in PlaceInput) (string, error) {
	if len(in.Items) == 0 || len(in.Items) > 100 || in.AddressID <= 0 || len(in.IdempotencyKey) == 0 || len(in.IdempotencyKey) > 64 || utf8.RuneCountInString(in.Remark) > 1000 {
		return "", domain.Invalid()
	}
	if len(in.PaintingFileIDs) > 0 {
		if !in.Painting || len(in.PaintingFileIDs) > painting.MaxImages {
			return "", domain.Invalid()
		}
		if err := s.pictures.Validate(ctx, in.PaintingFileIDs); err != nil {
			return "", err
		}
	}
	encoded, err := json.Marshal(in)
	if err != nil {
		return "", domain.Invalid()
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}
