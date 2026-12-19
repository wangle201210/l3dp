// The host job retires only plugin-owned model archives. Order items and
// historical file-center objects remain immutable, including after re-upload.
package modeling

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/modeling/internal/geometry"
)

// retiredArchive clears both nullable archive fields together, retaining all order references.
type retiredArchive struct {
	do.Model
	ArchivedAt any `orm:"archived_at"`
}

// inactiveModels excludes any protected order, including a second order for the same file.
// Recent completion and upload are independent vetoes. Only the payment owner closes live attempts.
func inactiveModels(ctx context.Context, cutoff time.Time) *gdb.Model {
	protected := dao.OrderItem.Ctx(ctx).As("i").Fields("i.id").InnerJoin(dao.Order.Table()+" o", "o.id = i.order_id").
		Where("i.model_id = "+dao.Model.Table()+".id").
		Where("(o.status NOT IN (?) OR o.completed_at >= ? OR o.delivered_at > ? OR o.customer_id <> "+dao.Model.Table()+".customer_id)", []domain.Status{domain.Cancelled, domain.Expired, domain.Refunded, domain.Completed, domain.PendingPayment, domain.PendingPainting}, cutoff, time.Now().Add(-domain.AfterSaleWindow))
	disputed := dao.OrderItem.Ctx(ctx).As("o").Fields("o.id").Where("o.model_id = " + dao.Model.Table() + ".id")
	tickets := dao.ServiceTicket.Ctx(ctx).As("t").Fields("t.id").Where("t.order_id = o.order_id").WhereNot("t.status", domain.Closed)
	return dao.Model.Ctx(ctx).WhereLT("archived_at", cutoff).WhereNotNull("archive_storage_path").
		WhereNot("parse_status", domain.Processing).WhereNotExists(protected).WhereNotExists(disputed.WhereExists(tickets))
}

// CleanupExpired pages past failed or deferred entries so one bad object cannot starve later batches.
func (s *serviceImpl) CleanupExpired(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, recoveryBatchTimeout)
	defer cancel()
	cutoff := time.Now().UTC().AddDate(0, 0, -s.config.RetentionDays)
	var cursor int64
	var failures []error
	for {
		var rows []*entity.Model
		if err := inactiveModels(ctx, cutoff).Fields("id").WhereGT("id", cursor).OrderAsc("id").Limit(50).Scan(&rows); err != nil {
			return errors.Join(append(failures, domain.Database(err))...)
		}
		if len(rows) == 0 {
			break
		}
		ids := make([]int64, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.Id)
		}
		if err := s.retireBatch(ctx, ids, cutoff); err != nil {
			failures = append(failures, err)
		}
		cursor = ids[len(ids)-1]
		if len(rows) < 50 || ctx.Err() != nil {
			break
		}
	}
	return errors.Join(failures...)
}

