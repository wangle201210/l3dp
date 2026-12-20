// This file exercises committed-task selection, routing, failed-recipient retries and safe message projections.
// Tests run in an isolated PostgreSQL transaction and never contact the real official account.

package staffalert

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/cachecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/integration"
)

// deliveryCache is scoped to this test and models the host's per-key value limit.
type deliveryCache struct {
	cachecap.Service
	saved map[string]string
}

func (c *deliveryCache) Get(_ context.Context, ns, key string) (*cachecap.CacheItem, bool, error) {
	v, ok := c.saved[ns+key]
	return &cachecap.CacheItem{Value: v}, ok, nil
}
func (c *deliveryCache) Set(_ context.Context, ns, key, value string, ttl time.Duration) (*cachecap.CacheItem, error) {
	if len(value) > 4096 || ttl < lookback {
		return nil, domain.Invalid()
	}
	c.saved[ns+key] = value
	return &cachecap.CacheItem{Value: value}, nil
}

// offlineWechat can inject a provider rejection for one recipient and records only synthetic messages.
type offlineWechat struct {
	integration.Service
	messages []integration.WechatTemplateMessage
	failed   string
	code     int
}

func (w *offlineWechat) SendWechatTemplate(_ context.Context, in integration.WechatTemplateMessage) (int, error) {
	w.messages = append(w.messages, in)
	if in.OpenID == w.failed && in.Data["thing1"] == "待上色报价" {
		w.failed = ""
		return w.code, domain.Unavailable(nil)
	}
	return 0, nil
}

