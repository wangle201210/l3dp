// This file keeps official-account OAuth independent from payments and rejects invalid identity/transport paths.
package protocol

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestWechatOAuthIdentity(t *testing.T) {
	for _, valid := range []bool{true, false} {
		t.Run(map[bool]string{true: "valid", false: "invalid"}[valid], func(t *testing.T) {
			f := newProviderFixture(t)
			c := f.client(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/sns/oauth2/access_token" || r.URL.Query().Get("appid") != "wx-app" || r.URL.Query().Get("secret") != "identity-secret" || r.URL.Query().Get("code") != "code" {
					t.Error("wrong OAuth request")
				}
				body := `{"openid":"openid","unionid":"unionid","access_token":"not-exposed","scope":"snsapi_base"}`
				if !valid {
					body = `{"errcode":40029}`
				}
				if _, err := io.WriteString(w, body); err != nil {
					t.Error(err)
				}
			})
			v, err := c.WechatOAuthIdentity(t.Context(), "code")
			if valid && (err != nil || v.OpenID != "openid" || v.UnionID != "unionid") {
				t.Fatalf("identity %+v %v", v, err)
			}
			if !valid && err == nil {
				t.Fatal("invalid identity accepted")
			}
		})
	}
}
func TestOAuthTransportSanitization(t *testing.T) {
	f := newProviderFixture(t)
	c := f.client(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) })
	_, err := c.WechatOAuthIdentity(t.Context(), "code")
	if err == nil || strings.Contains(err.Error(), "identity-secret") {
		t.Fatalf("secret-bearing error: %v", err)
	}
}
