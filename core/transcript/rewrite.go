package transcript

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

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
	return atomicWrite(path, func(w io.Writer) error {
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		var last [1]byte
		n := int64(0)
		if st, err := in.Stat(); err == nil {
			n = st.Size()
		}
		if _, err := io.Copy(w, in); err != nil {
			return err
		}
		if n > 0 {
			if _, err := in.ReadAt(last[:], n-1); err == nil && last[0] != '\n' {
				if _, err := w.Write([]byte("\n")); err != nil {
					return err
				}
			}
		}
		_, err = w.Write(entry)
		return err
	})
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
	in, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	changed := 0
	oldTrim := strings.TrimRight(oldRoot, `/\`)
	newTrim := strings.TrimRight(newRoot, `/\`)
	if oldTrim == "" { // root dir itself: keep as-is
		oldTrim = oldRoot
		newTrim = newRoot
	}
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
		if json.Unmarshal(v, &cwd) != nil || !paths.IsUnder(cwd, oldRoot) || len(cwd) < len(oldTrim) {
			return raw, false
		}
		o.Set("cwd", encStr(newTrim+cwd[len(oldTrim):]))
		return append(orderedjson.Encode(o, ""), eol...), true
	}

	// Dry scan.
	found := false
	if err := eachLine(in, func(raw []byte) error {
		if _, ok := rewrite(raw); ok {
			found = true
		}
		return nil
	}); err != nil {
		return 0, err
	}
	if !found {
		return 0, nil
	}
	if _, err := in.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	err = atomicWrite(path, func(w io.Writer) error {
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
