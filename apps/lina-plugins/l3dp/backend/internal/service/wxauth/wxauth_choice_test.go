// This file checks first-login tickets, profile refusal and mobile account binding without remote credentials.

package wxauth

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/model/do"

	"lina-core/pkg/plugin/capability/sessioncap"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
)

type choiceOwner struct {
	extidcap.Service
	extidcap.TicketService
	extidcap.LinkageService
	extidcap.LoginService
	held   *extidcap.VerifiedIdentity
	linked bool
	count  int
}

func (o *choiceOwner) Ticket() extidcap.TicketService   { return o }
func (o *choiceOwner) Linkage() extidcap.LinkageService { return o }
func (o *choiceOwner) Login() extidcap.LoginService     { return o }
func (o *choiceOwner) IssueVerifiedTicket(_ context.Context, v extidcap.VerifiedIdentity) (*extidcap.TicketIssueResult, error) {
	o.count++
	o.held = &v
	return &extidcap.TicketIssueResult{TicketID: strings.Repeat("owner", o.count)}, nil
}
func (o *choiceOwner) PeekVerifiedTicket(_ context.Context, id string) (*extidcap.VerifiedIdentity, error) {
	if o.held == nil || id != strings.Repeat("owner", o.count) {
		return nil, domain.Denied()
	}
	v := *o.held
	return &v, nil
}
func (o *choiceOwner) ConsumeVerifiedTicket(ctx context.Context, id string) (*extidcap.VerifiedIdentity, error) {
	v, err := o.PeekVerifiedTicket(ctx, id)
	if err == nil {
		o.held = nil
	}
	return v, err
}
func (o *choiceOwner) LoginPrepare(_ context.Context, in extidcap.LoginPrepareInput) (*extidcap.LoginPrepareResult, error) {
	if in.AllowAutoProvision || in.Identity == nil {
		return nil, domain.Denied()
	}
	return &extidcap.LoginPrepareResult{Outcome: extidcap.LoginOutcomeNeedsBind}, nil
}
func (o *choiceOwner) GetLinkage(context.Context, string, string) (*extidcap.LinkageDetail, error) {
	if o.linked {
		return &extidcap.LinkageDetail{UserID: 4}, nil
	}
	return nil, nil
}
func (o *choiceOwner) ListByUser(context.Context, int) ([]extidcap.LinkageDetail, error) {
	return nil, nil
}
func (o *choiceOwner) BindByTicket(ctx context.Context, uid int, id string) error {
	if uid != 8 {
		return domain.Denied()
	}
	_, err := o.ConsumeVerifiedTicket(ctx, id)
	o.linked = err == nil
	return err
}

type choiceActor struct {
	access.Service
	id int64
}

// A real rollback-only customer holds the binding event for successful ticket tests.
func choiceCustomer(t *testing.T) (context.Context, choiceActor) {
	t.Helper()
	setupGenerationDB(t)
	tx, err := dao.Customer.DB().Begin(context.WithoutCancel(t.Context()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if e := tx.Rollback(); e != nil {
			t.Error(e)
		}
	})
	ctx := gdb.WithTX(t.Context(), tx)
	id, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: "810000008"}).InsertAndGetId()
	if err != nil {
		t.Fatal(err)
	}
	return ctx, choiceActor{id: id}
}

type mobileUsers struct{ usercap.Service }

func (mobileUsers) Get(_ context.Context, id usercap.UserID) (*usercap.UserInfo, error) {
	return &usercap.UserInfo{ID: id, Username: "13800000000", Status: 1, TenantID: "0"}, nil
}

func (choiceActor) User(context.Context) (string, error)      { return "8", nil }
func (a choiceActor) Customer(context.Context) (int64, error) { return a.id, nil }

type choiceSession struct {
	sessioncap.Service
	info sessioncap.SessionInfo
}

func (s *choiceSession) Current(context.Context) (*sessioncap.SessionInfo, error) {
	return &s.info, nil
}

type choiceLocks struct{ lockcap.Service }

func (choiceLocks) Acquire(context.Context, lockcap.AcquireInput) (*lockcap.AcquireOutput, error) {
	return &lockcap.AcquireOutput{Acquired: true, Ticket: "guard"}, nil
}
func (choiceLocks) Release(context.Context, lockcap.ReleaseInput) error { return nil }

type wrongProfile struct{ integration.Service }

func (wrongProfile) WechatProfile(context.Context, string) (integration.Identity, error) {
	return integration.Identity{OpenID: "other"}, nil
}

func TestFirstLoginChoice(t *testing.T) {
	for _, mode := range []string{"missing-phone", "web", "bind", "stale", "wrong-user", "different-wechat", "already-linked", "refusal"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			var actor choiceActor
			if mode == "bind" || mode == "refusal" {
				ctx, actor = choiceCustomer(t)
			}
			svc, hand, _ := oauthFixture(t)
			s := svc.(*serviceImpl)
			owner := &choiceOwner{}
			s.identities = owner
			now := time.Now().Add(time.Second)
			session := &choiceSession{info: sessioncap.SessionInfo{UserID: "8", ClientType: "mobile", Username: "13800000000", LoginAt: &now}}
			s.access, s.sessions, s.locks, s.users = actor, session, choiceLocks{}, mobileUsers{}
			back, err := s.startLogin(ctx, "provider-code", "SHOP_1")
			if err != nil || back.Choice == nil || !back.Choice.HttpOnly || hand.got != nil || strings.Contains(back.URL, "owner") || !strings.Contains(back.URL, "shopCode=SHOP_1") {
				t.Fatal("account created or ticket exposed before choice", err)
			}
			ticket := back.Choice.Value
			state := choiceState(ticket)
			if err = s.Bind(ctx, ticket, "bad"); err == nil {
				t.Fatal("accepted cross-tab state")
			}
			switch mode {
			case "different-wechat":
				s.remote = wrongProfile{}
				if _, err = s.addProfile(ctx, browserState{Ticket: ticket}, "code"); err == nil {
					t.Fatal("wrong WeChat profile accepted")
				}
				return
			case "refusal":
				back, err = s.addProfile(ctx, browserState{Ticket: ticket}, "authdeny")
				if err != nil || !strings.Contains(back.URL, "skipped") {
					t.Fatal("refusal blocked binding", err)
				}
				ticket = back.Choice.Value
				state = choiceState(ticket)
			case "stale":
				now = now.Add(-time.Hour)
			case "wrong-user":
				session.info.UserID = "7"
			case "missing-phone":
				session.info.Username = "oidc-123456789abcdef0"
			case "web":
				session.info.ClientType = "web"
			case "already-linked":
				owner.linked = true
			}
			wantBind := mode == "bind" || mode == "refusal"
			err = s.Bind(ctx, ticket, state)
			if (err == nil) != wantBind || hand.got != nil {
				t.Fatal("incorrect mobile binding", err)
			}
			if wantBind && (!owner.linked || s.Bind(ctx, ticket, state) == nil) {
				t.Fatal("ticket replayed or binding missing")
			}
		})
	}
}
