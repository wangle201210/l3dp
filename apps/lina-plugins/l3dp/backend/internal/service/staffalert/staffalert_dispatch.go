// This file dispatches short-lived work reminders from committed, indexed task projections.
// A missing receipt cache is safe: WeChat deduplicates the same recipient/client_msg_id
// for ten minutes, longer than the entire local retry window.

package staffalert

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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
	lookback            = 8 * time.Minute
	scanLimit           = 100
	dispatchLock        = configLockName
	receiptNamespace    = "wechat-staff-sent"
	invalidTemplateCode = 40037
)

// work is a minimal projection; free-form customer fields never enter template rendering.
type work struct {
	id          int64
	reference   string
	at          time.Time // event clock for dispatch eligibility
	submittedAt time.Time // original order or ticket submission
	amount      int64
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
			if at != nil && row.CreatedAt != nil {
				result = append(result, work{id: row.Id, reference: row.OrderNo, at: *at, submittedAt: *row.CreatedAt, amount: row.PaidAmountFen})
			}
		}
	case Consultation, Reprint:
		var rows []entity.ServiceTicket
		q := dao.ServiceTicket.Ctx(ctx).Fields("id,ticket_no,created_at").Where(do.ServiceTicket{Status: support.Open}).
			WhereGT("last_customer_message_id", 0).WhereGTE("created_at", from).WhereLTE("created_at", to)
		if kind == Reprint {
			q = q.Where(do.ServiceTicket{AfterSaleType: domain.AfterSaleReprint, AfterSaleState: domain.AfterSalePending})
		} else {
			// Replies do not change ticket status. Only the original consultation
			// needs a template, subsequent messages use the conversation badge.
			replies := dao.ServiceMessage.Ctx(ctx).Fields("id").
				Where("ticket_id = " + dao.ServiceTicket.Table() + ".id").WhereNotNull("operator_id")
			q = q.Where("after_sale_type", "").WhereNotExists(replies)
		}
		if err := q.OrderDesc("created_at").OrderDesc("id").Limit(scanLimit).Scan(&rows); err != nil {
			return nil, domain.Database(err)
		}
		for _, row := range rows {
			if row.CreatedAt != nil {
				result = append(result, work{id: row.Id, reference: strings.TrimPrefix(row.TicketNo, "T"), at: *row.CreatedAt, submittedAt: *row.CreatedAt})
			}
		}
	default:
		return nil, domain.Invalid()
	}
	return result, nil
}

// Each mask stores terminal outcomes in the low maxStaff bits and template
// rejections in the next maxStaff bits. One mask per record keeps the 100 × 20
// receipt cache within 4096 bytes without storing identifiers or message content.
type deliveryState struct {
	Routes    []string
	Template  string
	Outcomes  map[int64]uint64 `json:"mask"`
	LastID    int64
	LastRoute string
}

// receiptDigest uses the same 96-bit identity budget for templates and staff routes.
func receiptDigest(value string) string {
	hash := sha256.Sum256([]byte(value))
	return base64.RawURLEncoding.EncodeToString(hash[:12])
}

// resume remaps receipt bits after edits by consent identity, never by position alone.
// Re-enabling a recipient starts a new route, independent of the prior subscription.
func (d deliveryState) resume(rows []work, rule Rule, since map[string]int64) (deliveryState, int) {
	next := deliveryState{Outcomes: make(map[int64]uint64, len(rows)), Template: receiptDigest(rule.TemplateID)}
	start := 0
	for index, id := range rule.Recipients {
		route := receiptDigest(fmt.Sprintf("%s/%d", id, since[id]))
		next.Routes = append(next.Routes, route)
		old := slices.Index(d.Routes, route)
		if old < 0 {
			continue
		}
		for i, row := range rows {
			mask := d.Outcomes[row.id]
			if mask&(1<<old) != 0 {
				next.Outcomes[row.id] |= 1 << index
			} else if d.Template == next.Template && mask&(1<<(maxStaff+old)) != 0 {
				next.Outcomes[row.id] |= 1 << (maxStaff + index)
			}
			if row.id == d.LastID && route == d.LastRoute {
				start = i*len(rule.Recipients) + index + 1
			}
		}
	}
	return next, start
}

