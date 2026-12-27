package sharedfile

import (
	"bytes"
	"encoding/json"

	"github.com/alexleyn/csm/core/internal/orderedjson"
	"github.com/alexleyn/csm/core/paths"
)

func encStr(s string) json.RawMessage {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return bytes.TrimRight(b.Bytes(), "\n")
}

func splitEOL(raw []byte) (body, eol []byte) {
	i := len(raw)
	if i > 0 && raw[i-1] == '\n' {
		i--
		if i > 0 && raw[i-1] == '\r' {
			i--
		}
	}
	return raw[:i], raw[i:]
}

// lineSession returns the decoded line and its sessionId if the line is valid
// JSON with a string sessionId contained in ids.
func lineSession(raw []byte, ids map[string]bool) (orderedjson.Object, []byte, bool) {
	body, eol := splitEOL(raw)
	if !bytes.Contains(body, []byte(`"sessionId"`)) {
		return orderedjson.Object{}, nil, false
	}
	o, err := orderedjson.Decode(body)
	if err != nil {
		return o, nil, false
	}
	v, ok := o.Get("sessionId")
	var id string
	if !ok || json.Unmarshal(v, &id) != nil || !ids[id] {
		return o, nil, false
	}
	return o, eol, true
}

// RemoveHistorySessions drops history lines belonging to ids and returns the
// removed lines byte-for-byte (for backup).
func RemoveHistorySessions(path string, ids map[string]bool) ([]byte, error) {
	var removed []byte
	err := GuardedRewrite(path, func(old []byte) ([]byte, error) {
		removed = nil
		var out []byte
		for _, raw := range bytes.SplitAfter(old, []byte("\n")) {
			if len(raw) == 0 {
				continue
			}
			if _, _, ok := lineSession(raw, ids); ok {
				removed = append(removed, raw...)
			} else {
				out = append(out, raw...)
			}
		}
		if len(removed) == 0 {
			return old, nil
		}
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	return removed, nil
}

// RewriteHistoryProject replaces the leading oldRoot of the project field with
// newRoot on lines of the given sessions. Other lines stay byte-identical.
func RewriteHistoryProject(path string, ids map[string]bool, oldRoot, newRoot string) error {
	return GuardedRewrite(path, func(old []byte) ([]byte, error) {
		var out []byte
		for _, raw := range bytes.SplitAfter(old, []byte("\n")) {
			if len(raw) == 0 {
				continue
			}
			out = append(out, rewriteProject(raw, ids, oldRoot, newRoot)...)
		}
		return out, nil
	})
}

// RewriteHistoryProjectExact sets the project field to newRoot on lines of
// the given sessions whose project is the same path as oldRoot
// (paths.SamePathKey); subfolders are left alone. Other lines stay
// byte-identical.
func RewriteHistoryProjectExact(path string, ids map[string]bool, oldRoot, newRoot string) error {
	key := paths.SamePathKey(oldRoot)
	same := map[string]bool{}
	swap := func(p string) (string, bool) {
		hit, ok := same[p]
		if !ok {
			hit = paths.SamePathKey(p) == key
			same[p] = hit
		}
		return newRoot, hit
	}
	return GuardedRewrite(path, func(old []byte) ([]byte, error) {
		var out []byte
		for _, raw := range bytes.SplitAfter(old, []byte("\n")) {
			if len(raw) == 0 {
				continue
			}
			out = append(out, rewriteProjectWith(raw, ids, swap)...)
		}
		return out, nil
	})
}

func rewriteProject(raw []byte, ids map[string]bool, oldRoot, newRoot string) []byte {
	return rewriteProjectWith(raw, ids, func(p string) (string, bool) { return replaceRoot(p, oldRoot, newRoot) })
}

func rewriteProjectWith(raw []byte, ids map[string]bool, swap func(string) (string, bool)) []byte {
	o, eol, ok := lineSession(raw, ids)
	if !ok {
		return raw
	}
	v, ok := o.Get("project")
	var proj string
	if !ok || json.Unmarshal(v, &proj) != nil {
		return raw
	}
	np, ok := swap(proj)
	if !ok {
		return raw
	}
	o.Set("project", encStr(np))
	return append(orderedjson.Encode(o, ""), eol...)
}

// replaceRoot swaps the oldRoot prefix of p for newRoot when p is under oldRoot,
// keeping p's separator style (see paths.SwapPrefix).
func replaceRoot(p, oldRoot, newRoot string) (string, bool) {
	return paths.SwapPrefix(p, oldRoot, newRoot)
}
