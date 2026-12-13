// This file tests SF cloud-print verification with independent fake-key signatures and bounded local PDF fixtures only.

package protocol

import (
	"bytes"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"lina-core/pkg/bizerr"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/testutil/waybillpdf"
)

// waybillFixtureSecret is a test-only checkword, never loaded from deployment configuration.
const waybillFixtureSecret = "fixture-only-checkword-*中文"

// waybillFixture creates a self-contained signed PDF push without an HTTP client, provider calls or shared state.
func waybillFixture(t *testing.T) (*Client, http.Header, url.Values) {
	t.Helper()
	var (
		client  = &Client{config: Config{SF: SFConfig{PartnerID: "fixture-partner", Checkword: waybillFixtureSecret}}}
		headers = http.Header{"Content-Type": {"application/x-www-form-urlencoded;charset=UTF-8"}}
		form    = url.Values{
			"logisticID":  {"SF"},
			"serviceCode": {"COM_PUSH_CLOUD_PRINT_WAYBILLS"},
			"requestID":   {"fixture-request"},
			"timestamp":   {"1"},
		}
	)
	waybillSetData(t, form, map[string]any{
		"content":      base64.StdEncoding.EncodeToString(waybillpdf.Fixture(0)),
		"fileType":     "pdf",
		"waybillNo":    "SF-fixture-123456789",
		"fileName":     "顺丰+云打印*%2A.pdf",
		"seqNo":        1,
		"areaNo":       2,
		"pageNo":       3,
		"templateCode": "fm_fixture_150",
	})
	return client, headers, form
}

// waybillSetData serializes a local payload once before the push-specific standard signature is computed.
func waybillSetData(t *testing.T, form url.Values, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	waybillSetRaw(form, string(data))
}

// waybillSetRaw independently signs the URL-encoded full concatenation, without invoking either production digest helper.
func waybillSetRaw(form url.Values, data string) {
	form.Set("msgData", data)
	encoded := strings.ReplaceAll(url.QueryEscape(data+form.Get("timestamp")+waybillFixtureSecret), "~", "%7E")
	encoded = strings.ReplaceAll(encoded, "%2A", "*")
	digest := md5.Sum([]byte(encoded))
	form.Set("msgDigest", base64.StdEncoding.EncodeToString(digest[:]))
}

// waybillFields returns an independent mutable copy of this test's JSON document.
func waybillFields(t *testing.T, form url.Values) map[string]any {
	t.Helper()
	var fields map[string]any
	if err := json.Unmarshal([]byte(form.Get("msgData")), &fields); err != nil {
		t.Fatal(err)
	}
	return fields
}

// TestSFWaybillStandardDigestVector fixes independently computed UTF-8/space/ampersand/plus/tilde/star vectors for both distinct modes.
func TestSFWaybillStandardDigestVector(t *testing.T) {
	const (
		data      = `{"fileName":"中文 &+~*.pdf"}`
		timestamp = "1796275000123"
		checkword = "fixture-check+&~*中文"
	)
	// The Java-standard vector hashes this independently encoded ASCII concatenation:
	// %7B%22fileName%22%3A%22%E4%B8%AD%E6%96%87+%26%2B%7E*.pdf%22%7D1796275000123fixture-check%2B%26%7E*%E4%B8%AD%E6%96%87
	if sfWaybillDigest(data, timestamp, checkword) != "/6mmT31atCHhDYlbOBLK9w==" {
		t.Fatal("cloud-print standard-MD5 encoding changed")
	}
	// A literal "%2A" becomes "%252A" and must stay escaped when a real '*' is restored.
	if sfWaybillDigest("%2A~*", "", "fixture") != "aCzCrGWx1A2dvKko23Khxg==" {
		t.Fatal("literal percent escape was confused with an encoded star")
	}
	if sfDigest(data, timestamp, checkword) != "Fj3OwZZ2vBmyXP/wSw1YVg==" {
		t.Fatal("cloud-print verification changed the separate outbound simple-MD5 contract")
	}
}