// dispatchRule uses one cache key per official account and category across revisions.
func (s *serviceImpl) dispatchRule(ctx context.Context, cfg storedConfig, rule Rule, now time.Time) error {
	since := cfg.Since[rule.Kind]
	from := now
	for _, id := range rule.Recipients {
		start := time.Unix(0, since[id])
		if start.Before(from) {
			from = start
		}
	}
	if earliest := now.Add(-lookback); from.Before(earliest) {
		from = earliest
	}
	rows, err := recentWork(ctx, rule.Kind, from, now)
	if err != nil || len(rows) == 0 {
		return err
	}
	// The database limits the projection to recent work. Within it, give
	// older items closer to the end of the retry window the first chance.
	slices.Reverse(rows)
	key := fmt.Sprintf("%s-%s", cfg.AppID, rule.Kind)
	item, found, err := s.cache.Get(ctx, receiptNamespace, key)
	if err != nil {
		return domain.Unavailable(err)
	}
	var prior deliveryState
	if found && item != nil && json.Unmarshal([]byte(item.Value), &prior) != nil {
		return domain.Unavailable(nil)
	}
	next, start := prior.resume(rows, rule, since)
	failed := s.sendBatch(ctx, rows, rule, since, &next, start)
	if next.LastID != 0 {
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
	zone := time.FixedZone("CST", 8*3600)
	const layout = "2006年01月02日 15:04"
	values := map[string]string{
		"time":        row.at.In(zone).Format(layout),
		"submittedAt": row.submittedAt.In(zone).Format(layout),
		"amount":      fmt.Sprintf("%d.%02d元", row.amount/100, row.amount%100),
		"id":          strconv.FormatInt(row.id, 10), "reference": row.reference,
		"task": task, "status": status, "service": "3D打印",
	}
	data := make(map[string]string, len(rule.Fields))
	for key, field := range rule.Fields {
		data[key] = values[field]
	}
	hash := sha256.Sum256([]byte(fmt.Sprintf("l3dp/%s/%d/%s/%s", rule.Kind, row.id, row.reference, recipient)))
	return integration.WechatTemplateMessage{OpenID: recipient, TemplateID: rule.TemplateID, ClientMessageID: hex.EncodeToString(hash[:16]), Data: data}
}

// sendBatch makes one circular pass at most. A slow recipient cannot monopolize
// the next tick even if this one runs out of time before any successful delivery.
func (s *serviceImpl) sendBatch(ctx context.Context, rows []work, rule Rule, since map[string]int64, state *deliveryState, start int) bool {
	var (
		failed    bool
		remaining = 20
		width     = len(rule.Recipients)
		size      = len(rows) * width
	)
	for offset := range size {
		if remaining <= 0 || ctx.Err() != nil {
			break
		}
		pos := (start + offset) % size
		row, index := rows[pos/width], pos%width
		recipient := rule.Recipients[index]
		mask := uint64(1) << index
		if state.Outcomes[row.id]&(mask|mask<<maxStaff) != 0 || row.at.UnixNano() < since[recipient] {
			continue
		}
		remaining--
		state.LastID, state.LastRoute = row.id, state.Routes[index]
		msg := templateMessage(rule, row, recipient)
		attempt, stop := context.WithTimeout(ctx, 4*time.Second)
		code, e := s.remote.SendWechatTemplate(attempt, msg)
		stop()
		if e != nil || code != 0 {
			failed = true
			logger.Warningf(ctx, "l3dp WeChat staff reminder failed kind=%s record=%d code=%d", rule.Kind, row.id, code)
			// A template rejection ends only this binding. A new template
			// must not replay successes or permanent recipient rejections.
			if code == invalidTemplateCode {
				state.Outcomes[row.id] |= mask << maxStaff
				continue
			}
			if code != 40003 && code != 43004 && code != 43101 {
				continue
			}
		}
		state.Outcomes[row.id] |= mask
	}
	return failed
}
