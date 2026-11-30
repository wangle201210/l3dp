// This file proves genuine image delivery and rejects JSON/provider failures during official Mini Program code generation.

package protocol

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"testing"
)

// TestOfficialShopQRCode verifies stable-token semantics, immutable scene and official image persistence payloads.
func TestOfficialShopQRCode(t *testing.T) {
	f := newProviderFixture(t)
	f.config.Wechat.QRCodePage = "pages/order/index"
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 430, 430))); err != nil {
		t.Fatal(err)
	}
	calls := 0
	client := f.client(func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch r.URL.Path {
		case "/cgi-bin/stable_token":
			var request struct {
				Grant  string `json:"grant_type"`
				AppID  string `json:"appid"`
				Secret string `json:"secret"`
				Force  *bool  `json:"force_refresh"`
			}
			if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&request) != nil || request.Grant != "client_credential" || request.AppID != "wx-app" || request.Secret != "identity-secret" || request.Force == nil || *request.Force {
				t.Error("stable token must not force refresh")
			}
			if _, err := io.WriteString(w, `{"access_token":"provider-token","expires_in":7200}`); err != nil {
				t.Error(err)
			}
		case "/wxa/getwxacodeunlimit":
			var request struct {
				Scene string `json:"scene"`
				Page  string `json:"page"`
				Check bool   `json:"check_path"`
			}
			if r.Method != http.MethodPost || r.URL.Query().Get("access_token") != "provider-token" || json.NewDecoder(r.Body).Decode(&request) != nil || request.Scene != "s=SHOP001" || request.Page != "pages/order/index" || !request.Check {
				t.Error("incorrect official unlimited code request")
			}
			w.Header().Set("Content-Type", "image/png")
			if _, err := w.Write(picture.Bytes()); err != nil {
				t.Error(err)
			}
		default:
			t.Errorf("unexpected QR request: %s", r.URL.Path)
		}
	})
	actual, err := client.CreateShopQRCode(t.Context(), "SHOP001")
	if err != nil || actual.ContentType != "image/png" || !bytes.Equal(actual.Bytes, picture.Bytes()) || calls != 2 {
		t.Fatalf("official image: bytes=%d type=%s calls=%d err=%v", len(actual.Bytes), actual.ContentType, calls, err)
	}
	if _, err = client.CreateShopQRCode(t.Context(), "invalid&shop=another"); err == nil || calls != 2 {
		t.Fatal("invalid shop scene issued provider requests")
	}
}

// TestQRCodeRejectsJSONAndMalformedImages covers both documented JSON errors and falsely labeled/truncated binary responses.
func TestQRCodeRejectsJSONAndMalformedImages(t *testing.T) {
	for _, scenario := range []string{"token-error", "json-error", "fake-image", "truncated-image"} {
		t.Run(scenario, func(t *testing.T) {
			f := newProviderFixture(t)
			client := f.client(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/cgi-bin/stable_token" {
					body := `{"access_token":"provider-token","expires_in":7200}`
					if scenario == "token-error" {
						body = `{"errcode":40013,"errmsg":"invalid appid"}`
					}
					if _, err := io.WriteString(w, body); err != nil {
						t.Error(err)
					}
					return
				}
				body := []byte(`{"errcode":41030,"errmsg":"invalid page"}`)
				w.Header().Set("Content-Type", "application/json")
				if scenario == "fake-image" {
					w.Header().Set("Content-Type", "image/png")
				}
				if scenario == "truncated-image" {
					w.Header().Set("Content-Type", "image/png")
					body = []byte("\x89PNG\r\n\x1a\ninvalid")
				}
				if _, err := w.Write(body); err != nil {
					t.Error(err)
				}
			})
			if result, err := client.CreateShopQRCode(t.Context(), "SHOP001"); err == nil || len(result.Bytes) != 0 {
				t.Fatalf("invalid QR response accepted: %v", err)
			}
		})
	}
}