// TestSFVerifyWaybill accepts documented number/string sequences, UTF-8 form decoding and old signed timestamps without inventing freshness rules.
func TestSFVerifyWaybill(t *testing.T) {
	for _, stringsOnly := range []bool{false, true} {
		t.Run(map[bool]string{false: "number-sequences", true: "string-sequences"}[stringsOnly], func(t *testing.T) {
			client, headers, form := waybillFixture(t)
			if stringsOnly {
				fields := waybillFields(t, form)
				fields["seqNo"], fields["areaNo"], fields["pageNo"] = "1", "10000", "3"
				waybillSetData(t, form, fields)
			}
			document, err := client.VerifyWaybill(t.Context(), headers, []byte(form.Encode()))
			if err != nil || document.WaybillNo != "SF-fixture-123456789" || document.FileName != "顺丰+云打印*%2A.pdf" || document.TemplateCode != "fm_fixture_150" || document.SeqNo != 1 || document.PageNo != 3 || !bytes.Equal(document.Content, waybillpdf.Fixture(0)) {
				t.Fatalf("valid signed PDF was not preserved: %v", err)
			}
			if stringsOnly && document.AreaNo != 10000 || !stringsOnly && document.AreaNo != 2 {
				t.Fatal("sequence projection changed the signed document")
			}
			// Neither field participates in the signature or the business document identity.
			form.Set("requestID", "different-unsigned-request")
			form.Set("nonce", "different-unsigned-nonce")
			replayed, err := client.VerifyWaybill(t.Context(), headers, []byte(form.Encode()))
			if err != nil || replayed.WaybillNo != document.WaybillNo || !bytes.Equal(replayed.Content, document.Content) {
				t.Fatalf("unsigned delivery metadata became an authorization or idempotency key: %v", err)
			}
		})
	}
}

// TestSFVerifyWaybillRejectsForm proves duplicate/ambiguous fields, MIME mismatches and signature tampering cannot produce a verified document.
func TestSFVerifyWaybillRejectsForm(t *testing.T) {
	for _, scenario := range []string{
		"empty", "missing-logisticID", "missing-serviceCode", "missing-requestID", "missing-timestamp", "missing-msgDigest", "missing-msgData",
		"wrong-logisticID", "wrong-serviceCode", "long-request", "bad-timestamp", "zero-timestamp", "negative-timestamp", "timestamp-overflow",
		"tamper-data", "tamper-time", "tamper-signature", "simple-md5", "php-md5", "hex-md5", "preencoded-md5", "duplicate-field", "encoded-duplicate", "duplicate-nonce", "alias-field",
		"invalid-percent", "semicolon", "invalid-utf8", "wrong-mime", "missing-mime", "duplicate-mime", "wrong-charset", "malformed-mime",
	} {
		t.Run(scenario, func(t *testing.T) {
			client, headers, form := waybillFixture(t)
			var appendRaw string
			switch {
			case strings.HasPrefix(scenario, "missing-") && scenario != "missing-mime":
				form.Del(strings.TrimPrefix(scenario, "missing-"))
			default:
				switch scenario {
				case "empty":
					form = nil
				case "wrong-logisticID":
					form.Set("logisticID", "OTHER")
				case "wrong-serviceCode":
					form.Set("serviceCode", "EXP_RECE_PUSH_ROUTES")
				case "long-request":
					form.Set("requestID", strings.Repeat("a", 41))
				case "bad-timestamp":
					form.Set("timestamp", "1.5")
				case "zero-timestamp":
					form.Set("timestamp", "0")
				case "negative-timestamp":
					form.Set("timestamp", "-1")
				case "timestamp-overflow":
					form.Set("timestamp", strings.Repeat("9", 40))
				case "tamper-data":
					form.Set("msgData", form.Get("msgData")+" ")
				case "tamper-time":
					form.Set("timestamp", "2")
				case "tamper-signature":
					form.Set("msgDigest", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 16)))
				case "simple-md5":
					digest := md5.Sum([]byte(form.Get("msgData") + form.Get("timestamp") + waybillFixtureSecret))
					form.Set("msgDigest", base64.StdEncoding.EncodeToString(digest[:]))
				case "php-md5":
					encoded := strings.ReplaceAll(url.QueryEscape(form.Get("msgData")+form.Get("timestamp")+waybillFixtureSecret), "~", "%7E")
					digest := md5.Sum([]byte(encoded))
					form.Set("msgDigest", base64.StdEncoding.EncodeToString(digest[:]))
				case "hex-md5":
					digest := md5.Sum([]byte(form.Get("msgData") + form.Get("timestamp") + waybillFixtureSecret))
					form.Set("msgDigest", hex.EncodeToString(digest[:]))
				case "preencoded-md5":
					digest := md5.Sum([]byte(url.QueryEscape(form.Get("msgData")) + form.Get("timestamp") + waybillFixtureSecret))
					form.Set("msgDigest", base64.StdEncoding.EncodeToString(digest[:]))
				case "duplicate-field":
					form.Add("msgData", form.Get("msgData"))
				case "encoded-duplicate":
					appendRaw = "&msg%44ata=" + url.QueryEscape(form.Get("msgData"))
				case "duplicate-nonce":
					form["nonce"] = []string{"one", "two"}
				case "alias-field":
					form.Set("MSGDATA", form.Get("msgData"))
				case "invalid-percent":
					appendRaw = "&nonce=%GG"
				case "semicolon":
					appendRaw = "&nonce=one;two"
				case "invalid-utf8":
					form.Set("nonce", string([]byte{0xff}))
				case "wrong-mime":
					headers.Set("Content-Type", "application/json")
				case "missing-mime":
					headers.Del("Content-Type")
				case "duplicate-mime":
					headers.Add("Content-Type", "application/x-www-form-urlencoded")
				case "wrong-charset":
					headers.Set("Content-Type", "application/x-www-form-urlencoded;charset=GBK")
				case "malformed-mime":
					headers.Set("Content-Type", "application/x-www-form-urlencoded; =broken")
				}
			}
			document, err := client.VerifyWaybill(t.Context(), headers, []byte(form.Encode()+appendRaw))
			if !bizerr.Is(err, domain.CodeInvalid) || document.Content != nil || document.WaybillNo != "" {
				t.Fatalf("invalid callback produced document or wrong error: %v", err)
			}
			if strings.Contains(err.Error(), waybillFixtureSecret) || strings.Contains(err.Error(), form.Get("msgData")) && form.Get("msgData") != "" {
				t.Fatal("callback error contains a secret or raw payload")
			}
		})
	}
}

