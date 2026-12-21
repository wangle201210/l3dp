// This file verifies versioned publication, ordinary-customer isolation and safe image staging using only published capability fakes.

package accountmanager

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/capmodel"
	"lina-core/pkg/plugin/capability/hostconfigcap"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// actorKey expresses only fixture identity; production uses the existing access owner.
type actorKey struct{}
type managerAccess struct{ access.Service }

func (managerAccess) Operator(ctx context.Context, permission string) (string, error) {
	role, _ := ctx.Value(actorKey{}).(string)
	if role == "write" || (role == "read" && permission == readPermission) {
		return "1", nil
	}
	return "", domain.Denied()
}
func (managerAccess) Customer(ctx context.Context) (int64, error) {
	if ctx.Value(actorKey{}) == "customer" {
		return 2, nil
	}
	return 0, domain.Denied()
}

// managerConfig copies the host's single-key persistence contract; only per-test fixtures hold mutable values.
type managerConfig struct {
	hostconfigcap.Service
	rows *managerRows
}

func (h managerConfig) SysConfig() hostconfigcap.SysConfigService { return h.rows }

type managerRows struct {
	hostconfigcap.SysConfigService
	mu     sync.Mutex
	value  string
	fail   bool
	writes int
}

func (r *managerRows) BatchGet(_ context.Context, keys []hostconfigcap.SysConfigKey) (*capmodel.BatchResult[*hostconfigcap.SysConfigInfo, hostconfigcap.SysConfigKey], error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(keys) != 1 || keys[0] != managerKey {
		return nil, gerror.New("unexpected config key")
	}
	out := &capmodel.BatchResult[*hostconfigcap.SysConfigInfo, hostconfigcap.SysConfigKey]{Items: map[hostconfigcap.SysConfigKey]*hostconfigcap.SysConfigInfo{}}
	if r.value != "" {
		out.Items[managerKey] = &hostconfigcap.SysConfigInfo{Key: managerKey, Value: r.value}
	}
	return out, nil
}
func (r *managerRows) SetValue(_ context.Context, key hostconfigcap.SysConfigKey, value string, options *hostconfigcap.SetSysConfigValueOptions) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fail {
		return gerror.New("configuration unavailable")
	}
	if key != managerKey || options == nil || options.SystemManageable == nil || *options.SystemManageable {
		return gerror.New("wrong scope/manageability")
	}
	r.value = value
	r.writes++
	return nil
}

// managerLockBackend models shared lock contention, never replacing runtime's official lock dependency.
type managerLockBackend struct {
	mu       sync.Mutex
	held     bool
	releases int
}

func (l *managerLockBackend) Acquire(_ context.Context, in lockcap.AcquireInput) (*lockcap.AcquireOutput, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if in.Name != managerLock {
		return nil, gerror.New("wrong lock")
	}
	if l.held {
		return &lockcap.AcquireOutput{}, nil
	}
	l.held = true
	return &lockcap.AcquireOutput{Acquired: true, Ticket: "fixture"}, nil
}
func (l *managerLockBackend) Release(_ context.Context, in lockcap.ReleaseInput) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if in.Name != managerLock || in.Ticket != "fixture" || !l.held {
		return gerror.New("wrong release")
	}
	l.held = false
	l.releases++
	return nil
}
func (l *managerLockBackend) Renew(context.Context, lockcap.RenewInput) (*lockcap.RenewOutput, error) {
	return nil, gerror.New("unexpected renewal")
}

type managerStorage struct {
	storagecap.Service
	data   map[string][]byte
	reads  int
	fail   bool
	closes int
}

func (s *managerStorage) Put(_ context.Context, in storagecap.PutInput) (*storagecap.PutOutput, error) {
	if s.fail {
		return nil, gerror.New("storage unavailable")
	}
	data, err := io.ReadAll(in.Body)
	if err != nil {
		return nil, err
	}
	if in.Overwrite || s.data[in.Path] != nil {
		return nil, gerror.New("candidate must be immutable")
	}
	s.data[in.Path] = data
	return &storagecap.PutOutput{Object: &storagecap.Object{Path: in.Path, Size: int64(len(data)), ContentType: in.ContentType}}, nil
}

type managerReadCloser struct {
	io.Reader
	onClose func()
}

func (r managerReadCloser) Close() error { r.onClose(); return nil }
func (s *managerStorage) Get(_ context.Context, in storagecap.GetInput) (*storagecap.GetOutput, error) {
	if s.fail {
		return nil, gerror.New("storage unavailable")
	}
	s.reads++
	data := s.data[in.Path]
	if data == nil {
		return &storagecap.GetOutput{}, nil
	}
	return &storagecap.GetOutput{Found: true, Body: managerReadCloser{bytes.NewReader(data), func() { s.closes++ }}}, nil
}

