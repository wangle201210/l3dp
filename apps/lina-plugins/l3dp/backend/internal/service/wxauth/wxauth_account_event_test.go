// Verify the immutable account history and generation-sensitive timestamps
// using an isolated PostgreSQL transaction, rolled back after each test.

package wxauth

import (
	"context"
	"errors"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/bizerr"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

func TestAccountEventHistory(t *testing.T) {
	setupGenerationDB(t)
	rollback := errors.New("rollback account history")
	err := dao.AccountEvent.Transaction(t.Context(), func(ctx context.Context, _ gdb.TX) error {
		actor, err := domain.Number("actor-")
		if err != nil {
			return err
		}
		customer, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: actor}).InsertAndGetId()
		if err != nil {
			return err
		}
		const base = "wx-app:verified-openid"
		other := bindingSubject(base, 1)
		if id, at, e := latestAccountEvent(ctx, customer, base); e != nil || id != 0 || at != 0 {
			t.Errorf("no events: id=%d time=%d err=%v", id, at, e)
			return rollback
		}
		for _, invalid := range []accountAction{accountBind, accountUnbind} {
			if e := recordAccountEvent(ctx, customer, actor, invalid, ""); !bizerr.Is(e, domain.CodeInvalid) {
				t.Errorf("accepted %q with empty subject: %v", invalid, e)
				return rollback
			}
		}
		if e := recordAccountEvent(ctx, customer, actor, "unknown", base); !bizerr.Is(e, domain.CodeInvalid) {
			t.Errorf("unexpected action accepted: %v", e)
			return rollback
		}
		otherCustomer, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: actor + "-other"}).InsertAndGetId()
		if err != nil {
			return err
		}
		var lastID int64
		for i, step := range []struct {
			action  accountAction
			subject string
		}{
			{accountBind, base}, {accountUnbind, base}, {accountBind, other},
			{accountRelease, other}, {accountRelease, ""},
		} {
			if err = recordAccountEvent(ctx, customer, actor, step.action, step.subject); err != nil {
				return err
			}
			var row entity.AccountEvent
			if err = dao.AccountEvent.Ctx(ctx).Where(do.AccountEvent{CustomerId: customer}).
				OrderDesc(dao.AccountEvent.Columns().Id).Limit(1).Scan(&row); err != nil {
				return err
			}
			var hash string
			if step.subject != "" {
				hash = bindingHash(step.subject)
			}
			if row.Id <= lastID || row.ActorId != actor || row.Action != string(step.action) || row.SubjectHash != hash || row.CreatedAt == nil {
				t.Errorf("inconsistent audit event at step %d", i)
				return rollback
			}
			lastID = row.Id
			for _, subject := range []string{base, other, ""} {
				var want int64
				if step.action == accountBind && subject == step.subject {
					want = row.CreatedAt.UnixMilli()
				}
				id, at, e := latestAccountEvent(ctx, customer, subject)
				if e != nil || id != lastID || at != want {
					t.Errorf("step %d: id=%d time=%d want=%d err=%v", i, id, at, want, e)
					return rollback
				}
			}
		}
		if id, at, e := latestAccountEvent(ctx, otherCustomer, base); e != nil || id != 0 || at != 0 {
			t.Errorf("another customer's history: id=%d time=%d err=%v", id, at, e)
		}
		count, err := dao.AccountEvent.Ctx(ctx).Where(do.AccountEvent{CustomerId: customer}).Count()
		if err != nil {
			return err
		}
		if count != 5 {
			t.Errorf("history was lost: %d events", count)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
