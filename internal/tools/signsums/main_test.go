package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/alexleyn/csm/core/update"
)

func TestKeygenSignVerify(t *testing.T) {
	dir := t.TempDir()
	keyFile := filepath.Join(dir, "priv")
	var out bytes.Buffer
	if err := run([]string{"keygen", keyFile}, &out); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(keyFile); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatal("mode", fi.Mode())
	}
	pubB64 := strings.TrimSpace(out.String())
	pub, err := base64.StdEncoding.DecodeString(pubB64)
	if err != nil || len(pub) != ed25519.PublicKeySize || strings.Count(out.String(), "\n") != 1 {
		t.Fatalf("stdout %q", out.String())
	}
	priv, _ := os.ReadFile(keyFile)
	t.Setenv("UPDATE_SIGNING_KEY", strings.TrimSpace(string(priv)))
	sums := filepath.Join(dir, "checksums.txt")
	os.WriteFile(sums, []byte("abc  f\n"), 0o644)
	if err := run([]string{"sign", sums}, &out); err != nil {
		t.Fatal(err)
	}
	sig, _ := os.ReadFile(sums + ".sig")
	data, _ := os.ReadFile(sums)
	if err := update.VerifySums(data, sig, ed25519.PublicKey(pub)); err != nil {
		t.Fatal(err)
	}
}
