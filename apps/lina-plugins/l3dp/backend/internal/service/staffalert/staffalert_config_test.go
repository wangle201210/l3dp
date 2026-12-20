// These offline tests use only the public host contracts. No credential or live template is involved.

package staffalert

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/capmodel"
	"lina-core/pkg/plugin/capability/hostconfigcap"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/integration"
)

// configActor denies all public entry points until the management grant is present.
type configActor struct {
	access.Service
	allowed bool
}

func (a *configActor) Operator(_ context.Context, key string) (string, error) {
	if !a.allowed || key != "l3dp:wechat-alerts:manage" {
		return "", domain.Denied()
	}
	return "101", nil
}

// configFixture simulates storage and a competing editor that can commit before lock acquisition.
type configFixture struct {
	hostconfigcap.SysConfigService
	lockcap.Service
	value         string
	writes, reads int
	locked        bool
	beforeLock    func()
}

func (f *configFixture) BatchGet(_ context.Context, keys []hostconfigcap.SysConfigKey) (*capmodel.BatchResult[*hostconfigcap.SysConfigInfo, hostconfigcap.SysConfigKey], error) {
	f.reads++
	if len(keys) != 1 || keys[0] != alertConfigKey {
		return nil, domain.Invalid()
	}
	out := &capmodel.BatchResult[*hostconfigcap.SysConfigInfo, hostconfigcap.SysConfigKey]{Items: map[hostconfigcap.SysConfigKey]*hostconfigcap.SysConfigInfo{}}
	if f.value != "" {
		out.Items[alertConfigKey] = &hostconfigcap.SysConfigInfo{Key: alertConfigKey, Value: f.value}
	}
	return out, nil
}
func (f *configFixture) SetValue(_ context.Context, key hostconfigcap.SysConfigKey, value string, opts *hostconfigcap.SetSysConfigValueOptions) error {
	if !f.locked || key != alertConfigKey || opts == nil || opts.SystemManageable == nil || *opts.SystemManageable {
		return domain.Denied()
	}
	f.writes++
	f.value = value
	return nil
}
func (f *configFixture) Acquire(_ context.Context, in lockcap.AcquireInput) (*lockcap.AcquireOutput, error) {
	if in.Name != configLockName || f.locked {
		return &lockcap.AcquireOutput{}, nil
	}
	if f.beforeLock != nil {
		f.beforeLock()
	}
	f.locked = true
	return &lockcap.AcquireOutput{Acquired: true, Ticket: "fixture"}, nil
}
func (f *configFixture) Release(_ context.Context, in lockcap.ReleaseInput) error {
	if in.Name != configLockName || in.Ticket != "fixture" || !f.locked {
		return domain.Denied()
	}
	f.locked = false
	return nil
}
func (*configFixture) Renew(context.Context, lockcap.RenewInput) (*lockcap.RenewOutput, error) {
	return nil, domain.Invalid()
}

// templateFixture exposes one supported definition alongside unsupported templates.
type templateFixture struct {
	integration.Service
	calls   int
	offline bool
}

func (f *templateFixture) WechatTemplates(context.Context) ([]integration.WechatTemplate, error) {
	f.calls++
	if f.offline {
		return nil, domain.Unavailable(nil)
	}
	return []integration.WechatTemplate{
		{ID: "a", Title: "订阅模板消息", Content: "{{thing1.DATA}}"},
		{ID: "b", Title: "订阅通知", Content: "{{content.DATA}}"},
		{ID: "c", Title: "其他模板", Content: "电话：{{phone_number1.DATA}}"},
		{ID: "task-template", Title: "任务提醒", Content: "事项：{{thing1.DATA}}\r\n提交时间: {{time2.DATA}}"},
	}, nil
}

// configService wires an isolated staff-alert settings fixture for each test.
func configService() (*serviceImpl, *configFixture, *templateFixture) {
	f := &configFixture{}
	r := &templateFixture{}
	return &serviceImpl{access: &configActor{allowed: true}, config: f, locks: f, remote: r, appID: "wx-test"}, f, r
}

// enabledConfig assigns four independent routes to two subscribers.
func enabledConfig() Config {
	c := defaultConfig("wx-test")
	c.Staff = []Member{{Name: "张老师", OpenID: "oExampleStaffOpenId123456789"}, {Name: "李老师", OpenID: "oExampleStaffOpenId123456788"}}
	for i := range c.Rules {
		c.Rules[i].Enabled = true
		c.Rules[i].TemplateID = "task-template"
		c.Rules[i].Recipients = []string{c.Staff[i%2].OpenID}
		c.Rules[i].Fields = map[string]string{"thing1": "task", "time2": "time"}
	}
	return c
}

