// This file checks identity ownership before any host account is created or logged in.

package wxauth

import (
	"context"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/authcap/extlogin"
	"lina-core/pkg/plugin/capability/authcap/extlogin/extidspi"
	"lina-core/pkg/plugin/capability/plugincap"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/h5url"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
)

// available checks the official identity provider before consuming a code or ticket.
func (s *serviceImpl) available(ctx context.Context) error {
	if s.config.AppID == "" || s.config.AppSecret == "" {
		return domain.Unavailable(nil)
	}
	active, err := s.plugins.State().IsProviderEnabled(ctx, plugincap.PluginID(extidcap.OwnerPluginID))
	if err != nil {
		return err
	}
	if !active {
		return domain.Unavailable(nil)
	}
	return nil
}

// startLogin resolves existing accounts silently. Unlinked identities must complete a password-backed mobile binding.
func (s *serviceImpl) startLogin(ctx context.Context, code, shop string) (CallbackResult, error) {
	if err := s.available(ctx); err != nil {
		return CallbackResult{}, err
	}
	identity, err := s.remote.WechatOAuthIdentity(ctx, code)
	if err != nil {
		return CallbackResult{}, err
	}
	if !validOpenID(identity.OpenID) {
		return CallbackResult{}, domain.Denied()
	}
	base := s.config.AppID + ":" + identity.OpenID
	generation, err := s.generations.current(ctx, base)
	if err != nil {
		return CallbackResult{}, err
	}
	principal := extidcap.VerifiedIdentity{Provider: Provider, Subject: bindingSubject(base, generation), SubjectKind: extidspi.SubjectKindOpenID, AppContext: s.config.AppID, PluginID: "l3dp", IssuedAt: s.now().UTC()}
	if generation > 0 {
		principal.SubjectKind = extidspi.SubjectKindCustom
	}
	if identity.UnionID != "" {
		principal.SecondarySubjects = []extidspi.SecondarySubject{{Kind: extidspi.SubjectKindUnionID, Value: identity.UnionID}}
	}
	prepared, err := s.identities.Login().LoginPrepare(ctx, extidcap.LoginPrepareInput{Identity: &principal, AllowAutoProvision: false})
	if err != nil {
		return CallbackResult{}, err
	}
	if prepared == nil {
		return CallbackResult{}, domain.Denied()
	}
	switch prepared.Outcome {
	case extidcap.LoginOutcomeNeedsBind:
		return s.choice(ctx, shop, principal, false)
	case extidcap.LoginOutcomeLinked:
		unlock, err := s.lockLinkedLogin(ctx, prepared.UserID, base, generation)
		if err != nil {
			return CallbackResult{}, err
		}
		defer unlock()
		out, err := s.login.LoginByVerifiedIdentity(ctx, extlogin.LoginInput{Provider: Provider, Subject: principal.Subject})
		if err != nil {
			if failure, ok := bizerr.As(err); ok && failure.RuntimeCode() == missingExternalUser {
				return s.rebindDeleted(ctx, shop, principal, prepared, base, generation)
			}
			return CallbackResult{}, err
		}
		handoff, err := s.handoff(out)
		if err != nil {
			return CallbackResult{}, err
		}
		target, err := h5url.Client(shop, handoff)
		return CallbackResult{URL: target, Choice: s.ChoiceCookie(ctx, "")}, err
	default:
		return CallbackResult{}, domain.Denied()
	}
}

// handoff leaves session issuance and one-use delivery with their existing owners.
func (s *serviceImpl) handoff(out *extlogin.LoginOutput) (string, error) {
	if out == nil || out.AccessToken == "" || out.PreToken != "" {
		return "", domain.Denied()
	}
	id, err := s.handoffs.CreateFromHost(out)
	if err != nil {
		return "", err
	}
	if id == "" {
		return "", domain.Unavailable(nil)
	}
	return id, nil
}
