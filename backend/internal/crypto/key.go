package crypto

import (
	"crypto/sha256"
)

// deriveKey hashes an arbitrary passphrase into a 32-byte AES-256 key.
func deriveKey(passphrase string) []byte {
	sum := sha256.Sum256([]byte(passphrase))
	return sum[:]
}