// retireBatch locks the same model rows as re-upload and checkout. A separate
// statement after locking observes orders that committed while this job waited.
func (s *serviceImpl) retireBatch(ctx context.Context, ids []int64, cutoff time.Time) error {
	var removalErr error
	err := dao.Model.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var locked []*entity.Model
		if err := dao.Model.Ctx(ctx).Fields("id").WhereIn("id", ids).OrderAsc("id").LockUpdateSkipLocked().Scan(&locked); err != nil {
			return domain.Database(err)
		}
		if len(locked) == 0 {
			return nil
		}
		ids = make([]int64, 0, len(ids))
		for _, r := range locked {
			ids = append(ids, r.Id)
		}
		links := dao.OrderItem.Ctx(ctx).Fields("order_id").WhereIn("model_id", ids)
		var orders []*entity.Order
		if err := dao.Order.Ctx(ctx).Fields("id").WhereIn("id", links).OrderAsc("id").LockUpdate().Scan(&orders); err != nil {
			return domain.Database(err)
		}
		var rows []*entity.Model
		if err := inactiveModels(ctx, cutoff).Fields("id,customer_id,sha256,archive_storage_path").WhereIn("id", ids).Scan(&rows); err != nil {
			return domain.Database(err)
		}
		if len(rows) == 0 {
			return nil
		}
		ids = make([]int64, 0, len(ids))
		for _, r := range rows {
			if !ownedArchive(r) {
				return domain.Conflict()
			}
			ids = append(ids, r.Id)
		}
		if err := endUnpaid(ctx, ids); err != nil {
			return err
		}
		// Pending payments now have an immediate deadline. The normal expiry worker
		// will reconcile the gateway and transition them before a later cleanup.
		pending := dao.OrderItem.Ctx(ctx).As("i").Fields("i.model_id").InnerJoin(dao.Order.Table()+" o", "o.id = i.order_id").WhereIn("i.model_id", ids).WhereIn("o.status", []domain.Status{domain.PendingPayment, domain.PendingPainting})
		var held []*entity.OrderItem
		if err := pending.Scan(&held); err != nil {
			return domain.Database(err)
		}
		blocked := make(map[int64]bool, len(held))
		for _, item := range held {
			blocked[item.ModelId] = true
		}
		paths := make([]string, 0, len(rows))
		ids = make([]int64, 0, len(ids))
		for _, r := range rows {
			if !blocked[r.Id] {
				paths = append(paths, r.ArchiveStoragePath)
				ids = append(ids, r.Id)
			}
		}
		if len(ids) == 0 {
			return nil
		}
		// DeleteMany can fail after deleting a prefix. Reconcile only confirmed
		// missing paths, retaining all other identifiers for the next host tick.
		removalErr = s.storage.DeleteMany(ctx, storagecap.DeleteManyInput{Paths: paths})
		if removalErr != nil {
			info, err := s.storage.BatchStat(ctx, storagecap.BatchStatInput{Paths: paths})
			if err != nil || info == nil {
				return domain.Unavailable(err)
			}
			missing := make(map[string]bool, len(info.MissingPaths))
			for _, key := range info.MissingPaths {
				missing[key] = true
			}
			retired := make([]int64, 0, len(ids))
			for i, key := range paths {
				if missing[key] {
					retired = append(retired, ids[i])
				}
			}
			if len(retired) == 0 {
				return nil
			}
			ids = retired
		}
		if _, err := dao.Model.Ctx(ctx).WhereIn("id", ids).Data(retiredArchive{Model: do.Model{ArchiveStoragePath: gdb.Raw("NULL"), Version: gdb.Raw("version + 1")}, ArchivedAt: gdb.Raw("NULL")}).Update(); err != nil {
			return domain.Database(err)
		}
		return nil
	})
	return errors.Join(err, removalErr)
}

// ownedArchive validates the exact customer and digest, even after a corrected extension.
func ownedArchive(row *entity.Model) bool {
	hash, err := hex.DecodeString(row.Sha256)
	if err != nil || len(hash) != 32 || row.CustomerId <= 0 {
		return false
	}
	prefix := fmt.Sprintf("models/%d/%s/source.", row.CustomerId, row.Sha256)
	ext, ok := strings.CutPrefix(row.ArchiveStoragePath, prefix)
	return ok && (geometry.ValidFormat(ext) || ext == "obj" || ext == "3mf")
}

// endUnpaid closes unquoted work and shortens payable deadlines under the order locks.
// No remote calls are made inside the transaction.
func endUnpaid(ctx context.Context, ids []int64) error {
	now := time.Now().UTC()
	linked := dao.OrderItem.Ctx(ctx).Fields("order_id").WhereIn("model_id", ids)
	unpaid := dao.Order.Ctx(ctx).WhereIn("id", linked).WhereNull("paid_at").Where("paid_amount_fen", 0)
	if _, err := unpaid.Clone().Where("status", domain.PendingPayment).Where("(payment_expires_at IS NULL OR payment_expires_at > ?)", now).Data(do.Order{PaymentExpiresAt: &now, Version: gdb.Raw("version + 1")}).Update(); err != nil {
		return domain.Database(err)
	}
	painting := unpaid.Where("status", domain.PendingPainting)
	var quotes []*entity.Order
	if err := painting.Clone().Fields("id").Scan(&quotes); err != nil {
		return domain.Database(err)
	}
	if len(quotes) == 0 {
		return nil
	}
	if _, err := painting.Data(do.Order{Status: domain.Cancelled, CancelledAt: &now, Version: gdb.Raw("version + 1")}).Update(); err != nil {
		return domain.Database(err)
	}
	events := make([]do.OrderEvent, 0, len(quotes))
	for _, o := range quotes {
		events = append(events, do.OrderEvent{OrderId: o.Id, EventKey: "model_retention", EventType: domain.EventCancelled, FromStatus: domain.PendingPainting, ToStatus: domain.Cancelled, ActorType: domain.ActorSystem, Note: "模型已超过保留期，请重新上传后下单"})
	}
	if _, err := dao.OrderEvent.Ctx(ctx).Data(events).Insert(); err != nil {
		return domain.Database(err)
	}
	return nil
}
