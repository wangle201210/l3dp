// This file validates the complete staff routing document and publishes it under
// the host configuration lock. It stores no OAuth secrets or access tokens.

package staffalert

import (
	"context"
	"encoding/json"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"lina-core/pkg/logger"
	"lina-core/pkg/plugin/capability/hostconfigcap"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-plugin-l3dp/backend/internal/domain"
)

// Config is the platform-only editing document. EnabledSince is set by the server on every revision.
type Config struct {
	Version      int64    `json:"version" dc:"当前配置版本，初始为0，保存时回传" eg:"1"`
	AppID        string   `json:"appId" dc:"当前服务号的应用标识，须与登录服务号一致" eg:"wx1234567890abcdef"`
	EnabledSince int64    `json:"enabledSince" dc:"本版配置生效时刻，Unix timestamp in milliseconds，初始为0，保存时由服务端生成" eg:"1795996800000"`
	Staff        []Member `json:"staff" dc:"已关注本服务号并同意接收提醒的工作人员，最多20人" eg:"[]"`
	Rules        []Rule   `json:"rules" dc:"固定四类业务提醒，每类一条" eg:"[]"`
}

// storedConfig keeps per-recipient consent boundaries out of the editable HTTP document.
// The active recipient set and its timestamps are published atomically under the same host lock.
type storedConfig struct {
	Config
	Since map[Kind]map[string]int64 `json:"sinceUnixNano"`
}

// publish preserves continuous opt-in even when a name, template or unrelated category changes.
func publish(current storedConfig, next Config, now time.Time) storedConfig {
	next.EnabledSince = now.UnixMilli()
	next.Version++
	out := storedConfig{Config: next, Since: make(map[Kind]map[string]int64)}
	for _, rule := range next.Rules {
		if !rule.Enabled {
			continue
		}
		since := make(map[string]int64, len(rule.Recipients))
		for _, id := range rule.Recipients {
			since[id] = current.Since[rule.Kind][id]
			if since[id] == 0 {
				since[id] = now.UnixNano()
			}
		}
		out.Since[rule.Kind] = since
	}
	return out
}

// Member identifies an opted-in employee by the current official account's OpenID.
type Member struct {
	Name   string `json:"name" dc:"工作人员显示名，1至32字" eg:"王老师"`
	OpenID string `json:"openId" dc:"工作人员在本服务号下的唯一OpenID，16至64位" eg:"oExampleStaffOpenId123456789"`
}

// Rule names only built-in values. Free-form text cannot be sent as a template field.
type Rule struct {
	Kind       Kind              `json:"kind" dc:"painting待上色报价、paid支付成功待审图、consultation新咨询、reprint补印申请" eg:"paid"`
	Enabled    bool              `json:"enabled" dc:"是否向该类接收人发送微信提醒，默认关闭" eg:"false"`
	TemplateID string            `json:"templateId" dc:"本服务号已选用的业务模板ID，停用时可空" eg:"template_example"`
	Recipients []string          `json:"recipients" dc:"已配置工作人员的OpenID列表，启用时至少一人" eg:"[]"`
	Fields     map[string]string `json:"fields" dc:"模板键映射至task事项、service服务名、time发生时间、submittedAt提交时间、reference业务编号、amount实付金额（仅支付）、status状态或id编号" eg:"{}"`
}

// Template exposes the official template's usable fields without sample or literal content.
type Template struct {
	ID     string  `json:"id" dc:"本服务号的业务模板ID" eg:"template_example"`
	Title  string  `json:"title" dc:"业务模板标题" eg:"订单处理提醒"`
	Fields []Field `json:"fields" dc:"按模板内容顺序排列的可用字段" eg:"[]"`
}

// Field is a WeChat parameter key paired with its original label.
type Field struct {
	Key   string `json:"key" dc:"微信模板字段标识" eg:"thing1"`
	Label string `json:"label" dc:"模板字段名称，缺省使用字段标识" eg:"待办事项"`
}

