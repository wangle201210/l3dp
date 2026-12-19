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

// offlineWechat rejects a single recipient once and records only synthetic messages.
type offlineWechat struct {
	integration.Service
	messages []integration.WechatTemplateMessage
	failed   string
}

func (w *offlineWechat) SendWechatTemplate(_ context.Context, in integration.WechatTemplateMessage) (int, error) {
	w.messages = append(w.messages, in)
	if in.OpenID == w.failed && in.Data["thing1"] == "待上色报价" {
		w.failed = ""
		return 0, domain.Unavailable(nil)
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
			for _, reprint := range []bool{false, true} {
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
				if _, e = dao.ServiceTicket.Ctx(ctx).Data(data).Insert(); e != nil {
					t.Fatal(e)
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
			for range 2 {
				if err = svc.Dispatch(ctx); err != nil {
					t.Fatal(err)
				}
			}
			if len(sink.messages) != 6 || retry == "" || sink.messages[5].ClientMessageID != retry {
				t.Fatal("successful recipients resent or retry changed identity")
			}
			for i := range config.Rules {
				config.Rules[i].Enabled = false
			}
			config.Version++
			save()
			createOrder(domain.PendingReview, now)
			if err = svc.Dispatch(ctx); err != nil || len(sink.messages) != 6 {
				t.Fatal("disabled rules still sent")
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
