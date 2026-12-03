// This file verifies SF cloud-print HTTP acknowledgements through the real signature verifier without external calls or storage.

package backend

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
	"lina-core/pkg/plugin/capability/cachecap"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/waybills"
)

// waybillCallbackSecret is a local fixture only; deployment configuration is never read by these tests.
const waybillCallbackSecret = "fixture-only-sf-waybill-secret*"

// waybillCallbackCache supplies the constructor dependency; verifying an inbound push never uses the token cache.
type waybillCallbackCache struct{ cachecap.Service }

// waybillCallbackLock supplies the constructor dependency; verifying an inbound push never acquires a remote lock.
type waybillCallbackLock struct{ lockcap.Service }

// callbackWaybills records only documents delivered after the production verifier succeeds.
type callbackWaybills struct {
	waybills.Service
	document integration.WaybillDocument
	calls    int
	err      error
}

func (s *callbackWaybills) Receive(_ context.Context, document integration.WaybillDocument) error {
	s.document = document
	s.calls++
	return s.err
}

// waybillCallbackBody independently signs the URL-encoded full message/timestamp/checkword concatenation with binary-MD5 Base64.
func waybillCallbackBody(t *testing.T, content []byte) url.Values {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"content": base64.StdEncoding.EncodeToString(content), "fileType": "pdf", "waybillNo": "SF-fixture-label",
		"fileName": "顺丰+fixture*.pdf", "templateCode": "fixture-template", "seqNo": "1", "areaNo": 2, "pageNo": 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded := strings.ReplaceAll(url.QueryEscape(string(data)+"1"+waybillCallbackSecret), "~", "%7E")
	encoded = strings.ReplaceAll(encoded, "%2A", "*")
	digest := md5.Sum([]byte(encoded))
	return url.Values{
		"logisticID": {"SF"}, "serviceCode": {"COM_PUSH_CLOUD_PRINT_WAYBILLS"}, "requestID": {"fixture-request"},
		"timestamp": {"1"}, "msgData": {string(data)}, "msgDigest": {base64.StdEncoding.EncodeToString(digest[:])},
	}
}