// managerFixture constructs fresh shared owners and a real service for every test.
func managerFixture(t *testing.T) (Service, *managerRows, *managerLockBackend, *managerStorage) {
	t.Helper()
	rows := &managerRows{}
	locks := &managerLockBackend{}
	storage := &managerStorage{data: map[string][]byte{}}
	svc, err := New(managerAccess{}, managerConfig{rows: rows}, locks, storage)
	if err != nil {
		t.Fatal(err)
	}
	return svc, rows, locks, storage
}
func managerActor(t *testing.T, role string) context.Context {
	t.Helper()
	return context.WithValue(t.Context(), actorKey{}, role)
}
func bitmap(t *testing.T, jpg bool) []byte {
	t.Helper()
	var data bytes.Buffer
	var err error
	if jpg {
		err = jpeg.Encode(&data, image.NewRGBA(image.Rect(0, 0, 3, 4)), nil)
	} else {
		err = png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 3, 4)))
	}
	if err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

// TestContactPublication verifies empty initialization, publication isolation, version concurrency and optional field clearing.
func TestContactPublication(t *testing.T) {
	svc, rows, locks, storage := managerFixture(t)
	admin := managerActor(t, "write")
	customer := managerActor(t, "customer")
	initial, err := svc.Public(customer)
	if err != nil || initial.Configured || initial.HasQrcode || initial.Version != 0 {
		t.Fatalf("initial: %+v %v", initial, err)
	}
	data := bitmap(t, false)
	id, err := svc.Upload(admin, QRCode, "qrcode.png", bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.PublishedImage(customer, QRCode, false); !bizerr.Is(err, domain.CodeNotFound) {
		t.Fatalf("unpublished image visible: %v", err)
	}
	published, err := svc.Update(admin, Manager{Name: " 联系经理 ", Position: " 服务 ", Phone: "+86 13800000000", Email: "manager@example.com", QrcodeFileID: id})
	if err != nil || published.Version != 1 || published.Name != "联系经理" {
		t.Fatalf("save: %+v %v", published, err)
	}
	if _, err = svc.Update(admin, Manager{Name: "stale"}); !bizerr.Is(err, domain.CodeConflict) {
		t.Fatalf("stale write: %v", err)
	}
	contact, err := svc.Public(customer)
	if err != nil || !contact.Configured || !contact.HasQrcode || contact.Name != published.Name {
		t.Fatalf("public: %+v %v", contact, err)
	}
	encoded, err := json.Marshal(contact)
	if err != nil || strings.Contains(string(encoded), "fileId") || strings.Contains(string(encoded), "qrcodeFileId") || strings.Contains(string(encoded), imagePrefix) {
		t.Fatalf("private references: %s %v", encoded, err)
	}
	for _, platform := range []bool{false, true} {
		ctx := customer
		if platform {
			ctx = managerActor(t, "read")
		}
		picture, err := svc.PublishedImage(ctx, QRCode, platform)
		if err != nil || picture.ContentType != "image/png" || !bytes.Equal(picture.Bytes, data) {
			t.Fatalf("image: %+v %v", picture, err)
		}
	}
	if storage.closes != storage.reads {
		t.Fatalf("unclosed streams: reads=%d closes=%d", storage.reads, storage.closes)
	}
	if len(storage.data) != 1 || !bytes.Equal(storage.data[QRCode.path(id)], data) {
		t.Fatal("expected exactly one private QR object")
	}
	if _, err = svc.Update(admin, Manager{Version: 1, Name: "only name"}); err != nil {
		t.Fatal(err)
	}
	contact, err = svc.Public(customer)
	if err != nil || contact.HasQrcode || contact.Phone != "" || contact.Email != "" {
		t.Fatalf("optional fields not cleared: %+v %v", contact, err)
	}
	if _, err = svc.PublishedImage(customer, QRCode, false); !bizerr.Is(err, domain.CodeNotFound) {
		t.Fatalf("removed image still published: %v", err)
	}
	before := rows.value
	rows.fail = true
	if _, err = svc.Update(admin, Manager{Version: 2, Name: "failed update"}); err == nil || rows.value != before || locks.held {
		t.Fatal("failed save changed data or held lock")
	}
}

// TestContactPermissionsAndValidation proves authorization precedes owner I/O and rejects malformed contact inputs.
func TestContactPermissionsAndValidation(t *testing.T) {
	svc, rows, _, storage := managerFixture(t)
	for _, role := range []string{"", "merchant", "customer"} {
		ctx := managerActor(t, role)
		if _, err := svc.Get(ctx); err == nil {
			t.Fatalf("%s management read", role)
		}
		if _, err := svc.Update(ctx, Manager{Name: "blocked"}); err == nil {
			t.Fatalf("%s management write", role)
		}
		if id, err := svc.Upload(ctx, QRCode, "q.png", bytes.NewReader(bitmap(t, false)), 1); !bizerr.Is(err, domain.CodeDenied) || id != "" {
			t.Fatalf("%s image upload", role)
		}
	}
	for _, role := range []string{"", "read", "write", "merchant"} {
		if _, err := svc.Public(managerActor(t, role)); err == nil {
			t.Fatalf("%s accessed customer projection", role)
		}
	}
	if rows.writes != 0 || len(storage.data) != 0 || storage.reads != 0 {
		t.Fatal("unauthorized owner operations")
	}
	invalid := []Manager{{}, {Name: strings.Repeat("中", 65)}, {Name: "ok", Position: strings.Repeat("a", 65)}, {Name: "ok", Phone: "abc13800000"}, {Name: "ok", Phone: "1234"}, {Name: "ok", Email: "Name <a@example.com>"}, {Name: "ok", Email: "bad"}, {Name: "bad\nname"}, {Name: "ok", QrcodeFileID: "../1"}, {Version: -1, Name: "ok"}}
	for _, in := range invalid {
		if _, err := svc.Update(managerActor(t, "write"), in); !bizerr.Is(err, domain.CodeInvalid) {
			t.Fatalf("invalid accepted: %+v %v", in, err)
		}
	}
	if _, err := svc.Update(managerActor(t, "write"), Manager{Name: "valid", QrcodeFileID: "999"}); !bizerr.Is(err, domain.CodeNotFound) {
		t.Fatalf("arbitrary file reference accepted: %v", err)
	}
	rows.value = `{"version":1,"name":"ok","storagePath":"elsewhere"}`
	if _, err := svc.Public(managerActor(t, "customer")); !bizerr.Is(err, domain.CodeUnavailable) {
		t.Fatalf("invalid persisted metadata accepted: %v", err)
	}
}

// TestRasterValidation covers actual bytes, mismatched suffixes, declared size bypass and pixel bombs without decoding full images.
func TestRasterValidation(t *testing.T) {
	svc, _, _, storage := managerFixture(t)
	ctx := managerActor(t, "write")
	webp, err := base64.StdEncoding.DecodeString("UklGRh4AAABXRUJQVlA4TBEAAAAvAAAAAAfQ//73v/+BiOh/AAA=")
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		name string
		data []byte
		mime string
	}{{"q.png", bitmap(t, false), "image/png"}, {"q.jpeg", bitmap(t, true), "image/jpeg"}, {"q.webp", webp, "image/webp"}} {
		mime, _, err := validateImage(sample.data)
		if err != nil || mime != sample.mime {
			t.Fatalf("valid %s rejected: %s %v", sample.name, mime, err)
		}
		if _, err = svc.Upload(ctx, QRCode, sample.name, bytes.NewReader(sample.data), int64(len(sample.data))); err != nil {
			t.Fatal(err)
		}
	}
	oversizedPixels := slices.Clone(bitmap(t, false))
	binary.BigEndian.PutUint32(oversizedPixels[16:20], 100000)
	binary.BigEndian.PutUint32(oversizedPixels[29:33], crc32.ChecksumIEEE(oversizedPixels[12:29]))
	for _, data := range [][]byte{[]byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), []byte("not image"), {}, bitmap(t, false)[:33], bitmap(t, true)[:len(bitmap(t, true))/2], oversizedPixels, bytes.Repeat([]byte("x"), int(MaxImageBytes+1))} {
		if _, err := svc.Upload(ctx, QRCode, "q.png", bytes.NewReader(data), 1); !bizerr.Is(err, domain.CodeInvalid) {
			t.Fatalf("bad raster accepted: bytes=%d %v", len(data), err)
		}
	}
	if _, err := svc.Upload(ctx, QRCode, "fake.jpg", bytes.NewReader(bitmap(t, false)), 1); !bizerr.Is(err, domain.CodeInvalid) {
		t.Fatal("mismatched image suffix accepted")
	}
	if len(storage.data) != 3 {
		t.Fatalf("invalid data reached private storage: %d", len(storage.data))
	}
	storage.fail = true
	if id, err := svc.Upload(ctx, QRCode, "q.png", bytes.NewReader(bitmap(t, false)), 1); !bizerr.Is(err, domain.CodeUnavailable) || id != "" || len(storage.data) != 3 {
		t.Fatal("failed storage reported success")
	}
}

