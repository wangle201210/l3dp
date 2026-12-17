// This file verifies generated pricing routes bind, preserve typed money and expose separate public/management metadata.

package pricing

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "lina-plugin-l3dp/backend/api/pricing/v1"
	service "lina-plugin-l3dp/backend/internal/service/pricing"
)

// routePolicy records only the conditional update used by the typed HTTP smoke test.
type routePolicy struct {
	service.Service
	updated service.Policy
}

func (*routePolicy) Get(context.Context) (service.Policy, error) {
	return service.Policy{Version: 2, ShippingFeeFen: 20, PostProcesses: []service.PostProcess{}}, nil
}
func (*routePolicy) GetPublic(context.Context) (service.Policy, error) {
	return service.Policy{Version: 2, ShippingFeeFen: 20, PostProcesses: []service.PostProcess{}}, nil
}
func (s *routePolicy) Update(_ context.Context, in service.Policy) (service.Policy, error) {
	s.updated = in
	in.Version++
	return in, nil
}

// TestRouteBinding checks default paths, permissions and JSON field binding without pretending to replace host authorization tests.
func TestRouteBinding(t *testing.T) {
	if _, err := NewV1(nil); err == nil {
		t.Fatal("missing pricing service accepted")
	}
	for _, entry := range []struct {
		typ        reflect.Type
		permission string
	}{{reflect.TypeFor[v1.GetReq](), "l3dp:pricing:read"}, {reflect.TypeFor[v1.UpdateReq](), "l3dp:pricing:write"}, {reflect.TypeFor[v1.PublicReq](), ""}} {
		meta, ok := entry.typ.FieldByName("Meta")
		if !ok || meta.Tag.Get("permission") != entry.permission {
			t.Fatalf("wrong permission metadata for %s", entry.typ.Name())
		}
	}
	svc := &routePolicy{}
	controller, err := NewV1(svc)
	if err != nil {
		t.Fatal(err)
	}
	server := ghttp.GetServer("pricing-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x/l3dp/api/v1", func(g *ghttp.RouterGroup) {
		g.Middleware(func(r *ghttp.Request) {
			r.Middleware.Next()
			if r.GetError() != nil {
				r.Response.WriteStatus(400)
				return
			}
			if r.GetHandlerResponse() != nil {
				r.Response.WriteJsonExit(r.GetHandlerResponse())
			}
		})
		g.Bind(controller)
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	for _, path := range []string{"/pricing", "/platform/pricing"} {
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, httptest.NewRequest("GET", "/x/l3dp/api/v1"+path, nil).WithContext(t.Context()))
		var out service.Policy
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 || out.Version != 2 || out.ShippingFeeFen != 20 {
			t.Fatalf("pricing route %s: %d %s %v", path, rec.Code, rec.Body.String(), err)
		}
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("PUT", "/x/l3dp/api/v1/platform/pricing", strings.NewReader(`{"version":2,"minimumMaterialFen":0,"startFeePerPieceFen":35,"shippingFeeFen":20,"standardFirstWeightG":1000,"standardExtraWeightG":1000,"standardExtraFeeFen":200,"expressFirstWeightG":1000,"expressFirstFeeFen":1200,"expressExtraWeightG":1000,"expressExtraFeeFen":300,"packagingWeightG":200,"expeditedRateBps":0,"postProcesses":[{"code":"polish","name":"打磨","rateBps":45,"enabled":true}]}`)).WithContext(t.Context())
	req.Header.Set("Content-Type", "application/json")
	server.ServeHTTP(rec, req)
	var out service.Policy
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 || out.Version != 3 || svc.updated.StartFeePerPieceFen != 35 || len(svc.updated.PostProcesses) != 1 || svc.updated.PostProcesses[0].RateBps != 45 {
		t.Fatalf("conditional policy lost typed fields: %d %s %v", rec.Code, rec.Body.String(), err)
	}
	// Check actual HTTP binding, including the zeroes that a permissive conversion would invent.
	const complete = `{"version":0,"minimumMaterialFen":0,"startFeePerPieceFen":0,"shippingFeeFen":0,"standardFirstWeightG":1000,"standardExtraWeightG":1000,"standardExtraFeeFen":200,"expressFirstWeightG":1000,"expressFirstFeeFen":1200,"expressExtraWeightG":1000,"expressExtraFeeFen":300,"packagingWeightG":200,"expeditedRateBps":0,"postProcesses":[{"code":"polish","name":"打磨","rateBps":0,"enabled":false}]}`
	update := func(body string, valid bool) {
		t.Helper()
		svc.updated.Version = -1
		req := httptest.NewRequest("PUT", "/x/l3dp/api/v1/platform/pricing", strings.NewReader(body)).WithContext(t.Context())
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if valid {
			if rec.Code != 200 || svc.updated.Version != 0 || svc.updated.ShippingFeeFen != 0 {
				t.Errorf("valid zero policy rejected: %s %s", body, rec.Body.String())
			}
		} else if rec.Code != 400 || svc.updated.Version != -1 {
			t.Errorf("invalid policy accepted: %s status=%d update=%+v", body, rec.Code, svc.updated)
		}
	}
	update(complete, true)
	update(strings.Replace(complete, `"packagingWeightG":200,`, "", 1), false)
	update(strings.Replace(complete, `"expressExtraFeeFen":300`, `"expressExtraFeeFen":300.5`, 1), false)
	update(`{"version":0,"minimumMaterialFen":0,"startFeePerPieceFen":0,"shippingFeeFen":0,"standardFirstWeightG":1000,"standardExtraWeightG":1000,"standardExtraFeeFen":200,"expressFirstWeightG":1000,"expressFirstFeeFen":1200,"expressExtraWeightG":1000,"expressExtraFeeFen":300,"packagingWeightG":200,"expeditedRateBps":0,"postProcesses":[]}`, true)
	for _, field := range []string{"version", "minimumMaterialFen", "startFeePerPieceFen", "shippingFeeFen", "expeditedRateBps", "rateBps"} {
		prefix := `"` + field + `":`
		update(strings.Replace(complete, prefix+"0,", "", 1), false)
		for _, bad := range []string{"null", "true", "123.9", "-0.5", `"broken"`, `"0"`, "9223372036854775808"} {
			update(strings.Replace(complete, prefix+"0", prefix+bad, 1), false)
		}
	}
	update(strings.Replace(complete, `,"enabled":false`, "", 1), false)
	update(strings.Replace(complete, "false", `"false"`, 1), false)
	update(`{"version":0,"minimumMaterialFen":0,"startFeePerPieceFen":0,"shippingFeeFen":0,"standardFirstWeightG":1000,"standardExtraWeightG":1000,"standardExtraFeeFen":200,"expressFirstWeightG":1000,"expressFirstFeeFen":1200,"expressExtraWeightG":1000,"expressExtraFeeFen":300,"packagingWeightG":200,"expeditedRateBps":0}`, false)
	update(`{"version":0,"minimumMaterialFen":0,"startFeePerPieceFen":0,"shippingFeeFen":0,"standardFirstWeightG":1000,"standardExtraWeightG":1000,"standardExtraFeeFen":200,"expressFirstWeightG":1000,"expressFirstFeeFen":1200,"expressExtraWeightG":1000,"expressExtraFeeFen":300,"packagingWeightG":200,"expeditedRateBps":0,"postProcesses":null}`, false)
}