// Keep one document and one platform lock shared across hosts, with bounded employee and field sets.
const (
	alertConfigKey   hostconfigcap.SysConfigKey = "l3dp.wechat_alerts"
	configLockName                              = "wechat-alerts-config"
	managePermission                            = "l3dp:wechat-alerts:manage"
	maxConfigBytes                              = 32 * 1024
	maxStaff                                    = 20
	maxFields                                   = 20
)

// Only WeChat identifiers and known template placeholders are accepted.
var (
	memberIDPattern    = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)
	templateIDPattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	fieldPattern       = regexp.MustCompile(`^(thing|short_thing|character_string|time|amount|const|phrase|number)[0-9]{0,4}$`)
	placeholderPattern = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_]+)\.DATA\s*\}\}`)
)

// defaultConfig disables all categories until the first authorized save.
func defaultConfig(appID string) Config {
	cfg := Config{AppID: appID, Staff: []Member{}}
	for _, kind := range []Kind{Painting, Paid, Consultation, Reprint} {
		cfg.Rules = append(cfg.Rules, Rule{Kind: kind, Recipients: []string{}, Fields: map[string]string{}})
	}
	return cfg
}

// allowedMapping binds each protocol type to the values the dispatcher can safely produce.
func allowedMapping(kind Kind, key, value string) bool {
	parts := fieldPattern.FindStringSubmatch(key)
	if parts == nil {
		return false
	}
	switch parts[1] {
	case "thing", "short_thing":
		return value == "task" || value == "service"
	case "time":
		return value == "time" || value == "submittedAt"
	case "character_string":
		return value == "reference"
	case "amount":
		return kind == Paid && value == "amount"
	case "const", "phrase":
		return value == "status"
	case "number":
		return value == "id"
	}
	return false
}

// validRule checks local invariants both before a save and on every unattended read.
func validRule(rule Rule, staff map[string]bool) bool {
	switch rule.Kind {
	case Painting, Paid, Consultation, Reprint:
	default:
		return false
	}
	if len(rule.Recipients) > len(staff) || len(rule.Fields) > maxFields {
		return false
	}
	if rule.Enabled && (rule.TemplateID == "" || len(rule.Fields) == 0 || len(rule.Recipients) == 0) {
		return false
	}
	if rule.TemplateID == "" && len(rule.Fields) > 0 || rule.TemplateID != "" && !templateIDPattern.MatchString(rule.TemplateID) {
		return false
	}
	seen := make(map[string]bool, len(rule.Recipients))
	for _, id := range rule.Recipients {
		if !staff[id] || seen[id] {
			return false
		}
		seen[id] = true
	}
	for key, value := range rule.Fields {
		if !allowedMapping(rule.Kind, key, value) {
			return false
		}
	}
	return true
}

// validConfig rejects unknown categories, malformed identities and cross-account copies.
func validConfig(c Config, appID string) bool {
	if c.AppID != appID || c.Version < 0 || len(c.Staff) > maxStaff || len(c.Rules) != 4 {
		return false
	}
	staff := make(map[string]bool, len(c.Staff))
	for _, member := range c.Staff {
		if staff[member.OpenID] || !memberIDPattern.MatchString(member.OpenID) {
			return false
		}
		if strings.TrimSpace(member.Name) == "" || !utf8.ValidString(member.Name) ||
			utf8.RuneCountInString(member.Name) > 32 || strings.IndexFunc(member.Name, unicode.IsControl) >= 0 {
			return false
		}
		staff[member.OpenID] = true
	}
	kinds := make(map[Kind]bool, 4)
	for _, rule := range c.Rules {
		if kinds[rule.Kind] || !validRule(rule, staff) || rule.Enabled && appID == "" {
			return false
		}
		kinds[rule.Kind] = true
	}
	return true
}

// load uses the host's platform scope. Corrupt configuration never falls back to sending.
func (s *serviceImpl) load(ctx context.Context) (storedConfig, error) {
	rows, err := s.config.BatchGet(ctx, []hostconfigcap.SysConfigKey{alertConfigKey})
	if err != nil || rows == nil {
		return storedConfig{}, domain.Unavailable(err)
	}
	row := rows.Items[alertConfigKey]
	if row == nil {
		return storedConfig{Config: defaultConfig(s.appID)}, nil
	}
	if len(row.Value) > maxConfigBytes || !utf8.ValidString(row.Value) || !json.Valid([]byte(row.Value)) {
		return storedConfig{}, domain.Unavailable(nil)
	}
	var c storedConfig
	decoder := json.NewDecoder(strings.NewReader(row.Value))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&c) != nil || c.Version <= 0 || c.EnabledSince <= 0 || !validConfig(c.Config, c.AppID) {
		return storedConfig{}, domain.Unavailable(nil)
	}
	if c.AppID != s.appID {
		// Keep the optimistic version, but never send to or display another account's staff.
		fresh := defaultConfig(s.appID)
		fresh.Version = c.Version
		return storedConfig{Config: fresh}, nil
	}
	// Only the active routes are authoritative. A document without individual
	// timestamps uses its original publication time for those routes.
	if c.Since == nil {
		c.Since = publish(storedConfig{}, c.Config, time.UnixMilli(c.EnabledSince)).Since
	}
	for _, rule := range c.Rules {
		members := c.Since[rule.Kind]
		if !rule.Enabled {
			delete(c.Since, rule.Kind)
			continue
		}
		if len(members) != len(rule.Recipients) {
			return storedConfig{}, domain.Unavailable(nil)
		}
		for _, id := range rule.Recipients {
			if members[id] <= 0 {
				return storedConfig{}, domain.Unavailable(nil)
			}
		}
	}
	return c, nil
}

// Get restricts employee identifiers to authorized platform staff.
func (s *serviceImpl) Get(ctx context.Context) (Config, error) {
	if _, err := s.access.Operator(ctx, managePermission); err != nil {
		return Config{}, err
	}
	current, err := s.load(ctx)
	return current.Config, err
}

// parseFields excludes unsupported or malformed templates as a whole instead of silently skipping placeholders.
func parseFields(content string) []Field {
	if len(content) > 8192 {
		return nil
	}
	matches := placeholderPattern.FindAllStringSubmatchIndex(content, maxFields+1)
	if len(matches) == 0 || len(matches) > maxFields {
		return nil
	}
	fields := make([]Field, 0, len(matches))
	seen := make(map[string]bool, len(matches))
	from := 0
	for _, m := range matches {
		prefix, key := content[from:m[0]], content[m[2]:m[3]]
		if strings.ContainsAny(prefix, "{}") || !fieldPattern.MatchString(key) || seen[key] {
			return nil
		}
		seen[key] = true
		label := strings.Trim(strings.TrimSpace(prefix[strings.LastIndexAny(prefix, "\r\n")+1:]), " :：\t")
		if label == "" || utf8.RuneCountInString(label) > 64 {
			label = key
		}
		fields = append(fields, Field{Key: key, Label: label})
		from = m[1]
	}
	if strings.ContainsAny(content[from:], "{}") {
		return nil
	}
	return fields
}

// Templates returns one bounded provider list and never exposes a one-time subscription template.
func (s *serviceImpl) Templates(ctx context.Context) ([]Template, error) {
	if _, err := s.access.Operator(ctx, managePermission); err != nil {
		return nil, err
	}
	return s.templates(ctx)
}

// templates performs one provider call for all rules and omits templates containing unsupported data.
func (s *serviceImpl) templates(ctx context.Context) ([]Template, error) {
	if s.appID == "" {
		return nil, domain.Unavailable(nil)
	}
	list, err := s.remote.WechatTemplates(ctx)
	if err != nil {
		return nil, err
	}
	if len(list) > 100 {
		return nil, domain.Unavailable(nil)
	}
	out := make([]Template, 0, len(list))
	for _, t := range list {
		title := strings.TrimSpace(t.Title)
		if title == "" || title == "订阅模板消息" || utf8.RuneCountInString(title) > 128 || !templateIDPattern.MatchString(t.ID) {
			continue
		}
		if fields := parseFields(t.Content); len(fields) > 0 {
			out = append(out, Template{ID: t.ID, Title: title, Fields: fields})
		}
	}
	return out, nil
}

// needsTemplates lets administrators disable routes or remove recipients even when WeChat is unavailable.
func needsTemplates(next, current Config) bool {
	for _, rule := range next.Rules {
		if !rule.Enabled {
			continue
		}
		prior := slices.IndexFunc(current.Rules, func(old Rule) bool { return old.Kind == rule.Kind })
		if prior < 0 {
			return true
		}
		old := current.Rules[prior]
		if !old.Enabled || rule.TemplateID != old.TemplateID || !maps.Equal(rule.Fields, old.Fields) {
			return true
		}
		for _, id := range rule.Recipients {
			if !slices.Contains(old.Recipients, id) {
				return true
			}
		}
	}
	return false
}

// checkTemplates compares the entire field set against the selected official template.
func (s *serviceImpl) checkTemplates(ctx context.Context, c Config) error {
	list, err := s.templates(ctx)
	if err != nil {
		return err
	}
	for _, rule := range c.Rules {
		if !rule.Enabled {
			continue
		}
		i := slices.IndexFunc(list, func(t Template) bool { return t.ID == rule.TemplateID })
		if i < 0 || len(list[i].Fields) != len(rule.Fields) {
			return domain.Invalid()
		}
		for _, field := range list[i].Fields {
			if _, ok := rule.Fields[field.Key]; !ok {
				return domain.Invalid()
			}
		}
	}
	return nil
}

// Update checks the effective account and exact field mapping before locking. The version
// is reread under the host lock so network latency cannot consume the write lease.
func (s *serviceImpl) Update(ctx context.Context, in Config) (Config, error) {
	if _, err := s.access.Operator(ctx, managePermission); err != nil {
		return Config{}, err
	}
	if !validConfig(in, s.appID) {
		return Config{}, domain.Invalid()
	}
	current, err := s.load(ctx)
	if err != nil {
		return Config{}, err
	}
	if current.Version != in.Version || current.Version == math.MaxInt64 {
		return Config{}, domain.Conflict()
	}
	if needsTemplates(in, current.Config) {
		if err = s.checkTemplates(ctx, in); err != nil {
			return Config{}, err
		}
	}
	ticket, err := s.locks.Acquire(ctx, lockcap.AcquireInput{Name: configLockName, Lease: time.Minute})
	if err != nil {
		return Config{}, domain.Unavailable(err)
	}
	if ticket == nil || !ticket.Acquired || ticket.Ticket == "" {
		return Config{}, domain.Conflict()
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		if e := s.locks.Release(releaseCtx, lockcap.ReleaseInput{Name: configLockName, Ticket: ticket.Ticket}); e != nil {
			logger.Warningf(ctx, "l3dp staff alert settings lock release failed")
		}
	}()
	writeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	current, err = s.load(writeCtx)
	if err != nil {
		return Config{}, err
	}
	if current.Version != in.Version {
		return Config{}, domain.Conflict()
	}
	next := publish(current, in, time.Now())
	raw, err := json.Marshal(next)
	if err != nil || len(raw) > maxConfigBytes {
		return Config{}, domain.Invalid()
	}
	manageable := false
	if err = s.config.SetValue(writeCtx, alertConfigKey, string(raw), &hostconfigcap.SetSysConfigValueOptions{SystemManageable: &manageable}); err != nil {
		return Config{}, domain.Unavailable(nil)
	}
	return next.Config, nil
}
