// Exercise the verified browser flow and the isolated PostgreSQL generation cursor.
package wxauth

import (
	"context"
	"errors"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/authcap/extlogin"
	"lina-core/pkg/plugin/capability/authcap/extlogin/extidspi"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-core/pkg/plugin/capability/capmodel"
	"lina-core/pkg/plugin/capability/sessioncap"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
)

type memoryGenerations struct{ value int64 }

func (m *memoryGenerations) current(context.Context, string) (int64, error) { return m.value, nil }
func (m *memoryGenerations) advance(_ context.Context, _ string, prev int64) error {
	if m.value != prev {
		return domain.Conflict()
	}
	m.value++
	return nil
}

type rebindOwner struct {
	*choiceOwner
	old          *extidcap.LinkageDetail
	changed      bool
	boundSubject string
}

func (o *rebindOwner) Login() extidcap.LoginService     { return o }
func (o *rebindOwner) Linkage() extidcap.LinkageService { return o }
func (o *rebindOwner) LoginPrepare(_ context.Context, in extidcap.LoginPrepareInput) (*extidcap.LoginPrepareResult, error) {
	if in.Identity.Subject == o.old.Subject {
		return &extidcap.LoginPrepareResult{Outcome: extidcap.LoginOutcomeLinked, UserID: 4, Linkage: o.old}, nil
	}
	if in.Identity.Subject == o.boundSubject {
		return &extidcap.LoginPrepareResult{Outcome: extidcap.LoginOutcomeLinked, UserID: 8}, nil
	}
	return &extidcap.LoginPrepareResult{Outcome: extidcap.LoginOutcomeNeedsBind}, nil
}
func (o *rebindOwner) GetLinkage(ctx context.Context, _ string, subject string) (*extidcap.LinkageDetail, error) {
	if subject == o.old.Subject {
		link := *o.old
		if o.changed {
			link.UserID = 7
		}
		return &link, nil
	}
	return o.choiceOwner.GetLinkage(ctx, Provider, subject)
}
func (o *rebindOwner) BindByTicket(ctx context.Context, uid int, ticket string) error {
	subject := o.held.Subject
	if err := o.choiceOwner.BindByTicket(ctx, uid, ticket); err != nil {
		return err
	}
	o.boundSubject = subject
	return nil
}

type rebindUsers struct {
	usercap.Service
	mode  string
	calls int
}

func (u *rebindUsers) BatchGet(ctx context.Context, ids []usercap.UserID) (*capmodel.BatchResult[*usercap.UserInfo, usercap.UserID], error) {
	u.calls++
	scope := bizctxcap.CurrentFromContext(ctx)
	if len(ids) != 1 || ids[0] != "4" || scope.UserID != 0 || !scope.PlatformBypass {
		return nil, domain.Denied()
	}
	out := &capmodel.BatchResult[*usercap.UserInfo, usercap.UserID]{Items: map[usercap.UserID]*usercap.UserInfo{}}
	switch u.mode {
	case "exists":
		out.Items["4"] = &usercap.UserInfo{ID: "4"}
	case "outage":
		return nil, errors.New("unavailable")
	case "incomplete":
		return out, nil
	default:
		out.MissingIDs = ids
	}
	return out, nil
}

type correctProfile struct{ integration.Service }

func (correctProfile) WechatProfile(context.Context, string) (integration.Identity, error) {
	return integration.Identity{OpenID: "verified-openid", DisplayName: "微信昵称"}, nil
}

func rebindFixture(t *testing.T, mode string) (*serviceImpl, *rebindOwner, *rebindUsers, *testHandoff) {
	t.Helper()
	svc, hand, _ := oauthFixture(t)
	s := svc.(*serviceImpl)
	owner := &rebindOwner{choiceOwner: &choiceOwner{}, old: &extidcap.LinkageDetail{UserID: 4, PluginID: "l3dp", Subject: "wx-app:verified-openid", SubjectKind: extidspi.SubjectKindOpenID, Provider: Provider, AppContext: "wx-app"}}
	users := &rebindUsers{mode: mode}
	s.identities = owner
	platform := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{PlatformBypass: true})
	s.confirmMissingUser = func(ctx context.Context, id int) error { return confirmMissingUser(ctx, platform, users, id) }
	s.login = hostSession{login: func(_ context.Context, in extlogin.LoginInput) (*extlogin.LoginOutput, error) {
		if in.Subject == owner.boundSubject && owner.linked {
			return &extlogin.LoginOutput{AccessToken: "new-account"}, nil
		}
		code := missingExternalUser
		if mode == "disabled" {
			code = "AUTH_USER_DISABLED"
		}
		if mode == "network" {
			return nil, errors.New("network")
		}
		return nil, bizerr.NewCode(bizerr.MustDefine(code, "login failed", gcode.CodeNotAuthorized))
	}}
	return s, owner, users, hand
}