// TestAlertConfiguration checks authorization, optimistic locking, cutoff ownership and offline opt-out.
func TestAlertConfiguration(t *testing.T) {
	s, store, api := configService()
	ctx := t.Context()
	s.access = &configActor{}
	_, err := s.Get(ctx)
	if !bizerr.Is(err, domain.CodeDenied) {
		t.Fatal(err)
	}
	_, err = s.Update(ctx, enabledConfig())
	if !bizerr.Is(err, domain.CodeDenied) {
		t.Fatal(err)
	}
	_, err = s.Templates(ctx)
	if !bizerr.Is(err, domain.CodeDenied) || api.calls != 0 || store.reads != 0 {
		t.Fatal("unauthorized provider or configuration access")
	}
	s.access = &configActor{allowed: true}
	first, err := s.Get(ctx)
	if err != nil || len(first.Rules) != 4 || first.Version != 0 || first.EnabledSince != 0 {
		t.Fatal(first, err)
	}
	for _, rule := range first.Rules {
		if rule.Enabled {
			t.Fatal("enabled by default")
		}
	}
	cfg := enabledConfig()
	cfg.EnabledSince = 42
	earliest := time.Now().UnixMilli()
	saved, err := s.Update(ctx, cfg)
	if err != nil || saved.EnabledSince < earliest || saved.Version != 1 || api.calls != 1 || store.writes != 1 || store.locked {
		t.Fatalf("save failed: %+v %v", saved, err)
	}
	loaded, err := s.Get(ctx)
	if err != nil || !reflect.DeepEqual(saved, loaded) {
		t.Fatal("read-back mismatch", err)
	}
	_, err = s.Update(ctx, cfg)
	if !bizerr.Is(err, domain.CodeConflict) || store.writes != 1 {
		t.Fatal("stale edit replaced configuration")
	}
	api.offline = true
	loaded.Rules[0].Enabled = false
	saved, err = s.Update(ctx, loaded)
	if err != nil || saved.Rules[0].Enabled || api.calls != 1 {
		t.Fatal("offline opt-out blocked", err)
	}
	saved.Rules[0].Enabled = true
	_, err = s.Update(ctx, saved)
	if !bizerr.Is(err, domain.CodeUnavailable) || store.writes != 2 {
		t.Fatal("enabled without checking templates")
	}
	saved.Rules[0].Enabled = false
	store.beforeLock = func() { store.value = strings.Replace(store.value, `"version":2`, `"version":3`, 1) }
	_, err = s.Update(ctx, saved)
	if !bizerr.Is(err, domain.CodeConflict) || store.locked || store.writes != 2 {
		t.Fatal("concurrent edit lost")
	}
}

// TestAlertConfigValidation rejects inconsistent routes before any provider request.
func TestAlertConfigValidation(t *testing.T) {
	for name, change := range map[string]func(*Config){
		"foreign account":     func(c *Config) { c.AppID = "other" },
		"duplicate openid":    func(c *Config) { c.Staff[0].OpenID = c.Staff[1].OpenID },
		"short openid":        func(c *Config) { c.Staff[0].OpenID = "o1" },
		"invalid member":      func(c *Config) { c.Staff[0].Name = "a\n" },
		"too many staff":      func(c *Config) { c.Staff = make([]Member, 21) },
		"missing rule":        func(c *Config) { c.Rules = c.Rules[:3] },
		"duplicate rule":      func(c *Config) { c.Rules[1].Kind = Painting },
		"unknown rule":        func(c *Config) { c.Rules[1].Kind = "unknown" },
		"bad recipient":       func(c *Config) { c.Rules[0].Recipients = []string{"oExampleStaffOpenId123456711"} },
		"duplicate recipient": func(c *Config) { c.Rules[0].Recipients = []string{c.Staff[0].OpenID, c.Staff[0].OpenID} },
		"missing recipient":   func(c *Config) { c.Rules[0].Recipients = nil },
		"missing template":    func(c *Config) { c.Rules[1].TemplateID = "" },
		"amount outside paid": func(c *Config) { c.Rules[0].Fields["amount1"] = "amount" },
		"wrong source":        func(c *Config) { c.Rules[0].Fields["thing1"] = "content" },
	} {
		t.Run(name, func(t *testing.T) {
			s, store, api := configService()
			c := enabledConfig()
			change(&c)
			if _, err := s.Update(t.Context(), c); !bizerr.Is(err, domain.CodeInvalid) || store.writes != 0 || api.calls != 0 {
				t.Fatal("invalid route passed", err)
			}
		})
	}
}

