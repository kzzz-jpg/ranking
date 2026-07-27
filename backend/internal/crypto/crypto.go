package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"strings"
)

// Box provides AES-GCM seal/open over a key derived from APP_SECRET_KEY.
type Box struct {
	aead       cipher.AEAD // current (v2, scrypt-derived) key
	legacyAEAD cipher.AEAD // legacy (sha256-derived) key for old ciphertexts
}

// New constructs a Box. The v2 key is scrypt-derived; the legacy SHA-256 key is
// kept so existing "dj_api_secret" ciphertexts can still be decrypted.
func New(passphrase string) (*Box, error) {
	b := &Box{}
	v2, err := aeadFromKey(deriveKeyV2(passphrase))
	if err != nil {
		return nil, err
	}
	b.aead = v2
	leg, err := aeadFromKey(deriveKey(passphrase))
	if err != nil {
		return nil, err
	}
	b.legacyAEAD = leg
	return b, nil
}

func aeadFromKey(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

const v2Prefix = "v2:"

// Encrypt returns base64-encoded ciphertext tagged with the v2 key version.
func (b *Box) Encrypt(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ct := b.aead.Seal(nil, nonce, []byte(plain), nil)
	out := append(nonce, ct...)
	return v2Prefix + base64.StdEncoding.EncodeToString(out), nil
}

// Decrypt reverses Encrypt. It accepts both v2 (scrypt) and legacy (sha256)
// ciphertexts, detected by the "v2:" prefix. Returns empty string for empty
// input.
func (b *Box) Decrypt(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	if strings.HasPrefix(encoded, v2Prefix) {
		return b.decryptWith(b.aead, strings.TrimPrefix(encoded, v2Prefix))
	}
	return b.decryptWith(b.legacyAEAD, encoded)
}

func (b *Box) decryptWith(aead cipher.AEAD, encoded string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	ns := aead.NonceSize()
	if len(raw) < ns+1 {
		return "", errors.New("ciphertext too short")
	}
	nonce, ct := raw[:ns], raw[ns:]
	pt, err := aead.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

// IsLegacy reports whether ct is a pre-v2 ciphertext that should be re-encrypted
// at the next opportunity.
func (b *Box) IsLegacy(ct string) bool {
	return ct != "" && !strings.HasPrefix(ct, v2Prefix)
}

// Reencrypt decrypts ct (either version) and re-encrypts the plaintext with the
// v2 key. Use it to lazily migrate legacy stored secrets.
func (b *Box) Reencrypt(ct string) (string, error) {
	pt, err := b.Decrypt(ct)
	if err != nil {
		return "", err
	}
	return b.Encrypt(pt)
}
