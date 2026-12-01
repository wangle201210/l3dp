// This file checks actual signed H5 requests and OAuth failure projections against official contracts.
package protocol

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestWechatH5SignedProtocol(t *testing.T) {
	f := newProviderFixture(t)
	f.config.Wechat.H5SceneName = "速立印"
	f.config.Wechat.H5SiteURL = "https://print.example.invalid"
	calls := 0
	client := f.client(func(w http.ResponseWriter, r *http.Request) {
		calls++
		body := f.verifyRequest(r)
		if r.Method != "POST" || r.URL.Path != "/v3/pay/transactions/h5" {
			t.Fatalf("wrong H5 endpoint %s %s", r.Method, r.URL.Path)
		}
		var request struct {
			AppID      string   `json:"appid"`
			MerchantID string   `json:"mchid"`
			Number     string   `json:"out_trade_no"`
			Amount     wxAmount `json:"amount"`
			Scene      struct {
				IP string `json:"payer_client_ip"`
				H5 struct {
					Type string `json:"type"`
					Name string `json:"app_name"`
					URL  string `json:"app_url"`
				} `json:"h5_info"`
			} `json:"scene_info"`
		}
		if err := json.Unmarshal(body, &request); err != nil {
			t.Fatal(err)
		}
		if request.AppID != "wx-app" || request.MerchantID != "merchant-1" || request.Number != "PAYH5001" || request.Amount.Total != 1234 || request.Amount.Currency != "CNY" || request.Scene.IP != "203.0.113.8" || request.Scene.H5.Type != "Wap" || request.Scene.H5.Name != "速立印" || request.Scene.H5.URL != "https://print.example.invalid" || strings.Contains(string(body), "openid") || strings.Contains(string(body), "payer\"") {
			t.Fatalf("wrong H5 body %s", body)
		}
		f.respondWechat(w, http.StatusOK, `{"h5_url":"https://wx.tenpay.com/cgi-bin/mmpayweb-bin/checkmweb?prepay_id=wx-real&package=original"}`)
	})
	result, err := client.CreatePayment(t.Context(), PaymentRequest{Channel: "h5", Number: "PAYH5001", ClientIP: "203.0.113.8", AmountFen: 1234, Description: "3D打印订单"})
	if err != nil || result.H5URL != "https://wx.tenpay.com/cgi-bin/mmpayweb-bin/checkmweb?prepay_id=wx-real&package=original" || result.PrepayID != "" || len(result.Parameters) != 0 || calls != 1 {
		t.Fatalf("H5 response altered %+v %v calls=%d", result, err, calls)
	}
}
func TestWechatH5RejectsBadProtocol(t *testing.T) {
	for _, scenario := range []string{"missing-scene", "bad-ip", "client-openid", "unknown-channel", "unsigned", "unsafe-url", "http-error"} {
		t.Run(scenario, func(t *testing.T) {
			f := newProviderFixture(t)
			f.config.Wechat.H5SceneName = "打印"
			f.config.Wechat.H5SiteURL = "https://print.example.invalid"
			in := PaymentRequest{Channel: "h5", Number: "PAYH5001", ClientIP: "203.0.113.8", AmountFen: 1, Description: "打印"}
			switch scenario {
			case "missing-scene":
				f.config.Wechat.H5SiteURL = ""
			case "bad-ip":
				in.ClientIP = "forged"
			case "client-openid":
				in.OpenID = "client-openid"
			case "unknown-channel":
				in.Channel = "unknown"
			}
			calls := 0
			client := f.client(func(w http.ResponseWriter, r *http.Request) {
				calls++
				f.verifyRequest(r)
				switch scenario {
				case "unsigned":
					if _, err := w.Write([]byte(`{"h5_url":"https://wx.tenpay.com/pay"}`)); err != nil {
						t.Error(err)
					}
				case "unsafe-url":
					f.respondWechat(w, http.StatusOK, `{"h5_url":"javascript:alert(1)"}`)
				default:
					f.respondWechat(w, http.StatusBadRequest, `{"code":"PARAM_ERROR"}`)
				}
			})
			if _, err := client.CreatePayment(t.Context(), in); err == nil {
				t.Fatal("invalid H5 request/response accepted")
			}
			if (scenario == "missing-scene" || scenario == "bad-ip" || scenario == "client-openid" || scenario == "unknown-channel") && calls != 0 {
				t.Fatal("invalid local input reached provider")
			}
		})
	}
}
func TestWechatOAuthRejectsUnverifiedIdentity(t *testing.T) {
	for _, body := range []string{`{"errcode":40029,"errmsg":"invalid code"}`, `{"openid":"unverified"}`, `{"openid":"virtual","scope":"snsapi_base","access_token":"secret","is_snapshotuser":1}`, `{"openid":"unverified","scope":"snsapi_userinfo","access_token":"secret"}`, `not-json`} {
		t.Run(body, func(t *testing.T) {
			f := newProviderFixture(t)
			client := f.client(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/sns/oauth2/access_token" || r.URL.Query().Get("code") != "one-time-code" || r.URL.Query().Has("js_code") {
					t.Errorf("wrong OAuth exchange %s", r.URL.Path)
				}
				f.respondWechat(w, http.StatusOK, body)
			})
			if got, err := client.WechatOAuthIdentity(t.Context(), "one-time-code"); err == nil || got.OpenID != "" {
				t.Fatalf("unverified identity accepted %+v %v", got, err)
			}
		})
	}
}
