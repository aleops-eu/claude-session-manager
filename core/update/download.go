package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// MaxAsset caps a downloaded asset.
const MaxAsset = 200 << 20

var allowedHosts = map[string]bool{
	"api.github.com":                       true,
	"github.com":                           true,
	"objects.githubusercontent.com":        true,
	"release-assets.githubusercontent.com": true,
}

// DefaultAllow permits only GitHub's release hosts.
func DefaultAllow(host string) bool { return allowedHosts[strings.ToLower(host)] }

// NewClient returns a client whose redirects must stay on allowed HTTPS hosts.
func NewClient(allow func(host string) bool) *http.Client {
	return &http.Client{
		Timeout: 10 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "https" {
				return fmt.Errorf("redirect to non-https URL refused")
			}
			if !allow(req.URL.Host) && !allow(req.URL.Hostname()) {
				return fmt.Errorf("redirect to disallowed host %s", req.URL.Host)
			}
			return nil
		},
	}
}

func get(ctx context.Context, c *http.Client, u string) (*http.Response, error) {
	pu, err := url.Parse(u)
	if err != nil || pu.Scheme != "https" {
		return nil, fmt.Errorf("refusing non-https URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "csm-updater")
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", pu.Host, resp.Status)
	}
	return resp, nil
}

// Fetch downloads a small file into memory, failing above max bytes.
func Fetch(ctx context.Context, c *http.Client, u string, max int64) ([]byte, error) {
	resp, err := get(ctx, c, u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return readCapped(resp.Body, max)
}

// DownloadTo streams u to dst via dst+".part", verifying size cap and sha256.
func DownloadTo(ctx context.Context, c *http.Client, u, dst string, max int64, wantSHA string) (err error) {
	resp, err := get(ctx, c, u)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.ContentLength > max {
		return fmt.Errorf("download larger than %d bytes", max)
	}
	part := dst + ".part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(part)
		}
	}()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, max+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n > max {
		return fmt.Errorf("download larger than %d bytes", max)
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, wantSHA) {
		return fmt.Errorf("checksum mismatch: got %s", got)
	}
	return os.Rename(part, dst)
}

// Prepare fetches and verifies the signed checksums and returns the expected
// sha256 of assetName. Any trust failure wraps ErrNotInstallable.
func Prepare(ctx context.Context, c *http.Client, rel Release, assetName, sumsName string) (string, error) {
	if len(PublicKey) == 0 {
		return "", fmt.Errorf("%w: no public key", ErrNotInstallable)
	}
	if _, ok := rel.Asset(assetName); !ok {
		return "", fmt.Errorf("release has no asset %s", assetName)
	}
	sa, ok1 := rel.Asset(sumsName)
	ga, ok2 := rel.Asset(sumsName + ".sig")
	if !ok1 || !ok2 {
		return "", fmt.Errorf("%w: missing %s or its signature", ErrNotInstallable, sumsName)
	}
	sums, err := Fetch(ctx, c, sa.URL, 1<<20)
	if err != nil {
		return "", err
	}
	sig, err := Fetch(ctx, c, ga.URL, 1<<10)
	if err != nil {
		return "", err
	}
	if err := VerifySums(sums, sig, PublicKey); err != nil {
		return "", err
	}
	return SumFor(sums, assetName)
}
