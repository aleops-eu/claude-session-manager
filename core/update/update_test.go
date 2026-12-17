package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		l, c string
		want bool
	}{
		{"0.3.0", "0.2.0", true}, {"0.2.0", "0.2.0", false},
		{"0.2.0", "0.3.0-rc.1", false}, {"0.3.0", "0.3.0-rc.1", true},
		{"0.10.0", "0.9.9", true}, {"0.3.0", "dev", false},
		{"garbage", "0.1.0", false}, {"0.3.0", "", false},
	}
	for _, c := range cases {
		if got := Newer(c.l, c.c); got != c.want {
			t.Errorf("Newer(%q,%q)=%v want %v", c.l, c.c, got, c.want)
		}
	}
}

func TestLatest(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/aleops-eu/claude-session-manager/releases/latest" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"tag_name":"v0.3.0","html_url":"https://x/rel","assets":[{"name":"a.zip","browser_download_url":"https://x/a.zip","size":12}]}`))
	}))
	defer srv.Close()
	old := apiBase
	apiBase = srv.URL
	defer func() { apiBase = old }()
	rel, err := Latest(context.Background(), srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if rel.Version != "0.3.0" || rel.PageURL != "https://x/rel" || len(rel.Assets) != 1 {
		t.Fatalf("%+v", rel)
	}
	a, ok := rel.Asset("a.zip")
	if !ok || a.URL != "https://x/a.zip" || a.Size != 12 {
		t.Fatalf("%+v", a)
	}
	if _, ok := rel.Asset("nope"); ok {
		t.Fatal("found missing asset")
	}
}

func TestVerifySums(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	sums := []byte("abc  file\n")
	sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sums)) + "\n")
	if err := VerifySums(sums, sig, pub); err != nil {
		t.Fatal(err)
	}
	bad := append([]byte(nil), sums...)
	bad[0] ^= 1
	if VerifySums(bad, sig, pub) == nil {
		t.Fatal("tampered sums accepted")
	}
	if err := VerifySums(sums, sig, nil); !errors.Is(err, ErrNotInstallable) {
		t.Fatalf("nil key: %v", err)
	}
}

func TestSumFor(t *testing.T) {
	sums := []byte("aaa  csm_0.3.0_linux_amd64.tar.gz\nbbb  other.tar.gz\nccc *bin.zip\n")
	if s, err := SumFor(sums, "other.tar.gz"); err != nil || s != "bbb" {
		t.Fatal(s, err)
	}
	if s, err := SumFor(sums, "bin.zip"); err != nil || s != "ccc" {
		t.Fatal(s, err)
	}
	if _, err := SumFor(sums, "missing"); err == nil {
		t.Fatal("expected error")
	}
	if _, err := SumFor(sums, "64.tar.gz"); err == nil {
		t.Fatal("suffix matched")
	}
}

func allowAll(string) bool { return true }

func TestDownloadTo(t *testing.T) {
	body := []byte("hello archive")
	h := sha256.Sum256(body)
	want := hex.EncodeToString(h[:])
	var other *httptest.Server
	var otherHits, plainHits atomic.Int32
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { plainHits.Add(1) }))
	defer plain.Close()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/f":
			w.Write(body)
		case "/redir":
			http.Redirect(w, r, other.URL+"/f", http.StatusFound)
		case "/plain":
			http.Redirect(w, r, plain.URL+"/f", http.StatusFound)
		}
	}))
	defer srv.Close()
	other = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { otherHits.Add(1); w.Write(body) }))
	defer other.Close()
	ctx := context.Background()
	dir := t.TempDir()
	dst := filepath.Join(dir, "out")

	c := srv.Client()
	if err := DownloadTo(ctx, c, srv.URL+"/f", dst, 1<<20, want); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != string(body) {
		t.Fatal("content")
	}
	os.Remove(dst)

	gone := func(label string) {
		t.Helper()
		for _, p := range []string{dst, dst + ".part"} {
			if _, err := os.Stat(p); err == nil {
				t.Fatalf("%s: %s exists", label, p)
			}
		}
	}
	if err := DownloadTo(ctx, c, srv.URL+"/f", dst, 1<<20, strings.Repeat("0", 64)); err == nil {
		t.Fatal("sha mismatch accepted")
	}
	gone("sha")
	if err := DownloadTo(ctx, c, srv.URL+"/f", dst, 5, want); err == nil {
		t.Fatal("over max accepted")
	}
	gone("max")

	// redirect to disallowed host
	srvHost := strings.TrimPrefix(srv.URL, "https://")
	rc := newClient(func(h string) bool { return h == srvHost }, c.Transport)
	if err := DownloadTo(ctx, rc, srv.URL+"/redir", dst, 1<<20, want); err == nil {
		t.Fatal("disallowed redirect followed")
	}
	gone("redir")
	// disallowed first hop: never contacted
	if err := DownloadTo(ctx, rc, other.URL+"/f", dst, 1<<20, want); err == nil {
		t.Fatal("disallowed first hop accepted")
	}
	gone("first")
	if otherHits.Load() != 0 {
		t.Fatalf("disallowed server contacted %d times", otherHits.Load())
	}
	// plain-http redirect target must never be contacted
	ac := newClient(allowAll, c.Transport)
	if err := DownloadTo(ctx, ac, srv.URL+"/plain", dst, 1<<20, want); err == nil {
		t.Fatal("http redirect followed")
	}
	gone("plain")
	if plainHits.Load() != 0 {
		t.Fatal("plain http server contacted")
	}
	if err := DownloadTo(ctx, ac, srv.URL+"/redir", dst, 1<<20, want); err != nil {
		t.Fatalf("allowed redirect: %v", err)
	}
}

