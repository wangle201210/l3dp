// Package wxauth adapts official-account OAuth to owner identity preparation and host sessions.
package wxauth

import (
	"context"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/authcap/extlogin"
	"lina-core/pkg/plugin/capability/plugincap"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
	"net/http"
	"time"
)

// Provider is the stable namespace for verified WeChat login identities; payment does not depend on it.
const Provider = "l3dp-wechat"

// StateCookieName is scoped to this plugin's OAuth endpoints and contains no provider or host credentials.
const StateCookieName = "l3dp_wechat_oauth"
const cookiePath = "/x/l3dp/api/v1/auth/wechat"

// Config contains deployment-owned OAuth and H5 publication values.
type Config struct {
	AppID        string
	AppSecret    string
	SiteURL      string
	AssetVersion string
}

// Authorization carries a provider redirect and the browser-bound CSRF cookie.
type Authorization struct {
	URL    string
	Cookie *http.Cookie
}

// Service keeps identity verification, session issuance and one-time SPA delivery with their official owners.
type Service interface {
	// Authorize issues a ten-minute browser-bound state and a fixed same-origin callback URL.
	Authorize(context.Context, string) (Authorization, error)
	// Callback verifies state before exchanging the code; its URL contains only an owner-issued handoff.
	Callback(context.Context, string, string, string) (string, error)
	// Landing redirects the stable QR entry to the current manifest-version H5 asset.
	Landing(context.Context, string) (string, error)
	// FailureURL returns only one of two fixed browser-facing error codes; provider details never appear in the URL.
	FailureURL(context.Context, error) (string, error)
	// ClearCookie expires the browser OAuth state after every callback outcome.
	ClearCookie(context.Context) *http.Cookie
}

type serviceImpl struct {
	remote     integration.Service
	identities extidcap.Service
	login      extlogin.Service
	plugins    plugincap.Service
	handoffs   extidcap.HandoffService
	config     Config
	now        func() time.Time
}

var _ Service = (*serviceImpl)(nil)

// New reuses startup-published owner services; it never creates a token store or account service.
func New(r integration.Service, ids extidcap.Service, l extlogin.Service, p plugincap.Service, h extidcap.HandoffService, c Config) (Service, error) {
	if r == nil || ids == nil || l == nil || p == nil || h == nil {
		return nil, gerror.New("web OAuth requires protocol, official identity, host session, governance and owner handoff services")
	}
	return &serviceImpl{remote: r, identities: ids, login: l, plugins: p, handoffs: h, config: c, now: time.Now}, nil
}
