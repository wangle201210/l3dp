// This file tests real PostgreSQL support workflows and denied cross-customer access in rollback-only fixtures.

package support

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/authcap/authz"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
)

// testContext uses the published host context projection without reaching into host internals.
type testContext struct{}

func (testContext) Current(ctx context.Context) bizctxcap.CurrentContext {
	actor := bizctxcap.CurrentFromContext(ctx)
	if actor.UserID > 0 && actor.Username == "" {
		actor.Username = "13800000000"
	}
	return actor
}

// testAuthorization keeps permission checks separate from the context projection, as the real host does.
type testAuthorization struct{ authz.Service }

func (testAuthorization) HasPermission(ctx context.Context, p authz.PermissionKey) (bool, error) {
	u := bizctxcap.CurrentFromContext(ctx)
	return u.IsSuperAdmin || slices.Contains(u.Permissions, string(p)), nil
}

// BatchHasPermissions mirrors host permission grants for customer identity exclusion.
func (s testAuthorization) BatchHasPermissions(ctx context.Context, keys []authz.PermissionKey) (map[authz.PermissionKey]bool, error) {
	out := make(map[authz.PermissionKey]bool, len(keys))
	for _, key := range keys {
		allowed, err := s.HasPermission(ctx, key)
		if err != nil {
			return nil, err
		}
		out[key] = allowed
	}
	return out, nil
}

// testUsers refuses assignment to an unknown or invisible host account.
type testUsers struct{ usercap.Service }

func (testUsers) EnsureVisible(_ context.Context, ids []usercap.UserID) error {
	for _, id := range ids {
		if id != "520003" && id != "520004" {
			return domain.NotFound()
		}
	}
	return nil
}

// identity derives a request actor while retaining the parent fixture's transaction context.
func identity(ctx context.Context, id int, permissions ...string) context.Context {
	return bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: id, DataScope: 1, Permissions: permissions})
}

// failingActivity proves business writes and an already incremented activity roll back together.
type failingActivity struct{ orderactivity.Service }

func (a failingActivity) Record(ctx context.Context, id int64) error {
	if err := a.Service.Record(ctx, id); err != nil {
		return err
	}
	return domain.Unavailable(nil)
}

