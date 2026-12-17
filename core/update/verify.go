package update

import (
	"crypto/ed25519"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

//go:embed release_pubkey.txt
var pubkeyTxt string

// PublicKey verifies checksum signatures; nil (empty file) makes every
// release link-only. Tests may override it.
var PublicKey = mustKey(pubkeyTxt)

// ErrNotInstallable means a release cannot be trusted for in-app install.
var ErrNotInstallable = errors.New("release is not installable (no valid signature)")

func mustKey(txt string) ed25519.PublicKey {
	txt = strings.TrimSpace(txt)
	if txt == "" {
		return nil
	}
	b, err := base64.StdEncoding.DecodeString(txt)
	if err != nil || len(b) != ed25519.PublicKeySize {
		panic("update: bad release_pubkey.txt")
	}
	return ed25519.PublicKey(b)
}

// VerifySums checks the base64 ed25519 signature of the checksums file.
func VerifySums(sums, sigB64 []byte, key ed25519.PublicKey) error {
	if len(key) != ed25519.PublicKeySize {
		return fmt.Errorf("%w: no public key", ErrNotInstallable)
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sigB64)))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return fmt.Errorf("%w: malformed signature", ErrNotInstallable)
	}
	if !ed25519.Verify(key, sums, sig) {
		return fmt.Errorf("%w: bad signature", ErrNotInstallable)
	}
	return nil
}

// SumFor returns the hex sha256 for name from "<hex>  <name>" lines.
func SumFor(sums []byte, name string) (string, error) {
	for _, line := range strings.Split(string(sums), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", fmt.Errorf("no checksum for %s", name)
}
