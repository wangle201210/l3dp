// This file checks opt-in and malformed credentials without contacting WeChat or Sanrun.

package protocol

import (
	"net/http"
	"testing"
)

func TestJSAPIMerchantAndCredentials(t *testing.T) {
	f := newProviderFixture(t)
	client := f.client(func(http.ResponseWriter, *http.Request) { t.Error("unexpected remote call") })
	if client.JSAPIAppID() != "" || !client.paymentConfigured() {
		t.Fatal("JSAPI opt-in affected normal payments")
	}
	client.config.Sanrun.JSAPIEnabled = true
	if client.JSAPIAppID() != "wx-app" {
		t.Fatal("missing OAuth app")
	}
	client.config.Wechat.AppSecret = ""
	if client.JSAPIAppID() != "" || !client.paymentConfigured() {
		t.Fatal("missing OAuth credentials must hide only JSAPI")
	}
	good := JSAPICredential{AppID: "wx-app", TimeStamp: "1795996800", NonceStr: "abc", Package: "prepay_id=wx-test", SignType: "RSA", PaySign: "YWJjZA=="}
	if !good.valid("wx-app", "wx-test") || good.valid("wx-other", "wx-test") || good.valid("wx-app", "other") {
		t.Fatal("app or prepayment identity was not checked")
	}
	for _, change := range []func(*JSAPICredential){
		func(v *JSAPICredential) { v.SignType = "MD5" },
		func(v *JSAPICredential) { v.PaySign = "invalid signature" },
		func(v *JSAPICredential) { v.TimeStamp = "NaN" },
		func(v *JSAPICredential) { v.NonceStr = "" },
	} {
		v := good
		change(&v)
		if v.valid("wx-app", "wx-test") {
			t.Fatal("malformed invocation accepted")
		}
	}
}