func TestDefaultAllow(t *testing.T) {
	if !DefaultAllow("github.com") || !DefaultAllow("objects.githubusercontent.com") || DefaultAllow("evil.com") {
		t.Fatal("allow list")
	}
}

func TestPrepare(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	old := PublicKey
	PublicKey = pub
	defer func() { PublicKey = old }()
	sums := []byte("abc123  csm.tgz\n")
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sums))
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sums":
			w.Write(sums)
		case "/sums.sig":
			w.Write([]byte(sig))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	rel := Release{Assets: []Asset{{Name: "csm.tgz"}, {Name: "checksums.txt", URL: srv.URL + "/sums"}, {Name: "checksums.txt.sig", URL: srv.URL + "/sums.sig"}}}
	got, err := Prepare(context.Background(), srv.Client(), rel, "csm.tgz", "checksums.txt")
	if err != nil || got != "abc123" {
		t.Fatal(got, err)
	}
	rel.Assets = rel.Assets[:2]
	if _, err := Prepare(context.Background(), srv.Client(), rel, "csm.tgz", "checksums.txt"); !errors.Is(err, ErrNotInstallable) {
		t.Fatalf("missing sig: %v", err)
	}
	PublicKey = nil
	if _, err := Prepare(context.Background(), srv.Client(), rel, "csm.tgz", "checksums.txt"); !errors.Is(err, ErrNotInstallable) {
		t.Fatalf("empty key: %v", err)
	}
}

func TestState(t *testing.T) {
	dir := t.TempDir()
	if s := LoadState(dir); !s.LastCheck.IsZero() {
		t.Fatal("missing not zero")
	}
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	in := State{LastCheck: now, Latest: "0.3.0", Skip: "0.2.5"}
	if err := SaveState(dir, in); err != nil {
		t.Fatal(err)
	}
	out := LoadState(dir)
	if !out.LastCheck.Equal(now) || out.Latest != "0.3.0" || out.Skip != "0.2.5" {
		t.Fatalf("%+v", out)
	}
	if fi, _ := os.Stat(filepath.Join(dir, "update.json")); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatal("mode", fi.Mode())
	}
	os.WriteFile(filepath.Join(dir, "update.json"), []byte("{garbage"), 0o600)
	if s := LoadState(dir); s != (State{}) {
		t.Fatalf("corrupt: %+v", s)
	}
	if !(State{}).Due(now) {
		t.Fatal("zero not due")
	}
	if (State{LastCheck: now}).Due(now.Add(23 * time.Hour)) {
		t.Fatal("23h due")
	}
	if !(State{LastCheck: now}).Due(now.Add(25 * time.Hour)) {
		t.Fatal("25h not due")
	}
}

func TestEmbeddedPublicKey(t *testing.T) {
	if len(PublicKey) != ed25519.PublicKeySize {
		t.Fatalf("embedded public key is %d bytes, want %d", len(PublicKey), ed25519.PublicKeySize)
	}
}

func TestCheckNewer(t *testing.T) {
	tests := []struct {
		latest, current, want string
	}{
		{"0.3.1", "0.3.0", ""},
		{"0.3.1", "0.3.1", "already up to date"},
		{"0.3.0", "0.3.1", "older"},
		{"0.3.1", "dev", "development build"},
		{"junk", "0.3.0", "invalid"},
	}
	for _, tt := range tests {
		err := checkNewer(tt.latest, tt.current)
		if tt.want == "" {
			if err != nil {
				t.Errorf("%s vs %s: %v", tt.latest, tt.current, err)
			}
			continue
		}
		if !errors.Is(err, ErrNotNewer) || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s vs %s: err = %v, want %q", tt.latest, tt.current, err, tt.want)
		}
	}
}