func TestDeletedAccountRebind(t *testing.T) {
	ctx, actor := choiceCustomer(t)
	s, owner, users, hand := rebindFixture(t, "deleted")
	auth, err := s.Authorize(ctx, "SHOP_1", "")
	if err != nil {
		t.Fatal(err)
	}
	target, _ := url.Parse(auth.URL)
	result, err := s.Callback(ctx, "provider-code", target.Query().Get("state"), auth.Cookie.Value)
	if err != nil || result.Choice == nil || hand.got != nil || !strings.Contains(result.URL, "shopCode=SHOP_1") || !strings.Contains(result.URL, "#/wechat?choice=") || strings.Contains(result.URL, "openid") {
		t.Fatal("missing rebind", err)
	}
	if users.calls != 1 || owner.held.Subject != "wx-app:verified-openid:1" || owner.held.SubjectKind != extidspi.SubjectKindCustom {
		t.Fatalf("wrong ticket: %+v", owner.held)
	}
	if err = s.Bind(ctx, result.Choice.Value, "bad"); err == nil {
		t.Fatal("missing browser proof accepted")
	}
	original := s.remote
	s.remote = correctProfile{}
	result, err = s.addProfile(ctx, browserState{Ticket: result.Choice.Value, ShopCode: "SHOP_1"}, "profile")
	s.remote = original
	if err != nil || owner.held.DisplayName != "微信昵称" {
		t.Fatal("profile consent failed", err)
	}
	now := time.Now().Add(time.Second)
	session := &choiceSession{info: sessioncap.SessionInfo{UserID: "8", ClientType: "mobile", Username: "13800000000", LoginAt: &now}}
	s.access, s.sessions, s.locks, s.users = actor, session, choiceLocks{}, mobileUsers{}
	ticket := result.Choice.Value
	if err = s.Bind(ctx, ticket, choiceState(ticket)); err != nil {
		t.Fatal(err)
	}
	if err = s.Bind(ctx, ticket, choiceState(ticket)); err == nil {
		t.Fatal("replayed ticket")
	}
	result, err = s.startLogin(ctx, "provider-code", "")
	if err != nil || hand.got == nil || hand.got.AccessToken != "new-account" || !strings.Contains(result.URL, "handoff=") || users.calls != 1 {
		t.Fatal("login after rebind failed", err)
	}
}

func TestRebindRefusesUncertainOwnership(t *testing.T) {
	for _, mode := range []string{"disabled", "network", "exists", "outage", "incomplete", "changed", "foreign", "wrong-app"} {
		t.Run(mode, func(t *testing.T) {
			s, o, u, h := rebindFixture(t, mode)
			switch mode {
			case "changed":
				o.changed = true
			case "foreign":
				o.old.PluginID = "foreign"
			case "wrong-app":
				o.old.AppContext = "another"
			}
			out, err := s.startLogin(t.Context(), "provider-code", "")
			if err == nil || out.Choice != nil || out.URL != "" || h.got != nil || o.held != nil || s.generations.(*memoryGenerations).value != 0 {
				t.Fatal("incorrect rotation", err)
			}
			if (mode == "disabled" || mode == "network" || mode == "foreign" || mode == "wrong-app") && u.calls != 0 {
				t.Fatal("unnecessary account lookup")
			}
		})
	}
}

func TestGenerationRejectsStaleTicket(t *testing.T) {
	s, _, _, _ := rebindFixture(t, "deleted")
	first, err := s.startLogin(t.Context(), "provider-code", "")
	if err != nil {
		t.Fatal(err)
	}
	s.generations.(*memoryGenerations).value++
	if _, err = s.pending(t.Context(), first.Choice.Value); !bizerr.Is(err, domain.CodeConflict) {
		t.Fatal("stale generation accepted", err)
	}
}

func setupGenerationDB(t *testing.T) {
	t.Helper()
	link := os.Getenv("L3DP_TEST_DATABASE")
	if link == "" {
		link = "pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp_test?sslmode=disable"
	}
	orig := slices.Clone(gdb.GetConfig("default"))
	t.Cleanup(func() {
		if err := gdb.SetConfigGroup("default", orig); err != nil {
			t.Error(err)
		}
	})
	if err := gdb.SetConfigGroup("default", gdb.ConfigGroup{{Link: link}}); err != nil {
		t.Fatal(err)
	}
}
func TestBindingGenerationCompareAndSet(t *testing.T) {
	setupGenerationDB(t)
	stop := errors.New("rollback")
	err := dao.WechatBinding.Transaction(t.Context(), func(ctx context.Context, _ gdb.TX) error {
		base, err := domain.Number("test:")
		if err != nil {
			return err
		}
		store := databaseGenerations{}
		for _, step := range []int64{0, 1, 2} {
			if n, e := store.current(ctx, base); e != nil || n != step {
				t.Errorf("generation %d, error %v", n, e)
				return stop
			}
			if e := store.advance(ctx, base, step); e != nil {
				t.Error(e)
				return stop
			}
			if e := store.advance(ctx, base, step); !bizerr.Is(e, domain.CodeConflict) {
				t.Errorf("duplicate update: %v", e)
				return stop
			}
		}
		if n, e := store.current(ctx, base+"other"); e != nil || n != 0 {
			t.Error("unrelated identity updated", e)
		}
		return stop
	})
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
}

// TestConcurrentGenerationAdvance uses independent database sessions, not a shared transaction.
func TestConcurrentGenerationAdvance(t *testing.T) {
	setupGenerationDB(t)
	base, err := domain.Number("race:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, e := dao.WechatBinding.Ctx(context.WithoutCancel(t.Context())).Where(dao.WechatBinding.Columns().IdentityHash, bindingHash(base)).Delete(); e != nil {
			t.Error(e)
		}
	})
	store := databaseGenerations{}
	for _, step := range []int64{0, 1} {
		start := make(chan struct{})
		done := make(chan error, 2)
		for range 2 {
			go func() { <-start; done <- store.advance(t.Context(), base, step) }()
		}
		close(start)
		a, b := <-done, <-done
		if a != nil {
			a, b = b, a
		}
		if a != nil || !bizerr.Is(b, domain.CodeConflict) {
			t.Fatalf("concurrent advances: %v, %v", a, b)
		}
		if n, e := store.current(t.Context(), base); e != nil || n != step+1 {
			t.Fatalf("generation %d after racing %d: %v", n, step, e)
		}
	}
}
