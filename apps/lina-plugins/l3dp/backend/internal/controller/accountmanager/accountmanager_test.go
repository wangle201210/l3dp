// This file verifies official generated route binding, multipart boundaries and binary publication headers without a long-running app instance.

package accountmanager

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
	v1 "lina-plugin-l3dp/backend/api/accountmanager/v1"
	"lina-plugin-l3dp/backend/internal/domain"
	service "lina-plugin-l3dp/backend/internal/service/accountmanager"
)

// routeManager records typed controller delegation; actual authorization/validation are covered in the service and access owners.
type routeManager struct {
	service.Service
	updated  service.Manager
	uploaded []byte
	image    []byte
	platform bool
	missing  bool
	uploads  int
	kind     service.ImageKind
}

func (s *routeManager) Get(context.Context) (service.Manager, error) {
	return service.Manager{Version: 2, Name: "经理", QrcodeFileID: "10"}, nil
}
func (s *routeManager) Public(context.Context) (service.Contact, error) {
	return service.Contact{Version: 2, Name: "经理", Configured: true, HasAvatar: true, HasQrcode: true}, nil
}
func (s *routeManager) Update(_ context.Context, in service.Manager) (service.Manager, error) {
	s.updated = in
	in.Version++
	return in, nil
}
func (s *routeManager) Upload(_ context.Context, kind service.ImageKind, _ string, reader io.Reader, _ int64) (string, error) {
	data, err := io.ReadAll(reader)
	if err != nil {
		return "", err
	}
	s.kind = kind
	s.uploaded = data
	s.uploads++
	return "11", nil
}
func (s *routeManager) PublishedImage(_ context.Context, kind service.ImageKind, platform bool) (service.Image, error) {
	s.kind = kind
	s.platform = platform
	if s.missing {
		return service.Image{}, domain.NotFound()
	}
	return service.Image{Bytes: s.image, ContentType: "image/png"}, nil
}

