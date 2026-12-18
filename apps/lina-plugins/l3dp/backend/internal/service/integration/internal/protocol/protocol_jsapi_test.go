// This file checks opt-in, isolation and malformed credentials without contacting WeChat or Sanrun.

package protocol

import (
	"net/http"
	"testing"
)

func TestJSAPIMerchantAndCredentials(t *testing.T) {
	f := newProviderFixture(t)
	f.config.SanrunJSAPI = SanrunConfig{AppID: "A-second", MerchantNo: "M-second", AppKey: "app", AppSecret: "private", SignSecret: "key"}
	base := f.client(func(http.ResponseWriter, *http.Request) { t.Error("unexpected remote call") })
	child, err := base.JSAPIMerchant()
	if err != nil || child.JSAPIAppID() != "" || base.tokenKey() == child.tokenKey() {
		t.Fatal("disabled app or token isolation failed", err)
	}
	child.config.Sanrun.Enabled = true
	if child.JSAPIAppID() != "wx-app" || base.JSAPIAppID() != "" || child.config.Sanrun.PaymentNotifyURL != base.config.Sanrun.PaymentNotifyURL {
		t.Fatal("invalid account configuration")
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
