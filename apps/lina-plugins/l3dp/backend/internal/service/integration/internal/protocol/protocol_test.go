// This file builds self-contained RSA-backed provider fixtures; no test contacts real merchants or leaves credentials behind.

package protocol

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// providerFixture owns fresh merchant/platform keys and signs the exact wire bytes for each test's fake provider.
type providerFixture struct {
	t        *testing.T
	merchant *rsa.PrivateKey
	platform *rsa.PrivateKey
	config   Config
}

// newProviderFixture explicitly creates all crypto dependencies without shared global keys or state.
func newProviderFixture(t *testing.T) *providerFixture {
	t.Helper()
	merchant, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	platform, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	public, err := x509.MarshalPKIXPublicKey(&platform.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return &providerFixture{t: t, merchant: merchant, platform: platform, config: Config{Wechat: WechatConfig{
		AppID: "wx-app", AppSecret: "identity-secret", MerchantID: "merchant-1", MerchantSerial: "MERCHANT_SERIAL",
		MerchantPrivateKeyPEM: string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(merchant)})),
		APIv3Key:              "0123456789abcdef0123456789abcdef", PlatformKeys: map[string]string{"PUB_KEY_ID_TEST": string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public}))},
		PaymentNotifyURL: "https://example.invalid/payment", RefundNotifyURL: "https://example.invalid/refund",
	}, SF: SFConfig{PartnerID: "partner", Checkword: "checkword-保密", PayMethod: 1}}}
}

// client injects the test's server while preserving production timeout, signature and business-validation behavior.
func (f *providerFixture) client(handler http.HandlerFunc) *Client {
	f.t.Helper()
	server := httptest.NewServer(handler)
	f.t.Cleanup(server.Close)
	config := f.config
	config.Wechat.APIBaseURL = server.URL
	config.Wechat.IdentityBaseURL = server.URL
	config.SF.BaseURL = server.URL
	client, err := New(config, server.Client())
	if err != nil {
		f.t.Fatal(err)
	}
	return client
}

// testSign is deliberately independent from the production signing helper.
func testSign(t *testing.T, key *rsa.PrivateKey, message string) string {
	t.Helper()
	hash := sha256.Sum256([]byte(message))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, hash[:])
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(signature)
}

// signedHeaders creates actual WeChat platform authentication headers, including a nonempty serial.
func (f *providerFixture) signedHeaders(body []byte) http.Header {
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	headers := make(http.Header)
	headers.Set("Wechatpay-Serial", "PUB_KEY_ID_TEST")
	headers.Set("Wechatpay-Timestamp", timestamp)
	headers.Set("Wechatpay-Nonce", "provider-nonce")
	headers.Set("Wechatpay-Signature", testSign(f.t, f.platform, timestamp+"\nprovider-nonce\n"+string(body)+"\n"))
	return headers
}

// respondWechat signs even 204/error bodies so the client cannot bypass verification on control requests.
func (f *providerFixture) respondWechat(w http.ResponseWriter, status int, body string) {
	for key, values := range f.signedHeaders([]byte(body)) {
		w.Header()[key] = values
	}
	w.WriteHeader(status)
	if _, err := io.WriteString(w, body); err != nil {
		f.t.Error(err)
	}
}

// verifyRequest proves that the exact URL including query and original body bytes were merchant signed.
func (f *providerFixture) verifyRequest(r *http.Request) []byte {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		f.t.Error(err)
		return nil
	}
	values := make(map[string]string)
	for _, match := range regexp.MustCompile(`([a-z_]+)="([^"]*)"`).FindAllStringSubmatch(r.Header.Get("Authorization"), -1) {
		values[match[1]] = match[2]
	}
	if !strings.HasPrefix(r.Header.Get("Authorization"), "WECHATPAY2-SHA256-RSA2048 ") || values["mchid"] != f.config.Wechat.MerchantID || values["serial_no"] != f.config.Wechat.MerchantSerial {
		f.t.Errorf("invalid merchant authorization: %q", r.Header.Get("Authorization"))
	}
	signature, err := base64.StdEncoding.DecodeString(values["signature"])
	if err != nil {
		f.t.Error(err)
	}
	message := r.Method + "\n" + r.URL.RequestURI() + "\n" + values["timestamp"] + "\n" + values["nonce_str"] + "\n" + string(body) + "\n"
	hash := sha256.Sum256([]byte(message))
	if err = rsa.VerifyPKCS1v15(&f.merchant.PublicKey, crypto.SHA256, hash[:], signature); err != nil {
		f.t.Errorf("merchant request signature: %v", err)
	}
	return body
}

// notification encrypts actual callback plaintext with AEAD additional data and then signs the outer JSON envelope.
func (f *providerFixture) notification(kind, event string, payload any) ([]byte, http.Header) {
	f.t.Helper()
	plain, err := json.Marshal(payload)
	if err != nil {
		f.t.Fatal(err)
	}
	block, err := aes.NewCipher([]byte(f.config.Wechat.APIv3Key))
	if err != nil {
		f.t.Fatal(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		f.t.Fatal(err)
	}
	var envelope resourceEnvelope
	envelope.ID = "provider-notification-id"
	envelope.EventType = event
	envelope.Resource.Algorithm = "AEAD_AES_256_GCM"
	envelope.Resource.OriginalType = kind
	envelope.Resource.Nonce = "nonce12bytes"
	envelope.Resource.AssociatedData = kind
	envelope.Resource.Ciphertext = base64.StdEncoding.EncodeToString(aead.Seal(nil, []byte(envelope.Resource.Nonce), plain, []byte(kind)))
	body, err := json.Marshal(envelope)
	if err != nil {
		f.t.Fatal(err)
	}
	return body, f.signedHeaders(body)
}
