// This file verifies H5 channel snapshots and ordinary QR publication against rollback PostgreSQL records.
package integrationtest

import (
	"bytes"
	"context"
	"github.com/skip2/go-qrcode"
	"image/png"
	"io"
	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/h5url"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"lina-plugin-l3dp/backend/internal/service/payment"
	"lina-plugin-l3dp/backend/internal/service/shopcode"
	"strconv"
	"testing"
	"time"
)

type webPaymentRemote struct {
	readyGateway
	inputs []integration.PaymentRequest
}

func (r *webPaymentRemote) CreatePayment(_ context.Context, in integration.PaymentRequest) (integration.PaymentCreated, error) {
	r.inputs = append(r.inputs, in)
	return integration.PaymentCreated{PrepayID: "gateway-" + in.Number, PayURL: "https://openapi.alipay.com/gateway.do?fixture=verified", Result: &integration.PaymentResult{Number: in.Number, State: string(domain.Waiting), TransactionID: "gateway-" + in.Number, AmountFen: in.AmountFen}}, nil
}

// TestWebPaymentChannelIsolation proves web payments need no identity provider, active numbers retain their scenario and callback facts remain immutable.
func TestWebPaymentChannelIsolation(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		order, err := f.orders.Place(f.ctx, f.selection("h5-channel"))
		requireNoError(t, err)
		remote := &webPaymentRemote{}
		// No identity or provider-governance dependency is provided to the payment service.
		svc, err := payment.New(f.actor, remote, orderactivity.New(), payment.Config{})
		requireNoError(t, err)
		created, err := svc.Create(f.ctx, order.ID, payment.CreateInput{Channel: "ali_wap", ClientIP: "203.0.113.8"})
		requireNoError(t, err)
		if created.Channel != "ali_wap" || created.PayURL == "" || created.CodeURL != "" || len(remote.inputs) != 1 || remote.inputs[0].AmountFen != 2700 || remote.inputs[0].ClientIP != "203.0.113.8" {
			t.Fatalf("invalid H5 request/result %+v %+v", created, remote.inputs)
		}
		again, err := svc.Create(f.ctx, order.ID, payment.CreateInput{Channel: "ali_wap", ClientIP: "203.0.113.8"})
		requireNoError(t, err)
		if again.Number != created.Number || len(remote.inputs) != 2 || remote.inputs[1].Number != created.Number {
			t.Fatal("H5 repeat allocated another merchant number")
		}
		var stored *entity.Payment
		requireNoError(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: created.ID}).Scan(&stored))
		if stored.Channel != "ali_wap" || stored.PrepayReference != "gateway-"+created.Number {
			t.Fatalf("gateway identity was not persisted %+v", stored)
		}
		_, err = f.payments.Create(f.ctx, order.ID, payment.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
		requireCode(t, err, domain.CodePaymentChannelConflict)
		if len(f.remote.payments) != 0 {
			t.Fatal("changed payment channel reached external provider")
		}
		other, err := payment.New(f.other, remote, orderactivity.New(), payment.Config{})
		requireNoError(t, err)
		_, err = other.Create(f.ctx, order.ID, payment.CreateInput{Channel: "ali_wap", ClientIP: "203.0.113.8"})
		requireCode(t, err, domain.CodeNotFound)
		paid := integration.PaymentResult{Number: created.Number, State: string(domain.Success), AmountFen: 2700, TransactionID: "gateway-" + created.Number, PaidAt: time.Now().UTC()}
		requireNoError(t, svc.ApplyPayment(f.ctx, paid))
		requireNoError(t, svc.ApplyPayment(f.ctx, paid))
		requireNoError(t, svc.ApplyPayment(f.ctx, integration.PaymentResult{Number: created.Number, State: string(domain.Waiting), AmountFen: 2700}))
		updated := f.order(t, order.ID)
		if updated.Status != string(domain.PendingReview) || updated.PaidGoodsAmountFen != 2500 || updated.CommissionAmountFen != 250 {
			t.Fatalf("H5 facts changed settlement basis %+v", updated)
		}
		assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: order.ID}), 1)
	})
}

