package securehttp

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"
)

func Client(pinSHA256 string, timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if pin := normalizePin(pinSHA256); pin != "" {
		transport.TLSClientConfig = &tls.Config{
			InsecureSkipVerify: true,
			VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
				if len(rawCerts) == 0 {
					return errors.New("missing peer certificate")
				}
				sum := sha256.Sum256(rawCerts[0])
				got := hex.EncodeToString(sum[:])
				if subtle.ConstantTimeCompare([]byte(got), []byte(pin)) != 1 {
					return errors.New("hub TLS certificate pin mismatch")
				}
				return nil
			},
		}
	}
	return &http.Client{Timeout: timeout, Transport: transport}
}

func normalizePin(pin string) string {
	pin = strings.TrimSpace(strings.ToLower(pin))
	pin = strings.TrimPrefix(pin, "sha256:")
	pin = strings.TrimPrefix(pin, "sha256/")
	pin = strings.ReplaceAll(pin, ":", "")
	pin = strings.ReplaceAll(pin, " ", "")
	if len(pin) != 64 {
		return ""
	}
	if _, err := hex.DecodeString(pin); err != nil {
		return ""
	}
	return pin
}