// TestSupportLifecycle verifies consultation, after-sales, assignment, pagination, idempotency and immutable evaluations.
func TestSupportLifecycle(t *testing.T) {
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
	actor, err := access.New(testContext{}, testAuthorization{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(actor, testUsers{}, nil); err == nil {
		t.Fatal("missing activity dependency was accepted")
	}
	svc, err := New(actor, testUsers{}, orderactivity.New())
	if err != nil {
		t.Fatal(err)
	}
	rollback := gerror.New("rollback support fixture")
	err = dao.ServiceTicket.Transaction(t.Context(), func(ctx context.Context, _ gdb.TX) error {
		t.Run("workflow and scope", func(t *testing.T) {
			var (
				customer = identity(ctx, 520001)
				other    = identity(ctx, 520002)
				operator = identity(ctx, 520003, ReadPermission, WritePermission)
				merchant = identity(ctx, 520004, "l3dp:shop:view")
				readOnly = identity(ctx, 520005, ReadPermission)
			)
			cid, err := actor.Customer(customer)
			if err != nil {
				t.Fatal(err)
			}
			otherID, err := actor.Customer(other)
			if err != nil {
				t.Fatal(err)
			}
			factory, err := dao.Factory.Ctx(ctx).Data(do.Factory{Code: "support-test-factory", Name: "支持模块测试工厂", ContactName: "联系人", ContactPhone: "123", Address: "测试地址", Status: domain.Active}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC()
			completedOrder := func(owner int64, key string) int64 {
				id, err := dao.Order.Ctx(ctx).Data(do.Order{OrderNo: key, CustomerId: owner, FactoryId: factory, AssignedAt: &now, ProductionStartedAt: &now, ProductionFinishedAt: &now, Status: domain.Completed, ReviewStatus: domain.ReviewApproved, ReviewedBy: "520003", ReviewedAt: &now, ReceiverSnapshot: "{}", GoodsAmountFen: 10000, TotalAmountFen: 10000, PaidAmountFen: 10000, PaidGoodsAmountFen: 10000, PaidAt: &now, CompletedAt: &now, IdempotencyKey: key, RequestHash: strings.Repeat("a", 64)}).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				return id
			}
			ownedOrder := completedOrder(cid, "support-owned-order")
			otherOrder := completedOrder(otherID, "support-other-order")
			assertActivity := func(id, want int64) {
				t.Helper()
				var row *entity.Order
				if err := dao.Order.Ctx(ctx).Where(do.Order{Id: id}).Scan(&row); err != nil || row == nil {
					t.Fatalf("read order activity: %+v %v", row, err)
				}
				if row.CustomerActivityVersion != want || row.Version != 0 {
					t.Fatalf("support activity changed commercial version or wrong unread version: %+v want=%d", row, want)
				}
			}
			pendingOrder, err := dao.Order.Ctx(ctx).Data(do.Order{OrderNo: "support-pending", CustomerId: cid, ReceiverSnapshot: "{}", GoodsAmountFen: 10000, TotalAmountFen: 10000, IdempotencyKey: "support-pending", RequestHash: strings.Repeat("b", 64)}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			baseline, err := svc.UnreadTicket(operator, Query{})
			if err != nil {
				t.Fatal(err)
			}
			first := MessageInput{Content: "请问材料如何选择？", ClientMessageKey: "initial"}
			ticket, err := svc.Create(customer, CreateInput{Kind: Consultation, Title: "材料咨询", MessageInput: first})
			if err != nil {
				t.Fatal(err)
			}
			initial, err := svc.UnreadTicket(operator, Query{})
			if err != nil || initial.TicketID != ticket || initial.MessageID <= 0 {
				t.Fatalf("initial consultation not visible: %+v %v", initial, err)
			}
			for _, denied := range []context.Context{merchant, customer, identity(ctx, 520006, "l3dp:orders:read")} {
				if _, err := svc.UnreadTicket(denied, Query{Page: 1, PageSize: 10}); err == nil {
					t.Fatal("unread tickets leaked outside support")
				}
				if err := svc.MarkTicketRead(denied, ticket, initial.MessageID); err == nil {
					t.Fatal("unauthorized read")
				}
			}
			if _, err = svc.Create(customer, CreateInput{Kind: Consultation, Title: "空消息不能留下工单", MessageInput: MessageInput{Content: " \t\n", ClientMessageKey: "atomic-create"}}); err == nil {
				t.Fatal("blank initial message accepted")
			}
			createdCases, err := svc.CustomerTickets(customer, Query{Page: 1, PageSize: 20})
			if err != nil || createdCases.Total != 1 {
				t.Fatalf("failed first message left an orphan ticket: %+v %v", createdCases, err)
			}
			if _, err = svc.Create(customer, CreateInput{Kind: AfterSale, Title: "缺订单", MessageInput: first}); err == nil {
				t.Fatal("after-sales without order accepted")
			}
			if _, err = svc.Create(customer, CreateInput{Kind: AfterSale, OrderID: otherOrder, Title: "他人订单", MessageInput: first}); err == nil {
				t.Fatal("cross-customer after-sales accepted")
			}
			assertActivity(ownedOrder, 0)
			assertActivity(otherOrder, 0)
			linked := CreateInput{Kind: AfterSale, OrderID: ownedOrder, Title: "本人售后", MessageInput: MessageInput{Content: "请确认生产进度", ClientMessageKey: "linked-ticket"}}
			linkedTicket, err := svc.Create(customer, linked)
			if err != nil {
				t.Fatal(err)
			}
			if retry, err := svc.Create(customer, linked); err != nil || retry != linkedTicket {
				t.Fatalf("lost response retry changed the ticket: %d %v", retry, err)
			}
			for _, change := range []func(*CreateInput){
				func(in *CreateInput) { in.OrderID = pendingOrder },
				func(in *CreateInput) { in.Kind = Consultation },
				func(in *CreateInput) { in.Title = "改动标题" },
				func(in *CreateInput) { in.Content = "改动正文" },
			} {
				changed := linked
				change(&changed)
				if _, err = svc.Create(customer, changed); err == nil {
					t.Fatalf("changed ticket accepted for the same retry key: %+v", changed)
				}
			}
			if count, err := dao.ServiceMessage.Ctx(ctx).Where(do.ServiceMessage{TicketId: linkedTicket}).Count(); err != nil || count != 1 {
				t.Fatalf("ticket replay created duplicate messages: %d %v", count, err)
			}
			assertActivity(ownedOrder, 1)
			linkedMessage := MessageInput{Content: "关联订单的客户补充", ClientMessageKey: "linked-new"}
			linkedID, err := svc.CustomerSend(customer, linkedTicket, linkedMessage)
			if err != nil {
				t.Fatal(err)
			}
			if retry, err := svc.CustomerSend(customer, linkedTicket, linkedMessage); err != nil || retry != linkedID {
				t.Fatalf("linked message replay changed identity: %d %v", retry, err)
			}
			if _, err := svc.CustomerSend(other, linkedTicket, linkedMessage); err == nil {
				t.Fatal("foreign linked message accepted")
			}
			if _, err := svc.PlatformSend(operator, linkedTicket, MessageInput{Content: "平台回复不是客户活动", ClientMessageKey: "operator-linked"}); err != nil {
				t.Fatal(err)
			}
			assertActivity(ownedOrder, 2)
			broken, err := New(actor, testUsers{}, failingActivity{Service: orderactivity.New()})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := broken.CustomerSend(customer, linkedTicket, MessageInput{Content: "必须回滚", ClientMessageKey: "rollback-send"}); err == nil {
				t.Fatal("activity failure did not reject message")
			}
			if _, err := broken.Create(customer, CreateInput{Kind: Consultation, OrderID: ownedOrder, Title: "必须整体回滚", MessageInput: MessageInput{Content: "必须整体回滚", ClientMessageKey: "rollback-create"}}); err == nil {
				t.Fatal("activity failure did not reject initial ticket")
			}
			if _, err := broken.Review(customer, ownedOrder, ReviewInput{Score: 4, Content: "必须回滚"}); err == nil {
				t.Fatal("activity failure did not reject review")
			}
			assertActivity(ownedOrder, 2)
			if count, err := dao.ServiceMessage.Ctx(ctx).Where(do.ServiceMessage{TicketId: linkedTicket}).Count(); err != nil || count != 3 {
				t.Fatalf("failed customer activity left a message: %d %v", count, err)
			}
			if count, err := dao.OrderReview.Ctx(ctx).Where(do.OrderReview{OrderId: ownedOrder}).Count(); err != nil || count != 0 {
				t.Fatalf("failed customer activity left a review: %d %v", count, err)
			}
			if latest, err := svc.UnreadTicket(operator, Query{}); err != nil || latest.TicketID != linkedTicket || latest.MessageID != linkedID {
				t.Fatalf("replays, rollback or operator reply changed attention: %+v %v", latest, err)
			}
			for _, q := range []Query{{Page: 0, PageSize: 1}, {Page: 1, PageSize: -1}, {Page: 1, PageSize: 101}} {
				if _, err := svc.UnreadTicket(operator, q); err == nil {
					t.Fatal("invalid page accepted")
				}
			}
			if page, err := svc.UnreadTicket(operator, Query{Page: 1, PageSize: 10, CustomerID: cid}); err != nil || !slices.Equal(page.PageIDs, []int64{linkedTicket, ticket}) || page.Total != 2 || len(page.Unread) != 2 || page.Unread[linkedTicket] != linkedID || page.Unread[ticket] != initial.MessageID {
				t.Fatalf("missing page dots: %+v %v", page, err)
			}
			if err := svc.MarkTicketRead(operator, linkedTicket, initial.MessageID); err == nil {
				t.Fatal("another ticket's message was accepted")
			}
			if err := svc.MarkTicketRead(operator, linkedTicket, linkedID); err != nil {
				t.Fatal(err)
			}
			if latest, err := svc.UnreadTicket(operator, Query{}); err != nil || latest.Attention != initial.Attention {
				t.Fatalf("reading after-sale cleared consultation: %+v %v", latest, err)
			}
			if page, err := svc.UnreadTicket(operator, Query{Page: 2, PageSize: 1, CustomerID: cid}); err != nil || !slices.Equal(page.PageIDs, []int64{linkedTicket}) || page.Total != 2 || page.Unread == nil || len(page.Unread) != 0 || page.TicketID != ticket {
				t.Fatalf("stale dot or incorrect global summary: %+v %v", page, err)
			}
			if latest, err := svc.UnreadTicket(readOnly, Query{}); err != nil || latest.TicketID != linkedTicket {
				t.Fatalf("read state leaked to another agent: %+v %v", latest, err)
			}
			top, err := svc.PlatformTickets(operator, Query{Page: 1, PageSize: 1, CustomerID: cid})
			if err != nil || len(top.Items) != 1 || top.Items[0].ID != ticket || top.Items[0].UnreadMessageID != initial.MessageID {
				t.Fatalf("unread before pagination: %+v %v", top, err)
			}
			// The platform filter uses the visible commercial number, never an internal ID the page no longer shows.
			byNumber, err := svc.PlatformTickets(operator, Query{Page: 1, PageSize: 20, OrderNo: "support-owned-order"})
			if err != nil || byNumber.Total != 1 || byNumber.Items[0].OrderID != ownedOrder {
				t.Fatalf("order-number ticket filter: %+v %v", byNumber, err)
			}
			for _, platform := range []bool{false, true} {
				var cases Page[Ticket]
				if platform {
					cases, err = svc.PlatformTickets(operator, Query{Page: 1, PageSize: 20})
				} else {
					cases, err = svc.CustomerTickets(customer, Query{Page: 1, PageSize: 20})
				}
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, item := range cases.Items {
					if item.OrderID == 0 && item.OrderNo != "" {
						t.Fatalf("consultation acquired an unrelated order number: %+v", item)
					}
					if item.OrderID != ownedOrder {
						continue
					}
					found = true
					if item.OrderNo != "support-owned-order" {
						t.Fatalf("ticket order number missing or wrong: %+v", item)
					}
					var detail Detail
					if platform {
						detail, err = svc.PlatformTicket(operator, item.ID)
					} else {
						detail, err = svc.CustomerTicket(customer, item.ID)
					}
					if err != nil || detail.Ticket.OrderNo != item.OrderNo {
						t.Fatalf("ticket detail lost order correlation: %+v %v", detail, err)
					}
				}
				if !found {
					t.Fatal("owned after-sales case missing from page")
				}
			}
			if _, err = svc.CustomerTicket(other, ticket); err == nil {
				t.Fatal("cross-customer ticket read allowed")
			}
			if _, err = svc.CustomerMessages(other, ticket, 0, 50); err == nil {
				t.Fatal("cross-customer message read allowed")
			}
			if _, err = svc.CustomerSend(other, ticket, MessageInput{Content: "越权", ClientMessageKey: "cross"}); err == nil {
				t.Fatal("cross-customer send allowed")
			}
			if _, err = svc.PlatformTickets(merchant, Query{Page: 1, PageSize: 20}); err == nil {
				t.Fatal("shop role read customer service conversations")
			}
			initialTicket, err := svc.PlatformTicket(operator, ticket)
			if err != nil || len(initialTicket.EditToken) != 64 {
				t.Fatal("missing initial edit token", err)
			}
			if err = svc.Update(readOnly, ticket, UpdateInput{EditToken: initialTicket.EditToken, Resolution: pointer("no write scope")}); err == nil {
				t.Fatal("read-only operator updated ticket")
			}
			message := MessageInput{Content: "补充问题", ClientMessageKey: "same-key"}
			mid, err := svc.CustomerSend(customer, ticket, message)
			if err != nil {
				t.Fatal(err)
			}
			duplicate, err := svc.CustomerSend(customer, ticket, message)
			if err != nil || duplicate != mid {
				t.Fatalf("message retry: %d %d %v", mid, duplicate, err)
			}
			if err := svc.MarkTicketRead(operator, ticket, initial.MessageID); err != nil {
				t.Fatal(err)
			}
			if err := svc.MarkTicketRead(operator, ticket, mid+1); err == nil {
				t.Fatal("future message accepted")
			}
			if latest, err := svc.UnreadTicket(operator, Query{}); err != nil || latest.MessageID != mid {
				t.Fatalf("old acknowledgement swallowed new message: %+v %v", latest, err)
			}
			for _, id := range []int64{mid, mid, initial.MessageID} {
				if err := svc.MarkTicketRead(operator, ticket, id); err != nil {
					t.Fatal(err)
				}
			}
			if now, err := svc.PlatformTicket(operator, ticket); err != nil || now.Ticket.UnreadMessageID != 0 || now.EditToken != initialTicket.EditToken {
				t.Fatalf("cursor regressed or draft invalidated: %+v %v", now, err)
			}
			if now, err := svc.PlatformTicket(readOnly, ticket); err != nil || now.Ticket.UnreadMessageID != mid || now.FirstUnreadMessageID != initial.MessageID {
				t.Fatalf("other account lost dot: %+v %v", now, err)
			}
			message.Content = "changed content"
			if _, err = svc.CustomerSend(customer, ticket, message); err == nil {
				t.Fatal("same key with changed content accepted")
			}
			if _, err = svc.CustomerSend(customer, ticket, MessageInput{Content: " \t\n", ClientMessageKey: "empty-text"}); err == nil {
				t.Fatal("blank message accepted")
			}
			assertActivity(ownedOrder, 2)
			operatorMessage, err := svc.PlatformSend(operator, ticket, MessageInput{Content: "客服答复", ClientMessageKey: "same-key"})
			if err != nil || operatorMessage == mid {
				t.Fatalf("sender keys collided %d %v", operatorMessage, err)
			}
			if latest, err := svc.UnreadTicket(operator, Query{}); err != nil || latest.Attention != baseline.Attention {
				t.Fatalf("operator reply generated attention: %+v %v", latest, err)
			}
			var currentMessage *entity.ServiceMessage
			if err = dao.ServiceMessage.Ctx(ctx).Where(do.ServiceMessage{Id: operatorMessage}).Scan(&currentMessage); err != nil {
				t.Fatal(err)
			}
			if currentMessage.AttachmentFileId != "" {
				t.Fatal("new plain-text message wrote an attachment")
			}
			// Simulate only a historical column value. It is not an uploaded/current attachment capability.
			legacyReference := "historical-reference-only"
			if _, err = dao.ServiceMessage.Ctx(ctx).Where(do.ServiceMessage{Id: operatorMessage}).Data(do.ServiceMessage{AttachmentFileId: legacyReference}).Update(); err != nil {
				t.Fatal(err)
			}
			if _, err = svc.PlatformSend(operator, ticket, MessageInput{Content: "客服答复", ClientMessageKey: "same-key"}); err == nil {
				t.Fatal("historical attachment-bearing payload was treated as an identical plain-text retry")
			}
			page, err := svc.CustomerMessages(customer, ticket, 0, 1)
			if err != nil || len(page.Messages) != 1 || page.NextBeforeID == 0 {
				t.Fatalf("first page %+v %v", page, err)
			}
			publicJSON, err := json.Marshal(page)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(publicJSON), "attachment") || strings.Contains(string(publicJSON), legacyReference) || strings.Contains(string(publicJSON), "operatorId") {
				t.Fatal("current message API exposed historical attachment metadata")
			}
			if err = dao.ServiceMessage.Ctx(ctx).Where(do.ServiceMessage{Id: operatorMessage}).Scan(&currentMessage); err != nil {
				t.Fatal(err)
			}
			if currentMessage.AttachmentFileId != legacyReference {
				t.Fatal("reading current text projection destroyed historical storage")
			}
			next, err := svc.CustomerMessages(customer, ticket, page.NextBeforeID, 10)
			if err != nil || len(next.Messages) != 2 || next.NextBeforeID != 0 {
				t.Fatalf("older page %+v %v", next, err)
			}
			if err = svc.Update(operator, ticket, UpdateInput{EditToken: initialTicket.EditToken, AssignedTo: pointer("not-visible")}); err == nil {
				t.Fatal("assignment to invisible host user allowed")
			}
			processing := Processing
			if err = svc.Update(operator, ticket, UpdateInput{Status: &processing}); !bizerr.Is(err, domain.CodeInvalid) {
				t.Fatal("missing edit token accepted", err)
			}
			if err = svc.Update(operator, ticket, UpdateInput{EditToken: initialTicket.EditToken, Status: &processing, AssignedTo: pointer("520004")}); err != nil {
				t.Fatal(err)
			}
			if err = svc.Update(operator, ticket, UpdateInput{EditToken: initialTicket.EditToken, AssignedTo: pointer(""), Resolution: pointer("旧稿")}); !bizerr.Is(err, domain.CodeConflict) {
				t.Fatal("stale draft overwrote an assignment", err)
			}
			detail, err := svc.PlatformTicket(operator, ticket)
			if err != nil || detail.EditToken == initialTicket.EditToken || detail.Ticket.Resolution != "" || detail.Ticket.AssignedTo != "520004" || detail.Ticket.Status != Processing {
				t.Fatalf("assignment %+v %v", detail, err)
			}
			customerDetail, err := svc.CustomerTicket(customer, ticket)
			if err != nil {
				t.Fatal(err)
			}
			customerCases, err := svc.CustomerTickets(customer, Query{Page: 1, PageSize: 20})
			if err != nil {
				t.Fatal(err)
			}
			for _, response := range []any{customerDetail, customerCases} {
				encoded, err := json.Marshal(response)
				if err != nil || strings.Contains(string(encoded), "unreadMessageId") || strings.Contains(string(encoded), "editToken") || strings.Contains(string(encoded), "assignedTo") || strings.Contains(string(encoded), "operatorId") || strings.Contains(string(encoded), "520004") || strings.Contains(string(encoded), "520003") {
					t.Fatalf("customer support response leaked staff identity: %s err=%v", encoded, err)
				}
			}
			platformPage, err := svc.PlatformMessages(operator, ticket, 0, 10)
			if err != nil || len(platformPage.Messages) != 3 || platformPage.Messages[0].OperatorID != "520003" || detail.Messages[0].OperatorID != "520003" {
				t.Fatalf("customer projection removed platform staff audit metadata: %+v %+v err=%v", platformPage, detail, err)
			}
			resolved := Resolved
			if err = svc.Update(operator, ticket, UpdateInput{EditToken: detail.EditToken, Status: &resolved}); err == nil {
				t.Fatal("resolved without resolution accepted")
			}
			if err = svc.Update(operator, ticket, UpdateInput{EditToken: detail.EditToken, Status: &resolved, Resolution: pointer("已说明材料区别")}); err != nil {
				t.Fatal(err)
			}
			closed := Closed
			detail, err = svc.PlatformTicket(operator, ticket)
			if err != nil {
				t.Fatal(err)
			}
			if err = svc.Update(operator, ticket, UpdateInput{EditToken: detail.EditToken, Status: &closed}); err != nil {
				t.Fatal(err)
			}
			if _, err = svc.PlatformSend(operator, ticket, MessageInput{Content: "新的消息", ClientMessageKey: "after-close"}); err == nil {
				t.Fatal("new closed-ticket message accepted")
			}
			if _, err = svc.CustomerSend(customer, ticket, MessageInput{Content: "补充问题", ClientMessageKey: "same-key"}); err != nil {
				t.Fatal("valid historical message retry rejected after closure", err)
			}
			detail, err = svc.PlatformTicket(operator, ticket)
			if err != nil {
				t.Fatal(err)
			}
			if err = svc.Update(operator, ticket, UpdateInput{EditToken: detail.EditToken, Status: &processing}); !bizerr.Is(err, domain.CodeConflict) {
				t.Fatal("closed ticket reopened")
			}
			list, err := svc.CustomerTickets(customer, Query{Page: 1, PageSize: 1})
			if err != nil || len(list.Items) != 1 || list.Total != 2 {
				t.Fatalf("ticket pagination %+v %v", list, err)
			}
			otherList, err := svc.CustomerTickets(other, Query{Page: 1, PageSize: 20})
			if err != nil || otherList.Total != 0 {
				t.Fatalf("customer list leaked cases %+v %v", otherList, err)
			}
			if another, err := svc.Create(other, CreateInput{Kind: Consultation, Title: "材料咨询", MessageInput: first}); err != nil || another == ticket {
				t.Fatalf("same key from another customer collided: %d %v", another, err)
			}
			if _, err = svc.Review(customer, pendingOrder, ReviewInput{Score: 5, Content: "未完成"}); err == nil {
				t.Fatal("pending order review allowed")
			}
			if _, err = svc.Review(other, ownedOrder, ReviewInput{Score: 5}); err == nil {
				t.Fatal("cross-customer review allowed")
			}
			review, err := svc.Review(customer, ownedOrder, ReviewInput{Score: 5, Content: "原始评价"})
			if err != nil {
				t.Fatal(err)
			}
			again, err := svc.Review(customer, ownedOrder, ReviewInput{Score: 5, Content: "原始评价"})
			if err != nil || again != review {
				t.Fatal("identical review retry not idempotent", err)
			}
			if _, err = svc.Review(customer, ownedOrder, ReviewInput{Score: 1, Content: "另一个评价"}); err == nil {
				t.Fatal("customer original review overwritten")
			}
			assertActivity(ownedOrder, 3)
			assertActivity(otherOrder, 0)
			hidden := Hidden
			currentReview := func() Review {
				t.Helper()
				page, err := svc.Reviews(operator, ReviewQuery{Page: 1, PageSize: 1, OrderNo: "support-owned-order"})
				if err != nil || len(page.Items) != 1 || len(page.Items[0].EditToken) != 64 {
					t.Fatalf("missing review snapshot: %+v %v", page, err)
				}
				return page.Items[0]
			}
			firstToken := currentReview().EditToken
			if err = svc.Moderate(customer, review, ModerateInput{EditToken: firstToken, Visibility: &hidden}); err == nil {
				t.Fatal("customer moderated a review")
			}
			if err = svc.Moderate(operator, review, ModerateInput{Visibility: &hidden}); !bizerr.Is(err, domain.CodeInvalid) {
				t.Fatalf("missing review token accepted: %v", err)
			}
			if err = svc.Moderate(operator, review, ModerateInput{EditToken: firstToken, Visibility: &hidden, Reply: pointer("已联系客户处理")}); err != nil {
				t.Fatal(err)
			}
			assertActivity(ownedOrder, 3)
			if unmatched, err := svc.Reviews(operator, ReviewQuery{Page: 1, PageSize: 20, OrderNo: "support-no-such-order"}); err != nil || unmatched.Total != 0 {
				t.Fatalf("unknown order number matched reviews: %+v %v", unmatched, err)
			}
			reviews, err := svc.Reviews(operator, ReviewQuery{Page: 1, PageSize: 20, OrderNo: " support-owned-order ", Visibility: Hidden})
			if err != nil || len(reviews.Items) != 1 {
				t.Fatalf("reviews %+v %v", reviews, err)
			}
			got := reviews.Items[0]
			if got.Score != 5 || got.Content != "原始评价" || got.Reply != "已联系客户处理" || got.RepliedBy != "520003" || got.RepliedAt == 0 || got.OrderNo != "support-owned-order" {
				t.Fatalf("moderation altered author fields %+v", got)
			}
			editor := identity(ctx, 520006, ReadPermission, WritePermission)
			visible := Visible
			if err := svc.Moderate(editor, review, ModerateInput{EditToken: firstToken, Reply: pointer("过期回复"), Visibility: &visible}); !bizerr.Is(err, domain.CodeConflict) {
				t.Fatalf("stale snapshot allowed: %v", err)
			}
			if err := svc.Moderate(editor, review, ModerateInput{EditToken: got.EditToken, Visibility: &visible, Reply: &got.Reply}); err != nil {
				t.Fatal(err)
			}
			changed := currentReview()
			if changed.Visibility != Visible || changed.EditToken == got.EditToken || changed.Reply != got.Reply || changed.RepliedAt != got.RepliedAt || changed.RepliedBy != got.RepliedBy {
				t.Fatalf("visibility edit replaced the reply author or time: %+v", changed)
			}
			if err := svc.Moderate(operator, review, ModerateInput{EditToken: got.EditToken, Reply: pointer("")}); !bizerr.Is(err, domain.CodeConflict) {
				t.Fatalf("stale clear allowed after visibility edit: %v", err)
			}
			for _, reply := range []string{"", " \t\n"} {
				if err := svc.Moderate(operator, review, ModerateInput{EditToken: currentReview().EditToken, Reply: &reply}); err != nil {
					t.Fatal(err)
				}
				var cleared *entity.OrderReview
				if err := dao.OrderReview.Ctx(ctx).Where(do.OrderReview{Id: review}).Scan(&cleared); err != nil {
					t.Fatal(err)
				}
				if cleared.Reply != "" || cleared.RepliedBy != "" || cleared.RepliedAt != nil || cleared.Score != 5 || cleared.Content != "原始评价" {
					t.Fatalf("empty reply kept stale author/time or changed customer content: %+v", cleared)
				}
				if err := svc.Moderate(operator, review, ModerateInput{EditToken: currentReview().EditToken, Visibility: &hidden}); err != nil {
					t.Fatal(err)
				}
				if count, err := dao.OrderReview.Ctx(ctx).Where(do.OrderReview{Id: review}).WhereNull("replied_by").WhereNull("replied_at").Count(); err != nil || count != 1 {
					t.Fatalf("clear or visibility-only update recreated reply metadata: count=%d err=%v", count, err)
				}
				if err := svc.Moderate(operator, review, ModerateInput{EditToken: currentReview().EditToken, Reply: pointer("已联系客户处理")}); err != nil {
					t.Fatal(err)
				}
			}
			// The same active claim can have several successive shipments under one workflow state.
			claimID, err := dao.ServiceTicket.Ctx(ctx).Data(do.ServiceTicket{
				TicketNo: "test-reprint-revision", CustomerId: cid, OrderId: ownedOrder, Kind: AfterSale, Status: Processing, Title: "补寄查询",
				AfterSaleType: domain.AfterSaleReprint, AfterSaleState: domain.AfterSaleReady, AfterSaleItems: `[{"quantity":1}]`,
			}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			checkRevision := func(want string) {
				t.Helper()
				customerView, err := svc.CustomerTicket(customer, claimID)
				if err != nil || customerView.Ticket.ReprintShipmentRevision != want {
					t.Fatalf("customer revision %q, want %q: %v", customerView.Ticket.ReprintShipmentRevision, want, err)
				}
				platformView, err := svc.PlatformTicket(identity(ctx, 520007, ReadPermission, "l3dp:orders:read"), claimID)
				if err != nil || platformView.Ticket.ReprintShipmentRevision != want {
					t.Fatalf("platform revision %q, want %q: %v", platformView.Ticket.ReprintShipmentRevision, want, err)
				}
			}
			checkRevision("")
			for attempt := 1; attempt <= 2; attempt++ {
				id, err := dao.Shipment.Ctx(ctx).Data(do.Shipment{
					OrderId: ownedOrder, TicketId: claimID, FactoryId: factory, RequestNo: fmt.Sprintf("test-reprint-%d", attempt), AttemptNo: attempt,
					CarrierProduct: "2", SenderSnapshot: "{}", ReceiverSnapshot: "{}", PackageSnapshot: "{}", Status: domain.PickedUp, PickedUpAt: &now,
				}).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				checkRevision(fmt.Sprintf("%d:picked_up", id))
				if _, err = dao.Shipment.Ctx(ctx).Where(do.Shipment{Id: id}).Data(do.Shipment{Status: domain.ReprintException}).Update(); err != nil {
					t.Fatal(err)
				}
				checkRevision(fmt.Sprintf("%d:exception", id))
			}
			if v, e := svc.PlatformTicket(operator, claimID); e != nil || v.Ticket.ReprintShipmentRevision != "" {
				t.Fatalf("operator without order access received a shipment revision: %v", e)
			}
			if _, e := svc.CustomerTicket(other, claimID); !bizerr.Is(e, domain.CodeNotFound) {
				t.Fatalf("cross-account shipment projection: %v", e)
			}
			var unchanged *entity.Order
			if err = dao.Order.Ctx(ctx).Where(do.Order{Id: ownedOrder}).Scan(&unchanged); err != nil {
				t.Fatal(err)
			}
			if unchanged.Status != string(domain.Completed) || unchanged.PaidAmountFen != 10000 {
				t.Fatal("support flow changed order or finances")
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("unexpected transaction result: %v", err)
	}
}

// pointer creates optional string edits without broadening production API surface.
func pointer(s string) *string { return &s }
