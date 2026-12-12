// This file binds generated model routes to verify bracket-array selections, expedited fees and invalid parallel-array rejection.

package modeling

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
	service "lina-plugin-l3dp/backend/internal/service/modeling"
)

// routeModels captures only the delegated server selection; real ownership and pricing use rollback database tests.
type routeModels struct {
	service.Service
	modelIDs  []int64
	inputs    []service.QuoteItemInput
	expedited bool
	calls     int
}

func (s *routeModels) List(_ context.Context, _, _ int, ids ...int64) (service.Page, error) {
	s.modelIDs = ids
	return service.Page{}, nil
}

func (s *routeModels) Quote(_ context.Context, inputs []service.QuoteItemInput, expedited bool) (service.Quotation, error) {
	s.inputs, s.expedited = inputs, expedited
	s.calls++
	return service.Quotation{Items: []service.QuoteItem{}, GoodsAmountFen: 100, ShippingAmountFen: 20, RushAmountFen: 30, TotalAmountFen: 150, PricingSnapshot: json.RawMessage(`{"policyVersion":1}`)}, nil
}

// TestQuoteRouteBinding proves the public GET contract does not lose shared post-process codes or the expedited choice.
func TestQuoteRouteBinding(t *testing.T) {
	owner := &routeModels{}
	controller, err := NewV1(owner)
	if err != nil {
		t.Fatal(err)
	}
	server := ghttp.GetServer("modeling-route-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x", func(group *ghttp.RouterGroup) {
		group.Middleware(func(r *ghttp.Request) {
			r.Middleware.Next()
			if r.GetError() != nil {
				r.Response.WriteJsonExit(map[string]string{"error": r.GetError().Error()})
			}
			if response := r.GetHandlerResponse(); response != nil {
				r.Response.WriteJsonExit(response)
			}
		})
		group.Bind(controller)
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest("GET", "/x/customer/quotation?modelIds[]=1&modelIds[]=2&materialIds[]=3&materialIds[]=4&quantities[]=2&quantities[]=5&postProcessCodes[]=polish&postProcessCodes[]=paint&expedited=true", nil).WithContext(t.Context()))
	want := []service.QuoteItemInput{{ModelID: 1, MaterialID: 3, Quantity: 2, PostProcessCodes: []string{"polish", "paint"}}, {ModelID: 2, MaterialID: 4, Quantity: 5, PostProcessCodes: []string{"polish", "paint"}}}
	var result service.Quotation
	if err = json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if response.Code != 200 || owner.calls != 1 || !owner.expedited || !reflect.DeepEqual(owner.inputs, want) || result.TotalAmountFen != 150 || result.RushAmountFen != 30 {
		t.Fatalf("quotation GET contract: %d %+v %+v %s", response.Code, owner, result, response.Body.String())
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest("GET", "/x/customer/quotation?modelIds[]=1&modelIds[]=2&materialIds[]=3&quantities[]=1", nil).WithContext(t.Context()))
	var failure struct{ Error string }
	if err = json.Unmarshal(response.Body.Bytes(), &failure); err != nil {
		t.Fatal(err)
	}
	if owner.calls != 1 || failure.Error == "" {
		t.Fatalf("mismatched arrays reached pricing: calls=%d body=%s", owner.calls, response.Body.String())
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest("GET", "/x/customer/models?ids[]=1&ids[]=5&pageSize=100", nil).WithContext(t.Context()))
	if response.Code != 200 || !reflect.DeepEqual(owner.modelIDs, []int64{1, 5}) {
		t.Fatalf("model batch lost its ID filter: %+v %s", owner.modelIDs, response.Body.String())
	}
}
