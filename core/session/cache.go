package session

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/alexleyn/csm/core/transcript"
)

type cacheEntry struct {
	Size  int64           `json:"size"`
	MTime int64           `json:"mtime"`
	Meta  transcript.Meta `json:"meta"`
}

const cacheVersion = 1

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
