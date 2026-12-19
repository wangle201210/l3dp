// This file dispatches short-lived work reminders from committed, indexed task projections.
// A missing receipt cache is safe: WeChat deduplicates the same recipient/client_msg_id
// for ten minutes, longer than the entire local retry window.

package staffalert

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"lina-core/pkg/logger"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/support"
)

// A short overlap tolerates transaction latency and restarts without backfilling historical traffic.
const (
	lookback         = 8 * time.Minute
	scanLimit        = 100
	dispatchLock     = configLockName
	receiptNamespace = "wechat-staff-sent"
)

// work is a minimal projection; free-form customer fields never enter template rendering.
type work struct {
	id        int64
	reference string
	at        time.Time
	amount    int64
}

// Dispatch is registered once through the host scheduler. One failed WeChat call
// cannot block order/payment work or leave a business transaction open.
func (s *serviceImpl) Dispatch(parent context.Context) error {
	if s.appID == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	cfg, err := s.load(ctx)
	if err != nil {
		return err
	}
	var enabled []Rule
	for _, rule := range cfg.Rules {
		if rule.Enabled {
			enabled = append(enabled, rule)
		}
	}
	if len(enabled) == 0 {
		return nil
	}
	lease, err := s.locks.Acquire(ctx, lockcap.AcquireInput{Name: dispatchLock, Lease: 30 * time.Second})
	if err != nil {
		return domain.Unavailable(err)
	}
	if lease == nil || !lease.Acquired || lease.Ticket == "" {
		return nil
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer stop()
		if err := s.locks.Release(cleanup, lockcap.ReleaseInput{Name: dispatchLock, Ticket: lease.Ticket}); err != nil {
			logger.Warningf(ctx, "l3dp staff alert lock release failed")
		}
	}()
	// The same lease protects settings publication. Recheck the revision under
	// the lease so removed staff cannot receive new sends after a successful save.
	current, err := s.load(ctx)
	if err != nil {
		return err
	}
	if current.Version != cfg.Version {
		return nil
	}
	// Rotate which category starts first when an external outage consumes the time budget.
	now := time.Now().UTC()
	var failures []error
	for i := range enabled {
		if ctx.Err() != nil {
			return domain.Unavailable(ctx.Err())
		}
		rule := enabled[(i+int(now.Unix()/15))%len(enabled)]
		if err := s.dispatchRule(ctx, cfg, rule, now); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// recentWork uses the first accepted payment time, never payment attempts or a late duplicate.
// A customer follow-up updates an existing ticket, not its original creation clock.
func recentWork(ctx context.Context, kind Kind, from, to time.Time) ([]work, error) {
	result := make([]work, 0)
	switch kind {
	case Painting, Paid:
		var rows []entity.Order
		column, status := "created_at", domain.PendingPainting
		if kind == Paid {
			column, status = "paid_at", domain.PendingReview
		}
		if err := dao.Order.Ctx(ctx).Fields("id,order_no,created_at,paid_at,paid_amount_fen").Where(do.Order{Status: status}).
			WhereGTE(column, from).WhereLTE(column, to).OrderDesc(column).OrderDesc("id").Limit(scanLimit).Scan(&rows); err != nil {
			return nil, domain.Database(err)
		}
		for _, row := range rows {
			at := row.CreatedAt
			if kind == Paid {
				at = row.PaidAt
			}
			if at != nil {
				result = append(result, work{row.Id, row.OrderNo, *at, row.PaidAmountFen})
			}
		}
	case Consultation, Reprint:
		var rows []entity.ServiceTicket
		q := dao.ServiceTicket.Ctx(ctx).Fields("id,ticket_no,created_at").Where(do.ServiceTicket{Status: support.Open}).
			WhereGT("last_customer_message_id", 0).WhereGTE("created_at", from).WhereLTE("created_at", to)
		if kind == Reprint {
			q = q.Where(do.ServiceTicket{AfterSaleType: domain.AfterSaleReprint, AfterSaleState: domain.AfterSalePending})
		} else {
			q = q.Where("after_sale_type", "")
		}
		if err := q.OrderDesc("created_at").OrderDesc("id").Limit(scanLimit).Scan(&rows); err != nil {
			return nil, domain.Database(err)
		}
		for _, row := range rows {
			if row.CreatedAt != nil {
				result = append(result, work{row.Id, strings.TrimPrefix(row.TicketNo, "T"), *row.CreatedAt, 0})
			}
		}
	default:
		return nil, domain.Invalid()
	}
	return result, nil
}

// One bounded receipt map per category/revision. Its bits are specific to the
// recipient ordering in this revision. No OpenID, access token or message is cached.
type receipts map[int64]uint32

// dispatchRule retries only missing recipients. Stop using the old recipient list on a configuration change.
func (s *serviceImpl) dispatchRule(ctx context.Context, cfg Config, rule Rule, now time.Time) error {
	from := now.Add(-lookback)
	if since := time.UnixMilli(cfg.EnabledSince); since.After(from) {
		from = since
	}
	rows, err := recentWork(ctx, rule.Kind, from, now)
	if err != nil || len(rows) == 0 {
		return err
	}
	key := fmt.Sprintf("%s-%d-%d-%s", cfg.AppID, cfg.Version, cfg.EnabledSince, rule.Kind)
	item, found, err := s.cache.Get(ctx, receiptNamespace, key)
	if err != nil {
		return domain.Unavailable(err)
	}
	prior := make(receipts)
	if found && item != nil && json.Unmarshal([]byte(item.Value), &prior) != nil {
		return domain.Unavailable(nil)
	}
	next := make(receipts, len(rows))
	for _, row := range rows {
		if prior[row.id] != 0 {
			next[row.id] = prior[row.id]
		}
	}
	changed, failed := s.sendBatch(ctx, rows, rule, next)
	if changed {
		raw, e := json.Marshal(next)
		if e != nil {
			return domain.Unavailable(e)
		}
		save, stop := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer stop()
		if _, e = s.cache.Set(save, receiptNamespace, key, string(raw), lookback+time.Minute); e != nil {
			return domain.Unavailable(e)
		}
	}
	if failed || ctx.Err() != nil {
		return domain.Unavailable(ctx.Err())
	}
	return nil
}

// templateMessage uses only server-owned values and keeps order/ticket IDs in different deduplication domains.
func templateMessage(rule Rule, row work, recipient string) integration.WechatTemplateMessage {
	task, status := "新客服咨询", "待回复"
	switch rule.Kind {
	case Painting:
		task, status = "待上色报价", "待报价"
	case Paid:
		task, status = "支付成功待审图", "待审图"
	case Reprint:
		task, status = "受损件补印申请", "待审核"
	}
	values := map[string]string{
		"time":   row.at.In(time.FixedZone("CST", 8*3600)).Format("2006年01月02日 15:04"),
		"amount": fmt.Sprintf("%d.%02d元", row.amount/100, row.amount%100),
		"id":     strconv.FormatInt(row.id, 10), "reference": row.reference,
		"task": task, "status": status, "service": "3D打印",
	}
	data := make(map[string]string, len(rule.Fields))
	for key, field := range rule.Fields {
		data[key] = values[field]
	}
	hash := sha256.Sum256([]byte(fmt.Sprintf("l3dp/%s/%d/%s/%s", rule.Kind, row.id, row.reference, recipient)))
	return integration.WechatTemplateMessage{OpenID: recipient, TemplateID: rule.TemplateID, ClientMessageID: hex.EncodeToString(hash[:16]), Data: data}
}

// sendBatch bounds both the number of outgoing requests and the time spent on one category.
func (s *serviceImpl) sendBatch(ctx context.Context, rows []work, rule Rule, next receipts) (bool, bool) {
	changed, failed := false, false
	remaining := 20
	for _, row := range rows {
		if remaining <= 0 || ctx.Err() != nil {
			break
		}
		for index, recipient := range rule.Recipients {
			mask := uint32(1) << index
			if next[row.id]&mask != 0 {
				continue
			}
			if remaining <= 0 || ctx.Err() != nil {
				break
			}
			remaining--
			msg := templateMessage(rule, row, recipient)
			attempt, stop := context.WithTimeout(ctx, 4*time.Second)
			code, e := s.remote.SendWechatTemplate(attempt, msg)
			stop()
			if e != nil || code != 0 {
				failed = true
				logger.Warningf(ctx, "l3dp WeChat staff reminder failed kind=%s record=%d code=%d", rule.Kind, row.id, code)
				// Unknown outcomes and temporary failures use the same ID on the next tick.
				// Do not repeatedly send to an invalid or unsubscribed recipient.
				if code != 40003 && code != 43004 && code != 43101 && code != 40037 {
					continue
				}
			}
			next[row.id] |= mask
			changed = true
		}
	}
	return changed, failed
}
