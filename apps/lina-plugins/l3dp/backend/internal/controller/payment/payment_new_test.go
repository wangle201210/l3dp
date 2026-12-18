// This file proves the payment API cannot supply its own amount, payer identity or IP.
package payment

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"github.com/gogf/gf/v2/net/ghttp"
	service "lina-plugin-l3dp/backend/internal/service/payment"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type routePayment struct {
	service.Service
	input service.CreateInput
	peer  string
	calls int
}

func (s *routePayment) PayerIP(_ context.Context, peer string, _ http.Header) (string, error) {
	s.peer = peer
	return "203.0.113.8", nil
}
func (s *routePayment) Create(_ context.Context, id int64, in service.CreateInput) (service.Payment, error) {
	s.input = in
	s.calls++
	return service.Payment{ID: 1, OrderID: id, Channel: in.Channel, AmountFen: 2700, PayURL: "https://openapi.alipay.com/gateway.do?fixture=1"}, nil
}
func TestPaymentRouteUsesServerAddress(t *testing.T) {
	owner := &routePayment{}
	controller, err := NewV1(owner, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := ghttp.GetServer("payment-web-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x", func(g *ghttp.RouterGroup) {
		g.Middleware(func(r *ghttp.Request) {
			r.Middleware.Next()
			if out := r.GetHandlerResponse(); out != nil {
				r.Response.WriteJsonExit(out)
			}
		})
		g.Bind(controller)
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	request := httptest.NewRequest("POST", "/x/customer/orders/5/payment", strings.NewReader(`{"channel":"ali_wap","clientIp":"1.2.3.4","payer_client_ip":"1.2.3.4","openId":"client-identity","amountFen":1}`)).WithContext(t.Context())
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Forwarded-For", "6.6.6.6")
	request.RemoteAddr = "192.0.2.5:1234"
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	var out service.Payment
	if err = json.Unmarshal(response.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if response.Code != 200 || owner.calls != 1 || owner.input.Channel != "ali_wap" || owner.input.ClientIP != "203.0.113.8" || owner.peer != "192.0.2.5:1234" || out.AmountFen != 2700 || out.PayURL == "" {
		t.Fatalf("client values crossed server boundary %+v %+v %s", owner, out, response.Body.String())
	}

	request = httptest.NewRequest("POST", "/x/customer/orders/5/payment", strings.NewReader(`{"channel":"jsapi","wechatCode":"one-use","openId":"client-identity","amountFen":1}`)).WithContext(t.Context())
	request.Header.Set("Content-Type", "application/json")
	response = httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != 200 || owner.calls != 2 || owner.input.Channel != "jsapi" || owner.input.WechatCode != "one-use" || response.Header().Get("Cache-Control") != "no-store" || strings.Contains(response.Body.String(), "one-use") {
		t.Fatal("JSAPI route lost the authorization code or exposed it in the response")
	}
}
