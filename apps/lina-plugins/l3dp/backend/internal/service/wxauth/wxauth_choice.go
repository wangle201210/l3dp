// This file keeps the first-login choice bound to a verified, single-use, browser-only identity ticket.

package wxauth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"lina-core/pkg/logger"
	"lina-core/pkg/plugin/capability/authcap/token"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/h5url"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
)

var mobileName = regexp.MustCompile(`^1[3-9][0-9]{9}$`)

// ChoiceCookie is scoped to the plugin API. Only its digest travels in the H5 fragment.
func (s *serviceImpl) ChoiceCookie(ctx context.Context, ticket string) *http.Cookie {
	c := s.ClearCookie(ctx)
	c.Name, c.Path, c.Value = ChoiceCookieName, "/x/l3dp/api/v1", ticket
	if ticket != "" {
		c.MaxAge = 300
		c.Expires = s.now().Add(5 * time.Minute)
	}
	return c
}

// choiceState binds the form to this particular browser cookie and prevents cross-tab mixups.
func choiceState(ticket string) string {
	d := sha256.Sum256([]byte(ticket))
	return hex.EncodeToString(d[:])
}

// choice issues a fresh owner ticket, keeping merchant attribution on the original H5 path.
func (s *serviceImpl) choice(ctx context.Context, shop string, identity extidcap.VerifiedIdentity, skipped bool) (CallbackResult, error) {
	issued, err := s.identities.Ticket().IssueVerifiedTicket(ctx, identity)
	if err != nil {
		return CallbackResult{}, err
	}
	if issued == nil || issued.TicketID == "" {
		return CallbackResult{}, domain.Unavailable(nil)
	}
	destination, err := h5url.Client(shop, "")
	if err != nil {
		return CallbackResult{}, err
	}
	u, err := url.Parse(destination)
	if err != nil {
		return CallbackResult{}, domain.Invalid()
	}
	q := url.Values{"choice": {choiceState(issued.TicketID)}}
	if skipped {
		q.Set("profile", "skipped")
	} else if identity.DisplayName != "" || identity.AvatarURL != "" {
		q.Set("profile", "ready")
	}
	u.Fragment = "/wechat?" + q.Encode()
	return CallbackResult{URL: u.String(), Choice: s.ChoiceCookie(ctx, issued.TicketID)}, nil
}

// pending never trusts a subject, phone or account supplied by H5.
func (s *serviceImpl) pending(ctx context.Context, ticket string) (*extidcap.VerifiedIdentity, error) {
	if err := s.available(ctx); err != nil {
		return nil, err
	}
	if ticket == "" || len(ticket) > 128 {
		return nil, domain.Denied()
	}
	v, err := s.identities.Ticket().PeekVerifiedTicket(ctx, ticket)
	if err != nil || v == nil || v.Provider != Provider || v.PluginID != "l3dp" || v.AppContext != s.config.AppID || !strings.HasPrefix(v.Subject, s.config.AppID+":") {
		return nil, domain.Denied()
	}
	return v, nil
}

// addProfile replaces a pending ticket only for the original OpenID. A refusal still permits login.
func (s *serviceImpl) addProfile(ctx context.Context, state browserState, code string) (CallbackResult, error) {
	v, err := s.pending(ctx, state.Ticket)
	if err != nil {
		return CallbackResult{}, err
	}
	skipped := true
	if code != "" && code != "authdeny" {
		profile, e := s.remote.WechatProfile(ctx, code)
		if e == nil {
			if v.Subject != s.config.AppID+":"+profile.OpenID {
				return CallbackResult{}, domain.Denied()
			}
			v.DisplayName, v.AvatarURL = profile.DisplayName, profile.AvatarURL
			skipped = v.DisplayName == "" && v.AvatarURL == ""
		}
	}
	if _, err := s.identities.Ticket().ConsumeVerifiedTicket(ctx, state.Ticket); err != nil {
		return CallbackResult{}, domain.Denied()
	}
	if state.Owner > 0 {
		if skipped {
			return CallbackResult{URL: "/x/l3dp/h5?wechatProfile=skipped#/profile"}, nil
		}
		linked, err := s.identities.Linkage().GetLinkage(ctx, Provider, v.Subject)
		if err != nil {
			return CallbackResult{}, err
		}
		if linked == nil || linked.UserID != state.Owner {
			return CallbackResult{}, domain.Denied()
		}
		v.Email, v.Phone = linked.Email, linked.Phone
		updated, err := s.identities.Ticket().IssueVerifiedTicket(ctx, *v)
		if err != nil {
			return CallbackResult{}, err
		}
		if updated == nil {
			return CallbackResult{}, domain.Unavailable(nil)
		}
		if err = s.identities.Linkage().SyncProfile(ctx, updated.TicketID); err != nil {
			return CallbackResult{}, err
		}
		return CallbackResult{URL: "/x/l3dp/h5?wechatProfile=ready#/profile"}, nil
	}
	return s.choice(ctx, state.ShopCode, *v, skipped)
}

