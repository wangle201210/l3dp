// Package wxauth adapts official-account OAuth to owner identity preparation and host sessions.
package wxauth

import (
	"context"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/authcap/authz"
	"lina-core/pkg/plugin/capability/authcap/extlogin"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-core/pkg/plugin/capability/plugincap"
	"lina-core/pkg/plugin/capability/sessioncap"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
	"net/http"
	"time"
)

// Provider isolates password-backed mobile links from former standalone WeChat identities.
const Provider = "l3dp-wechat-mobile"

// StateCookieName is scoped to this plugin's OAuth endpoints and contains no provider or host credentials.
const StateCookieName = "l3dp_wechat_oauth"

// ChoiceCookieName carries only a short-lived owner ticket, never a credential supplied by the browser.
const ChoiceCookieName = "l3dp_wechat_choice"
const cookiePath = "/x/l3dp/api/v1/auth/wechat"

// Config contains deployment-owned OAuth credentials and the stable public origin.
type Config struct {
	AppID     string
	AppSecret string
	SiteURL   string
}

// Authorization carries a provider redirect and the browser-bound CSRF cookie.
type Authorization struct {
	URL    string
	Cookie *http.Cookie
}

// CallbackResult carries a safe redirect and optionally a pending first-login cookie.
type CallbackResult struct {
	URL    string
	Choice *http.Cookie
}

// Service keeps identity verification, session issuance and one-time SPA delivery with their official owners.
type Service interface {
	// CustomerAccount reads one masked account for a platform operator. Missing or inaccessible accounts fail closed.
	CustomerAccount(ctx context.Context, customerID int64) (Account, error)
	// CustomerOpenID discloses an active OpenID only when the reviewed version still matches.
	CustomerOpenID(ctx context.Context, customerID int64, version string) (string, error)
	// ReleaseAccount retires a binding and optionally the login name and recovery email. A stale account returns a conflict.
	ReleaseAccount(ctx context.Context, customerID int64, version string, releaseMobile bool) error
	// ShareSignature signs only the configured H5 entry for anonymous visitors. Invalid URLs and unavailable credentials fail closed.
	ShareSignature(ctx context.Context, pageURL string) (integration.WechatAddressConfig, error)
	// AddressSignature checks customer access and the exact configured H5 origin and path before requesting a JS-SDK signature.
	AddressSignature(ctx context.Context, pageURL string) (integration.WechatAddressConfig, error)
	// Authorize issues a ten-minute browser-bound state and a fixed same-origin callback URL.
	Authorize(context.Context, string, string) (Authorization, error)
	// Callback verifies state before exchanging the code; its URL contains only an owner-issued handoff.
	Callback(context.Context, string, string, string) (CallbackResult, error)
	// ProfileAuthorization requests optional display data for the current linked customer only.
	ProfileAuthorization(context.Context) (Authorization, error)
	// Bind requires a browser-bound one-use ticket and a fresh ordinary mobile login, never a request-supplied account id.
	Bind(ctx context.Context, ticket, state string) error
	// ChoiceCookie creates or clears the HttpOnly ticket used across customer and OAuth routes.
	ChoiceCookie(ctx context.Context, ticket string) *http.Cookie
	// FailureURL returns only one of two fixed browser-facing error codes; provider details never appear in the URL.
	FailureURL(context.Context, error) (string, error)
	// ClearCookie expires the browser OAuth state after every callback outcome.
	ClearCookie(context.Context) *http.Cookie
}

type serviceImpl struct {
	users              usercap.Service
	biz                bizctxcap.Service
	authz              authz.Service
	access             access.Service
	sessions           sessioncap.Service
	confirmMissingUser func(ctx context.Context, uid int) error
	generations        bindingGenerations
	locks              lockcap.Service
	remote             integration.Service
	identities         extidcap.Service
	login              extlogin.Service
	plugins            plugincap.Service
	handoffs           extidcap.HandoffService
	config             Config
	now                func() time.Time
}

var _ Service = (*serviceImpl)(nil)

// New reuses startup-published owner services; it never creates a token store or account service.
func New(r integration.Service, ids extidcap.Service, l extlogin.Service, p plugincap.Service, h extidcap.HandoffService, a access.Service, sessions sessioncap.Service, locks lockcap.Service, users usercap.Service, biz bizctxcap.Service, authorization authz.Service, c Config) (Service, error) {
	if r == nil || ids == nil || l == nil || p == nil || h == nil || a == nil || sessions == nil || locks == nil || users == nil || biz == nil || authorization == nil {
		return nil, gerror.New("web OAuth requires protocol, official identity, host session, users, governance and owner handoff services")
	}
	// The platform lookup is bound at startup, never to a browser-supplied actor or tenant.
	platform := bizctxcap.WithCurrentContext(context.Background(), bizctxcap.CurrentContext{PlatformBypass: true})
	return &serviceImpl{
		users: users, biz: biz, authz: authorization, access: a, sessions: sessions, locks: locks, generations: databaseGenerations{},
		remote: r, identities: ids, login: l, plugins: p, handoffs: h, config: c, now: time.Now,
		confirmMissingUser: func(ctx context.Context, uid int) error {
			return confirmMissingUser(ctx, platform, users, uid)
		},
	}, nil
}
