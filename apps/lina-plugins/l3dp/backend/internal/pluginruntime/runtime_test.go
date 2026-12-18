// Verify model configuration through the same GoFrame scan used by the host adapter.
package pluginruntime

import (
	"context"
	"github.com/gogf/gf/v2/container/gvar"
	"lina-core/pkg/plugin/capability/plugincap"
	"testing"
	"time"
)

// modelSettings supplies only the model section used by readModel.
type modelSettings struct {
	plugincap.ConfigService
	section *gvar.Var
}

func (s modelSettings) Scan(_ context.Context, key string, target any) error {
	if key != "model" || s.section == nil {
		return nil
	}
	return s.section.Scan(target)
}
func (modelSettings) Duration(_ context.Context, _ string, fallback time.Duration) (time.Duration, error) {
	return fallback, nil
}

// TestModelModeConfig checks absent and explicit booleans during initialization.
func TestModelModeConfig(t *testing.T) {
	for _, tc := range []struct {
		section  *gvar.Var
		stl, cad bool
	}{
		{nil, false, false},
		{gvar.New(map[string]bool{"strictSTL": true, "strictCAD": false}), true, false},
		{gvar.New(map[string]bool{"strictSTL": false, "strictCAD": true}), false, true},
		{gvar.New(map[string]bool{"strictSTL": true, "strictCAD": true}), true, true},
	} {
		cfg, err := readModel(t.Context(), modelSettings{section: tc.section})
		if err != nil || cfg.StrictSTL != tc.stl || cfg.StrictCAD != tc.cad {
			t.Fatalf("model config: %+v %v", cfg, err)
		}
	}
}

// TestModelRetentionConfig checks the deployment key separately from the SDK budgets.
func TestModelRetentionConfig(t *testing.T) {
	cfg, err := readModel(t.Context(), modelSettings{section: gvar.New(map[string]int{"retentionDays": 7})})
	if err != nil || cfg.RetentionDays != 7 {
		t.Fatalf("retention: %+v %v", cfg, err)
	}
}

// paymentSettings mirrors the host's integration section without reading deployment credentials.
type paymentSettings struct{ modelSettings }

func (s paymentSettings) Scan(_ context.Context, key string, target any) error {
	if key != "integration" {
		return nil
	}
	return s.section.Scan(target)
}

// TestPaymentApplicationConfig keeps the JSAPI credentials separate from the QR application.
func TestPaymentApplicationConfig(t *testing.T) {
	settings := paymentSettings{modelSettings{section: gvar.New(map[string]any{
		"sanrun":      map[string]string{"appId": "primary"},
		"sanrunJsapi": map[string]any{"appId": "second", "enabled": true, "merchantNo": "merchant"},
		"wechat":      map[string]string{"appId": "official"},
	})}}
	cfg, err := readProtocol(t.Context(), settings)
	if err != nil || cfg.Sanrun.AppID != "primary" || cfg.SanrunJSAPI.AppID != "second" || !cfg.SanrunJSAPI.Enabled || cfg.SanrunJSAPI.MerchantNo != "merchant" || cfg.Wechat.AppID != "official" {
		t.Fatal("GoFrame payment configuration did not preserve separate applications", err)
	}
}
