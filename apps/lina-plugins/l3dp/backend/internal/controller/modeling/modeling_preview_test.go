// This file validates binary preview route delegation, security headers and resource release independently from geometry parsing.

package modeling

import (
	"bytes"
	"context"
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"
	v1 "lina-plugin-l3dp/backend/api/modeling/v1"
	"lina-plugin-l3dp/backend/internal/domain"
	service "lina-plugin-l3dp/backend/internal/service/modeling"
)

// routeETag is the single customer validator accepted by the test owner.
const routeETag = `"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"`

// previewRouteOwner records the trusted route scope and closes a finite source representation supplied by the test.
type previewRouteOwner struct {
	service.Service
	id       int64
	platform bool
	closed   bool
	failure  error
	format   string
}

type previewRouteBody struct {
	io.Reader
	owner *previewRouteOwner
}

func (body previewRouteBody) Close() error { body.owner.closed = true; return nil }

// previewDeadlineRecorder models the net/http writer's deadline contract through GoFrame's RawWriter boundary.
type previewDeadlineRecorder struct {
	*httptest.ResponseRecorder
	deadlines []time.Time
	writeErr  error
}

func (writer *previewDeadlineRecorder) SetWriteDeadline(deadline time.Time) error {
	writer.deadlines = append(writer.deadlines, deadline)
	return nil
}

func (writer *previewDeadlineRecorder) Write(data []byte) (int, error) {
	if writer.writeErr != nil {
		return 0, writer.writeErr
	}
	return writer.ResponseRecorder.Write(data)
}

func (owner *previewRouteOwner) OpenPreview(_ context.Context, id int64, platform bool, ifNoneMatch ...string) (*service.Preview, error) {
	owner.id, owner.platform, owner.closed = id, platform, false
	if owner.failure != nil {
		return nil, owner.failure
	}
	format := owner.format
	if format == "" {
		format = "stl"
	}
	contentType := "model/stl"
	if format != "stl" {
		contentType = "model/step"
	}
	var etag string
	if !platform {
		etag = routeETag
		if len(ifNoneMatch) == 1 && ifNoneMatch[0] == etag {
			return &service.Preview{Format: format, ETag: etag, NotModified: true}, nil
		}
	}
	return &service.Preview{ETag: etag, Body: previewRouteBody{Reader: bytes.NewReader([]byte{0, 1, 2, 3, 4}), owner: owner}, SizeBytes: 5, Format: format, Filename: "model-31." + format, ContentType: contentType}, nil
}

