package session

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/transcript"
)

// FolderCacheDir returns the scan cache directory for cfg's Claude folder
// under base, so switching folders doesn't evict each other's cache. An empty
// base gives "" (cache disabled).
func FolderCacheDir(base string, cfg paths.Config) string {
	if base == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(paths.SamePathKey(cfg.ConfigDir)))
	return filepath.Join(base, hex.EncodeToString(sum[:])[:16])
}

type cacheEntry struct {
	Size  int64           `json:"size"`
	MTime int64           `json:"mtime"`
	Meta  transcript.Meta `json:"meta"`
}

const cacheVersion = 2 // 2: Remote Control session in Meta

type cacheFile struct {
	Version int                   `json:"version"`
	Files   map[string]cacheEntry `json:"files"`
}

// loadCache returns the cache; a missing or corrupt file yields an empty one.
func loadCache(dir string) map[string]cacheEntry {
	if dir == "" {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(dir, "scan.json"))
	if err != nil {
		return nil
	}
	var cf cacheFile
	if json.Unmarshal(b, &cf) != nil || cf.Version != cacheVersion {
		return nil
	}
	return cf.Files
}

// saveCache writes atomically (temp + rename); errors are ignored on purpose.
func saveCache(dir string, files map[string]cacheEntry) {
	if dir == "" {
		return
	}
	b, err := json.Marshal(cacheFile{Version: cacheVersion, Files: files})
	if err != nil || os.MkdirAll(dir, 0o755) != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, "scan-*.tmp")
	if err != nil {
		return
	}
	_, werr := tmp.Write(b)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), filepath.Join(dir, "scan.json")) != nil {
		os.Remove(tmp.Name())
	}
}
