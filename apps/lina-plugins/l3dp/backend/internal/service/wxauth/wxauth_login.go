// This file exchanges verified WeChat identities for official host sessions without trusting client IDs.

package wxauth

import (
	"context"
	"lina-core/pkg/plugin/capability/authcap/extlogin"
	"lina-core/pkg/plugin/capability/authcap/extlogin/extidspi"
	"lina-core/pkg/plugin/capability/plugincap"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/payment"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
	"strings"
	"time"
)

// Login never trusts an openid, user identifier or profile supplied by the client.
func (s *serviceImpl) Login(ctx context.Context, code string) (Session, error) {
	if strings.TrimSpace(code) == "" || len(code) > 512 {
		return Session{}, domain.Invalid()
	}
	if s.appID == "" {
		return Session{}, domain.Unavailable(nil)
	}
	enabled, err := s.plugins.State().IsProviderEnabled(ctx, plugincap.PluginID(extidcap.OwnerPluginID))
	if err != nil {
		return Session{}, err
	}
	if !enabled {
		return Session{}, domain.Unavailable(nil)
	}
	identity, err := s.remote.WechatIdentity(ctx, code)
	if err != nil {
		return Session{}, err
	}
	if identity.OpenID == "" {
		return Session{}, domain.Invalid()
	}
	principal := &extidcap.VerifiedIdentity{Provider: payment.Provider, Subject: s.appID + ":" + identity.OpenID, SubjectKind: extidspi.SubjectKindOpenID, AppContext: s.appID, PluginID: "l3dp", IssuedAt: time.Now().UTC()}
	if identity.UnionID != "" {
		principal.SecondarySubjects = []extidspi.SecondarySubject{{Kind: extidspi.SubjectKindUnionID, Value: identity.UnionID}}
	}
	prepared, err := s.identities.Login().LoginPrepare(ctx, extidcap.LoginPrepareInput{Identity: principal, AllowAutoProvision: true})
	if err != nil {
		return Session{}, err
	}
	if prepared == nil || (prepared.Outcome != extidcap.LoginOutcomeLinked && prepared.Outcome != extidcap.LoginOutcomeProvisioned) {
		return Session{}, domain.Denied()
	}
	out, err := s.login.LoginByVerifiedIdentity(ctx, extlogin.LoginInput{Provider: payment.Provider, Subject: principal.Subject})
	if err != nil {
		return Session{}, err
	}
	if out == nil || out.AccessToken == "" || out.PreToken != "" {
		return Session{}, domain.Denied()
	}
	return Session{AccessToken: out.AccessToken, RefreshToken: out.RefreshToken}, nil
}
