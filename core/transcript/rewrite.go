package transcript

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/alexleyn/csm/core/internal/orderedjson"
	"github.com/alexleyn/csm/core/paths"
)

// atomicWrite streams fill's output to a temp file next to path, then renames
// it over path, keeping the original file mode.
func atomicWrite(path string, fill func(w io.Writer) error) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".csm-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(name)
		}
	}()
	bw := bufio.NewWriter(tmp)
	if err := fill(bw); err != nil {
		return err
	}
	if err := bw.Flush(); err != nil {
		return err
	}
	if err := tmp.Chmod(st.Mode().Perm()); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	ok = true
	return nil
}

// AppendCustomTitle appends a custom-title line, leaving existing bytes intact.
func AppendCustomTitle(path, sessionID, title string) error {
	o := orderedjson.Object{}
	o.Set("type", json.RawMessage(`"custom-title"`))
	o.Set("customTitle", encStr(title))
	o.Set("sessionId", encStr(sessionID))
	entry := append(orderedjson.Encode(o, ""), '\n')
	fh, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer fh.Close()
	if st, err := fh.Stat(); err == nil && st.Size() > 0 {
		rd, err := os.Open(path)
		if err != nil {
			return err
		}
		var last [1]byte
		_, rerr := rd.ReadAt(last[:], st.Size()-1)
		rd.Close()
		if rerr == nil && last[0] != '\n' {
			entry = append([]byte{'\n'}, entry...)
		}
	}
	_, err = fh.Write(entry)
	return err
}

func encStr(s string) json.RawMessage {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return bytes.TrimRight(b.Bytes(), "\n")
}

// RewriteCwdPrefix replaces the leading oldRoot of each line's cwd with
// newRoot. Only changed lines are re-encoded; all other bytes are preserved.
func RewriteCwdPrefix(path, oldRoot, newRoot string) (int, error) {
	return rewriteCwd(path, func(cwd string) (string, bool) {
		return paths.SwapPrefix(cwd, oldRoot, newRoot)
	})
}

// RewriteCwdExact sets cwd to newRoot on lines whose cwd is the same path as
// oldRoot (paths.SamePathKey); cwds of subfolders and other folders stay.
// Only changed lines are re-encoded; all other bytes are preserved.
func RewriteCwdExact(path, oldRoot, newRoot string) (int, error) {
	key := paths.SamePathKey(oldRoot)
	same := map[string]bool{}
	return rewriteCwd(path, func(cwd string) (string, bool) {
		hit, ok := same[cwd]
		if !ok {
			hit = paths.SamePathKey(cwd) == key
			same[cwd] = hit
		}
		return newRoot, hit
	})
}

// rewriteCwd replaces each line's cwd with swap(cwd) where swap reports a
// change, writing the file only when some line changes.
func rewriteCwd(path string, swap func(cwd string) (string, bool)) (int, error) {
	changed := 0
	// First pass: decide whether anything changes, to avoid touching the file.
	rewrite := func(raw []byte) ([]byte, bool) {
		body, eol := splitEOL(raw)
		if !bytes.Contains(body, []byte(`"cwd"`)) {
			return raw, false
		}
		o, err := orderedjson.Decode(body)
		if err != nil {
			return raw, false
		}
		v, ok := o.Get("cwd")
		if !ok {
			return raw, false
		}
		var cwd string
		if json.Unmarshal(v, &cwd) != nil {
			return raw, false
		}
		nc, ok := swap(cwd)
		if !ok {
			return raw, false
		}
		o.Set("cwd", encStr(nc))
		return append(orderedjson.Encode(o, ""), eol...), true
	}

	// Dry scan.
	found := false
	in, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	err = eachLine(in, func(raw []byte) error {
		if _, ok := rewrite(raw); ok {
			found = true
		}
		return nil
	})
	in.Close()
	if err != nil {
		return 0, err
	}
	if !found {
		return 0, nil
	}
	err = atomicWrite(path, func(w io.Writer) error {
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		return eachLine(in, func(raw []byte) error {
			out, ok := rewrite(raw)
			if ok {
				changed++
			}
			_, err := w.Write(out)
			return err
		})
	})
	if err != nil {
		return 0, err
	}
	return changed, nil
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

func eachLine(r io.Reader, fn func([]byte) error) error {
	br := bufio.NewReaderSize(r, 1<<20)
	for {
		raw, err := br.ReadBytes('\n')
		if len(raw) > 0 {
			if ferr := fn(raw); ferr != nil {
				return ferr
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}
