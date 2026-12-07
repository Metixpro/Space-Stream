package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"strings"
)

const secretPrefix = "v1:"

// DeriveSecretKey derives a deterministic 32-byte AES-256-GCM key from server secrets
// so dynamic bot tokens stored in SQLite remain encrypted at rest across restarts.
func DeriveSecretKey(parts ...string) [32]byte {
	return sha256.Sum256([]byte("space-stream-bot:v1:" + strings.Join(parts, "\x00")))
}

func encryptSecret(key [32]byte, plaintext string) (string, error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return secretPrefix + base64.RawStdEncoding.EncodeToString(sealed), nil
}

func decryptSecret(key [32]byte, encoded string) (string, error) {
	payload, ok := strings.CutPrefix(strings.TrimSpace(encoded), secretPrefix)
	if !ok {
		return "", errors.New("unsupported encrypted secret format")
	}
	raw, err := base64.RawStdEncoding.DecodeString(payload)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	pt, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}