type qrFiles struct {
	filecap.Service
	data     []byte
	filename string
	sequence int
}

func (f *qrFiles) Upload(_ context.Context, in filecap.UploadInput) (*filecap.FileInfo, error) {
	data, err := io.ReadAll(in.Reader)
	if err != nil {
		return nil, err
	}
	f.data = data
	f.filename = in.Filename
	f.sequence++
	return &filecap.FileInfo{ID: filecap.FileID(strconv.Itoa(f.sequence))}, nil
}

type qrStorage struct {
	storagecap.Service
	objects map[string][]byte
	onPut   func()
	onGet   func()
}

func (s *qrStorage) Put(_ context.Context, in storagecap.PutInput) (*storagecap.PutOutput, error) {
	data, err := io.ReadAll(in.Body)
	if err != nil {
		return nil, err
	}
	if s.objects == nil {
		s.objects = make(map[string][]byte)
	}
	s.objects[in.Path] = data
	if s.onPut != nil {
		callback := s.onPut
		s.onPut = nil
		callback()
	}
	return &storagecap.PutOutput{}, nil
}

// Get returns only the exact committed or staged object addressed by the service.
func (s *qrStorage) Get(_ context.Context, in storagecap.GetInput) (*storagecap.GetOutput, error) {
	if s.onGet != nil {
		callback := s.onGet
		s.onGet = nil
		callback()
	}
	data, found := s.objects[in.Path]
	if !found {
		return &storagecap.GetOutput{}, nil
	}
	return &storagecap.GetOutput{Found: true, Body: io.NopCloser(bytes.NewReader(data))}, nil
}

// Delete simulates cleanup of retired or rejected private copies.
func (s *qrStorage) Delete(_ context.Context, in storagecap.DeleteInput) error {
	delete(s.objects, in.Path)
	return nil
}

// TestH5ShopQRCodeNeedsNoWechatCredentials proves the production service uploads a real PNG encoding the stable, authorized shop URL.
func TestH5ShopQRCodeNeedsNoWechatCredentials(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		files, storage := &qrFiles{}, &qrStorage{}
		svc, err := shopcode.New(f.actor, files, storage, shopcode.Config{SiteURL: "http://127.0.0.1:15667"})
		requireNoError(t, err)
		requireNoError(t, svc.Generate(f.ctx, f.actor.shop))
		target, err := h5url.Landing("http://127.0.0.1:15667", f.code)
		requireNoError(t, err)
		expected, err := qrcode.New(target, qrcode.Highest)
		requireNoError(t, err)
		published, err := svc.Mine(f.ctx)
		requireNoError(t, err)
		if !bytes.Equal(files.data, published.Bytes) || published.ContentType != "image/png" || files.filename != f.code+".png" {
			t.Fatal("ordinary QR target/publication mismatched")
		}
		image, err := png.Decode(bytes.NewReader(files.data))
		requireNoError(t, err)
		if image.Bounds().Dx() != 512 || image.Bounds().Dy() != 512 {
			t.Fatal("actual QR bitmap missing")
		}
		// The modules outside the badge must match the exact URL generated for this shop.
		bits := expected.Bitmap()
		for y, row := range bits {
			for x, black := range row {
				cx, cy := (2*x+1)*256/len(bits), (2*y+1)*256/len(bits)
				if cx >= 200 && cx < 312 && cy >= 200 && cy < 312 {
					continue
				}
				r, g, b, _ := image.At(cx, cy).RGBA()
				if (r == 0 && g == 0 && b == 0) != black {
					t.Fatalf("unexpected module at %d,%d", x, y)
				}
			}
		}
		var shop *entity.Shop
		requireNoError(t, dao.Shop.Ctx(f.ctx).Where(do.Shop{Id: f.actor.shop}).Scan(&shop))
		if shop.QrcodeFileId != "1" {
			t.Fatal("official file center reference was lost")
		}
	})
}

