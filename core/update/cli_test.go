package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func tarGz(t *testing.T, name, content string) []byte {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "README", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg})
	tw.Write([]byte("x"))
	tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg})
	tw.Write([]byte(content))
	tw.Close()
	gz.Close()
	return b.Bytes()
}

func zipOf(t *testing.T, name, content string) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, _ := zw.Create(name)
	w.Write([]byte(content))
	zw.Close()
	return b.Bytes()
}

// fakeRelease serves an archive with sums signed by a test key.
func fakeRelease(t *testing.T, goos, goarch string, archive []byte, badSum bool) (Release, *http.Client) {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(nil)
	old := PublicKey
	PublicKey = pub
	t.Cleanup(func() { PublicKey = old })

	name := CLIAssetName("0.3.1", goos, goarch)
	sum := sha256.Sum256(archive)
	hexSum := hex.EncodeToString(sum[:])
	if badSum {
		hexSum = strings.Repeat("0", 64)
	}
	sums := []byte(fmt.Sprintf("%s  %s\n", hexSum, name))
	sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sums)))
	mux := http.NewServeMux()
	mux.HandleFunc("/a", func(w http.ResponseWriter, _ *http.Request) { w.Write(archive) })
	mux.HandleFunc("/s", func(w http.ResponseWriter, _ *http.Request) { w.Write(sums) })
	mux.HandleFunc("/g", func(w http.ResponseWriter, _ *http.Request) { w.Write(sig) })
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	rel := Release{Version: "0.3.1", PageURL: "https://example/r", Assets: []Asset{
		{Name: name, URL: srv.URL + "/a"},
		{Name: "checksums.txt", URL: srv.URL + "/s"},
		{Name: "checksums.txt.sig", URL: srv.URL + "/g"},
	}}
	return rel, newClient(allowAll, srv.Client().Transport)
}

func writeExe(t *testing.T) string {
	exe := filepath.Join(t.TempDir(), "csm")
	os.WriteFile(exe, []byte("old"), 0o755)
	return exe
}

func read(t *testing.T, p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInstallCLI_ReplacesBinary(t *testing.T) {
	rel, c := fakeRelease(t, "linux", "amd64", tarGz(t, "csm_0.3.1_linux_amd64/csm", "new"), false)
	exe := writeExe(t)
	if err := InstallCLI(context.Background(), c, rel, "0.3.0", exe, "linux", "amd64"); err != nil {
		t.Fatal(err)
	}
	if read(t, exe) != "new" {
		t.Errorf("exe = %q", read(t, exe))
	}
	if st, _ := os.Stat(exe); runtime.GOOS != "windows" && st.Mode()&0o111 == 0 {
		t.Errorf("not executable")
	}
	ents, _ := os.ReadDir(filepath.Dir(exe))
	if len(ents) != 1 {
		t.Errorf("leftovers: %v", ents)
	}
}

func TestInstallCLI_BadSHA_KeepsOld(t *testing.T) {
	rel, c := fakeRelease(t, "linux", "amd64", tarGz(t, "csm", "new"), true)
	exe := writeExe(t)
	if err := InstallCLI(context.Background(), c, rel, "0.3.0", exe, "linux", "amd64"); err == nil {
		t.Fatal("want error")
	}
	if read(t, exe) != "old" {
		t.Errorf("exe changed")
	}
	ents, _ := os.ReadDir(filepath.Dir(exe))
	if len(ents) != 1 {
		t.Errorf("temp dir remains: %v", ents)
	}
}

func TestInstallCLI_WindowsRename(t *testing.T) {
	rel, c := fakeRelease(t, "windows", "amd64", zipOf(t, "csm.exe", "new"), false)
	exe := writeExe(t)
	if err := InstallCLI(context.Background(), c, rel, "0.3.0", exe, "windows", "amd64"); err != nil {
		t.Fatal(err)
	}
	if read(t, exe) != "new" || read(t, exe+".old") != "old" {
		t.Errorf("exe=%q old=%q", read(t, exe), read(t, exe+".old"))
	}
	CleanupOld(exe)
	if _, err := os.Stat(exe + ".old"); err == nil {
		t.Errorf(".old not removed")
	}
}

func TestInstallCLI_NotWritable(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip()
	}
	rel, c := fakeRelease(t, "linux", "amd64", tarGz(t, "csm", "new"), false)
	exe := writeExe(t)
	dir := filepath.Dir(exe)
	os.Chmod(dir, 0o555)
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	err := InstallCLI(context.Background(), c, rel, "0.3.0", exe, "linux", "amd64")
	if err == nil {
		t.Fatal("want error")
	}
	want := "cannot replace " + exe + ": " + dir + " is not writable; rerun with sufficient permissions (e.g. sudo csm update)"
	if !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v\nwant it to contain %q", err, want)
	}
}

func TestNotWritableHint(t *testing.T) {
	if got := notWritableHint("windows"); !strings.Contains(got, "as administrator") || strings.Contains(got, "sudo") {
		t.Errorf("windows hint = %q", got)
	}
	if got := notWritableHint("darwin"); !strings.Contains(got, "sudo csm update") {
		t.Errorf("darwin hint = %q", got)
	}
}

func TestInstallCLI_RefusesNotNewer(t *testing.T) {
	for _, current := range []string{"0.3.1", "0.4.0", "dev"} {
		t.Run(current, func(t *testing.T) {
			rel, c := fakeRelease(t, "linux", "amd64", tarGz(t, "csm", "new"), false)
			exe := writeExe(t)
			err := InstallCLI(context.Background(), c, rel, current, exe, "linux", "amd64")
			if !errors.Is(err, ErrNotNewer) {
				t.Fatalf("err = %v, want ErrNotNewer", err)
			}
			if read(t, exe) != "old" {
				t.Errorf("exe changed")
			}
			if ents, _ := os.ReadDir(filepath.Dir(exe)); len(ents) != 1 {
				t.Errorf("leftovers: %v", ents)
			}
		})
	}
}
