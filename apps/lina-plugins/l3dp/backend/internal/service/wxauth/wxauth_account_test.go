// Exercise the real identity owner, generation cursor and event history in one rollback-only database transaction.
package wxauth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/authcap/authz"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-core/pkg/plugin/capability/capmodel"
	"lina-core/pkg/plugin/capability/sessioncap"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-core/pkg/statusflag"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	owner "lina-plugin-linapro-extlogin-core"
	_ "lina-plugin-linapro-extlogin-core/backend"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
)

type accountActor struct{ choiceActor }

func (a accountActor) User(context.Context) (string, error)             { return "810000008", nil }
func (a accountActor) Operator(context.Context, string) (string, error) { return "11", nil }

type accountHost struct {
	usercap.Service
	user           usercap.UserInfo
	email          string
	elevated, fail bool
}

func (h *accountHost) Get(_ context.Context, id usercap.UserID) (*usercap.UserInfo, error) {
	if h.user.ID != id {
		return nil, domain.NotFound()
	}
	user := h.user
	return &user, nil
}
func (h *accountHost) Update(_ context.Context, in usercap.UpdateInput) error {
	if h.fail || in.ID != h.user.ID || in.Status == nil || in.Username == nil {
		return errors.New("host update rejected")
	}
	if in.Email != nil {
		h.email = *in.Email
	}
	h.user.Status, h.user.Username = *in.Status, *in.Username
	return nil
}

type accountAuth struct {
	authz.Service
	host *accountHost
}

func (a accountAuth) IsPlatformAdmin(context.Context, authz.UserID) (bool, error) {
	return a.host.elevated, nil
}

type accountContext struct{ impersonating bool }

func (a accountContext) Current(context.Context) bizctxcap.CurrentContext {
	return bizctxcap.CurrentContext{UserID: 11, DataScope: 1, IsImpersonation: a.impersonating}
}

type accountSessions struct {
	fail bool
	choiceSession
	revoked int
}

func (a *accountSessions) List(_ context.Context, in sessioncap.ListInput) (*capmodel.PageResult[*sessioncap.SessionInfo], error) {
	if a.fail || in.Username != a.info.Username {
		return nil, domain.Denied()
	}
	return &capmodel.PageResult[*sessioncap.SessionInfo]{Items: []*sessioncap.SessionInfo{&a.info, {ID: "other", UserID: "901"}}, Total: 2}, nil
}
func (a *accountSessions) RevokeMany(_ context.Context, ids []sessioncap.SessionID) error {
	if len(ids) != 1 || ids[0] != a.info.ID {
		return domain.Denied()
	}
	a.revoked++
	return nil
}