// TestContactConcurrentUpdate proves two editors on the same revision cannot overwrite each other.
func TestContactConcurrentUpdate(t *testing.T) {
	svc, rows, locks, _ := managerFixture(t)
	ctx := managerActor(t, "write")
	var group sync.WaitGroup
	results := make(chan error, 2)
	for _, name := range []string{"first", "second"} {
		group.Go(func() { _, err := svc.Update(ctx, Manager{Name: name}); results <- err })
	}
	group.Wait()
	close(results)
	succeeded, conflicted := 0, 0
	for err := range results {
		if err == nil {
			succeeded++
		} else if bizerr.Is(err, domain.CodeConflict) {
			conflicted++
		} else {
			t.Fatal(err)
		}
	}
	if succeeded != 1 || conflicted != 1 || rows.writes != 1 || locks.held {
		t.Fatalf("CAS: success=%d conflicts=%d writes=%d held=%v", succeeded, conflicted, rows.writes, locks.held)
	}
	current, err := svc.Get(managerActor(t, "read"))
	if err != nil || current.Version != 1 {
		t.Fatalf("authoritative version: %+v %v", current, err)
	}
}

// TestContactVisibility verifies a legacy card defaults to visible and hidden fields never reach customers.
func TestContactVisibility(t *testing.T) {
	svc, rows, _, storage := managerFixture(t)
	rows.value = `{"version":7,"name":"经理","phone":"13800000000","email":"contact@example.com","qrcodeFileId":"9"}`
	var (
		reader   = managerActor(t, "read")
		admin    = managerActor(t, "write")
		customer = managerActor(t, "customer")
	)
	original, err := svc.Get(reader)
	if err != nil || original.HidePhone || original.HideEmail || original.AvatarFileID != "" {
		t.Fatalf("legacy defaults: %+v %v", original, err)
	}
	previous := original
	for _, flags := range []struct{ phone, email bool }{{false, false}, {true, false}, {false, true}, {true, true}, {false, false}} {
		draft := previous
		draft.HidePhone, draft.HideEmail = flags.phone, flags.email
		saved, err := svc.Update(admin, draft)
		if err != nil || saved.Version != previous.Version+1 {
			t.Fatalf("saving visibility: %+v %v", saved, err)
		}
		previous, err = svc.Get(reader)
		if err != nil || previous != saved || previous.Phone != original.Phone || previous.Email != original.Email || previous.HidePhone != flags.phone || previous.HideEmail != flags.email {
			t.Fatalf("platform lost contact details: %+v %v", previous, err)
		}
		published, err := svc.Public(customer)
		if err != nil || published.HasAvatar || !published.HasQrcode || published.Version != saved.Version || !published.Configured {
			t.Fatalf("customer card: %+v %v", published, err)
		}
		raw, err := json.Marshal(published)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range []struct {
			key, value string
			hidden     bool
		}{
			{"phone", original.Phone, flags.phone},
			{"email", original.Email, flags.email},
		} {
			if strings.Contains(string(raw), `"`+field.key+`"`) == field.hidden || strings.Contains(string(raw), field.value) == field.hidden {
				t.Fatalf("visibility mismatch for %s: %s", field.key, raw)
			}
		}
	}
	if storage.reads != 0 {
		t.Fatal("visibility updates should not reload unchanged images")
	}
}

