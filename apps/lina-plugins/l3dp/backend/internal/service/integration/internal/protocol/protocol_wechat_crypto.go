// This file implements WeChat Pay's RSA-SHA256 request/response signatures and AES-256-GCM callback resource decryption.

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
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-plugin-l3dp/backend/internal/domain"
	"net/http"
	"os"
	"strconv"
	"time"
)

// loadWechatKeys parses deployment-owned PEM values once without fetching untrusted verification keys dynamically.
func (s *Client) loadWechatKeys() error {
	raw := []byte(s.config.Wechat.MerchantPrivateKeyPEM)
	if len(raw) == 0 && s.config.Wechat.MerchantPrivateKeyFile != "" {
		var err error
		raw, err = os.ReadFile(s.config.Wechat.MerchantPrivateKeyFile)
		if err != nil {
			return gerror.Wrap(err, "read merchant private key")
		}
	}
	if len(raw) > 0 {
		block, _ := pem.Decode(raw)
		if block == nil {
			return gerror.New("invalid merchant private-key PEM")
		}
		var key *rsa.PrivateKey
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err == nil {
			var ok bool
			key, ok = parsed.(*rsa.PrivateKey)
			if !ok {
				return gerror.New("merchant key must be RSA")
			}
		} else {
			key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
			if err != nil {
				return gerror.New("invalid RSA merchant key")
			}
		}
		if key.N.BitLen() < 2048 {
			return gerror.New("merchant RSA key must be at least2048 bits")
		}
		s.merchantKey = key
	}
	values := make(map[string]string, len(s.config.Wechat.PlatformKeys)+len(s.config.Wechat.PlatformKeyFiles))
	for id, value := range s.config.Wechat.PlatformKeys {
		values[id] = value
	}
	for id, path := range s.config.Wechat.PlatformKeyFiles {
		data, err := os.ReadFile(path)
		if err != nil {
			return gerror.Wrap(err, "read WeChat platform verification key")
		}
		values[id] = string(data)
	}
	for id, value := range values {
		if id == "" {
			return gerror.New("platform verification-key identifier is empty")
		}
		key, err := parsePublicKey([]byte(value))
		if err != nil {
			return err
		}
		s.platformKeys[id] = key
		if block, _ := pem.Decode([]byte(value)); block != nil {
			if cert, err := x509.ParseCertificate(block.Bytes); err == nil {
				s.platformCertificates[id] = cert
			}
		}
	}
	return nil
}

// parsePublicKey accepts the official platform certificate or public-key mode PEM; other algorithms are rejected.
func parsePublicKey(data []byte) (*rsa.PublicKey, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, gerror.New("invalid platform verification-key PEM")
	}
	if cert, err := x509.ParseCertificate(block.Bytes); err == nil {
		key, ok := cert.PublicKey.(*rsa.PublicKey)
		if !ok || key.N.BitLen() < 2048 {
			return nil, gerror.New("platform certificate must use RSA")
		}
		if time.Now().Before(cert.NotBefore) || time.Now().After(cert.NotAfter) {
			return nil, gerror.New("platform certificate is outside validity period")
		}
		return key, nil
	}
	if parsed, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
		key, ok := parsed.(*rsa.PublicKey)
		if ok && key.N.BitLen() >= 2048 {
			return key, nil
		}
	}
	if key, err := x509.ParsePKCS1PublicKey(block.Bytes); err == nil && key.N.BitLen() >= 2048 {
		return key, nil
	}
	return nil, gerror.New("invalid RSA platform verification key")
}

// nonce generates the merchant request's unpredictable printable nonce.
func nonce() (string, error) {
	data := make([]byte, 16)
	if _, err := rand.Read(data); err != nil {
		return "", domain.Unavailable(err)
	}
	return hex.EncodeToString(data), nil
}

