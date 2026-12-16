// This file exercises post-commit payment closure and refund dispatch using isolated, explicitly removed test rows.

package integrationtest

import (
	"cmp"
	"context"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"lina-plugin-l3dp/backend/internal/service/ordering"
	"lina-plugin-l3dp/backend/internal/service/payment"
)

// heldRefund pauses the first submission until the independent recovery job has had a chance to run.
type heldRefund struct {
	integration.Service
	started chan integration.RefundRequest
	release chan struct{}
	calls   atomic.Int32
}

func (r *heldRefund) Refund(ctx context.Context, in integration.RefundRequest) (integration.RefundResult, error) {
	r.calls.Add(1)
	select {
	case r.started <- in:
	case <-ctx.Done():
		return integration.RefundResult{}, ctx.Err()
	}
	select {
	case <-r.release:
	case <-ctx.Done():
		return integration.RefundResult{}, ctx.Err()
	}
	return integration.RefundResult{Number: in.Number, PaymentNumber: in.PaymentNumber, AmountFen: in.AmountFen, State: string(domain.Success), RefundID: "verified-" + in.Number, RefundedAt: time.Now().UTC()}, nil
}

func (r *heldRefund) QueryRefund(context.Context, string) (integration.RefundResult, error) {
	r.calls.Add(1)
	return integration.RefundResult{}, domain.NotFound()
}

// committedPayment creates the minimum commercial rows visible to a separate worker connection.
func committedPayment(t *testing.T, paid bool) (transactionAccess, int64, string) {
	t.Helper()
	link := cmp.Or(os.Getenv("L3DP_TEST_DATABASE"), "pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp_test?sslmode=disable")
	original := slices.Clone(gdb.GetConfig("default"))
	requireNoError(t, gdb.SetConfigGroup("default", gdb.ConfigGroup{{Link: link}}))
	t.Cleanup(func() {
		if err := gdb.SetConfigGroup("default", original); err != nil {
			t.Error(err)
		}
	})
	ctx := t.Context()
	db, err := dao.Order.DB().GetValue(ctx, "SELECT current_database()")
	requireNoError(t, err)
	if name := db.String(); name != "l3dp_test" && !strings.HasPrefix(name, "l3dp_test_") {
		t.Fatal("requires an isolated l3dp test database")
	}
	code, err := domain.Number("T")
	requireNoError(t, err)
	var (
		actor = transactionAccess{user: "10001"}
		id    int64
		now   = time.Now().UTC()
	)
	err = dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var e error
		actor.customer, e = dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: code}).InsertAndGetId()
		if e != nil {
			return e
		}
		order := do.Order{OrderNo: code, CustomerId: actor.customer, Status: domain.PendingPayment, ReceiverSnapshot: "{}", IdempotencyKey: code, RequestHash: strings.Repeat("a", 64), GoodsAmountFen: 300, TotalAmountFen: 300}
		if paid {
			order.Status, order.PaidAmountFen, order.PaidGoodsAmountFen, order.PaidAt = domain.PendingReview, 300, 300, &now
		}
		id, e = dao.Order.Ctx(ctx).Data(order).InsertAndGetId()
		if e != nil {
			return e
		}
		if !paid {
			_, e = dao.Payment.Ctx(ctx).Data(do.Payment{PaymentNo: code, PrepayReference: code, Status: domain.Closed, OrderId: id, ClosedAt: &now, AmountFen: 300}).Insert()
			return e
		}
		if _, e = dao.Payment.Ctx(ctx).Data(do.Payment{PaymentNo: code, ProviderTradeNo: code, Status: domain.Success, OrderId: id, PaidAt: &now, AmountFen: 300}).Insert(); e != nil {
			return e
		}
		_, e = dao.OrderEvent.Ctx(ctx).Data(do.OrderEvent{OrderId: id, EventType: domain.EventPaid, EventKey: "paid:" + code, ActorType: domain.ActorSystem, ToStatus: domain.PendingReview}).Insert()
		return e
	})
	requireNoError(t, err)
	t.Cleanup(func() {
		clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		for _, m := range []*gdb.Model{
			dao.OrderEvent.Ctx(clean).Where(do.OrderEvent{OrderId: id}),
			dao.Refund.Ctx(clean).Where(do.Refund{OrderId: id}),
			dao.Payment.Ctx(clean).Where(do.Payment{OrderId: id}),
			dao.Order.Ctx(clean).Where(do.Order{Id: id}),
			dao.Customer.Ctx(clean).Where(do.Customer{Id: actor.customer}),
		} {
			if _, err := m.Delete(); err != nil {
				t.Error(err)
			}
		}
	})
	return actor, id, code
}

// committedClose observes the commercial receipt from the worker connection before closing.
type committedClose struct {
	gatewayRemote
	orderID int64
	closed  chan string
}