// TestAvatarPublication verifies that only the selected kind and revision are accessible.
func TestAvatarPublication(t *testing.T) {
	svc, _, _, storage := managerFixture(t)
	var (
		admin    = managerActor(t, "write")
		reader   = managerActor(t, "read")
		customer = managerActor(t, "customer")
		avatar   = bitmap(t, true)
		qr       = bitmap(t, false)
	)
	for _, role := range []string{"", "merchant", "read", "customer"} {
		if _, err := svc.Upload(managerActor(t, role), Avatar, "profile.jpg", bytes.NewReader(avatar), int64(len(avatar))); !bizerr.Is(err, domain.CodeDenied) {
			t.Fatalf("avatar upload by %q: %v", role, err)
		}
	}
	if _, err := svc.Upload(admin, Avatar, "fake.png", bytes.NewReader(avatar), 1); !bizerr.Is(err, domain.CodeInvalid) || len(storage.data) != 0 {
		t.Fatalf("invalid avatar uploaded: %v", err)
	}
	avatarID, err := svc.Upload(admin, Avatar, "profile.jpg", bytes.NewReader(avatar), int64(len(avatar)))
	if err != nil {
		t.Fatal(err)
	}
	qrID, err := svc.Upload(admin, QRCode, "qr.png", bytes.NewReader(qr), int64(len(qr)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.PublishedImage(customer, Avatar, false); !bizerr.Is(err, domain.CodeNotFound) {
		t.Fatalf("unsaved avatar published: %v", err)
	}
	for _, invalid := range []Manager{{Name: "经理", AvatarFileID: qrID}, {Name: "经理", QrcodeFileID: avatarID}, {Name: "经理", AvatarFileID: "../1"}} {
		if _, err := svc.Update(admin, invalid); err == nil {
			t.Fatalf("accepted wrong image kind or invalid ID: %+v", invalid)
		}
	}
	saved, err := svc.Update(admin, Manager{Name: "经理", AvatarFileID: avatarID, QrcodeFileID: qrID})
	if err != nil {
		t.Fatal(err)
	}
	if card, err := svc.Public(customer); err != nil || !card.HasAvatar || !card.HasQrcode {
		t.Fatalf("publication: %+v %v", card, err)
	}
	before := storage.reads
	for _, access := range []struct {
		ctx      context.Context
		platform bool
	}{{customer, true}, {reader, false}, {managerActor(t, "merchant"), false}} {
		if _, err = svc.PublishedImage(access.ctx, Avatar, access.platform); !bizerr.Is(err, domain.CodeDenied) || storage.reads != before {
			t.Fatalf("unexpected avatar read: %v", err)
		}
	}
	if image, err := svc.PublishedImage(reader, Avatar, true); err != nil || !bytes.Equal(image.Bytes, avatar) {
		t.Fatalf("platform avatar: %v", err)
	}
	saved.AvatarFileID, err = svc.Upload(admin, Avatar, "next.png", bytes.NewReader(qr), int64(len(qr)))
	if err != nil {
		t.Fatal(err)
	}
	if image, err := svc.PublishedImage(customer, Avatar, false); err != nil || !bytes.Equal(image.Bytes, avatar) {
		t.Fatalf("avatar changed before save: %v", err)
	}
	saved, err = svc.Update(admin, saved)
	if err != nil {
		t.Fatal(err)
	}
	if image, err := svc.PublishedImage(customer, Avatar, false); err != nil || !bytes.Equal(image.Bytes, qr) {
		t.Fatalf("saved replacement: %v", err)
	}
	saved.AvatarFileID = ""
	if _, err = svc.Update(admin, saved); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.PublishedImage(customer, Avatar, false); !bizerr.Is(err, domain.CodeNotFound) {
		t.Fatalf("removed avatar still visible: %v", err)
	}
	if image, err := svc.PublishedImage(customer, QRCode, false); err != nil || !bytes.Equal(image.Bytes, qr) {
		t.Fatalf("avatar removal affected QR code: %v", err)
	}
}

// TestPrivateImageReferences covers publication without a file-center service and preexisting private objects.
func TestPrivateImageReferences(t *testing.T) {
	svc, rows, _, storage := managerFixture(t)
	admin := managerActor(t, "write")
	customer := managerActor(t, "customer")
	data := bitmap(t, false)
	rows.value = `{"version":1,"name":"经理","qrcodeFileId":"74"}`
	storage.data["account-manager/qrcodes/74"] = data
	old, err := svc.PublishedImage(customer, QRCode, false)
	if err != nil || !bytes.Equal(old.Bytes, data) {
		t.Fatalf("existing QR code: %v", err)
	}
	for _, kind := range []ImageKind{Avatar, QRCode} {
		id, err := svc.Upload(admin, kind, "img.png", bytes.NewReader(data), int64(len(data)))
		if err != nil || len(id) != 32 || !validFileID(id) || !bytes.Equal(storage.data[kind.path(id)], data) {
			t.Fatalf("private %s reference: %q %v", kind, id, err)
		}
		if strings.Contains(rows.value, id) {
			t.Fatal("draft changed the published configuration")
		}
	}
	if len(storage.data) != 3 {
		t.Fatal("expected one private object per upload")
	}
	for _, invalid := range []string{"-1", "0", "01", "12/34", strings.Repeat("A", 32), strings.Repeat("a", 31) + "/", strings.Repeat("z", 32)} {
		if validFileID(invalid) {
			t.Fatalf("accepted noncanonical ID: %q", invalid)
		}
	}
}