func TestCustomerAccountLifecycle(t *testing.T) {
	ctx, actor := choiceCustomer(t)
	schema, err := owner.EmbeddedFiles.ReadFile("manifest/sql/001-linapro-extlogin-core-identities.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = dao.Customer.DB().Exec(ctx, string(schema)); err != nil {
		t.Fatal(err)
	}
	svc, _, _ := oauthFixture(t)
	s := svc.(*serviceImpl)
	const originalEmail = "recovery@example.com"
	host := &accountHost{email: originalEmail, user: usercap.UserInfo{ID: "810000008", Username: "13800000000", TenantID: "0", Status: statusflag.EnabledValue}}
	s.identities, err = extidcap.ResolveService(host)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(time.Minute)
	sessions := &accountSessions{choiceSession: choiceSession{info: sessioncap.SessionInfo{ID: "mobile", UserID: string(host.user.ID), Username: host.user.Username, ClientType: "mobile", LoginAt: &now}}}
	s.sessions, s.users, s.access, s.authz, s.biz = sessions, host, accountActor{actor}, accountAuth{host: host}, accountContext{}
	s.generations = databaseGenerations{}
	base := s.config.AppID + ":verified-openid"
	bind := func() Account {
		t.Helper()
		choice, e := s.startLogin(ctx, "provider-code", "")
		if e != nil || choice.Choice == nil {
			t.Fatal("expected new verified ticket", e)
		}
		ticket := choice.Choice.Value
		if e = s.Bind(ctx, ticket, choiceState(ticket)); e != nil {
			t.Fatal(e)
		}
		view, e := s.CustomerAccount(ctx, actor.id)
		if e != nil || !view.WechatBound || view.WechatBoundAt <= 0 || strings.Contains(view.MaskedOpenID, "verified-openid") || view.Mobile != "138****0000" {
			t.Fatal("wrong projection", view, e)
		}
		openID, e := s.CustomerOpenID(ctx, actor.id, view.Version)
		if e != nil || openID != "verified-openid" {
			t.Fatal("wrong OpenID", e)
		}
		return view
	}
	s.biz = accountContext{impersonating: true}
	if _, err = s.CustomerAccount(ctx, actor.id); !bizerr.Is(err, domain.CodeDenied) {
		t.Fatal("impersonation not rejected")
	}
	s.biz = accountContext{}
	view := bind()
	host.elevated = true
	if _, err = s.CustomerAccount(ctx, actor.id); !bizerr.Is(err, domain.CodeDenied) {
		t.Fatal("platform target", err)
	}
	host.elevated = false
	if err = s.ReleaseAccount(ctx, actor.id, "stale", true); !bizerr.Is(err, domain.CodeConflict) {
		t.Fatal("stale release", err)
	}
	if err = s.ReleaseAccount(ctx, actor.id, view.Version, false); err != nil {
		t.Fatal(err)
	}
	direct, err := s.CustomerAccount(ctx, actor.id)
	if err != nil || direct.WechatBound || direct.WechatBoundAt != 0 || direct.Mobile != view.Mobile || host.email != originalEmail || sessions.revoked != 1 {
		t.Fatal("incorrect unlink", direct, err)
	}
	if _, err = s.CustomerOpenID(ctx, actor.id, view.Version); err == nil {
		t.Fatal("stale disclosure")
	}
	if _, err = s.ProfileAuthorization(ctx); err == nil {
		t.Fatal("retired profile accepted")
	}
	if _, err = s.lockLinkedLogin(ctx, 810000008, base, 0); err == nil {
		t.Fatal("old sign-in accepted")
	}
	rebound := bind()
	if rebound.Version == view.Version {
		t.Fatal("reused version")
	}
	if err = s.ReleaseAccount(ctx, actor.id, view.Version, true); !bizerr.Is(err, domain.CodeConflict) {
		t.Fatal("old confirmation accepted", err)
	}
	host.fail = true
	if err = s.ReleaseAccount(ctx, actor.id, rebound.Version, true); err == nil {
		t.Fatal("ignored write failure")
	}
	current, err := s.CustomerAccount(ctx, actor.id)
	if err != nil || current != rebound || host.email != originalEmail || sessions.revoked != 1 {
		t.Fatal("partial write after rollback", current, err)
	}
	host.fail = false
	sessions.fail = true
	if err = s.ReleaseAccount(ctx, actor.id, rebound.Version, true); !bizerr.Is(err, domain.CodeSessionRevokePending) {
		t.Fatal("committed release must report failed session revocation", err)
	}
	released, err := s.CustomerAccount(ctx, actor.id)
	if err != nil || !released.Released || released.Mobile != "" || host.email != "" || released.WechatBound || sessions.revoked != 1 || host.user.Status != statusflag.Disabled {
		t.Fatal("release", released, err)
	}
	if g, e := s.generations.current(ctx, base); e != nil || g != 2 {
		t.Fatal("generation", g, e)
	}
	if err = s.ReleaseAccount(ctx, actor.id, rebound.Version, true); err == nil {
		t.Fatal("release replay")
	}
	if _, err = s.CustomerAccount(ctx, -1); err == nil {
		t.Fatal("unrelated customer visible")
	}
}
