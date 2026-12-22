// Resolve the current mobile-login link using the identity owner's public contract.
// Retired subjects remain in the owner directory and must never authorize a new session.

package wxauth

import (
	"context"
	"lina-core/pkg/plugin/capability/authcap/extlogin/extidspi"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
	"strings"
)

// currentLink ignores old generations, including earlier bindings to this same user.
// The owner list omits PluginID, so check the single winning subject with GetLinkage.
func (s *serviceImpl) currentLink(ctx context.Context, uid int) (*extidcap.LinkageDetail, error) {
	links, err := s.identities.Linkage().ListByUser(ctx, uid)
	if err != nil {
		return nil, err
	}
	var candidates []extidcap.LinkageDetail
	for _, link := range links {
		if link.Provider != Provider {
			continue
		}
		if s.config.AppID == "" {
			return nil, domain.Unavailable(nil)
		}
		if link.AppContext != s.config.AppID {
			continue
		}
		base := bindingBase(link.Subject)
		if link.UserID != uid || !strings.HasPrefix(base, s.config.AppID+":") || !validOpenID(strings.TrimPrefix(base, s.config.AppID+":")) {
			return nil, domain.Conflict()
		}
		candidates = append(candidates, link)
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	generations, err := s.linkGenerations(ctx, candidates)
	if err != nil {
		return nil, err
	}
	var active *extidcap.LinkageDetail
	for i, link := range candidates {
		base := bindingBase(link.Subject)
		current := generations[bindingHash(base)]
		if link.Subject != bindingSubject(base, current) {
			continue
		}
		kind := extidspi.SubjectKindOpenID
		if current > 0 {
			kind = extidspi.SubjectKindCustom
		}
		if active != nil || link.SubjectKind != kind {
			return nil, domain.Conflict()
		}
		active = &candidates[i]
	}
	if active == nil {
		return nil, nil
	}
	owner, err := s.identities.Linkage().GetLinkage(ctx, Provider, active.Subject)
	if err != nil {
		return nil, err
	}
	if owner == nil || owner.UserID != uid || owner.Provider != Provider || owner.PluginID != "l3dp" || owner.AppContext != s.config.AppID || owner.Subject != active.Subject || owner.SubjectKind != active.SubjectKind {
		return nil, domain.Conflict()
	}
	return owner, nil
}

// linkGenerations performs a single indexed lookup even after repeated releases.
func (s *serviceImpl) linkGenerations(ctx context.Context, links []extidcap.LinkageDetail) (map[string]int64, error) {
	keys := make([]string, len(links))
	for i, link := range links {
		keys[i] = bindingHash(bindingBase(link.Subject))
	}
	result := make(map[string]int64, len(keys))
	if len(keys) == 1 {
		n, err := s.generations.current(ctx, bindingBase(links[0].Subject))
		result[keys[0]] = n
		return result, err
	}
	var rows []*entity.WechatBinding
	if err := dao.WechatBinding.Ctx(ctx).WhereIn(dao.WechatBinding.Columns().IdentityHash, keys).Scan(&rows); err != nil {
		return nil, domain.Database(err)
	}
	for _, row := range rows {
		result[row.IdentityHash] = row.Generation
	}
	return result, nil
}
