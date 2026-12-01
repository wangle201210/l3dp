// This file proves browser-state, official handoff and fixed-origin redirect boundaries.
package wxauth

import (
	"context"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/authcap/extlogin"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

type testHandoff struct {
	extidcap.HandoffService
	got *extlogin.LoginOutput
}

func (h *testHandoff) CreateFromHost(out *extlogin.LoginOutput) (string, error) {
	h.got = out
	return "elh_official-owner-once", nil
}

// oauthFixture injects every owner and records whether untrusted state can reach identity/session creation.
func oauthFixture(t *testing.T) (Service, *testHandoff, *int) {
	t.Helper()
	calls := new(int)
	handoff := &testHandoff{}
	remote := identityProtocol{verify: func(_ context.Context, code string) (integration.Identity, error) {
		*calls++
		if code != "provider-code" {
			t.Fatalf("changed provider code %q", code)
		}
		return integration.Identity{OpenID: "verified-openid"}, nil
	}}
	owner := identityOwner{prepare: func(_ context.Context, in extidcap.LoginPrepareInput) (*extidcap.LoginPrepareResult, error) {
		if in.Identity.Subject != "wx-app:verified-openid" {
			t.Fatal("unverified subject")
		}
		return &extidcap.LoginPrepareResult{Outcome: extidcap.LoginOutcomeProvisioned}, nil
	}}
	host := hostSession{login: func(context.Context, extlogin.LoginInput) (*extlogin.LoginOutput, error) {
		return &extlogin.LoginOutput{AccessToken: "host-secret-access", RefreshToken: "host-secret-refresh"}, nil
	}}
	svc, err := New(remote, owner, host, ownerGovernance{enabled: true}, handoff, Config{AppID: "wx-app", AppSecret: "server-secret-only", SiteURL: "https://print.example.invalid", AssetVersion: "v0.4.0"})
	if err != nil {
		t.Fatal(err)
	}
	return svc, handoff, calls
}

// TestBrowserOAuthFlow validates the official URL, browser cookie and owner-only token delivery.
func TestBrowserOAuthFlow(t *testing.T) {
	svc, handoff, calls := oauthFixture(t)
	auth, err := svc.Authorize(t.Context(), "SHOP_1")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(auth.URL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	cookie := auth.Cookie
	if u.Host != "open.weixin.qq.com" || u.Fragment != "wechat_redirect" || q.Get("scope") != "snsapi_base" || q.Get("appid") != "wx-app" || len(q.Get("state")) != 32 || q.Get("redirect_uri") != "https://print.example.invalid/x/l3dp/api/v1/auth/wechat/callback" || strings.Contains(auth.URL, "server-secret") {
		t.Fatalf("wrong official OAuth URL %s", auth.URL)
	}
	if cookie.Name != StateCookieName || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.MaxAge != 600 || cookie.Path != cookiePath {
		t.Fatalf("unsafe browser state cookie %+v", cookie)
	}
	destination, err := svc.Callback(t.Context(), "provider-code", q.Get("state"), cookie.Value)
	if err != nil || *calls != 1 || handoff.got == nil || handoff.got.AccessToken != "host-secret-access" {
		t.Fatalf("owner handoff failed %s %v", destination, err)
	}
	target, err := url.Parse(destination)
	if err != nil {
		t.Fatal(err)
	}
	if target.IsAbs() || target.Path != "/x-assets/l3dp/v0.4.0/client/" || target.Query().Get("handoff") != "elh_official-owner-once" || target.Query().Get("shopCode") != "SHOP_1" || target.Fragment != "/" || strings.Contains(destination, "host-secret") {
		t.Fatalf("unsafe callback destination %s", destination)
	}
	if cleared := svc.ClearCookie(t.Context()); cleared.MaxAge != -1 || cleared.Path != cookie.Path || cleared.Name != cookie.Name {
		t.Fatalf("cookie was not removed on the same path %+v", cleared)
	}
}

// TestOAuthRejectsCSRFBeforeAccounts proves missing/cross-browser/tampered/expired state cannot provision users.
func TestOAuthRejectsCSRFBeforeAccounts(t *testing.T) {
	for _, scenario := range []string{"missing-cookie", "tampered-cookie", "cross-browser", "wrong-state", "expired", "missing-code", "invalid-shop", "missing-secret"} {
		t.Run(scenario, func(t *testing.T) {
			svc, handoff, calls := oauthFixture(t)
			auth, err := svc.Authorize(t.Context(), "SHOP_1")
			if err != nil {
				t.Fatal(err)
			}
			u, _ := url.Parse(auth.URL)
			state := u.Query().Get("state")
			cookie := auth.Cookie.Value
			code := "provider-code"
			switch scenario {
			case "missing-cookie":
				cookie = ""
			case "tampered-cookie":
				cookie += "tampered"
			case "cross-browser":
				other, err := svc.Authorize(t.Context(), "SHOP_1")
				if err != nil {
					t.Fatal(err)
				}
				cookie = other.Cookie.Value
			case "wrong-state":
				state = strings.Repeat("a", 32)
			case "expired":
				svc.(*serviceImpl).now = func() time.Time { return time.Now().Add(11 * time.Minute) }
			case "missing-code":
				code = ""
			case "invalid-shop":
				if _, err = svc.Authorize(t.Context(), "https://evil.invalid"); err == nil {
					t.Fatal("arbitrary URL accepted as shop")
				}
				return
			case "missing-secret":
				svc.(*serviceImpl).config.AppSecret = ""
			}
			if destination, err := svc.Callback(t.Context(), code, state, cookie); err == nil || destination != "" || *calls != 0 || handoff.got != nil {
				t.Fatalf("CSRF reached official owners %s %v calls=%d", destination, err, *calls)
			}
		})
	}
}

// TestLandingCannotChooseRedirect prevents permanent merchant codes from turning into open redirects.
func TestLandingCannotChooseRedirect(t *testing.T) {
	svc, _, _ := oauthFixture(t)
	for _, code := range []string{"//evil.invalid", "../", "S&handoff=secret", "\nLocation:evil"} {
		if _, err := svc.Landing(t.Context(), code); err == nil {
			t.Fatalf("unsafe code accepted %q", code)
		}
	}
	out, err := svc.Landing(t.Context(), "SHOP_1")
	if err != nil || out != "/x-assets/l3dp/v0.4.0/client/?shopCode=SHOP_1#/" {
		t.Fatalf("wrong manifest publication %s %v", out, err)
	}
}

// TestBrowserFailureCodes suppresses third-party detail and keeps failures on the fixed H5 publication.
func TestBrowserFailureCodes(t *testing.T) {
	svc, _, _ := oauthFixture(t)
	for _, tt := range []struct {
		cause error
		code  string
	}{{domain.Unavailable(gerror.New("secret=must-not-leak")), "wechat_unavailable"}, {domain.Denied(), "wechat_login_failed"}} {
		out, err := svc.FailureURL(t.Context(), tt.cause)
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(out)
		if err != nil {
			t.Fatal(err)
		}
		if u.IsAbs() || u.Path != "/x-assets/l3dp/v0.4.0/client/" || u.Query().Get("authError") != tt.code || len(u.Query()) != 1 || strings.Contains(out, "secret") {
			t.Fatalf("unsafe browser error URL %s", out)
		}
	}
}
