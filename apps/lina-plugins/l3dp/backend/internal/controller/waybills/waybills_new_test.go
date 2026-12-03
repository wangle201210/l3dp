// This file binds the native waybill API and verifies safe metadata, PDF attachment headers and resource closure.

package waybills

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
	v1 "lina-plugin-l3dp/backend/api/waybills/v1"
	"lina-plugin-l3dp/backend/internal/domain"
	service "lina-plugin-l3dp/backend/internal/service/waybills"
)

// routeWaybills records controller forwarding only; real storage authorization and idempotency belong to service tests.
type routeWaybills struct {
	service.Service
	orderID int64
	cursor  string
	limit   int
	fileID  string
	page    service.Page
	file    service.Download
	openErr error
	calls   int
}

func (s *routeWaybills) List(_ context.Context, orderID int64, cursor string, limit int) (service.Page, error) {
	s.orderID, s.cursor, s.limit = orderID, cursor, limit
	s.calls++
	return s.page, nil
}

func (s *routeWaybills) Open(_ context.Context, orderID int64, fileID string) (service.Download, error) {
	s.orderID, s.fileID = orderID, fileID
	s.calls++
	return s.file, s.openErr
}

// routeWaybillBody tracks the native stream's Close call without opening a private storage object.
type routeWaybillBody struct {
	*bytes.Reader
	closed bool
}

func (b *routeWaybillBody) Close() error {
	b.closed = true
	return nil
}

// waybillRouteServer installs only a small JSON result adapter; native request binding and the actual controller remain unchanged.
func waybillRouteServer(t *testing.T, owner *routeWaybills) *ghttp.Server {
	t.Helper()
	controller, err := NewV1(owner)
	if err != nil {
		t.Fatal(err)
	}
	server := ghttp.GetServer("waybill-controller-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x", func(group *ghttp.RouterGroup) {
		group.Middleware(func(request *ghttp.Request) {
			request.Middleware.Next()
			if request.GetError() != nil {
				request.Response.WriteStatusExit(http.StatusForbidden)
			}
			if response := request.GetHandlerResponse(); response != nil {
				request.Response.WriteJsonExit(response)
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
	return server
}

// TestWaybillControllerDependencies rejects an incomplete startup graph and preserves each route's platform permission metadata.
func TestWaybillControllerDependencies(t *testing.T) {
	if controller, err := NewV1(nil); err == nil || controller != nil {
		t.Fatal("nil waybill service was accepted")
	}
	for _, requestType := range []reflect.Type{reflect.TypeFor[v1.ListReq](), reflect.TypeFor[v1.DownloadReq]()} {
		field, ok := requestType.FieldByName("Meta")
		if !ok || field.Tag.Get("permission") != "l3dp:orders:read" || field.Tag.Get("method") != "get" {
			t.Fatalf("waybill route lost its declared read permission: %s", requestType.Name())
		}
	}
}

// TestWaybillListRoute proves path/query binding and numeric milliseconds while keeping private storage details outside the JSON DTO.
func TestWaybillListRoute(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		t.Run(map[bool]string{false: "default-limit", true: "cursor-and-limit"}[explicit], func(t *testing.T) {
			var (
				fileID = strings.Repeat("a", 64)
				owner  = &routeWaybills{page: service.Page{
					Items: []service.File{{ID: fileID, Filename: "waybill-fixture.pdf", SizeBytes: 1234, UpdatedAt: 1796266500123}}, NextCursor: "next-fixture-cursor",
				}}
				target = "/x/platform/orders/17/shipment/waybills"
				cursor = ""
				limit  = 20
			)
			if explicit {
				cursor, limit = "cursor+/=fixture", 37
				target += "?cursor=" + url.QueryEscape(cursor) + "&limit=37"
			}
			response := httptest.NewRecorder()
			waybillRouteServer(t, owner).ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil).WithContext(t.Context()))
			if response.Code != http.StatusOK || owner.orderID != 17 || owner.cursor != cursor || owner.limit != limit || owner.calls != 1 {
				t.Fatalf("native list binding changed: status=%d id=%d cursor=%q limit=%d", response.Code, owner.orderID, owner.cursor, owner.limit)
			}
			var page struct {
				Items      []map[string]json.RawMessage `json:"items"`
				NextCursor string                       `json:"nextCursor"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
			if len(page.Items) != 1 || page.NextCursor != "next-fixture-cursor" || string(page.Items[0]["updatedAt"]) != "1796266500123" || string(page.Items[0]["sizeBytes"]) != "1234" {
				t.Fatal("bounded metadata or numeric millisecond response changed")
			}
			for key := range page.Items[0] {
				if key != "id" && key != "filename" && key != "sizeBytes" && key != "updatedAt" {
					t.Fatalf("private storage metadata leaked through file DTO: %s", key)
				}
			}
		})
	}
}

// TestWaybillDownloadRoute proves authorized bytes are sent as a non-cacheable attachment and the reader always closes.
func TestWaybillDownloadRoute(t *testing.T) {
	for _, denied := range []bool{false, true} {
		t.Run(map[bool]string{false: "authorized-pdf", true: "denied-without-pdf"}[denied], func(t *testing.T) {
			var (
				content = []byte("%PDF-1.7\nfixture attachment\n%%EOF\n")
				body    = &routeWaybillBody{Reader: bytes.NewReader(content)}
				fileID  = strings.Repeat("b", 64)
				owner   = &routeWaybills{file: service.Download{Body: body, Filename: "waybill-23-fixture.pdf", SizeBytes: int64(len(content))}}
			)
			if denied {
				owner.file = service.Download{}
				owner.openErr = domain.Denied()
			}
			response := httptest.NewRecorder()
			target := "/x/platform/orders/23/shipment/waybills/" + fileID
			waybillRouteServer(t, owner).ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil).WithContext(t.Context()))
			if owner.calls != 1 || owner.orderID != 23 || owner.fileID != fileID {
				t.Fatal("download did not forward the owning order and opaque file ID")
			}
			if denied {
				if response.Code != http.StatusForbidden || bytes.Contains(response.Body.Bytes(), []byte("%PDF-")) || response.Header().Get("Content-Disposition") != "" || response.Header().Get("Content-Type") == "application/pdf" {
					t.Fatal("unauthorized open emitted a PDF attachment")
				}
				return
			}
			if response.Code != http.StatusOK || !bytes.Equal(response.Body.Bytes(), content) || !body.closed {
				t.Fatalf("attachment bytes or reader lifetime changed: status=%d closed=%t", response.Code, body.closed)
			}
			for key, want := range map[string]string{
				"Content-Type": "application/pdf", "Content-Length": strconv.Itoa(len(content)), "Content-Disposition": "attachment; filename=waybill-23-fixture.pdf",
				"Cache-Control": "private, no-store", "X-Content-Type-Options": "nosniff", "Content-Security-Policy": "default-src 'none'; sandbox",
			} {
				if response.Header().Get(key) != want {
					t.Fatalf("attachment %s: got %q", key, response.Header().Get(key))
				}
			}
		})
	}
}
