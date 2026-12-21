// This file checks startup publication failures and the stable public HTML route without provider or database access.

package h5

import (
	"bytes"
	"crypto/rand"
	"image/png"
	"io/fs"
	assets "lina-plugin-l3dp"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gogf/gf/v2/net/ghttp"
)

func testLogo(t *testing.T) []byte {
	t.Helper()
	data, err := assets.EmbeddedFiles.ReadFile("frontend/client/images/logo.png")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestNewV1RejectsMissingPublication prevents startup with missing, malformed or unpublished H5 assets.
func TestNewV1RejectsMissingPublication(t *testing.T) {
	for _, scenario := range []string{"nil", "manifest", "yaml", "version", "entry", "unbuilt", "logo", "broken-logo"} {
		t.Run(scenario, func(t *testing.T) {
			files := fstest.MapFS{
				"plugin.yaml":                       {Data: []byte("version: v0.7.0\n")},
				"frontend/public/client/index.html": {Data: []byte(`<script src="./assets/app.js"></script>`)},
			}
			files["frontend/client/images/logo.png"] = &fstest.MapFile{Data: testLogo(t)}
			var publication fs.FS = files
			switch scenario {
			case "nil":
				publication = nil
			case "manifest":
				delete(files, "plugin.yaml")
			case "yaml":
				files["plugin.yaml"].Data = []byte("version: [")
			case "version":
				files["plugin.yaml"].Data = []byte("version: ../../elsewhere\n")
			case "logo":
				delete(files, "frontend/client/images/logo.png")
			case "broken-logo":
				files["frontend/client/images/logo.png"].Data = []byte("invalid")
			case "entry":
				delete(files, "frontend/public/client/index.html")
			case "unbuilt":
				files["frontend/public/client/index.html"].Data = []byte(`<script src="./main.ts"></script>`)
			}
			if _, err := NewV1(publication, "https://print.example.invalid"); err == nil {
				t.Fatal("invalid publication accepted")
			}
		})
	}
}

// TestH5StableDocument proves the document stays at the stable route while scripts retain the official publication prefix.
func TestH5StableDocument(t *testing.T) {
	const original = `<!doctype html><html><head><script src="./assets/app.js"></script><link href="./assets/app.css" rel="stylesheet"></head><body><div id="app"></div><a href="#/orders">Orders</a></body></html>`
	files := fstest.MapFS{
		"plugin.yaml":                       {Data: []byte("version: v0.7.0\n")},
		"frontend/public/client/index.html": {Data: []byte(original)},
	}
	files["frontend/client/images/logo.png"] = &fstest.MapFile{Data: testLogo(t)}
	controller, err := NewV1(files, "https://print.example.invalid/")
	if err != nil {
		t.Fatal(err)
	}
	// Mutation after construction cannot change the published request snapshot.
	files["frontend/public/client/index.html"].Data = []byte("unpublished replacement")
	server := ghttp.GetServer("h5-stable-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x/l3dp", func(group *ghttp.RouterGroup) { group.Bind(controller) })
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	for _, query := range []string{"", "?shopCode=SHOP_1", "?handoff=elh_owner&authError=wechat_login_failed", "?redirect=https://evil.invalid"} {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, httptest.NewRequest("GET", "/x/l3dp/h5"+query, nil).WithContext(t.Context()))
		body := response.Body.String()
		if response.Code != http.StatusOK || response.Header().Get("Location") != "" || response.Header().Get("Content-Type") != "text/html; charset=utf-8" || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Referrer-Policy") != "no-referrer" {
			t.Fatalf("stable HTML response: %d %v", response.Code, response.Header())
		}
		if !strings.Contains(body, `property="og:image" content="https://print.example.invalid/x/l3dp/h5-share.png"`) || !strings.Contains(body, `property="og:title" content="闪立造 · 在线3D打印"`) {
			t.Fatal("missing share metadata")
		}
		if !strings.Contains(body, `src="/x-assets/l3dp/v0.7.0/client/assets/app.js"`) || !strings.Contains(body, `href="/x-assets/l3dp/v0.7.0/client/assets/app.css"`) || !strings.Contains(body, `href="#/orders"`) || strings.Contains(body, "<base") || strings.Contains(body, "unpublished replacement") || strings.Contains(body, "elh_owner") || strings.Contains(body, "evil.invalid") {
			t.Fatalf("document or navigation base changed: %s", body)
		}
	}
	thumb := httptest.NewRecorder()
	server.ServeHTTP(thumb, httptest.NewRequest("GET", shareLogoPath, nil).WithContext(t.Context()))
	img, err := png.Decode(bytes.NewReader(thumb.Body.Bytes()))
	if err != nil || thumb.Code != 200 || thumb.Header().Get("Content-Type") != "image/png" || img.Bounds().Dx() != 320 || img.Bounds().Dy() != 320 {
		t.Fatalf("invalid public thumbnail: %v", err)
	}
	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest("GET", "/x/l3dp/h5?shopCode=x%26redirect%3Devil", nil).WithContext(t.Context()))
	if strings.Contains(response.Body.String(), `<div id="app">`) {
		t.Fatal("invalid shop code received the customer document")
	}
}