// TestShopCodeLegacyCopy requires a committed reference and rejects an old bitmap from another site.
func TestShopCodeLegacyCopy(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		store := &qrStorage{objects: make(map[string][]byte)}
		svc, err := shopcode.New(f.actor, &qrFiles{}, store, shopcode.Config{SiteURL: "https://current.example"})
		requireNoError(t, err)
		legacyKey := "shops/" + strconv.FormatInt(f.actor.shop, 10) + "/qrcode.png"
		target, err := h5url.Landing("https://current.example", f.code)
		requireNoError(t, err)
		store.objects[legacyKey], err = qrcode.Encode(target, qrcode.Medium, 512)
		requireNoError(t, err)
		_, err = svc.Mine(f.ctx)
		requireCode(t, err, domain.CodeNotFound)
		_, err = dao.Shop.Ctx(f.ctx).Where(do.Shop{Id: f.actor.shop}).Data(do.Shop{QrcodeFileId: "77"}).Update()
		requireNoError(t, err)
		legacy, err := svc.Mine(f.ctx)
		requireNoError(t, err)
		if !bytes.Equal(legacy.Bytes, store.objects[legacyKey]) {
			t.Fatal("missing legacy publication")
		}
		store.objects[legacyKey], err = qrcode.Encode("https://stale.example", qrcode.Medium, 512)
		requireNoError(t, err)
		_, err = svc.Mine(f.ctx)
		requireCode(t, err, domain.CodeNotFound)
	})
}

// TestShopCodePublicationRace simulates another writer updating the shop between staging and publishing a PNG.
func TestShopCodePublicationRace(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		files, store := &qrFiles{}, &qrStorage{}
		id := f.actor.shop
		newPublisher := func(site string) shopcode.Service {
			svc, err := shopcode.New(f.actor, files, store, shopcode.Config{SiteURL: site})
			requireNoError(t, err)
			return svc
		}
		current := newPublisher("https://current.example")
		stale := newPublisher("https://stale.example")
		requireNoError(t, current.Generate(f.ctx, id))
		first, err := current.Mine(f.ctx)
		requireNoError(t, err)
		store.onPut = func() {
			visible, err := current.Mine(f.ctx)
			requireNoError(t, err)
			if !bytes.Equal(visible.Bytes, first.Bytes) {
				t.Error("uncommitted image already visible to merchant")
			}
			_, err = dao.Shop.Ctx(f.ctx).Where(do.Shop{Id: id}).Data(do.Shop{Status: domain.Disabled}).Update()
			requireNoError(t, err)
		}
		requireCode(t, stale.Generate(f.ctx, id), domain.CodeConflict)
		after, err := current.Mine(f.ctx)
		requireNoError(t, err)
		if !bytes.Equal(after.Bytes, first.Bytes) || len(store.objects) != 1 {
			t.Error("rejected publication damaged the previous copy or left an orphan")
		}
		_, err = dao.Shop.Ctx(f.ctx).Where(do.Shop{Id: id}).Data(do.Shop{Status: domain.Active}).Update()
		requireNoError(t, err)
		store.onPut = func() { requireNoError(t, current.Generate(f.ctx, id)) }
		requireCode(t, stale.Generate(f.ctx, id), domain.CodeConflict)
		winner, err := current.Mine(f.ctx)
		requireNoError(t, err)
		if !bytes.Equal(winner.Bytes, first.Bytes) || len(store.objects) != 1 {
			t.Fatal("a late writer replaced or removed the newer publication")
		}
		assertRows(t, dao.Shop.Ctx(f.ctx).Where(do.Shop{Id: id, QrcodeFileId: "4"}), 1)
		// The successful publication may retire a copy between Mine's reference lookup and storage read.
		store.onGet = func() { requireNoError(t, stale.Generate(f.ctx, id)) }
		renewed, err := current.Mine(f.ctx)
		requireNoError(t, err)
		if !bytes.Equal(renewed.Bytes, files.data) || bytes.Equal(renewed.Bytes, first.Bytes) {
			t.Fatal("read did not follow the replacement committed during download")
		}
	})
}
