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
	"lina-plugin-l3dp/backend/internal/service/payment"
	"lina-plugin-l3dp/backend/internal/service/shopcode"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
	"testing"
	"time"
)

type h5Remote struct {
	integration.Service
	inputs []integration.PaymentRequest
}

func (r *h5Remote) CreatePayment(_ context.Context, in integration.PaymentRequest) (integration.PaymentCreated, error) {
	r.inputs = append(r.inputs, in)
	return integration.PaymentCreated{H5URL: "https://wx.tenpay.com/cgi-bin/mmpayweb-bin/checkmweb?prepay_id=verified"}, nil
}

// TestH5PaymentChannelIsolation proves H5 never requests an OpenID, active numbers retain their scenario and callback facts remain immutable.
func TestH5PaymentChannelIsolation(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		order, err := f.orders.Place(f.ctx, f.selection("h5-channel"))
		requireNoError(t, err)
		remote := &h5Remote{}
		// An embedded, unused identity owner would panic if the H5 flow attempted identity lookup.
		svc, err := payment.New(f.actor, remote, struct{ extidcap.Service }{}, transactionPlugins{}, payment.Config{AppID: "wx-fixture"})
		requireNoError(t, err)
		created, err := svc.Create(f.ctx, order.ID, payment.CreateInput{Channel: "h5", ClientIP: "203.0.113.8"})
		requireNoError(t, err)
		if created.Channel != "h5" || created.H5URL == "" || len(created.Parameters) != 0 || len(remote.inputs) != 1 || remote.inputs[0].OpenID != "" || remote.inputs[0].AmountFen != 2700 || remote.inputs[0].ClientIP != "203.0.113.8" {
			t.Fatalf("invalid H5 request/result %+v %+v", created, remote.inputs)
		}
		again, err := svc.Create(f.ctx, order.ID, payment.CreateInput{Channel: "h5", ClientIP: "203.0.113.8"})
		requireNoError(t, err)
		if again.Number != created.Number || len(remote.inputs) != 2 || remote.inputs[1].Number != created.Number {
			t.Fatal("H5 repeat allocated another merchant number")
		}
		var stored *entity.Payment
		requireNoError(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: created.ID}).Scan(&stored))
		if stored.Channel != "h5" || stored.PrepayReference != "" {
			t.Fatalf("H5 URL was persisted as prepay id %+v", stored)
		}
		_, err = f.payments.Create(f.ctx, order.ID, payment.CreateInput{Channel: "jsapi"})
		requireCode(t, err, domain.CodeConflict)
		if len(f.remote.payments) != 0 {
			t.Fatal("changed payment channel reached external provider")
		}
		other, err := payment.New(f.other, remote, struct{ extidcap.Service }{}, transactionPlugins{}, payment.Config{AppID: "wx-fixture"})
		requireNoError(t, err)
		_, err = other.Create(f.ctx, order.ID, payment.CreateInput{Channel: "h5", ClientIP: "203.0.113.8"})
		requireCode(t, err, domain.CodeNotFound)
		paid := integration.PaymentResult{Number: created.Number, State: string(domain.Success), AmountFen: 2700, TransactionID: "verified-h5-transaction", PaidAt: time.Now().UTC()}
		requireNoError(t, svc.ApplyPayment(f.ctx, paid))
		requireNoError(t, svc.ApplyPayment(f.ctx, paid))
		requireNoError(t, svc.ApplyPayment(f.ctx, integration.PaymentResult{Number: created.Number, State: string(domain.Waiting)}))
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
}

func (f *qrFiles) Upload(_ context.Context, in filecap.UploadInput) (*filecap.FileInfo, error) {
	data, err := io.ReadAll(in.Reader)
	if err != nil {
		return nil, err
	}
	f.data = data
	f.filename = in.Filename
	return &filecap.FileInfo{ID: "host-file-demo-test"}, nil
}

type qrStorage struct {
	storagecap.Service
	data []byte
	path string
}

func (s *qrStorage) Put(_ context.Context, in storagecap.PutInput) (*storagecap.PutOutput, error) {
	data, err := io.ReadAll(in.Body)
	if err != nil {
		return nil, err
	}
	s.data = data
	s.path = in.Path
	return &storagecap.PutOutput{}, nil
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
		expected, err := qrcode.Encode(target, qrcode.Medium, 512)
		requireNoError(t, err)
		if !bytes.Equal(files.data, expected) || !bytes.Equal(storage.data, expected) || files.filename != f.code+".png" || storage.path == "" {
			t.Fatal("ordinary QR target/publication mismatched")
		}
		image, err := png.Decode(bytes.NewReader(files.data))
		requireNoError(t, err)
		if image.Bounds().Dx() != 512 || image.Bounds().Dy() != 512 {
			t.Fatal("actual QR bitmap missing")
		}
		var shop *entity.Shop
		requireNoError(t, dao.Shop.Ctx(f.ctx).Where(do.Shop{Id: f.actor.shop}).Scan(&shop))
		if shop.QrcodeFileId != "host-file-demo-test" {
			t.Fatal("official file center reference was lost")
		}
	})
}
