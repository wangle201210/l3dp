// Read masked login details for one authorized customer. The OpenID never enters the list or the audit log.

package wxauth

import (
	"context"
	"fmt"
	"lina-core/pkg/logger"
	"lina-core/pkg/plugin/capability/authcap/authz"
	"lina-core/pkg/plugin/capability/plugincap"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-core/pkg/statusflag"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
	"strconv"
	"strings"
)

// Account exposes only non-secret display data and a state-specific confirmation version.
type Account struct {
	Mobile        string `json:"mobile" dc:"脱敏登录手机号，释放后为空" eg:"138****0000"`
	WechatBound   bool   `json:"wechatBound" dc:"是否关联到当前公众号的有效微信身份" eg:"true"`
	MaskedOpenID  string `json:"maskedOpenId" dc:"脱敏后的微信标识，未绑定时为空" eg:"oTes****1234"`
	WechatBoundAt int64  `json:"wechatBoundAt" dc:"本次微信绑定时间，Unix毫秒，未记录时为0" eg:"1795996800000"`
	Released      bool   `json:"released" dc:"原账号已停用且登录手机号已释放" eg:"false"`
	Version       string `json:"version" dc:"核对账号状态的版本摘要" eg:"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"`
}

// accountState is private and must not be serialized to the operator.
type accountState struct {
	view            Account
	user            *usercap.UserInfo
	subject, openID string
}

// accountTarget intersects the protected wildcard route with platform scope and host visibility.
func (s *serviceImpl) accountTarget(ctx context.Context, id int64) (string, string, error) {
	actor, err := s.access.Operator(ctx, "l3dp:customers:read")
	if err != nil {
		return "", "", err
	}
	scope := s.biz.Current(ctx)
	if scope.UserID <= 0 || strconv.Itoa(scope.UserID) != actor || scope.TenantID != 0 || scope.IsImpersonation || scope.ActingAsTenant || scope.DataScope != 1 || scope.DataScopeUnsupported || id <= 0 {
		return "", "", domain.Denied()
	}
	var customer *entity.Customer
	if err = dao.Customer.Ctx(ctx).Fields(dao.Customer.Columns().HostUserId).Where(do.Customer{Id: id}).Scan(&customer); err != nil {
		return "", "", domain.Database(err)
	}
	if customer == nil || customer.HostUserId == actor {
		return "", "", domain.NotFound()
	}
	return actor, customer.HostUserId, nil
}

// accountState checks the current host owner before reading associated private identities.
func (s *serviceImpl) accountState(ctx context.Context, id int64, target string) (accountState, error) {
	var state accountState
	uid, err := strconv.Atoi(target)
	if err != nil || uid <= 0 || strconv.Itoa(uid) != target {
		return state, domain.NotFound()
	}
	user, err := s.users.Get(ctx, usercap.UserID(target))
	if err != nil || user == nil || string(user.ID) != target || user.TenantID != "0" {
		return state, domain.NotFound()
	}
	admin, err := s.authz.IsPlatformAdmin(ctx, authz.UserID(target))
	if err != nil {
		return state, domain.Unavailable(nil)
	}
	shop, err := dao.ShopUser.Ctx(ctx).Where(do.ShopUser{HostUserId: target, Status: domain.Active}).Exist()
	if err != nil {
		return state, domain.Database(err)
	}
	if admin || shop {
		return state, domain.Denied()
	}
	state.user = user
	if user.Username == releasedName(target) && user.Status == statusflag.Disabled {
		state.view.Released = true
		return state, nil
	}
	if !access.IsMobileLogin(user.Username) {
		return state, domain.NotFound()
	}
	enabled, err := s.plugins.State().IsProviderEnabled(ctx, plugincap.PluginID(extidcap.OwnerPluginID))
	if err != nil || !enabled {
		return state, domain.Unavailable(nil)
	}
	link, err := s.currentLink(ctx, uid)
	if err != nil {
		return state, err
	}
	state.view.Mobile = user.Username[:3] + "****" + user.Username[7:]
	if link != nil {
		state.subject = link.Subject
		state.openID = strings.TrimPrefix(bindingBase(link.Subject), s.config.AppID+":")
		state.view.WechatBound = true
		state.view.MaskedOpenID = "****"
		if len(state.openID) > 8 {
			state.view.MaskedOpenID = state.openID[:4] + "****" + state.openID[len(state.openID)-4:]
		}
	}
	event, at, err := latestAccountEvent(ctx, id, state.subject)
	if err != nil {
		return state, err
	}
	state.view.WechatBoundAt = at
	state.view.Version = bindingHash(fmt.Sprintf("%d:%s:%s:%d:%d:%s", id, target, user.Username, user.Status, event, state.subject))
	return state, nil
}

// CustomerAccount exposes only the reviewed state.
func (s *serviceImpl) CustomerAccount(ctx context.Context, id int64) (Account, error) {
	_, target, err := s.accountTarget(ctx, id)
	if err != nil {
		return Account{}, err
	}
	state, err := s.accountState(ctx, id, target)
	if err != nil {
		return Account{}, err
	}
	return state.view, nil
}

// CustomerOpenID verifies the snapshot again and records the operator without logging the value.
func (s *serviceImpl) CustomerOpenID(ctx context.Context, id int64, version string) (string, error) {
	actor, target, err := s.accountTarget(ctx, id)
	if err != nil {
		return "", err
	}
	state, err := s.accountState(ctx, id, target)
	if err != nil {
		return "", err
	}
	if state.view.Version != version || state.openID == "" {
		return "", domain.Conflict()
	}
	logger.Infof(ctx, "l3dp customer OpenID requested operator=%s customer=%d", actor, id)
	return state.openID, nil
}

// releasedName keeps the host account and all original references, without a valid mobile login.
func releasedName(target string) string { return "l3dp-released-" + target }
