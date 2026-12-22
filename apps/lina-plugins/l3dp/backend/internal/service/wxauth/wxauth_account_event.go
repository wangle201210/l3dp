// Store customer account changes separately from shop attribution. The caller
// authorizes and serializes the change and passes its transaction context here.

package wxauth

import (
	"context"
	"strings"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// accountAction identifies a completed operation.
type accountAction string

// These actions are the complete audit vocabulary in plugin_l3dp_account_event.
const (
	accountBind    accountAction = "bind"
	accountUnbind  accountAction = "unbind"
	accountRelease accountAction = "release"
)

// recordAccountEvent hashes the complete verified subject, including its generation.
// An account without WeChat may release its phone with an empty subject.
func recordAccountEvent(ctx context.Context, customerID int64, actorID string, action accountAction, subject string) error {
	if customerID <= 0 || actorID == "" || strings.TrimSpace(actorID) != actorID || strings.TrimSpace(subject) != subject {
		return domain.Invalid()
	}
	if action != accountBind && action != accountUnbind && action != accountRelease {
		return domain.Invalid()
	}
	if subject == "" && action != accountRelease {
		return domain.Invalid()
	}
	var hash string
	if subject != "" {
		hash = bindingHash(subject)
	}
	_, err := dao.AccountEvent.Ctx(ctx).Data(do.AccountEvent{
		CustomerId: customerID, ActorId: actorID, Action: action, SubjectHash: hash,
	}).Insert()
	if err != nil {
		return domain.Database(err)
	}
	return nil
}

// latestAccountEvent returns the latest event ID for optimistic concurrency.
// Never search past a release, unbind or another generation for a binding time.
func latestAccountEvent(ctx context.Context, customerID int64, subject string) (eventID int64, boundAt int64, err error) {
	if customerID <= 0 {
		return 0, 0, domain.Invalid()
	}
	cols := dao.AccountEvent.Columns()
	var row *entity.AccountEvent
	err = dao.AccountEvent.Ctx(ctx).Fields(cols.Id, cols.Action, cols.SubjectHash, cols.CreatedAt).
		Where(do.AccountEvent{CustomerId: customerID}).OrderDesc(cols.Id).Limit(1).Scan(&row)
	if err != nil {
		return 0, 0, domain.Database(err)
	}
	if row == nil {
		return 0, 0, nil
	}
	if accountAction(row.Action) == accountBind && subject != "" && row.SubjectHash == bindingHash(subject) {
		boundAt = domain.Milli(row.CreatedAt)
	}
	return row.Id, boundAt, nil
}
