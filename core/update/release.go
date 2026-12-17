// Package update looks up GitHub releases and verifies signed downloads.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const repo = "aleops-eu/claude-session-manager"

// apiBase is the GitHub API root; only tests change it.
var apiBase = "https://api.github.com"

// Asset is one downloadable file of a release.
type Asset struct {
	Name, URL string
	Size      int64
}

// Release is the latest published release.
type Release struct {
	Version, PageURL string
	Assets           []Asset
}

// Asset finds an asset by exact name.
func (r Release) Asset(name string) (Asset, bool) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return Asset{}, false
}

// Latest fetches the latest non-draft, non-prerelease release.
func Latest(ctx context.Context, c *http.Client) (Release, error) {
	b, err := Fetch(ctx, c, apiBase+"/repos/"+repo+"/releases/latest", 4<<20)
	if err != nil {
		return Release{}, err
	}
	var raw struct {
		Tag     string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Assets  []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return Release{}, fmt.Errorf("release: %w", err)
	}
	rel := Release{Version: strings.TrimPrefix(raw.Tag, "v"), PageURL: raw.HTMLURL}
	for _, a := range raw.Assets {
		rel.Assets = append(rel.Assets, Asset{Name: a.Name, URL: a.URL, Size: a.Size})
	}
	return rel, nil
}

func readCapped(r io.Reader, max int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("response larger than %d bytes", max)
	}
	return b, nil
}
