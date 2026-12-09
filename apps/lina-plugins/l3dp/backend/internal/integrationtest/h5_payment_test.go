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
	"testing"
	"time"
)

type webPaymentRemote struct {
	integration.Service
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
