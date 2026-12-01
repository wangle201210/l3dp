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

// exchange never trusts an openid, user identifier or profile supplied by the client.
func (s *serviceImpl) exchange(ctx context.Context, code string) (*extlogin.LoginOutput, error) {
	if strings.TrimSpace(code) == "" || len(code) > 512 {
		return nil, domain.Invalid()
	}
	if s.config.AppID == "" {
		return nil, domain.Unavailable(nil)
	}
	enabled, err := s.plugins.State().IsProviderEnabled(ctx, plugincap.PluginID(extidcap.OwnerPluginID))
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, domain.Unavailable(nil)
	}
	identity, err := s.remote.WechatOAuthIdentity(ctx, code)
	if err != nil {
		return nil, err
	}
	if identity.OpenID == "" {
		return nil, domain.Invalid()
	}
	principal := &extidcap.VerifiedIdentity{Provider: payment.Provider, Subject: s.config.AppID + ":" + identity.OpenID, SubjectKind: extidspi.SubjectKindOpenID, AppContext: s.config.AppID, PluginID: "l3dp", IssuedAt: time.Now().UTC()}
	if identity.UnionID != "" {
		principal.SecondarySubjects = []extidspi.SecondarySubject{{Kind: extidspi.SubjectKindUnionID, Value: identity.UnionID}}
	}
	prepared, err := s.identities.Login().LoginPrepare(ctx, extidcap.LoginPrepareInput{Identity: principal, AllowAutoProvision: true})
	if err != nil {
		return nil, err
	}
	if prepared == nil || (prepared.Outcome != extidcap.LoginOutcomeLinked && prepared.Outcome != extidcap.LoginOutcomeProvisioned) {
		return nil, domain.Denied()
	}
	out, err := s.login.LoginByVerifiedIdentity(ctx, extlogin.LoginInput{Provider: payment.Provider, Subject: principal.Subject})
	if err != nil {
		return nil, err
	}
	if out == nil || out.AccessToken == "" || out.PreToken != "" {
		return nil, domain.Denied()
	}
	return out, nil
}
