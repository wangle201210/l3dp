// Retire only the plugin's current WeChat generation. The official self-service
// unlink contract is never invoked on behalf of another person.

package wxauth

import (
	"context"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/logger"
	"lina-core/pkg/plugin/capability/capmodel"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-core/pkg/plugin/capability/sessioncap"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-core/pkg/statusflag"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// lockAccount serializes mobile binds, linked sign-ins and administrator releases.
func (s *serviceImpl) lockAccount(ctx context.Context, id string) (func(), error) {
	name := "wxbind:" + id
	guard, err := s.locks.Acquire(ctx, lockcap.AcquireInput{Name: name, Lease: time.Minute})
	if err != nil {
		return nil, domain.Unavailable(err)
	}
	if guard == nil || !guard.Acquired {
		return nil, domain.Conflict()
	}
	return func() {
		if e := s.locks.Release(context.WithoutCancel(ctx), lockcap.ReleaseInput{Name: name, Ticket: guard.Ticket}); e != nil {
			logger.Warningf(ctx, "l3dp WeChat binding lock release failed")
		}
	}, nil
}

// ReleaseAccount uses the same transaction for the generation, audit record and host user update.
func (s *serviceImpl) ReleaseAccount(ctx context.Context, id int64, version string, releaseMobile bool) error {
	actor, target, err := s.accountTarget(ctx, id)
	if err != nil {
		return err
	}
	unlock, err := s.lockAccount(ctx, target)
	if err != nil {
		return err
	}
	defer unlock()
	var username string
	err = dao.Customer.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var customer *entity.Customer
		if e := dao.Customer.Ctx(ctx).Where(do.Customer{Id: id, HostUserId: target}).LockUpdate().Scan(&customer); e != nil {
			return domain.Database(e)
		}
		if customer == nil {
			return domain.NotFound()
		}
		state, e := s.accountState(ctx, id, target)
		if e != nil {
			return e
		}
		if state.view.Released || state.view.Version != version || (!state.view.WechatBound && !releaseMobile) {
			return domain.Conflict()
		}
		username = state.user.Username
		if state.view.WechatBound {
			base := bindingBase(state.subject)
			generation, e := s.generations.current(ctx, base)
			if e != nil {
				return e
			}
			if bindingSubject(base, generation) != state.subject {
				return domain.Conflict()
			}
			if e = s.generations.advance(ctx, base, generation); e != nil {
				return e
			}
		}
		if !releaseMobile {
			return recordAccountEvent(ctx, id, actor, accountUnbind, state.subject)
		}
		if e = recordAccountEvent(ctx, id, actor, accountRelease, state.subject); e != nil {
			return e
		}
		var (
			name     = releasedName(target)
			email    = ""
			disabled = statusflag.Disabled
		)
		if e = s.users.Update(ctx, usercap.UpdateInput{ID: state.user.ID, Username: &name, Email: &email, Status: &disabled}); e != nil {
			return domain.Unavailable(nil)
		}
		updated, e := s.users.Get(ctx, state.user.ID)
		if e != nil || updated == nil || updated.ID != state.user.ID || updated.Status != disabled || updated.Username != name {
			return domain.Conflict()
		}
		return nil
	})
	if err != nil {
		return err
	}
	// Host sessions are external to the business transaction. Only invalidate after commit.
	revokeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err = s.revokeCustomerSessions(revokeCtx, target, username); err != nil {
		logger.Warningf(ctx, "l3dp account release committed but session revocation failed operator=%s customer=%d", actor, id)
		return bizerr.NewCode(domain.CodeSessionRevokePending)
	}
	return nil
}

// revokeCustomerSessions filters username search hits by the immutable ID before revoking them.
func (s *serviceImpl) revokeCustomerSessions(ctx context.Context, target, username string) error {
	// Revocation removes rows from the result. Read the first page again only on overflow.
	for attempt := 0; attempt < 5; attempt++ {
		page, err := s.sessions.List(ctx, sessioncap.ListInput{Username: username, Page: capmodel.PageRequest{PageNum: 1, PageSize: sessioncap.MaxEnsureVisible}})
		if err != nil {
			return err
		}
		if page == nil {
			return domain.Unavailable(nil)
		}
		ids := make([]sessioncap.SessionID, 0, len(page.Items))
		for _, session := range page.Items {
			if session != nil && session.UserID == target && session.ID != "" {
				ids = append(ids, session.ID)
			}
		}
		if len(ids) > 0 {
			if err = s.sessions.RevokeMany(ctx, ids); err != nil {
				return err
			}
		}
		if page.Total <= len(page.Items) {
			return nil
		}
		if len(ids) == 0 {
			break
		}
	}
	return domain.Unavailable(nil)
}

// lockLinkedLogin rejects a callback prepared against a now-retired subject.
func (s *serviceImpl) lockLinkedLogin(ctx context.Context, uid int, base string, generation int64) (func(), error) {
	if uid <= 0 {
		return nil, domain.Denied()
	}
	unlock, err := s.lockAccount(ctx, strconv.Itoa(uid))
	if err != nil {
		return nil, err
	}
	current, err := s.generations.current(ctx, base)
	if err != nil || current != generation {
		unlock()
		if err != nil {
			return nil, err
		}
		return nil, domain.Conflict()
	}
	return unlock, nil
}
