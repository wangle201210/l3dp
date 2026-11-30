// This file verifies bounded dynamic self-file reads close streams on success and oversized rejection.

package wasm

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-core/pkg/plugin/capability/capmodel"
	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/orgcap/orgspi"
	"lina-core/pkg/plugin/capability/tenantcap/tenantspi"
	"lina-core/pkg/plugin/pluginbridge/protocol"
)

type mineFileReader struct {
	io.Reader
	closed bool
}

func (r *mineFileReader) Close() error { r.closed = true; return nil }

type mineFileService struct {
	filecap.Service
	reader *mineFileReader
	size   int64
}

func (s mineFileService) OpenMine(context.Context, filecap.FileID) (*filecap.FileContent, error) {
	return &filecap.FileContent{Reader: s.reader, Filename: "part.obj", SizeBytes: s.size}, nil
}

// TestOpenMineFilePayload always closes the stream and enforces advertised and actual sizes.
func TestOpenMineFilePayload(t *testing.T) {
	for _, size := range []int64{5, filecap.MaxDirectOpenBytes + 1} {
		reader := &mineFileReader{Reader: strings.NewReader("owned")}
		out, err := openMineFilePayload(t.Context(), mineFileService{reader: reader, size: size}, "17")
		if !reader.closed {
			t.Fatal("owner stream leaked")
		}
		if size == 5 && (err != nil || string(out.Body) != "owned") {
			t.Fatal("owned payload failed", err)
		}
		if size > filecap.MaxDirectOpenBytes && err == nil {
			t.Fatal("oversized payload accepted")
		}
	}
	reader := &mineFileReader{Reader: io.LimitReader(zeroReader{}, filecap.MaxDirectOpenBytes+1)}
	if _, err := openMineFilePayload(t.Context(), mineFileService{reader: reader, size: 0}, "17"); err == nil || !reader.closed {
		t.Fatal("unknown oversized stream not rejected and closed")
	}
	reader = &mineFileReader{Reader: failedMineReader{}}
	if _, err := openMineFilePayload(t.Context(), mineFileService{reader: reader, size: 0}, "17"); err == nil || !reader.closed {
		t.Fatal("failed read was not rejected and closed")
	} else if _, structured := bizerr.As(err); !structured {
		t.Fatal("raw storage read failure crossed the host-service boundary", err)
	}
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// failedMineReader simulates an interrupted storage response after opening an owned object.
type failedMineReader struct{}

func (failedMineReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

// mineDispatchFiles records the host-stamped identity without reading content for metadata validation.
type mineDispatchFiles struct {
	filecap.Service
	current   bizctxcap.CurrentContext
	ids       []filecap.FileID
	openCalls int
	reader    *mineFileReader
}

func (s *mineDispatchFiles) EnsureMineVisible(ctx context.Context, ids []filecap.FileID) error {
	s.current = bizctxcap.CurrentFromContext(ctx)
	s.ids = slices.Clone(ids)
	if slices.Contains(ids, "hidden") {
		return bizerr.NewCode(capmodel.CodeCapabilityDenied)
	}
	return nil
}

func (s *mineDispatchFiles) OpenMine(ctx context.Context, _ filecap.FileID) (*filecap.FileContent, error) {
	s.current = bizctxcap.CurrentFromContext(ctx)
	s.openCalls++
	s.reader = &mineFileReader{Reader: strings.NewReader("owned")}
	return &filecap.FileContent{Reader: s.reader, Filename: "part.obj", SizeBytes: 5}, nil
}

// TestSelfFilesHostServiceAuthorization verifies method grants, actor propagation and metadata-only validation.
func TestSelfFilesHostServiceAuthorization(t *testing.T) {
	files := &mineDispatchFiles{}
	configureDomainHostServicesForCapabilityTest(t, &capabilityHostServiceTestServices{
		files: files, org: orgspi.New(nil, nil, nil), tenant: tenantspi.New(nil, nil, nil, nil),
	})
	hcc := filesHostCallContext()
	request := marshalCapabilityJSONRequest(t, map[string]any{"ids": []string{"17", ""}})
	denied := invokeCapabilityHostService(t, hcc, protocol.HostServiceFiles, protocol.HostServiceMethodFilesEnsureMineVisible, request)
	if denied.Status == protocol.HostCallStatusSuccess || files.ids != nil {
		t.Fatal("undeclared self-file method reached the owner")
	}
	// Authorization snapshots are immutable after the first request; use a new plugin context for new grants.
	hcc = filesHostCallContext()
	hcc.hostServices[0].Methods = append(hcc.hostServices[0].Methods, protocol.HostServiceMethodFilesEnsureMineVisible, protocol.HostServiceMethodFilesOpenMine)
	response := invokeCapabilityHostService(t, hcc, protocol.HostServiceFiles, protocol.HostServiceMethodFilesEnsureMineVisible, request)
	if response.Status != protocol.HostCallStatusSuccess || files.current.UserID != 21 || files.current.TenantID != 9 || !slices.Equal(files.ids, []filecap.FileID{"17", ""}) || files.openCalls != 0 {
		t.Fatalf("metadata dispatch lost scope or read bytes: status=%d current=%+v ids=%v opens=%d", response.Status, files.current, files.ids, files.openCalls)
	}
	response = invokeCapabilityHostService(t, hcc, protocol.HostServiceFiles, protocol.HostServiceMethodFilesEnsureMineVisible, marshalCapabilityJSONRequest(t, map[string]any{"ids": []string{"17", "hidden"}}))
	if response.Status == protocol.HostCallStatusSuccess {
		t.Fatal("owner batch denial was discarded")
	}
	response = invokeCapabilityHostService(t, hcc, protocol.HostServiceFiles, protocol.HostServiceMethodFilesOpenMine, marshalCapabilityJSONRequest(t, map[string]any{"fileId": "17"}))
	if response.Status != protocol.HostCallStatusSuccess || files.openCalls != 1 || files.reader == nil || !files.reader.closed {
		t.Fatalf("owned-content dispatch failed or leaked its stream: status=%d opens=%d", response.Status, files.openCalls)
	}
}
