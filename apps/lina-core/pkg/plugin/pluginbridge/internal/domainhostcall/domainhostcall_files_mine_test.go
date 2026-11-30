// This file verifies the self-file guest SDK uses the governed method and bounded content projection.

package domainhostcall

import (
	"encoding/json"
	"io"
	"slices"
	"testing"

	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/pluginbridge/protocol"
)

// TestFilesOpenMineWire checks safe metadata and binary data survive the JSON facade.
func TestFilesOpenMineWire(t *testing.T) {
	files := Files(func(service, method string, _ []byte, out any) error {
		if service != protocol.HostServiceFiles || method != protocol.HostServiceMethodFilesOpenMine {
			t.Fatalf("wrong method %s %s", service, method)
		}
		result := out.(*protocol.HostServiceFileContentResponse)
		*result = protocol.HostServiceFileContentResponse{Body: []byte("owned"), Filename: "part.obj", ContentType: "application/octet-stream"}
		return nil
	})
	content, err := files.OpenMine(t.Context(), "17")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(content.Reader)
	closeErr := content.Reader.Close()
	if err != nil || closeErr != nil || string(body) != "owned" || content.Filename != "part.obj" {
		t.Fatalf("bad wire content %q %v %v", body, err, closeErr)
	}
}

// TestFilesEnsureMineVisibleWire preserves all supplied IDs and rejects oversized batches before host calls.
func TestFilesEnsureMineVisibleWire(t *testing.T) {
	calls := 0
	files := Files(func(service, method string, request []byte, _ any) error {
		calls++
		if service != protocol.HostServiceFiles || method != protocol.HostServiceMethodFilesEnsureMineVisible {
			t.Fatalf("wrong self-visibility method: %s %s", service, method)
		}
		envelope, err := protocol.UnmarshalHostServiceJSONRequest(request)
		if err != nil {
			return err
		}
		var body idsRequest
		if err := json.Unmarshal(envelope.Value, &body); err != nil {
			return err
		}
		if !slices.Equal(body.IDs, []string{"17", ""}) {
			t.Fatalf("IDs were silently discarded before owner validation: %v", body.IDs)
		}
		return nil
	})
	if err := files.EnsureMineVisible(t.Context(), []filecap.FileID{"17", ""}); err != nil {
		t.Fatal(err)
	}
	if err := files.EnsureMineVisible(t.Context(), make([]filecap.FileID, filecap.MaxEnsureVisibleFiles+1)); err == nil || calls != 1 {
		t.Fatalf("oversized batch reached the host: calls=%d err=%v", calls, err)
	}
}
