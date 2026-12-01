// This file verifies the text-only message contract independently of HTTP and database availability.

package support

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// TestMessageRequiresText rejects empty and attachment-only payloads without reintroducing an active file-reference field.
func TestMessageRequiresText(t *testing.T) {
	for _, raw := range []string{`{"clientMessageKey":"empty"}`, `{"content":"","clientMessageKey":"empty"}`, `{"content":" ","clientMessageKey":"blank"}`, `{"attachmentFileId":"placeholder","clientMessageKey":"attachment-only"}`} {
		var input MessageInput
		if err := json.Unmarshal([]byte(raw), &input); err != nil {
			t.Fatal(err)
		}
		if err := validateMessage(input); err == nil {
			t.Fatalf("non-text message accepted %s", raw)
		}
	}
	if err := validateMessage(MessageInput{Content: "纯文字问题", ClientMessageKey: "text-only"}); err != nil {
		t.Fatal(err)
	}
	if err := validateMessage(MessageInput{Content: strings.Repeat("字", 10000), ClientMessageKey: "max"}); err != nil {
		t.Fatal("maximum Unicode text rejected", err)
	}
	if err := validateMessage(MessageInput{Content: strings.Repeat("字", 10001), ClientMessageKey: "oversized"}); err == nil {
		t.Fatal("oversized text accepted")
	}
	for _, typ := range []reflect.Type{reflect.TypeFor[MessageInput](), reflect.TypeFor[Message](), reflect.TypeFor[ReviewInput](), reflect.TypeFor[Review]()} {
		if _, ok := typ.FieldByName("AttachmentFileID"); ok {
			t.Fatalf("active attachment field remains in %s", typ)
		}
	}
}
