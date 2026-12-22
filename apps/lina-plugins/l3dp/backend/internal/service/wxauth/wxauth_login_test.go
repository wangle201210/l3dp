// This file verifies that login can only exchange a provider-verified, app-scoped identity for host-owned tokens.

package wxauth

import (
	"context"
	"lina-core/pkg/plugin/capability/authcap/authz"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-core/pkg/plugin/capability/sessioncap"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-plugin-l3dp/backend/internal/service/access"
	"testing"

	"lina-core/pkg/plugin/capability/authcap/extlogin"
	"lina-core/pkg/plugin/capability/plugincap"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
)

// identityProtocol records the one official verification operation consumed by login.
type identityProtocol struct {
	integration.Service
	verify func(context.Context, string) (integration.Identity, error)
}

func (p identityProtocol) WechatOAuthIdentity(ctx context.Context, code string) (integration.Identity, error) {
	return p.verify(ctx, code)
}

// identityOwner exposes the owner's public preparation subresource without any private implementation.
type identityOwner struct {
	extidcap.Service
	extidcap.LoginService
	prepare func(context.Context, extidcap.LoginPrepareInput) (*extidcap.LoginPrepareResult, error)
}

func (o identityOwner) Login() extidcap.LoginService { return o }
func (o identityOwner) LoginPrepare(ctx context.Context, in extidcap.LoginPrepareInput) (*extidcap.LoginPrepareResult, error) {
	return o.prepare(ctx, in)
}

// hostSession records exactly what is handed to the authoritative host session owner.
type hostSession struct {
	login func(context.Context, extlogin.LoginInput) (*extlogin.LoginOutput, error)
}

func (h hostSession) LoginByVerifiedIdentity(ctx context.Context, in extlogin.LoginInput) (*extlogin.LoginOutput, error) {
	return h.login(ctx, in)
}

// ownerGovernance controls only the owner enablement lookup used by the login path.
type ownerGovernance struct {
	plugincap.Service
	plugincap.StateService
	enabled bool
}

func (p ownerGovernance) State() plugincap.StateService { return p }
func (p ownerGovernance) IsProviderEnabled(_ context.Context, id plugincap.PluginID) (bool, error) {
	return p.enabled && id == extidcap.OwnerPluginID, nil
}

// TestLoginTrustBoundaries proves disabled/unlinked/multi-tenant paths never leak a usable host session.
func TestLoginTrustBoundaries(t *testing.T) {
	for _, scenario := range []struct {
		name       string
		enabled    bool
		outcome    extidcap.LoginPrepareOutcome
		preToken   string
		wantTokens bool
	}{
		{"verified linked", true, extidcap.LoginOutcomeLinked, "", true},
		{"unexpected provision", true, extidcap.LoginOutcomeProvisioned, "", false},
		{"owner disabled", false, extidcap.LoginOutcomeLinked, "", false},
		{"unresolved identity", true, extidcap.LoginOutcomeUnavailable, "", false},
		{"tenant selection rejected", true, extidcap.LoginOutcomeLinked, "selection-token", false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var verified, prepared, exchanged int
			remote := identityProtocol{verify: func(_ context.Context, code string) (integration.Identity, error) {
				verified++
				if code != "one-use-code" {
					t.Fatalf("code was replaced: %q", code)
				}
				return integration.Identity{OpenID: "verified-openid", UnionID: "verified-unionid"}, nil
			}}
			owner := identityOwner{prepare: func(_ context.Context, in extidcap.LoginPrepareInput) (*extidcap.LoginPrepareResult, error) {
				prepared++
				if in.Identity == nil || in.Identity.Provider != Provider || in.Identity.Subject != "wx-app:verified-openid" || in.Identity.AppContext != "wx-app" || in.Identity.PluginID != "l3dp" || in.AllowAutoProvision || len(in.Identity.SecondarySubjects) != 1 || in.Identity.SecondarySubjects[0].Value != "verified-unionid" {
					t.Fatalf("unverified or unscoped identity: %+v", in)
				}
				return &extidcap.LoginPrepareResult{Outcome: scenario.outcome, UserID: 1}, nil
			}}
			host := hostSession{login: func(_ context.Context, in extlogin.LoginInput) (*extlogin.LoginOutput, error) {
				exchanged++
				if in.Provider != Provider || in.Subject != "wx-app:verified-openid" || in.AllowAutoProvision {
					t.Fatalf("host exchange bypassed owner preparation: %+v", in)
				}
				return &extlogin.LoginOutput{AccessToken: "host-access", RefreshToken: "host-refresh", PreToken: scenario.preToken}, nil
			}}
			svc, err := New(remote, owner, host, ownerGovernance{enabled: scenario.enabled}, &testHandoff{}, struct{ access.Service }{}, struct{ sessioncap.Service }{}, choiceLocks{}, struct{ usercap.Service }{}, struct{ bizctxcap.Service }{}, struct{ authz.Service }{}, Config{AppID: "wx-app", AppSecret: "fixture"})
			if err != nil {
				t.Fatal(err)
			}
			svc.(*serviceImpl).generations = &memoryGenerations{}
			result, err := svc.(*serviceImpl).startLogin(t.Context(), "one-use-code", "")
			if scenario.wantTokens {
				if err != nil || result.URL == "" || exchanged != 1 {
					t.Fatalf("host token exchange failed: %+v %v", result, err)
				}
			} else if err == nil || result.URL != "" {
				t.Fatalf("rejected identity returned session: %+v %v", result, err)
			}
			if !scenario.enabled && (verified != 0 || prepared != 0 || exchanged != 0) {
				t.Fatal("disabled owner was called")
			}
			if scenario.outcome == extidcap.LoginOutcomeNeedsBind && exchanged != 0 {
				t.Fatal("unlinked subject reached host token minting")
			}
		})
	}
}
