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

// TestWechatProfile verifies the second scope, subject match and safe avatar projection independently from payment.
func TestWechatProfile(t *testing.T) {
	for _, scenario := range []string{"allowed", "base", "mismatch", "avatar", "refused"} {
		t.Run(scenario, func(t *testing.T) {
			c := newProviderFixture(t).client(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/sns/oauth2/access_token" {
					scope := "snsapi_userinfo"
					if scenario == "base" {
						scope = "snsapi_base"
					}
					writeJSON(t, w, map[string]any{"openid": "wx1", "access_token": "private", "scope": scope})
					return
				}
				if r.URL.Path != "/sns/userinfo" || r.URL.Query().Get("access_token") != "private" || r.URL.Query().Get("openid") != "wx1" || scenario == "base" {
					t.Error("unexpected profile request")
				}
				if scenario == "refused" {
					writeJSON(t, w, map[string]int{"errcode": 40003})
					return
				}
				openID, avatar := "wx1", "http://thirdwx.qlogo.cn/sample"
				if scenario == "mismatch" {
					openID = "wx2"
				}
				if scenario == "avatar" {
					avatar = "https://thirdwx.qlogo.cn.example.org/user"
				}
				writeJSON(t, w, map[string]string{"openid": openID, "nickname": " 小林 ", "headimgurl": avatar})
			})
			v, err := c.WechatProfile(t.Context(), "code")
			if scenario == "allowed" || scenario == "avatar" {
				if err != nil || v.DisplayName != "小林" || scenario == "allowed" && v.AvatarURL != "https://thirdwx.qlogo.cn/sample" || scenario == "avatar" && v.AvatarURL != "" {
					t.Fatal("wrong profile result")
				}
			} else if err == nil {
				t.Fatal("invalid profile accepted")
			}
		})
	}
}