// TestDispatch verifies that the four independently routed tasks cannot generate extra inquiry messages.
func TestDispatch(t *testing.T) {
	link := os.Getenv("L3DP_TEST_DATABASE")
	if link == "" {
		link = "pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp_test?sslmode=disable"
	}
	original := slices.Clone(gdb.GetConfig("default"))
	t.Cleanup(func() {
		if err := gdb.SetConfigGroup("default", original); err != nil {
			t.Error(err)
		}
	})
	if err := gdb.SetConfigGroup("default", gdb.ConfigGroup{{Link: link}}); err != nil {
		t.Fatal(err)
	}
	svc, store, _ := configService()
	config := enabledConfig()
	config.Version = 1
	config.EnabledSince = time.Now().Add(-time.Second).UnixMilli()
	config.Rules[0].Recipients = append(config.Rules[0].Recipients, config.Staff[1].OpenID)
	config.Rules[1].Fields["amount2"] = "amount"
	for _, r := range config.Rules {
		r.Fields["character_string3"] = "reference"
	}
	sink := &offlineWechat{failed: config.Staff[1].OpenID}
	svc.remote = sink
	svc.cache = &deliveryCache{saved: make(map[string]string)}
	save := func() {
		b, err := json.Marshal(config)
		if err != nil {
			t.Fatal(err)
		}
		store.value = string(b)
	}
	save()
	rollback := gerror.New("rollback worker tests")
	err := dao.Customer.Transaction(t.Context(), func(ctx context.Context, _ gdb.TX) error {
		t.Run("independent routes", func(t *testing.T) {
			code, err := domain.Number("A")
			if err != nil {
				t.Fatal(err)
			}
			customer, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: code}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC()
			createOrder := func(status domain.Status, at time.Time) int64 {
				t.Helper()
				number, e := domain.Number("O")
				if e != nil {
					t.Fatal(e)
				}
				data := do.Order{OrderNo: number, CustomerId: customer, Status: status, GoodsAmountFen: 2381, TotalAmountFen: 2381, ReceiverSnapshot: "{}", RequestHash: strings.Repeat("a", 64), IdempotencyKey: number, Remark: "secret customer content"}
				if status == domain.PendingPainting {
					data.Painting = true
				}
				if status == domain.PendingReview {
					data.PaidAt = &at
					data.PaidAmountFen = 2381
					data.PaidGoodsAmountFen = 2381
				}
				id, e := dao.Order.Ctx(ctx).Data(data).InsertAndGetId()
				if e != nil {
					t.Fatal(e)
				}
				return id
			}
			createOrder(domain.PendingPayment, now)
			createOrder(domain.PendingPainting, now)
			paid := createOrder(domain.PendingReview, now)
			createOrder(domain.PendingReview, now.Add(-time.Minute))
			for i, reprint := range []bool{false, true, false} {
				number, e := domain.Number("T")
				if e != nil {
					t.Fatal(e)
				}
				data := do.ServiceTicket{TicketNo: number, CustomerId: customer, Title: "secret customer content", Kind: "consultation", LastCustomerMessageId: 22}
				if reprint {
					data.AfterSaleType = domain.AfterSaleReprint
					data.Kind = "after_sale"
					data.OrderId = paid
					data.AfterSaleState = domain.AfterSalePending
					data.AfterSaleItems = `[{"quantity":1}]`
				}
				ticket, e := dao.ServiceTicket.Ctx(ctx).Data(data).InsertAndGetId()
				if e != nil {
					t.Fatal(e)
				}
				if i == 2 {
					// Replying does not automatically move an ordinary ticket out of open status.
					reply := do.ServiceMessage{TicketId: ticket, SenderType: "operator", OperatorId: "101", Content: "已答复", ClientMessageKey: number}
					if _, e = dao.ServiceMessage.Ctx(ctx).Data(reply).Insert(); e != nil {
						t.Fatal(e)
					}
				}
			}
			if err = svc.Dispatch(ctx); err == nil {
				t.Fatal("temporary failure not reported")
			}
			if len(sink.messages) != 5 {
				t.Fatalf("expected 5 sends, got %+v", sink.messages)
			}
			ids := map[string]bool{}
			var retry string
			for _, msg := range sink.messages {
				if ids[msg.ClientMessageID] || msg.ClientMessageID == "" || msg.TemplateID != "task-template" {
					t.Fatal("unstable routing identity")
				}
				ids[msg.ClientMessageID] = true
				for _, v := range msg.Data {
					if strings.Contains(v, "secret") {
						t.Fatal("customer text leaked")
					}
				}
				target := config.Staff[1].OpenID
				switch msg.Data["thing1"] {
				case "待上色报价":
					if msg.OpenID == target {
						retry = msg.ClientMessageID
					}
					continue
				case "新客服咨询":
					target = config.Staff[0].OpenID
				case "受损件补印申请":
				case "支付成功待审图":
					if msg.Data["amount2"] != "23.81元" {
						t.Fatal(msg.Data)
					}
				default:
					t.Fatal(msg.Data)
				}
				if msg.OpenID != target {
					t.Fatal("wrong recipient")
				}
			}
			// A non-routing edit and reordering staff must retain both retry and receipt state.
			config.Staff[0].Name = "张先生"
			slices.Reverse(config.Rules[0].Recipients)
			if config, err = svc.Update(ctx, config); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err = svc.Dispatch(ctx); err != nil {
					t.Fatal(err)
				}
			}
			if len(sink.messages) != 6 || retry == "" || sink.messages[5].ClientMessageID != retry {
				t.Fatal("successful recipients resent or retry changed identity")
			}
			// This payment has not been seen by any scan. The rename must not move its cutoff.
			createOrder(domain.PendingReview, now)
			config.Staff[0].Name = "张老师"
			if config, err = svc.Update(ctx, config); err != nil {
				t.Fatal(err)
			}
			if err = svc.Dispatch(ctx); err != nil || len(sink.messages) != 7 || sink.messages[6].Data["thing1"] != "支付成功待审图" {
				t.Fatal("unrelated edit suppressed a pending reminder", err)
			}
			for i := range config.Rules {
				config.Rules[i].Enabled = false
			}
			if _, err = svc.Update(ctx, config); err != nil {
				t.Fatal(err)
			}
			createOrder(domain.PendingReview, time.Now().UTC())
			if err = svc.Dispatch(ctx); err != nil || len(sink.messages) != 7 {
				t.Fatal("disabled rules still sent")
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}

// intermittentWechat simulates both a failed recipient and a deadline exhausted by the first call.
type intermittentWechat struct {
	integration.Service
	failing  string
	accepted map[string]int
	cancel   context.CancelFunc
}

func (w *intermittentWechat) SendWechatTemplate(_ context.Context, msg integration.WechatTemplateMessage) (int, error) {
	if msg.OpenID == w.failing {
		if w.cancel != nil {
			w.cancel()
			w.cancel = nil
		}
		return 0, domain.Unavailable(nil)
	}
	w.accepted[msg.ClientMessageID]++
	return 0, nil
}

// TestDispatchContinuation exercises both time and count exhaustion with a permanently failing first recipient.
func TestDispatchContinuation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var (
		cfg   = enabledConfig()
		rule  = cfg.Rules[0]
		rows  = make([]work, 21)
		sink  = &intermittentWechat{failing: cfg.Staff[0].OpenID, accepted: make(map[string]int), cancel: cancel}
		svc   = &serviceImpl{remote: sink}
		prior deliveryState
	)
	rule.Recipients = append(rule.Recipients, cfg.Staff[1].OpenID)
	since := map[string]int64{rule.Recipients[0]: 1, rule.Recipients[1]: 2}
	for i := range rows {
		rows[i] = work{id: int64(i + 1), at: time.Unix(0, 2)}
	}
	for round := range 4 {
		next, start := prior.resume(rows, rule, since)
		svc.sendBatch(ctx, rows, rule, since, &next, start)
		if round == 0 {
			if len(sink.accepted) != 0 || next.LastID != rows[0].id || next.LastRoute != next.Routes[0] {
				t.Fatal("lost progress when all attempts timed out")
			}
			ctx = t.Context()
		}
		prior = next
	}
	if len(sink.accepted) != len(rows) {
		t.Fatalf("healthy recipient missed work: %d of %d", len(sink.accepted), len(rows))
	}
	for _, count := range sink.accepted {
		if count != 1 {
			t.Fatal("resent after success")
		}
	}
}

// TestDispatchTemplateReplacement simulates a template removed between two sends.
// Only that rejection is released on replacement, even if recipients are reordered.
func TestDispatchTemplateReplacement(t *testing.T) {
	var (
		cfg      = enabledConfig()
		rule     = cfg.Rules[0]
		rejected = cfg.Staff[1].OpenID
		since    = map[string]int64{cfg.Staff[0].OpenID: 1, rejected: 1}
		rows     = []work{{id: 1, at: time.Unix(0, 2)}}
		sink     = &offlineWechat{failed: rejected, code: 40037}
		svc      = &serviceImpl{remote: sink}
		prior    deliveryState
	)
	rule.Recipients = append(rule.Recipients, rejected)
	run := func() {
		t.Helper()
		next, start := prior.resume(rows, rule, since)
		svc.sendBatch(t.Context(), rows, rule, since, &next, start)
		raw, err := json.Marshal(next)
		if err != nil {
			t.Fatal(err)
		}
		prior = deliveryState{}
		if err = json.Unmarshal(raw, &prior); err != nil {
			t.Fatal(err)
		}
	}
	run()
	slices.Reverse(rule.Recipients)
	run()
	if len(sink.messages) != 2 || sink.messages[1].OpenID != rejected {
		t.Fatal("retried the rejected template or lost a recipient")
	}
	rule.TemplateID = "replacement"
	run()
	run()
	if len(sink.messages) != 3 || sink.messages[2].TemplateID != rule.TemplateID ||
		sink.messages[2].OpenID != rejected || sink.messages[2].ClientMessageID != sink.messages[1].ClientMessageID {
		t.Fatalf("expected exactly one retry to the rejected recipient, got %d total sends", len(sink.messages))
	}
}

// TestDispatchCutoff protects new routes from earlier work, including changes within the same millisecond.
func TestDispatchCutoff(t *testing.T) {
	var (
		cfg  = enabledConfig()
		rule = cfg.Rules[0]
		rows = []work{{id: 1, at: time.Unix(0, 2)}}
		sink = &offlineWechat{}
		svc  = &serviceImpl{remote: sink}
	)
	rule.Recipients = append(rule.Recipients, cfg.Staff[1].OpenID)
	since := map[string]int64{rule.Recipients[0]: 1, rule.Recipients[1]: 3}
	state, start := (deliveryState{}).resume(rows, rule, since)
	svc.sendBatch(t.Context(), rows, rule, since, &state, start)
	if len(sink.messages) != 1 || sink.messages[0].OpenID != rule.Recipients[0] {
		t.Fatal("backfilled work to a new recipient or dropped a continuous recipient")
	}
}

// TestDeliveryStateCapacity uses maximum IDs, maxStaff and scanLimit to enforce the host's per-key size limit.
func TestDeliveryStateCapacity(t *testing.T) {
	var (
		rows  = make([]work, scanLimit)
		rule  = Rule{Recipients: make([]string, maxStaff)}
		since = make(map[string]int64)
	)
	for i := range rule.Recipients {
		rule.Recipients[i] = strings.Repeat("x", 32) + string(rune('a'+i))
		since[rule.Recipients[i]] = 1
	}
	for i := range rows {
		rows[i].id = 9223372036854775807 - int64(i)
	}
	state, _ := (deliveryState{}).resume(rows, rule, since)
	for _, row := range rows {
		state.Outcomes[row.id] = ((1 << maxStaff) - 1) << maxStaff
	}
	state.LastID = rows[0].id
	state.LastRoute = state.Routes[0]
	data, err := json.Marshal(state)
	if err != nil || len(data) > 4096 || strings.Contains(string(data), "xxxxxxxx") {
		t.Fatalf("invalid receipt cache payload: bytes=%d, error=%v", len(data), err)
	}
}

// TestNewOrderTemplate keeps payment eligibility on the payment clock while showing the original submission.
func TestNewOrderTemplate(t *testing.T) {
	const content = "订单号:{{character_string2.DATA}}\n订单类型:{{thing3.DATA}}\n下单时间:{{time6.DATA}}\n"
	fields := parseFields(content)
	if len(fields) != 3 {
		t.Fatal("unrecognized template fields")
	}
	submitted := time.Date(2026, 12, 20, 2, 15, 0, 0, time.UTC)
	for kind, name := range map[Kind]string{Paid: "支付成功待审图", Painting: "待上色报价", Consultation: "新客服咨询", Reprint: "受损件补印申请"} {
		rule := Rule{Kind: kind, TemplateID: "order-notice", Fields: map[string]string{"character_string2": "reference", "thing3": "task", "time6": "submittedAt"}}
		for _, field := range fields {
			if !allowedMapping(kind, field.Key, rule.Fields[field.Key]) {
				t.Fatal("mapping rejected", kind, field.Key)
			}
		}
		msg := templateMessage(rule, work{id: 42, reference: "B123", at: submitted.Add(time.Hour), submittedAt: submitted}, "employee")
		if len(msg.Data) != 3 || msg.Data["character_string2"] != "B123" || msg.Data["thing3"] != name || msg.Data["time6"] != "2026年12月20日 10:15" {
			t.Fatal("incorrect template projection", kind, msg.Data)
		}
	}
}