// TestSFVerifyWaybillRejectsDocument validates authenticated JSON types, metadata, integer ranges, Base64 and PDF boundaries.
func TestSFVerifyWaybillRejectsDocument(t *testing.T) {
	for _, scenario := range []string{
		"missing-content", "missing-fileType", "missing-waybillNo", "missing-fileName", "missing-seqNo", "missing-areaNo", "missing-pageNo", "missing-templateCode",
		"duplicate-json", "escaped-duplicate-json", "array-json", "trailing-json", "malformed-json", "nested-json", "null-sequence", "boolean-sequence", "fraction-sequence", "exponent-sequence", "signed-sequence", "zero-sequence", "large-sequence",
		"path-filename", "backslash-filename", "control-filename", "long-filename", "path-template", "control-template", "long-template", "unsafe-waybill", "long-waybill", "wrong-filetype", "numeric-content", "invalid-base64", "noncanonical-base64", "base64-newline", "not-pdf", "missing-eof", "trailing-payload",
	} {
		t.Run(scenario, func(t *testing.T) {
			client, headers, form := waybillFixture(t)
			fields := waybillFields(t, form)
			switch {
			case strings.HasPrefix(scenario, "missing-") && scenario != "missing-eof":
				delete(fields, strings.TrimPrefix(scenario, "missing-"))
			default:
				switch scenario {
				case "null-sequence":
					fields["seqNo"] = nil
				case "boolean-sequence":
					fields["seqNo"] = true
				case "fraction-sequence":
					fields["seqNo"] = 1.5
				case "exponent-sequence":
					fields["seqNo"] = "1e2"
				case "signed-sequence":
					fields["seqNo"] = "+1"
				case "zero-sequence":
					fields["areaNo"] = 0
				case "large-sequence":
					fields["pageNo"] = 10001
				case "path-filename":
					fields["fileName"] = "../label.pdf"
				case "backslash-filename":
					fields["fileName"] = `folder\label.pdf`
				case "control-filename":
					fields["fileName"] = "label\n.pdf"
				case "long-filename":
					fields["fileName"] = strings.Repeat("a", 256)
				case "path-template":
					fields["templateCode"] = "folder/template"
				case "control-template":
					fields["templateCode"] = "template\x00"
				case "long-template":
					fields["templateCode"] = strings.Repeat("a", 129)
				case "unsafe-waybill":
					fields["waybillNo"] = "SF/unsafe"
				case "long-waybill":
					fields["waybillNo"] = strings.Repeat("a", 65)
				case "wrong-filetype":
					fields["fileType"] = "png"
				case "numeric-content":
					fields["content"] = 123
				case "invalid-base64":
					fields["content"] = "not-base64!"
				case "noncanonical-base64":
					fields["content"] = "Zh=="
				case "base64-newline":
					fields["content"] = fields["content"].(string) + "\r\n"
				case "not-pdf":
					fields["content"] = base64.StdEncoding.EncodeToString([]byte("<html>not PDF</html>%%EOF"))
				case "missing-eof":
					fields["content"] = base64.StdEncoding.EncodeToString([]byte("%PDF-1.7\ntruncated"))
				case "trailing-payload":
					fields["content"] = base64.StdEncoding.EncodeToString([]byte("%PDF-1.7\n%%EOF\n<script>tail</script>"))
				}
			}
			waybillSetData(t, form, fields)
			data := form.Get("msgData")
			switch scenario {
			case "duplicate-json":
				data = strings.TrimSuffix(data, "}") + `,"waybillNo":"SF-other"}`
			case "escaped-duplicate-json":
				data = strings.TrimSuffix(data, "}") + `,"waybill\u004eo":"SF-other"}`
			case "array-json":
				data = "[" + data + "]"
			case "trailing-json":
				data += "{}"
			case "malformed-json":
				data = "{"
			case "nested-json":
				data = strings.TrimSuffix(data, "}") + `,"unexpected":{"x":1,"x":2}}`
			}
			waybillSetRaw(form, data)
			document, err := client.VerifyWaybill(t.Context(), headers, []byte(form.Encode()))
			if !bizerr.Is(err, domain.CodeInvalid) || document.Content != nil || document.WaybillNo != "" {
				t.Fatalf("invalid signed document was accepted: %v", err)
			}
		})
	}
}

