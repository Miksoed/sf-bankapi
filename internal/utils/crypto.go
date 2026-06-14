package utils

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// EncryptPGP encrypts plaintext using PGP symmetric (password-based) encryption.
func EncryptPGP(plaintext string, passphrase string) ([]byte, error) {
	var buf bytes.Buffer

	cfg := &packet.Config{}

	w, err := openpgp.SymmetricallyEncrypt(&buf, []byte(passphrase), nil, cfg)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write([]byte(plaintext)); err != nil {
		_ = w.Close()
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// DecryptPGP decrypts ciphertext produced by EncryptPGP.
func DecryptPGP(ciphertext []byte, passphrase string) (string, error) {
	promptCalled := false
	prompt := func(keys []openpgp.Key, symmetric bool) ([]byte, error) {
		if promptCalled {
			return nil, errors.New("invalid passphrase")
		}
		promptCalled = true
		return []byte(passphrase), nil
	}

	md, err := openpgp.ReadMessage(bytes.NewReader(ciphertext), nil, prompt, nil)
	if err != nil {
		return "", err
	}

	plaintext, err := io.ReadAll(md.UnverifiedBody)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

// ComputeHMAC computes the HMAC-SHA256 of data using the given secret,
// returning the result as a lowercase hex string.
func ComputeHMAC(data string, secret []byte) string {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(data))
	return hex.EncodeToString(h.Sum(nil))
}

// VerifyHMAC checks that the HMAC of data matches the provided hex digest,
// using constant-time comparison.
func VerifyHMAC(data, digestHex string, secret []byte) bool {
	expected := ComputeHMAC(data, secret)
	return hmac.Equal([]byte(expected), []byte(digestHex))
}