// TestModelPreviewRouteBinding verifies raw body framing and dedicated platform permission metadata without embedding authentication tokens in URLs.
func TestModelPreviewRouteBinding(t *testing.T) {
	owner := &previewRouteOwner{}
	controller, err := NewV1(owner)
	if err != nil {
		t.Fatal(err)
	}
	server := ghttp.GetServer("model-preview-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x", func(group *ghttp.RouterGroup) {
		group.Middleware(func(r *ghttp.Request) {
			r.Middleware.Next()
			if err := r.GetError(); err != nil {
				r.Response.WriteJsonExit(map[string]string{"error": err.Error()})
			}
			if out := r.GetHandlerResponse(); out != nil {
				r.Response.WriteJsonExit(out)
			}
		})
		group.Bind(controller)
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	for _, scope := range []string{"customer", "platform"} {
		response := &previewDeadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
		before := time.Now()
		server.ServeHTTP(response, httptest.NewRequest("GET", "/x/"+scope+"/models/31/preview", nil).WithContext(t.Context()))
		if owner.id != 31 || owner.platform != (scope == "platform") || !owner.closed || !bytes.Equal(response.Body.Bytes(), []byte{0, 1, 2, 3, 4}) {
			t.Fatalf("preview route lost scope, bytes or close: owner=%+v body=%v", owner, response.Body.Bytes())
		}
		for key, value := range map[string]string{"Content-Type": "model/stl", "Content-Length": "5", "X-L3DP-Preview-Format": "stl", "X-Content-Type-Options": "nosniff", "Cache-Control": "private, no-store"} {
			if response.Header().Get(key) != value {
				t.Fatalf("preview security/framing header %s: %q", key, response.Header().Get(key))
			}
		}
		if len(response.deadlines) != 2 || response.deadlines[0].Before(before.Add(previewWriteTimeout-time.Second)) || response.deadlines[0].After(time.Now().Add(previewWriteTimeout)) || !response.deadlines[1].IsZero() {
			t.Fatalf("preview write deadline was not set to 60 seconds and cleared: %v", response.deadlines)
		}
		if response.Header().Get("X-L3DP-Preview-Unit") != "" {
			t.Fatal("original CAD sources cannot declare normalized server units")
		}
	}
	// CAD originals retain their actual extension and source units for the browser's own parser.
	for _, format := range []string{"step", "stp"} {
		owner.format = format
		response := &previewDeadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
		server.ServeHTTP(response, httptest.NewRequest("GET", "/x/customer/models/31/preview", nil).WithContext(t.Context()))
		if !owner.closed || response.Header().Get("X-L3DP-Preview-Format") != format || response.Header().Get("Content-Type") != "model/step" || response.Header().Get("Content-Disposition") != "inline; filename=model-31."+format || response.Header().Get("X-L3DP-Preview-Unit") != "" {
			t.Fatal("CAD source framing changed its original format or declared normalized units")
		}
	}
	owner.format = ""
	// A partial/failed response must still release the service's held admission and clear the connection deadline.
	broken := &previewDeadlineRecorder{ResponseRecorder: httptest.NewRecorder(), writeErr: io.ErrClosedPipe}
	server.ServeHTTP(broken, httptest.NewRequest("GET", "/x/customer/models/31/preview", nil).WithContext(t.Context()))
	if !owner.closed || len(broken.deadlines) != 2 || !broken.deadlines[1].IsZero() {
		t.Fatal("failed preview write leaked its body admission or deadline")
	}
	// A ResponseRecorder deliberately lacks deadlines: the route must return JSON refusal, close the body and expose no mesh header.
	unsupported := httptest.NewRecorder()
	server.ServeHTTP(unsupported, httptest.NewRequest("GET", "/x/customer/models/31/preview", nil).WithContext(t.Context()))
	if !owner.closed || unsupported.Header().Get("X-L3DP-Preview-Format") != "" || !bytes.Contains(unsupported.Body.Bytes(), []byte("error")) {
		t.Fatal("unsupported response deadlines silently bypassed the preview resource bound")
	}
	// A real GoFrame/net-http writer supports the same deadline contract, not only the test recorder.
	actualServer := httptest.NewServer(server)
	defer actualServer.Close()
	url := actualServer.URL + "/x/customer/models/31/preview"
	responseHTTP, err := actualServer.Client().Get(url)
	if err != nil {
		t.Fatal(err)
	}
	actualData, readErr := io.ReadAll(responseHTTP.Body)
	closeErr := responseHTTP.Body.Close()
	if readErr != nil || closeErr != nil || responseHTTP.Header.Get("ETag") != routeETag || responseHTTP.StatusCode != http.StatusOK || !bytes.Equal(actualData, []byte{0, 1, 2, 3, 4}) || !owner.closed {
		t.Fatalf("real framework RawWriter does not support bounded preview writes: status=%d bytes=%v read=%v close=%v", responseHTTP.StatusCode, actualData, readErr, closeErr)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("If-None-Match", responseHTTP.Header.Get("ETag"))
	hit, err := actualServer.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, readErr := io.ReadAll(hit.Body)
	closeErr = hit.Body.Close()
	if readErr != nil || closeErr != nil || hit.StatusCode != http.StatusNotModified || len(body) != 0 ||
		hit.Header.Get("ETag") != routeETag || hit.Header.Get("X-L3DP-Preview-Format") != "stl" ||
		hit.Header.Get("Cache-Control") != "private, no-store" || hit.Header.Get("Content-Length") != "" {
		t.Fatalf("unexpected revalidation: status=%d headers=%v bytes=%d read=%v close=%v", hit.StatusCode, hit.Header, len(body), readErr, closeErr)
	}
	owner.failure = domain.NotFound()
	response := httptest.NewRecorder()
	denied := httptest.NewRequest("GET", "/x/customer/models/31/preview", nil).WithContext(t.Context())
	denied.Header.Set("If-None-Match", routeETag)
	server.ServeHTTP(response, denied)
	if response.Code == http.StatusNotModified || response.Header().Get("ETag") != "" || response.Header().Get("X-L3DP-Preview-Format") != "" || !bytes.Contains(response.Body.Bytes(), []byte("error")) {
		t.Fatal("rejected preview was framed as mesh data")
	}
	if reflect.TypeOf(v1.PlatformPreviewReq{}).Field(0).Tag.Get("permission") != "l3dp:customers:read" {
		t.Fatal("platform preview lost its host permission metadata")
	}
}
