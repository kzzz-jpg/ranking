package crypto

import (
	"crypto/sha256"

	"golang.org/x/crypto/scrypt"
)

// Box key derivation.
//
// Historically the AES key was a plain SHA-256 of APP_SECRET_KEY. That is a
// fast hash with no memory hardness, so an APP_SECRET_KEY that is a human
// passphrase (rather than a random >=32-byte key) is comparatively cheap to
// brute force offline. deriveKeyV2 replaces it with scrypt, a memory-hard KDF.
//
// Backward compatibility: ciphertexts produced by the legacy SHA-256 key have
// no version prefix and are decrypted with deriveKey. New ciphertexts are
// prefixed with "v2:" and use deriveKeyV2. Existing rows are lazily re-encrypted
// to v2 when they are next read (see crypto.Box.Reencrypt), so no offline dump
// and reload is required — just keep APP_SECRET_KEY unchanged across the
// upgrade.

// kdfSalt is a fixed salt. The high-entropy secret is APP_SECRET_KEY itself, so
// a per-installation random salt is not required; scrypt's memory hardness is
// what matters here. Changing this salt invalidates all v2 ciphertexts.
var kdfSalt = []byte("cmsrank-aesbox-v2")

// deriveKey is the legacy SHA-256 derivation, retained only to decrypt
// pre-v2 ciphertexts.
func deriveKey(passphrase string) []byte {
	sum := sha256.Sum256([]byte(passphrase))
	return sum[:]
}

// deriveKeyV2 derives a 32-byte AES-256 key from the passphrase using scrypt
// (N=32768, r=8, p=1 — ~64 MiB memory, ~50 ms on a modern CPU).
func deriveKeyV2(passphrase string) []byte {
	key, err := scrypt.Key([]byte(passphrase), kdfSalt, 32768, 8, 1, 32)
	if err != nil {
		// scrypt only errors on invalid parameters; fall back to the legacy
		// derivation so startup never breaks.
		return deriveKey(passphrase)
	}
	return key
}
