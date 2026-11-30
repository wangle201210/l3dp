// This file verifies generated published routes, validation and content-only HTTP serialization for ordinary readers.

package notice

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/bizctxcap"
	v1 "lina-plugin-linapro-content-notice/backend/api/notice/v1"
	noticesvc "lina-plugin-linapro-content-notice/backend/internal/service/notice"
)

// publishedRouteService isolates route/projection behavior; PostgreSQL filtering is covered in service tests.
type publishedRouteService struct{ noticesvc.Service }

func (publishedRouteService) ListPublished(context.Context, noticesvc.PublishedListInput) (*noticesvc.PublishedListOutput, error) {
	updated := time.UnixMilli(1796006400123)
	return &noticesvc.PublishedListOutput{List: []*noticesvc.PublishedNotice{{Id: 17, Title: "Published notice", Type: 2, Content: "<p>Published</p>", FileIds: "", UpdatedAt: &updated}}, Total: 1}, nil
}

func (publishedRouteService) GetPublished(ctx context.Context, id int64) (*noticesvc.PublishedNotice, error) {
	if id != 17 {
		return nil, bizerr.NewCode(noticesvc.CodeNoticeNotFound)
	}
	out, err := (publishedRouteService{}).ListPublished(ctx, noticesvc.PublishedListInput{})
	if err != nil {
		return nil, err
	}
	return out.List[0], nil
}

// TestPublishedRoutes checks public DTO metadata, defaults, validation and absence of administrative fields.
func TestPublishedRoutes(t *testing.T) {
	for _, dto := range []reflect.Type{reflect.TypeFor[v1.PublishedListReq](), reflect.TypeFor[v1.PublishedGetReq]()} {
		meta, ok := dto.FieldByName("Meta")
		if !ok || meta.Tag.Get("permission") != "" {
			t.Fatalf("reader route %s unexpectedly requires a management grant", dto.Name())
		}
	}
	server := ghttp.GetServer("published-notice-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x/linapro-content-notice/api/v1", func(group *ghttp.RouterGroup) {
		group.Middleware(func(r *ghttp.Request) {
			// Host Auth/Tenancy/Permission are verified separately against the running host.
			if bizctxcap.CurrentFromContext(r.Context()).UserID <= 0 {
				r.Response.WriteStatusExit(http.StatusUnauthorized)
			}
			r.Middleware.Next()
			if err := r.GetError(); err != nil {
				r.Response.WriteStatus(http.StatusBadRequest)
				r.Response.WriteJsonExit(map[string]string{"error": "request rejected"})
			}
			if response := r.GetHandlerResponse(); response != nil {
				r.Response.WriteJsonExit(response)
			}
		})
		group.Bind(NewV1(publishedRouteService{}))
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	reader := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 710106, DataScope: 5})
	for _, resource := range []string{"/published-notices", "/published-notices/17"} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/x/linapro-content-notice/api/v1"+resource, nil).WithContext(reader)
		server.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("reader request failed: %d %s", recorder.Code, recorder.Body.String())
		}
		var payload map[string]json.RawMessage
		if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		item := payload
		if resource == "/published-notices" {
			var rows []map[string]json.RawMessage
			if err := json.Unmarshal(payload["list"], &rows); err != nil || len(rows) != 1 || string(payload["total"]) != "1" {
				t.Fatalf("invalid list response: %s %v", recorder.Body.String(), err)
			}
			item = rows[0]
		}
		if len(item) != 6 || string(item["updatedAt"]) != "1796006400123" || string(item["id"]) != "17" {
			t.Fatalf("published projection leaked fields or changed timestamp: %s", recorder.Body.String())
		}
		for _, private := range []string{"status", "remark", "tenantId", "createdBy", "updatedBy", "deletedAt"} {
			if _, exists := item[private]; exists {
				t.Fatalf("published response exposed %s", private)
			}
		}
	}
	for _, resource := range []string{"/published-notices?pageSize=101", "/published-notices?pageNum=0", "/published-notices/0", "/published-notices/18"} {
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/x/linapro-content-notice/api/v1"+resource, nil).WithContext(reader))
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("invalid reader request accepted: %s %d %s", resource, recorder.Code, recorder.Body.String())
		}
	}
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/x/linapro-content-notice/api/v1/published-notices", nil).WithContext(t.Context()))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous reader request accepted: %d", recorder.Code)
	}
}