// TestAlertTemplateMatching verifies exact keys and the allowed protocol-field vocabulary.
func TestAlertTemplateMatching(t *testing.T) {
	s, store, _ := configService()
	templates, err := s.Templates(t.Context())
	if err != nil || len(templates) != 1 || !reflect.DeepEqual(templates[0].Fields, []Field{{Key: "thing1", Label: "事项"}, {Key: "time2", Label: "提交时间"}}) {
		t.Fatal(templates, err)
	}
	for _, content := range []string{"", "{{content.DATA}}", "{{thing.DATA}} {{thing.DATA}}", "{{thing1.DATA}} {{unknown.DATA}}", "{{thing1.DATA}} {{time2}}"} {
		if parseFields(content) != nil {
			t.Fatalf("unsafe template accepted %q", content)
		}
	}
	for field, value := range map[string]string{"thing1": "task", "short_thing2": "service", "time3": "time", "character_string4": "reference", "amount5": "amount", "const6": "status", "phrase7": "status", "number8": "id"} {
		if !allowedMapping(Paid, field, value) {
			t.Fatalf("valid mapping missing %q", field)
		}
	}
	c := enabledConfig()
	delete(c.Rules[0].Fields, "thing1")
	if _, err = s.Update(t.Context(), c); !bizerr.Is(err, domain.CodeInvalid) {
		t.Fatal("missing field accepted")
	}
	c.Rules[0].Fields["thing2"] = "task"
	if _, err = s.Update(t.Context(), c); !bizerr.Is(err, domain.CodeInvalid) {
		t.Fatal("mismatched field accepted")
	}
	c = enabledConfig()
	c.Rules[0].TemplateID = "not-selected"
	if _, err = s.Update(t.Context(), c); !bizerr.Is(err, domain.CodeInvalid) || store.writes != 0 {
		t.Fatal("unknown template accepted")
	}
}

// TestAlertConfigLoad fails closed on a malformed stored document.
func TestAlertConfigLoad(t *testing.T) {
	s, store, _ := configService()
	c := enabledConfig()
	c.Version = 1
	c.EnabledSince = 1
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"null", "{}", "{", string(raw) + "{}", strings.Replace(string(raw), "{", `{"appSecret":"test",`, 1)} {
		store.value = value
		if _, err := s.load(t.Context()); !bizerr.Is(err, domain.CodeUnavailable) {
			t.Fatal("corrupt settings loaded", err)
		}
	}
}

// TestAccountRotation ensures no staff, enabled rules or credentials cross an account change.
func TestAccountRotation(t *testing.T) {
	for _, app := range []string{"", "wx-test"} {
		s, _, _ := configService()
		s.appID = app
		config := enabledConfig()
		if app == "" {
			config = defaultConfig(app)
		}
		before, err := s.Update(t.Context(), config)
		if err != nil {
			t.Fatal(err)
		}
		s.appID = "wx-other"
		fresh, err := s.Get(t.Context())
		expected := defaultConfig(s.appID)
		expected.Version = before.Version
		if err != nil || !reflect.DeepEqual(fresh, expected) {
			t.Fatalf("settings from %q leaked after account change: %+v %v", app, fresh, err)
		}
		if err = s.Dispatch(t.Context()); err != nil {
			t.Fatal("account change did not disable old routes", err)
		}
		fresh.Staff = []Member{{Name: "新员工", OpenID: "oExampleNewStaffOpenId"}}
		saved, err := s.Update(t.Context(), fresh)
		if err != nil || saved.Version != before.Version+1 {
			t.Fatal("reconfiguration blocked", err)
		}
		if _, err = s.Update(t.Context(), fresh); !bizerr.Is(err, domain.CodeConflict) {
			t.Fatal("stale settings accepted")
		}
	}
}

// TestRecipientActivation preserves only uninterrupted consent for the same event kind.
func TestRecipientActivation(t *testing.T) {
	cfg := enabledConfig()
	first := time.Unix(1800000000, 0)
	later := first.Add(time.Minute)
	a, b := cfg.Staff[0].OpenID, cfg.Staff[1].OpenID
	old := publish(storedConfig{}, cfg, first)
	cfg.Rules[0].Recipients = []string{b, a}
	cfg.Rules[1].Enabled = false
	cfg.Staff[0].Name = "新姓名"
	updated := publish(old, cfg, later)
	if updated.Since[Painting][a] != first.UnixNano() || updated.Since[Painting][b] != later.UnixNano() || updated.Since[Paid] != nil {
		t.Fatal("new subscription affected an unrelated recipient")
	}
	cfg.Rules[0].Recipients = []string{b}
	cfg.Rules[1].Enabled = true
	removed := publish(updated, cfg, later.Add(time.Second))
	cfg.Rules[0].Recipients = []string{b, a}
	rejoined := publish(removed, cfg, later.Add(2*time.Second))
	if removed.Since[Painting][a] != 0 || rejoined.Since[Painting][a] != later.Add(2*time.Second).UnixNano() || rejoined.Since[Paid][b] != later.Add(time.Second).UnixNano() {
		t.Fatal("reactivating a recipient backfilled the opt-out period")
	}
}
