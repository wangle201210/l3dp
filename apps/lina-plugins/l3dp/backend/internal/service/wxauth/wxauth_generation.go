// Keep a per-WeChat binding generation without changing another account's official identity link.
package wxauth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"strconv"
	"strings"
	"time"

	"lina-core/pkg/plugin/capability/authcap/extlogin/extidspi"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
)

// A missing provider can produce this code too. It is never sufficient on its own.
const missingExternalUser = "AUTH_EXTERNAL_USER_NOT_PROVISIONED"

type bindingGenerations interface {
	current(ctx context.Context, base string) (int64, error)
	advance(ctx context.Context, base string, previous int64) error
}

type databaseGenerations struct{}

func bindingHash(base string) string {
	sum := sha256.Sum256([]byte(base))
	return hex.EncodeToString(sum[:])
}

func validOpenID(openID string) bool {
	return openID != "" && !strings.Contains(openID, ":") && strings.TrimSpace(openID) == openID
}

func bindingBase(subject string) string {
	app, rest, _ := strings.Cut(subject, ":")
	openID, _, _ := strings.Cut(rest, ":")
	return app + ":" + openID
}

func bindingSubject(base string, generation int64) string {
	if generation == 0 {
		return base
	}
	return base + ":" + strconv.FormatInt(generation, 10)
}

func (databaseGenerations) current(ctx context.Context, base string) (int64, error) {
	var row *entity.WechatBinding
	if err := dao.WechatBinding.Ctx(ctx).Where(do.WechatBinding{IdentityHash: bindingHash(base)}).Scan(&row); err != nil {
		return 0, domain.Database(err)
	}
	if row == nil {
		return 0, nil
	}
	return row.Generation, nil
}

// A single compare-and-set prevents overlapping callbacks from skipping the winning binding.
func (databaseGenerations) advance(ctx context.Context, base string, previous int64) error {
	if previous < 0 || previous == math.MaxInt64 {
		return domain.Invalid()
	}
	key := bindingHash(base)
	m := dao.WechatBinding.Ctx(ctx)
	var affected int64
	if previous == 0 {
		result, err := m.Data(do.WechatBinding{IdentityHash: key, Generation: int64(1)}).OnConflict(dao.WechatBinding.Columns().IdentityHash).InsertIgnore()
		if err != nil {
			return domain.Database(err)
		}
		affected, err = result.RowsAffected()
		if err != nil {
			return domain.Database(err)
		}
	} else {
		var err error
		affected, err = m.Where(do.WechatBinding{IdentityHash: key, Generation: previous}).Data(do.WechatBinding{Generation: previous + 1}).UpdateAndGetAffected()
		if err != nil {
			return domain.Database(err)
		}
	}
	if affected != 1 {
		return domain.Conflict()
	}
	return nil
}

// rebindDeleted runs only after browser state, OAuth and the host's login decision.
// Other failures, including disabled accounts and missing visibility, must never rotate the binding.
func (s *serviceImpl) rebindDeleted(ctx context.Context, shop string, principal extidcap.VerifiedIdentity, prepared *extidcap.LoginPrepareResult, base string, generation int64) (CallbackResult, error) {
	link := prepared.Linkage
	if link == nil || prepared.UserID <= 0 || link.UserID != prepared.UserID || link.Provider != Provider || link.Subject != principal.Subject || link.SubjectKind != principal.SubjectKind || link.AppContext != principal.AppContext || link.PluginID != principal.PluginID {
		return CallbackResult{}, domain.Denied()
	}
	if err := s.available(ctx); err != nil {
		return CallbackResult{}, err
	}
	if err := s.confirmMissingUser(ctx, link.UserID); err != nil {
		return CallbackResult{}, err
	}
	current, err := s.identities.Linkage().GetLinkage(ctx, Provider, principal.Subject)
	if err != nil {
		return CallbackResult{}, err
	}
	if current == nil || current.UserID != link.UserID || current.PluginID != link.PluginID || current.AppContext != link.AppContext || current.Subject != link.Subject || current.Provider != link.Provider || current.SubjectKind != link.SubjectKind {
		return CallbackResult{}, domain.Conflict()
	}
	if err = s.generations.advance(ctx, base, generation); err != nil {
		return CallbackResult{}, err
	}
	principal.Subject = bindingSubject(base, generation+1)
	principal.SubjectKind = extidspi.SubjectKindCustom
	return s.choice(ctx, shop, principal, false)
}

// The pre-login HTTP scope has no user. A platform lifecycle check is restricted
// to the one ID returned by the verified identity owner. Never return the user projection.
func confirmMissingUser(ctx, platform context.Context, owner usercap.Service, uid int) error {
	id := usercap.UserID(strconv.Itoa(uid))
	check, cancel := context.WithTimeout(platform, 3*time.Second)
	defer cancel()
	stop := context.AfterFunc(ctx, cancel)
	defer stop()
	users, err := owner.BatchGet(check, []usercap.UserID{id})
	if err != nil {
		return domain.Unavailable(err)
	}
	if ctx.Err() != nil || check.Err() != nil || users == nil || users.Items == nil || len(users.Items) != 0 || len(users.MissingIDs) != 1 || users.MissingIDs[0] != id {
		return domain.Denied()
	}
	return nil
}