// TestAccountManagerRoutes proves nine typed endpoints bind and success images bypass JSON while missing images retain error envelopes.
func TestAccountManagerRoutes(t *testing.T) {
	if _, err := NewV1(nil); err == nil {
		t.Fatal("nil service accepted")
	}
	for _, entry := range []struct {
		typ        reflect.Type
		permission string
	}{
		{reflect.TypeFor[v1.UploadAvatarReq](), "l3dp:account-manager:write"},
		{reflect.TypeFor[v1.PlatformAvatarReq](), "l3dp:account-manager:read"},
		{reflect.TypeFor[v1.CustomerAvatarReq](), ""},
		{reflect.TypeFor[v1.GetReq](), "l3dp:account-manager:read"},
		{reflect.TypeFor[v1.UpdateReq](), "l3dp:account-manager:write"},
		{reflect.TypeFor[v1.UploadReq](), "l3dp:account-manager:write"},
		{reflect.TypeFor[v1.PlatformQRReq](), "l3dp:account-manager:read"},
		{reflect.TypeFor[v1.PublicReq](), ""},
		{reflect.TypeFor[v1.CustomerQRReq](), ""},
	} {
		meta, ok := entry.typ.FieldByName("Meta")
		if !ok || meta.Tag.Get("permission") != entry.permission {
			t.Fatalf("wrong permission for %v", entry.typ)
		}
	}
	svc := &routeManager{image: []byte("png-byte-fixture")}
	controller, err := NewV1(svc)
	if err != nil {
		t.Fatal(err)
	}
	server := ghttp.GetServer("account-manager-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x/l3dp/api/v1", func(group *ghttp.RouterGroup) {
		group.Middleware(func(r *ghttp.Request) {
			r.Middleware.Next()
			if r.GetError() != nil {
				r.Response.WriteStatus(400, `{"error":"business-error"}`)
				return
			}
			if r.GetHandlerResponse() != nil {
				r.Response.WriteJsonExit(r.GetHandlerResponse())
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
	for _, path := range []string{"/platform/account-manager", "/customer/account-manager"} {
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, httptest.NewRequest("GET", "/x/l3dp/api/v1"+path, nil).WithContext(t.Context()))
		var out map[string]any
		if err = json.Unmarshal(recorder.Body.Bytes(), &out); err != nil || out["name"] != "经理" || out["version"] != float64(2) {
			t.Fatalf("route %s: %d %s %v", path, recorder.Code, recorder.Body.String(), err)
		}
		if recorder.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("contact response can be cached: %s", path)
		}
		if strings.HasPrefix(path, "/customer") {
			if out["hasAvatar"] != true || out["hasQrcode"] != true {
				t.Fatal("missing customer image flags")
			}
			for _, key := range []string{"avatarFileId", "qrcodeFileId", "phone", "email", "hidePhone", "hideEmail"} {
				if _, exists := out[key]; exists {
					t.Fatalf("public response contains %q", key)
				}
			}
		}
	}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest("PUT", "/x/l3dp/api/v1/platform/account-manager", strings.NewReader(`{"version":2,"name":"new","position":"sales","phone":"13800000000","email":"new@example.com","hidePhone":true,"hideEmail":true,"avatarFileId":"12","qrcodeFileId":"11"}`)).WithContext(t.Context())
	request.Header.Set("Content-Type", "application/json")
	server.ServeHTTP(recorder, request)
	if recorder.Code != 200 || svc.updated.Version != 2 || svc.updated.QrcodeFileID != "11" || svc.updated.Position != "sales" || svc.updated.AvatarFileID != "12" || !svc.updated.HidePhone || !svc.updated.HideEmail {
		t.Fatalf("update lost fields: %+v %s", svc.updated, recorder.Body.String())
	}
	for _, kind := range []service.ImageKind{service.Avatar, service.QRCode} {
		svc.missing = false
		for _, platform := range []bool{true, false} {
			path := "/customer/account-manager/" + string(kind)
			if platform {
				path = "/platform/account-manager/" + string(kind)
			}
			recorder = httptest.NewRecorder()
			server.ServeHTTP(recorder, httptest.NewRequest("GET", "/x/l3dp/api/v1"+path+"?fileId=untrusted", nil).WithContext(t.Context()))
			if recorder.Code != 200 || !bytes.Equal(recorder.Body.Bytes(), svc.image) || svc.platform != platform || svc.kind != kind || recorder.Header().Get("Content-Type") != "image/png" || recorder.Header().Get("X-Content-Type-Options") != "nosniff" || recorder.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatalf("binary publication: %d %v %q", recorder.Code, recorder.Header(), recorder.Body.String())
			}
		}
		svc.uploads = 0
		for _, count := range []int{0, 2, 1} {
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			for range count {
				part, err := writer.CreateFormFile("file", "qr.png")
				if err != nil {
					t.Fatal(err)
				}
				if _, err = part.Write(svc.image); err != nil {
					t.Fatal(err)
				}
			}
			if err = writer.Close(); err != nil {
				t.Fatal(err)
			}
			request = httptest.NewRequest("POST", "/x/l3dp/api/v1/platform/account-manager/"+string(kind), &body).WithContext(t.Context())
			request.Header.Set("Content-Type", writer.FormDataContentType())
			recorder = httptest.NewRecorder()
			server.ServeHTTP(recorder, request)
			if count == 1 {
				if recorder.Code != 200 || svc.kind != kind || !bytes.Equal(svc.uploaded, svc.image) || !strings.Contains(recorder.Body.String(), `"fileId":"11"`) {
					t.Fatalf("upload: %d %s", recorder.Code, recorder.Body.String())
				}
			} else if recorder.Code != 400 || svc.uploads != 0 {
				t.Fatalf("bad multipart accepted: count=%d status=%d", count, recorder.Code)
			}
		}
		svc.missing = true
		recorder = httptest.NewRecorder()
		server.ServeHTTP(recorder, httptest.NewRequest("GET", "/x/l3dp/api/v1/customer/account-manager/"+string(kind), nil).WithContext(t.Context()))
		if recorder.Code != 400 || strings.Contains(recorder.Header().Get("Content-Type"), "image/") || !strings.Contains(recorder.Body.String(), "business-error") {
			t.Fatalf("missing publication was not structured: %d %s", recorder.Code, recorder.Body.String())
		}
	}
}
