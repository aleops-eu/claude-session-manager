package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/alexleyn/csm/core/update"
)

type rewriteTransport struct {
	base http.RoundTripper
	host string
}

func (r rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.URL.Scheme, req.URL.Host = "https", r.host
	return r.base.RoundTrip(req)
}

type updEnv struct {
	*env
	exe    string
	client *http.Client
	now    time.Time
	errTTY bool
	delay  time.Duration // stdin answers only after this long
	lt     time.Duration
}

// newUpdEnv serves a fake latest release (tag v<latest>) and sets version.
func newUpdEnv(t *testing.T, current, latest string) *updEnv {
	t.Helper()
	e := &updEnv{env: newEnv(t), now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), errTTY: true}
	old := version
	version = current
	t.Cleanup(func() { version = old })
	t.Setenv("CSM_NO_UPDATE_CHECK", "")

	pub, priv, _ := ed25519.GenerateKey(nil)
	oldKey := update.PublicKey
	update.PublicKey = pub
	t.Cleanup(func() { update.PublicKey = oldKey })

	name := update.CLIAssetName(latest, runtime.GOOS, runtime.GOARCH)
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "csm", Mode: 0o755, Size: 3, Typeflag: tar.TypeReg})
	tw.Write([]byte("new"))
	tw.Close()
	gz.Close()
	sum := sha256.Sum256(b.Bytes())
	sums := []byte(hex.EncodeToString(sum[:]) + "  " + name + "\n")
	sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sums)))

	mux := http.NewServeMux()
	mux.HandleFunc("/repos/aleops-eu/claude-session-manager/releases/latest", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"tag_name":"v%s","html_url":"https://github.com/r","assets":[
{"name":%q,"browser_download_url":"https://github.com/dl/a"},
{"name":"checksums.txt","browser_download_url":"https://github.com/dl/s"},
{"name":"checksums.txt.sig","browser_download_url":"https://github.com/dl/g"}]}`, latest, name)
	})
	mux.HandleFunc("/dl/a", func(w http.ResponseWriter, _ *http.Request) { w.Write(b.Bytes()) })
	mux.HandleFunc("/dl/s", func(w http.ResponseWriter, _ *http.Request) { w.Write(sums) })
	mux.HandleFunc("/dl/g", func(w http.ResponseWriter, _ *http.Request) { w.Write(sig) })
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	e.client = &http.Client{Transport: rewriteTransport{srv.Client().Transport, u.Host}}
	e.exe = filepath.Join(t.TempDir(), "csm")
	os.WriteFile(e.exe, []byte("old"), 0o755)
	return e
}

func (e *updEnv) run(args ...string) (string, string, int) {
	var out, errb bytes.Buffer
	var in io.Reader = strings.NewReader(e.stdin)
	if e.delay > 0 {
		in = slowReader{in, e.delay}
	}
	a := &app{in: in, latestTimeout: e.lt, out: &out, err: &errb, isTTY: func() bool { return e.tty },
		httpClient: e.client, exePath: func() (string, error) { return e.exe, nil },
		now: func() time.Time { return e.now }, errIsTTY: func() bool { return e.errTTY }}
	code := a.execute(args)
	return out.String(), errb.String(), code
}

func TestUpdate_CheckAvailable(t *testing.T) {
	e := newUpdEnv(t, "0.3.0", "0.3.1")
	out, _, code := e.run("update", "--check")
	if code != 10 || !strings.Contains(out, "Update available: 0.3.0 → 0.3.1") {
		t.Errorf("code %d out %q", code, out)
	}
}

func TestUpdate_UpToDate(t *testing.T) {
	e := newUpdEnv(t, "0.3.1", "0.3.1")
	out, _, code := e.run("update", "--check")
	if code != 0 || !strings.Contains(out, "csm is up to date (0.3.1)") {
		t.Errorf("code %d out %q", code, out)
	}
}

func TestUpdate_Dev(t *testing.T) {
	e := newUpdEnv(t, "dev", "0.3.1")
	out, _, code := e.run("update")
	if code != 0 || !strings.Contains(out, "development build; updates are disabled") {
		t.Errorf("code %d out %q", code, out)
	}
}

func TestUpdate_NonTTYNeedsYes(t *testing.T) {
	e := newUpdEnv(t, "0.3.0", "0.3.1")
	_, _, code := e.run("update")
	if code != exitNoTTY {
		t.Errorf("code %d", code)
	}
	if b, _ := os.ReadFile(e.exe); string(b) != "old" {
		t.Errorf("exe changed")
	}
}

func TestUpdate_Yes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture is a tar.gz")
	}
	e := newUpdEnv(t, "0.3.0", "0.3.1")
	out, _, code := e.run("update", "-y")
	if code != 0 || !strings.Contains(out, "Installed 0.3.1") {
		t.Fatalf("code %d out %q", code, out)
	}
	if b, _ := os.ReadFile(e.exe); string(b) != "new" {
		t.Errorf("exe = %q", b)
	}
}

func TestUpdate_LinkOnlyWithoutKey(t *testing.T) {
	e := newUpdEnv(t, "0.3.0", "0.3.1")
	update.PublicKey = nil
	out, _, code := e.run("update", "-y")
	if code != 0 || !strings.Contains(out, "cannot be installed automatically") || !strings.Contains(out, "https://github.com/r") {
		t.Errorf("code %d out %q", code, out)
	}
}

func TestNotice_OncePerDay(t *testing.T) {
	e := newUpdEnv(t, "0.3.0", "0.3.1")
	_, errs, _ := e.run("list")
	want := `A new version of csm is available: 0.3.1 (run "csm update")`
	if !strings.Contains(errs, want) {
		t.Fatalf("stderr %q", errs)
	}
	_, errs, _ = e.run("list")
	if strings.Contains(errs, "new version") {
		t.Errorf("second run within 24h printed: %q", errs)
	}
	e.now = e.now.Add(25 * time.Hour)
	if _, errs, _ = e.run("list"); !strings.Contains(errs, want) {
		t.Errorf("after 25h: %q", errs)
	}
}

func TestNotice_Suppressed(t *testing.T) {
	e := newUpdEnv(t, "0.3.0", "0.3.1")
	t.Setenv("CSM_NO_UPDATE_CHECK", "1")
	if _, errs, _ := e.run("list"); strings.Contains(errs, "new version") {
		t.Errorf("env: %q", errs)
	}
	t.Setenv("CSM_NO_UPDATE_CHECK", "")
	if _, errs, _ := e.run("list", "--json"); strings.Contains(errs, "new version") {
		t.Errorf("json: %q", errs)
	}
	e.errTTY = false
	if _, errs, _ := e.run("list"); strings.Contains(errs, "new version") {
		t.Errorf("non-tty: %q", errs)
	}
	e.errTTY = true
	e.run("update", "--check")
	if _, errs, _ := e.run("update", "--check"); strings.Contains(errs, "new version") {
		t.Errorf("update cmd: %q", errs)
	}
}

type slowReader struct {
	r io.Reader
	d time.Duration
}

func (s slowReader) Read(p []byte) (int, error) { time.Sleep(s.d); return s.r.Read(p) }

func TestUpdate_SlowConfirmStillInstalls(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture is a tar.gz")
	}
	e := newUpdEnv(t, "0.3.0", "0.3.1")
	e.tty, e.stdin = true, "y\n"
	e.lt, e.delay = 300*time.Millisecond, 900*time.Millisecond
	out, _, code := e.run("update")
	if code != 0 || !strings.Contains(out, "Installed 0.3.1") {
		t.Fatalf("code %d out %q", code, out)
	}
	if b, _ := os.ReadFile(e.exe); string(b) != "new" {
		t.Errorf("exe = %q", b)
	}
}

func TestNotice_NotForUpdateCommand(t *testing.T) {
	e := newUpdEnv(t, "0.3.1", "0.3.1")
	_, errs, code := e.run("update", "-y")
	if code != 0 || strings.Contains(errs, "new version") {
		t.Errorf("code %d stderr %q", code, errs)
	}
	// Fresh state must not have been consumed by the notice path.
	e2 := newUpdEnv(t, "0.3.0", "0.3.1")
	e2.tty = true
	e2.stdin = "n\n"
	_, errs, _ = e2.run("update")
	if strings.Contains(errs, "new version") {
		t.Errorf("update printed notice: %q", errs)
	}
}