// checkChoice enforces the browser proof and refuses identities linked since OAuth started.
func (s *serviceImpl) checkChoice(ctx context.Context, ticket, state string) (*extidcap.VerifiedIdentity, error) {
	if !hmac.Equal([]byte(choiceState(ticket)), []byte(state)) {
		return nil, domain.Denied()
	}
	v, err := s.pending(ctx, ticket)
	if err != nil {
		return nil, err
	}
	linked, err := s.identities.Linkage().GetLinkage(ctx, Provider, v.Subject)
	if err != nil {
		return nil, err
	}
	if linked != nil {
		return nil, domain.Conflict()
	}
	return v, nil
}

// Continue explicitly opts into an independent account, with no mobile or password requirement.
func (s *serviceImpl) Continue(ctx context.Context, ticket, state string) (string, error) {
	v, err := s.checkChoice(ctx, ticket, state)
	if err != nil {
		return "", err
	}
	prepared, err := s.identities.Login().LoginPrepare(ctx, extidcap.LoginPrepareInput{TicketID: ticket, AllowAutoProvision: true})
	if err != nil {
		return "", err
	}
	if prepared == nil || prepared.Outcome != extidcap.LoginOutcomeProvisioned {
		return "", domain.Conflict()
	}
	return s.handoff(ctx, v.Subject)
}

// Bind accepts only a fresh, post-OAuth mobile login. Host sessions and existing shop ownership stay intact.
func (s *serviceImpl) Bind(ctx context.Context, ticket, state string) error {
	v, err := s.checkChoice(ctx, ticket, state)
	if err != nil {
		return err
	}
	session, err := s.sessions.Current(ctx)
	if err != nil {
		return err
	}
	if session == nil || session.LoginAt == nil || session.LoginAt.Unix() < v.IssuedAt.Unix() || session.ClientType != token.ClientTypeMobile.String() || !mobileName.MatchString(session.Username) {
		return domain.Denied()
	}
	id, err := s.access.User(ctx)
	if err != nil {
		return err
	}
	uid, err := strconv.Atoi(id)
	if err != nil || uid <= 0 || session.UserID != id {
		return domain.Denied()
	}
	if _, err = s.access.Customer(ctx); err != nil {
		return err
	}
	name := "wxbind:" + id
	guard, err := s.locks.Acquire(ctx, lockcap.AcquireInput{Name: name, Lease: time.Minute})
	if err != nil {
		return domain.Unavailable(err)
	}
	if guard == nil || !guard.Acquired {
		return domain.Conflict()
	}
	defer func() {
		if e := s.locks.Release(context.WithoutCancel(ctx), lockcap.ReleaseInput{Name: name, Ticket: guard.Ticket}); e != nil {
			logger.Warningf(ctx, "l3dp WeChat binding lock release failed: %v", e)
		}
	}()
	links, err := s.identities.Linkage().ListByUser(ctx, uid)
	if err != nil {
		return err
	}
	for _, l := range links {
		if l.Provider == Provider && l.AppContext == s.config.AppID {
			return domain.Conflict()
		}
	}
	return s.identities.Linkage().BindByTicket(ctx, uid, ticket)
}

// ProfileAuthorization anchors the second consent to the authenticated account's existing linkage.
func (s *serviceImpl) ProfileAuthorization(ctx context.Context) (Authorization, error) {
	if err := s.available(ctx); err != nil {
		return Authorization{}, err
	}
	id, err := s.access.User(ctx)
	if err != nil {
		return Authorization{}, err
	}
	uid, err := strconv.Atoi(id)
	if err != nil || uid <= 0 {
		return Authorization{}, domain.Denied()
	}
	links, err := s.identities.Linkage().ListByUser(ctx, uid)
	if err != nil {
		return Authorization{}, err
	}
	for _, l := range links {
		if l.Provider != Provider || l.AppContext != s.config.AppID || l.UserID != uid {
			continue
		}
		issued, err := s.identities.Ticket().IssueVerifiedTicket(ctx, extidcap.VerifiedIdentity{Provider: Provider, PluginID: "l3dp", Subject: l.Subject, SubjectKind: l.SubjectKind, AppContext: l.AppContext, IssuedAt: s.now()})
		if err != nil {
			return Authorization{}, err
		}
		if issued == nil || issued.TicketID == "" {
			return Authorization{}, domain.Unavailable(nil)
		}
		return s.authorize(ctx, "", issued.TicketID, uid)
	}
	return Authorization{}, domain.Denied()
}