// signWechat follows the official newline-terminated SHA256withRSA message construction.
func (s *Client) signWechat(message string) (string, error) {
	if s.merchantKey == nil {
		return "", domain.Unavailable(nil)
	}
	digest := sha256.Sum256([]byte(message))
	signed, err := rsa.SignPKCS1v15(rand.Reader, s.merchantKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", domain.Unavailable(err)
	}
	return base64.StdEncoding.EncodeToString(signed), nil
}

// verifyWechat binds the exact response/callback body to an explicitly trusted serial and a fresh timestamp.
func (s *Client) verifyWechat(headers http.Header, body []byte) error {
	serial := headers.Get("Wechatpay-Serial")
	key := s.platformKeys[serial]
	if key == nil {
		return domain.Unavailable(gerror.New("unknown WeChat platform verification key"))
	}
	if certificate := s.platformCertificates[serial]; certificate != nil && (time.Now().Before(certificate.NotBefore) || time.Now().After(certificate.NotAfter)) {
		return domain.Unavailable(gerror.New("WeChat platform certificate has expired or is not yet valid"))
	}
	timestamp := headers.Get("Wechatpay-Timestamp")
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return domain.Invalid()
	}
	age := time.Since(time.Unix(seconds, 0))
	if age > 5*time.Minute || age < -5*time.Minute {
		return domain.Invalid()
	}
	random := headers.Get("Wechatpay-Nonce")
	if random == "" || len(random) > 128 {
		return domain.Invalid()
	}
	signed, err := base64.StdEncoding.DecodeString(headers.Get("Wechatpay-Signature"))
	if err != nil {
		return domain.Invalid()
	}
	digest := sha256.Sum256([]byte(timestamp + "\n" + random + "\n" + string(body) + "\n"))
	if err = rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], signed); err != nil {
		return domain.Denied()
	}
	return nil
}

type resourceEnvelope struct {
	ID        string `json:"id"`
	EventType string `json:"event_type"`
	Resource  struct {
		Algorithm      string `json:"algorithm"`
		OriginalType   string `json:"original_type"`
		Ciphertext     string `json:"ciphertext"`
		Nonce          string `json:"nonce"`
		AssociatedData string `json:"associated_data"`
	} `json:"resource"`
}

// decryptWechat authenticates the outer signature before decrypting any resource or trusting its merchant identifiers.
func (s *Client) decryptWechat(headers http.Header, body []byte, expectedType string) ([]byte, error) {
	if len(body) == 0 || len(body) > 2*1024*1024 || len(s.config.Wechat.APIv3Key) != 32 {
		return nil, domain.Unavailable(nil)
	}
	if err := s.verifyWechat(headers, body); err != nil {
		return nil, err
	}
	var envelope resourceEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, domain.Invalid()
	}
	r := envelope.Resource
	if envelope.ID == "" || r.Algorithm != "AEAD_AES_256_GCM" || r.OriginalType != expectedType {
		return nil, domain.Invalid()
	}
	if (expectedType == "transaction" && envelope.EventType != "TRANSACTION.SUCCESS") || (expectedType == "refund" && envelope.EventType != "REFUND.SUCCESS" && envelope.EventType != "REFUND.ABNORMAL" && envelope.EventType != "REFUND.CLOSED") {
		return nil, domain.Invalid()
	}
	ciphertext, err := base64.StdEncoding.DecodeString(r.Ciphertext)
	if err != nil {
		return nil, domain.Invalid()
	}
	block, err := aes.NewCipher([]byte(s.config.Wechat.APIv3Key))
	if err != nil {
		return nil, domain.Unavailable(nil)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, domain.Unavailable(nil)
	}
	if len(r.Nonce) != gcm.NonceSize() {
		return nil, domain.Invalid()
	}
	plaintext, err := gcm.Open(nil, []byte(r.Nonce), ciphertext, []byte(r.AssociatedData))
	if err != nil {
		return nil, domain.Denied()
	}
	return plaintext, nil
}
