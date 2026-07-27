package crypto

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestBox_RoundTrip(t *testing.T) {
	box, err := New("some-very-secret-passphrase")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	cases := []string{
		"hello world",
		"domjudge-api-token-12345",
		"短文字與 unicode 🎉",
		strings.Repeat("x", 4096),
	}
	for _, plain := range cases {
		ct, err := box.Encrypt(plain)
		if err != nil {
			t.Fatalf("Encrypt(%q): %v", plain, err)
		}
		if ct == "" || ct == plain {
			t.Fatalf("ciphertext not transformed for %q", plain)
		}
		got, err := box.Decrypt(ct)
		if err != nil {
			t.Fatalf("Decrypt: %v", err)
		}
		if got != plain {
			t.Fatalf("round trip mismatch: got %q want %q", got, plain)
		}
	}
}

func TestBox_EmptyInput(t *testing.T) {
	box, _ := New("k")
	ct, err := box.Encrypt("")
	if err != nil || ct != "" {
		t.Fatalf("Encrypt(\"\") = %q, %v; want \"\", nil", ct, err)
	}
	got, err := box.Decrypt("")
	if err != nil || got != "" {
		t.Fatalf("Decrypt(\"\") = %q, %v; want \"\", nil", got, err)
	}
}

func TestBox_NoncesAreUnique(t *testing.T) {
	box, _ := New("k")
	a, _ := box.Encrypt("same plaintext")
	b, _ := box.Encrypt("same plaintext")
	if a == b {
		t.Fatal("two encryptions of the same plaintext produced identical ciphertext; nonce not random")
	}
}

func TestBox_WrongKeyFails(t *testing.T) {
	enc, _ := New("key-one")
	dec, _ := New("key-two")
	ct, _ := enc.Encrypt("secret")
	if _, err := dec.Decrypt(ct); err == nil {
		t.Fatal("Decrypt with wrong key succeeded; want failure")
	}
}

func TestBox_TamperedCiphertextFails(t *testing.T) {
	box, _ := New("k")
	ct, _ := box.Encrypt("secret")
	// Flip a character in the base64 payload (skip the rare case where the char
	// maps to itself).
	tampered := ct[:len(ct)-2] + "AA"
	if _, err := box.Decrypt(tampered); err == nil {
		t.Fatal("Decrypt of tampered ciphertext succeeded; want failure")
	}
}

func TestBox_ShortCiphertextFails(t *testing.T) {
	box, _ := New("k")
	// A base64 string that decodes to fewer than nonce+1 bytes.
	if _, err := box.Decrypt("AA=="); err == nil {
		t.Fatal("Decrypt of too-short ciphertext succeeded; want failure")
	}
}

func TestBox_InvalidBase64Fails(t *testing.T) {
	box, _ := New("k")
	if _, err := box.Decrypt("not!!!base64@@"); err == nil {
		t.Fatal("Decrypt of non-base64 input succeeded; want failure")
	}
}

func TestNew_AcceptsArbitraryPassphraseLength(t *testing.T) {
	// deriveKey hashes the passphrase to 32 bytes, so any length must work.
	for _, pw := range []string{"x", strings.Repeat("y", 1000)} {
		if _, err := New(pw); err != nil {
			t.Fatalf("New(%d chars): %v", len(pw), err)
		}
	}
}

// legacyEncrypt produces a pre-v2 ciphertext (no "v2:" prefix) using the
// SHA-256-derived key, simulating a stored secret from before the KDF upgrade.
func legacyEncrypt(t *testing.T, passphrase, plain string) string {
	t.Helper()
	box, err := New(passphrase)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	// Seal directly with the legacy AEAD and base64-encode without the v2 tag.
	nonce := make([]byte, box.legacyAEAD.NonceSize())
	for i := range nonce {
		nonce[i] = byte(i)
	}
	ct := box.legacyAEAD.Seal(nil, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(append(nonce, ct...))
}

func TestBox_LegacyCiphertextDecryptsAndMigrates(t *testing.T) {
	const pass = "migration-passphrase"
	const plain = "domjudge-secret-xyz"
	box, err := New(pass)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	legacy := legacyEncrypt(t, pass, plain)
	if !box.IsLegacy(legacy) {
		t.Fatal("IsLegacy should be true for pre-v2 ciphertext")
	}
	got, err := box.Decrypt(legacy)
	if err != nil {
		t.Fatalf("Decrypt legacy: %v", err)
	}
	if got != plain {
		t.Fatalf("legacy round trip: got %q want %q", got, plain)
	}

	// Re-encrypt with the v2 key and verify it is no longer legacy.
	migrated, err := box.Reencrypt(legacy)
	if err != nil {
		t.Fatalf("Reencrypt: %v", err)
	}
	if box.IsLegacy(migrated) {
		t.Fatal("Reencrypt produced a legacy ciphertext; want v2")
	}
	got2, err := box.Decrypt(migrated)
	if err != nil {
		t.Fatalf("Decrypt migrated: %v", err)
	}
	if got2 != plain {
		t.Fatalf("migrated round trip: got %q want %q", got2, plain)
	}

	// New plaintexts are encrypted as v2.
	fresh, err := box.Encrypt("new secret")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if box.IsLegacy(fresh) {
		t.Fatal("new Encrypt produced legacy ciphertext; want v2")
	}
}