// waybillCallbackServer binds a fresh native raw handler, retaining the production protocol verifier and acknowledgement path.
func waybillCallbackServer(t *testing.T, receiver *callbackWaybills) *ghttp.Server {
	t.Helper()
	remote, err := integration.New(integration.Config{SF: integration.SFConfig{PartnerID: "fixture-partner", Checkword: waybillCallbackSecret}}, nil, waybillCallbackCache{}, waybillCallbackLock{})
	if err != nil {
		t.Fatal(err)
	}
	handler := protocolHandlers{remote: remote, waybills: receiver}
	server := ghttp.GetServer("sf-waybill-callback-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	// Match the real host startup: route middleware and handlers own their distinct bounded budgets.
	server.SetClientMaxBodySize(0)
	server.Group("/x/l3dp/api/v1", func(group *ghttp.RouterGroup) {
		group.POST("/callbacks/sf-waybills", handler.waybill)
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

// TestWaybillCallbackAcknowledgement proves no unsigned, invalid or unpersisted document receives SF's success acknowledgement.
func TestWaybillCallbackAcknowledgement(t *testing.T) {
	for _, scenario := range []string{"valid", "malformed", "bad-signature", "simple-signature", "php-signature", "duplicate-field", "not-pdf", "query-parameters", "oversize-declared", "oversize-stream", "receive-failure"} {
		t.Run(scenario, func(t *testing.T) {
			var (
				content  = []byte("%PDF-1.7\nfixture callback\n%%EOF\n")
				receiver = &callbackWaybills{}
				form     = waybillCallbackBody(t, content)
				target   = "/x/l3dp/api/v1/callbacks/sf-waybills"
			)
			switch scenario {
			case "bad-signature":
				form.Set("msgDigest", "invalid-fixture-digest")
			case "simple-signature":
				digest := md5.Sum([]byte(form.Get("msgData") + form.Get("timestamp") + waybillCallbackSecret))
				form.Set("msgDigest", base64.StdEncoding.EncodeToString(digest[:]))
			case "php-signature":
				encoded := strings.ReplaceAll(url.QueryEscape(form.Get("msgData")+form.Get("timestamp")+waybillCallbackSecret), "~", "%7E")
				digest := md5.Sum([]byte(encoded))
				form.Set("msgDigest", base64.StdEncoding.EncodeToString(digest[:]))
			case "duplicate-field":
				form.Add("requestID", "duplicate")
			case "not-pdf":
				form = waybillCallbackBody(t, []byte("<html>not a PDF</html>"))
			case "query-parameters":
				target += "?nonce=ambiguous"
			case "receive-failure":
				receiver.err = domain.Unavailable(nil)
			}
			body := form.Encode()
			if scenario == "malformed" {
				body = "msgData=%GG"
			}
			if strings.HasPrefix(scenario, "oversize-") {
				body = strings.Repeat("x", integration.MaxWaybillCallbackBytes+1)
			}
			request := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body)).WithContext(t.Context())
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=UTF-8")
			if scenario == "oversize-stream" {
				request.ContentLength = -1
			}
			response := httptest.NewRecorder()
			waybillCallbackServer(t, receiver).ServeHTTP(response, request)
			if !strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("callback response headers changed: %+v", response.Header())
			}
			if scenario == "valid" {
				if response.Code != http.StatusOK || response.Body.String() != `{"success":"true","msg":""}` || receiver.calls != 1 || receiver.document.WaybillNo != "SF-fixture-label" || receiver.document.SeqNo != 1 || receiver.document.AreaNo != 2 || receiver.document.PageNo != 3 || !bytes.Equal(receiver.document.Content, content) {
					t.Fatalf("verified persisted callback was not exactly acknowledged: status=%d calls=%d body=%s", response.Code, receiver.calls, response.Body.String())
				}
				return
			}
			wantStatus, wantCalls := http.StatusBadRequest, 0
			if scenario == "receive-failure" {
				wantStatus, wantCalls = http.StatusServiceUnavailable, 1
			}
			if response.Code != wantStatus || response.Body.String() != `{"success":"false","msg":"Waybill not accepted"}` || receiver.calls != wantCalls {
				t.Fatalf("rejected callback acknowledgement changed: status=%d calls=%d body=%s", response.Code, receiver.calls, response.Body.String())
			}
		})
	}
}

// TestWaybillCallbackLargeEncodedPDF proves a valid bounded PDF survives worst-case form expansion beyond the host's usual 8MiB form budget.
func TestWaybillCallbackLargeEncodedPDF(t *testing.T) {
	var (
		content  = bytes.Repeat([]byte{0xff}, 3*1024*1024)
		receiver = &callbackWaybills{}
	)
	copy(content, "%PDF-1.7\n")
	copy(content[len(content)-5:], "%%EOF")
	body := waybillCallbackBody(t, content).Encode()
	if len(body) <= 8*1024*1024 || len(body) > integration.MaxWaybillCallbackBytes {
		t.Fatalf("fixture does not exercise the independent form budget: bytes=%d", len(body))
	}
	request := httptest.NewRequest(http.MethodPost, "/x/l3dp/api/v1/callbacks/sf-waybills", strings.NewReader(body)).WithContext(t.Context())
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=UTF-8")
	response := httptest.NewRecorder()
	waybillCallbackServer(t, receiver).ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Body.String() != `{"success":"true","msg":""}` || receiver.calls != 1 || !bytes.Equal(receiver.document.Content, content) {
		t.Fatalf("bounded large PDF did not survive native HTTP binding: status=%d calls=%d", response.Code, receiver.calls)
	}
}

// TestOriginalCallbackBodyBudget proves the new cloud-print route did not widen the original raw payment/route callback helper.
func TestOriginalCallbackBodyBudget(t *testing.T) {
	server := ghttp.GetServer("original-callback-budget-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.BindHandler("POST:/original", func(request *ghttp.Request) {
		if _, err := callbackBody(request); err != nil {
			request.Response.WriteStatus(http.StatusBadRequest)
			return
		}
		request.Response.WriteStatus(http.StatusOK)
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/original", strings.NewReader(strings.Repeat("x", 1024*1024+1))).WithContext(t.Context()))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("original 1MiB callback limit was widened: %d", response.Code)
	}
}
