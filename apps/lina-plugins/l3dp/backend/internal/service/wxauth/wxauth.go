// Package wxauth adapts verified mini-program identities to the official external-identity and host session capabilities.
package wxauth

import (
	"context"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/authcap/extlogin"
	"lina-core/pkg/plugin/capability/plugincap"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
)

// Session returns host-minted credentials; the plugin never signs or persists its own sessions.
type Session struct {
	AccessToken  string `json:"accessToken" dc:"宿主签发的访问令牌" eg:"host-access-token"`
	RefreshToken string `json:"refreshToken" dc:"宿主签发的刷新令牌" eg:"host-refresh-token"`
}

// Service verifies WeChat's code response, then delegates identity policy and session issuance to their official owners.
type Service interface {
	// Login consumes one code2session authorization code and creates no account unless verified provider policy permits it.
	Login(context.Context, string) (Session, error)
}

// serviceImpl uses explicitly injected startup services, not private owner implementations.
type serviceImpl struct {
	remote     integration.Service
	identities extidcap.Service
	login      extlogin.Service
	plugins    plugincap.Service
	appID      string
}

var _ Service = (*serviceImpl)(nil)

// New validates official capability dependencies while leaving app credentials fail-closed at call time.
func New(r integration.Service, ids extidcap.Service, l extlogin.Service, p plugincap.Service, appID string) (Service, error) {
	if r == nil || ids == nil || l == nil || p == nil {
		return nil, gerror.New("mini-program login requires protocol, official identity, session and plugin governance services")
	}
	return &serviceImpl{remote: r, identities: ids, login: l, plugins: p, appID: appID}, nil
}