func (r *committedClose) ClosePayment(ctx context.Context, number string) error {
	committed, err := dao.Order.Ctx(ctx).Where(do.Order{Id: r.orderID, Status: domain.PendingReview, PaidAmountFen: 300}).Exist()
	if err != nil {
		return err
	}
	if !committed || gdb.TXFromCtx(ctx, dao.Order.Group()) != nil {
		return gerror.New("close ran before the receipt commit or inherited a transaction")
	}
	if err := r.gatewayRemote.ClosePayment(ctx, number); err != nil {
		return err
	}
	select {
	case r.closed <- number:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// TestCloseAfterCommit does not run the minute scanner. The receipt itself must wake the close.
func TestCloseAfterCommit(t *testing.T) {
	actor, id, first := committedPayment(t, false)
	var (
		ctx       = t.Context()
		second    = first + "-2"
		gatewayID = "gateway-" + second
		remote    = &committedClose{orderID: id, closed: make(chan string, 1)}
	)
	remote.payments = map[string]integration.PaymentResult{
		second: {Number: second, State: string(domain.Waiting), TransactionID: gatewayID, AmountFen: 300},
	}
	_, err := dao.Payment.Ctx(ctx).Data(do.Payment{PaymentNo: second, OrderId: id, PrepayReference: gatewayID, AmountFen: 300, Status: domain.Waiting}).Insert()
	requireNoError(t, err)
	svc, err := payment.New(actor, remote, orderactivity.New(), payment.Config{})
	requireNoError(t, err)
	request, cancel := context.WithTimeout(ctx, 3*time.Second)
	err = svc.ApplyPayment(request, integration.PaymentResult{Number: first, TransactionID: first, AmountFen: 300, State: string(domain.Success), PaidAt: time.Now().UTC()})
	cancel()
	requireNoError(t, err)
	deadline := time.After(3 * time.Second)
	select {
	case number := <-remote.closed:
		if number != second {
			t.Fatalf("closed %q instead of replacement %q", number, second)
		}
	case <-deadline:
		t.Fatal("receipt did not trigger a post-commit close")
	}
	for {
		closed, err := dao.Payment.Ctx(ctx).Where(do.Payment{OrderId: id, PaymentNo: second, Status: domain.Closed}).Exist()
		requireNoError(t, err)
		if closed {
			break
		}
		select {
		case <-deadline:
			t.Fatal("verified close was not committed")
		case <-time.After(10 * time.Millisecond):
		}
	}
	assertRows(t, dao.Payment.Ctx(ctx).Where(do.Payment{OrderId: id, PaymentNo: first, Status: domain.Success}), 1)
}

// TestRefundAfterCommit covers both entry points using a real commit instead of the rollback-only suite.
func TestRefundAfterCommit(t *testing.T) {
	for _, source := range []string{"customer", "rejected"} {
		t.Run(source, func(t *testing.T) {
			actor, id, code := committedPayment(t, true)
			ctx := t.Context()
			remote := &heldRefund{started: make(chan integration.RefundRequest, 2), release: make(chan struct{})}
			unblock := sync.OnceFunc(func() { close(remote.release) })
			t.Cleanup(unblock)
			activity := orderactivity.New()
			p, err := payment.New(actor, remote, activity, payment.Config{})
			requireNoError(t, err)
			o, err := ordering.New(actor, &transactionQuotes{}, activity, p, transactionUsers{}, transactionPictures{})
			requireNoError(t, err)
			request, cancel := context.WithTimeout(ctx, 3*time.Second)
			if source == "customer" {
				err = o.RequestRefund(request, id, "取消")
			} else {
				err = o.Review(request, id, 0, false, "驳回")
			}
			cancel()
			requireNoError(t, err)
			select {
			case sent := <-remote.started:
				if sent.AmountFen != 300 || sent.PaymentNumber != code {
					t.Fatalf("wrong refund: %+v", sent)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("no refund before the first scheduled scan")
			}
			requireNoError(t, o.RequestRefund(ctx, id, "重试"))
			// Scope the global scan to the real in-flight row on this connection.
			// The view disappears on rollback, or explicitly before returning the connection.
			err = dao.Refund.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
				db := dao.Refund.DB()
				if _, err := db.Exec(ctx, "CREATE TEMP VIEW plugin_l3dp_refund AS SELECT * FROM plugin_l3dp_refund WHERE order_id = "+strconv.FormatInt(id, 10)); err != nil {
					return err
				}
				orders, err := dao.Refund.Ctx(ctx).Fields("order_id").Limit(2).Array()
				if err != nil {
					return err
				}
				if len(orders) != 1 || orders[0].Int64() != id {
					return gerror.New("refund recovery scan must see only the in-flight order")
				}
				if err := p.ProcessRefunds(ctx, 50); err != nil {
					return err
				}
				_, err = db.Exec(ctx, "DROP VIEW pg_temp.plugin_l3dp_refund")
				return err
			})
			requireNoError(t, err)
			unblock()
			deadline := time.After(3 * time.Second)
			for {
				out, err := p.PlatformRefund(ctx, id)
				requireNoError(t, err)
				if out.Status == string(domain.Success) {
					break
				}
				select {
				case <-deadline:
					t.Fatal("accepted refund did not finish")
				case <-time.After(10 * time.Millisecond):
				}
			}
			if remote.calls.Load() != 1 {
				t.Fatalf("provider called %d times", remote.calls.Load())
			}
		})
	}
}
