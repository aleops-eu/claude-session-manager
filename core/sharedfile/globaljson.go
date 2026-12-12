package sharedfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"

	"github.com/alexleyn/csm/core/internal/orderedjson"
)

// RenameProjectKeys renames keys of "projects" located under oldRoot to newRoot,
// preserving key order, unknown fields, 2-space indent and trailing newline.
// If any new key already exists, ErrKeyExists is returned and the file is unchanged.
func RenameProjectKeys(path, oldRoot, newRoot string) ([]string, error) {
	var renamed []string
	err := GuardedRewrite(path, func(old []byte) ([]byte, error) {
		renamed = nil
		top, err := orderedjson.Decode(old)
		if err != nil {
			return nil, err
		}
		raw, ok := top.Get("projects")
		if !ok {
			return old, nil
		}
		projects, err := orderedjson.Decode(raw)
		if err != nil {
			return nil, err
		}
		keys, err := projectKeys(raw)
		if err != nil {
			return nil, err
		}
		have := map[string]bool{}
		for _, k := range keys {
			have[k] = true
		}
		type pair struct{ from, to string }
		var todo []pair
		for _, k := range keys {
			if nk, ok := replaceRoot(k, oldRoot, newRoot); ok && nk != k {
				if have[nk] {
					return nil, ErrKeyExists
				}
				todo = append(todo, pair{k, nk})
			}
		}
		if len(todo) == 0 {
			return old, nil
		}
		for _, p := range todo {
			if err := projects.RenameKey(p.from, p.to); err != nil {
				return nil, err
			}
			renamed = append(renamed, p.to)
		}
		top.Set("projects", json.RawMessage(orderedjson.Encode(projects, "  ")))
		return append(orderedjson.Encode(top, "  "), '\n'), nil
	})
	if err != nil {
		return nil, err
	}
	return renamed, nil
}

// projectKeys lists the keys of a JSON object in document order.
func projectKeys(raw []byte) ([]string, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	var keys []string
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, err
		}
		keys = append(keys, t.(string))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return nil, err
		}
	}
	return keys, nil
}

// VerifyProjectKeys reports whether every key in want is present in "projects".
// A missing file yields false.
func VerifyProjectKeys(path string, want []string) (bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	top, err := orderedjson.Decode(data)
	if err != nil {
		return false, err
	}
	raw, ok := top.Get("projects")
	if !ok {
		return false, nil
	}
	projects, err := orderedjson.Decode(raw)
	if err != nil {
		return false, err
	}
	for _, k := range want {
		if _, ok := projects.Get(k); !ok {
			return false, nil
		}
	}
	return true, nil
}