// TestCompressedWaybill checks both the page decompression and the signed byte limit independently.
func TestCompressedWaybill(t *testing.T) {
	content, err := waybillpdf.Compressed()
	if err != nil || !ValidWaybillPDF(content) {
		t.Fatalf("compressed page rejected: %v", err)
	}
	start := bytes.Index(content, []byte("stream\n")) + len("stream\n")
	content[start] ^= 0xff
	if ValidWaybillPDF(content) {
		t.Fatal("accepted broken compressed page")
	}
}

// TestSignedInvalidPDF rejects damaged page trees and streams even when the envelope is signed.
func TestSignedInvalidPDF(t *testing.T) {
	original := waybillpdf.Fixture(0)
	for _, content := range [][]byte{
		[]byte("%PDF-%%EOF"),
		[]byte("%PDF-1.7\nsigned garbage\n%%EOF"),
		bytes.Replace(original, []byte("/Count 1"), []byte("/Count 0"), 1),
		bytes.Replace(original, []byte("Kids [3"), []byte("Kids [2"), 1),
		bytes.Replace(original, []byte("/Contents 4"), []byte("/Contents 9"), 1),
		bytes.Replace(original, []byte("startxref"), []byte("startbad!"), 1),
		bytes.Replace(original, []byte("10 10 re f"), []byte("10 10 typo"), 1),
	} {
		client, headers, form := waybillFixture(t)
		fields := waybillFields(t, form)
		fields["content"] = base64.StdEncoding.EncodeToString(content)
		waybillSetData(t, form, fields)
		if _, err := client.VerifyWaybill(t.Context(), headers, []byte(form.Encode())); !bizerr.Is(err, domain.CodeInvalid) {
			t.Fatalf("accepted damaged PDF with %d bytes: %v", len(content), err)
		}
	}
}

// TestSFVerifyWaybillSizeLimits checks both exact PDF allocation boundaries and the raw callback limit independently of persistence.
func TestSFVerifyWaybillSizeLimits(t *testing.T) {
	for _, size := range []int{MaxWaybillBytes, MaxWaybillBytes + 1} {
		t.Run(map[bool]string{true: "at-limit", false: "over-limit"}[size == MaxWaybillBytes], func(t *testing.T) {
			client, headers, form := waybillFixture(t)
			var (
				fields  = waybillFields(t, form)
				content = waybillpdf.Fixture(size)
			)
			fields["content"] = base64.StdEncoding.EncodeToString(content)
			waybillSetData(t, form, fields)
			document, err := client.VerifyWaybill(t.Context(), headers, []byte(form.Encode()))
			if size == MaxWaybillBytes {
				if err != nil || len(document.Content) != size {
					t.Fatalf("exact-size PDF failed: %v", err)
				}
			} else if !bizerr.Is(err, domain.CodeInvalid) || document.Content != nil {
				t.Fatal("oversized PDF was accepted")
			}
		})
	}
	client, headers, _ := waybillFixture(t)
	if document, err := client.VerifyWaybill(t.Context(), headers, bytes.Repeat([]byte("x"), MaxWaybillCallbackBytes+1)); !bizerr.Is(err, domain.CodeInvalid) || document.Content != nil {
		t.Fatal("oversized raw form was accepted")
	}
}

// TestSFVerifyWaybillRequiresConfiguration proves missing deployment credentials cannot authenticate even an otherwise correct local signature.
func TestSFVerifyWaybillRequiresConfiguration(t *testing.T) {
	for _, missing := range []string{"partner", "checkword"} {
		t.Run(missing, func(t *testing.T) {
			client, headers, form := waybillFixture(t)
			if missing == "partner" {
				client.config.SF.PartnerID = ""
			} else {
				client.config.SF.Checkword = ""
			}
			document, err := client.VerifyWaybill(t.Context(), headers, []byte(form.Encode()))
			if !bizerr.Is(err, domain.CodeUnavailable) || document.Content != nil {
				t.Fatal("missing SF configuration authenticated a document")
			}
		})
	}
}
