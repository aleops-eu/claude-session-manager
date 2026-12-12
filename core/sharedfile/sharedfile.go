// Package sharedfile rewrites files shared with running Claude Code processes
// (history.jsonl, ~/.claude.json) guarded against concurrent writes.
package sharedfile

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

var (
	// ErrConcurrentWrite means the file kept changing under us; it is left untouched.
	ErrConcurrentWrite = errors.New("sharedfile: file changed concurrently, giving up")
	// ErrKeyExists means a rename target key is already present.
	ErrKeyExists = errors.New("sharedfile: target key already exists")
)

const maxAttempts = 5

// rename is os.Rename; a test hook.
var rename = os.Rename

// renameError marks a failed final rename; GuardedRewrite retries it.
type renameError struct{ err error }

func (e *renameError) Error() string { return e.err.Error() }
func (e *renameError) Unwrap() error { return e.err }

type stamp struct {
	size  int64
	mtime time.Time
}

func (a stamp) equal(b stamp) bool { return a.size == b.size && a.mtime.Equal(b.mtime) }

func statStamp(path string) (stamp, fs.FileMode, error) {
	st, err := os.Stat(path)
	if err != nil {
		return stamp{}, 0, err
	}
	return stamp{st.Size(), st.ModTime()}, st.Mode().Perm(), nil
}

// GuardedRewrite reads path, applies transform and replaces the file atomically,
// but only if its size and mtime are unchanged since the read. Otherwise it
// starts over (up to 5 attempts) and finally returns ErrConcurrentWrite. A
// failed final rename (e.g. a transient sharing violation) is retried the same
// way; if it keeps failing its error is returned.
// A missing file is a no-op. If transform returns identical bytes nothing is written.
func GuardedRewrite(path string, transform func(old []byte) ([]byte, error)) error {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved // keep a symlinked file a symlink: rewrite its target
	} else if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else {
		return err
	}
	var renameErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 20 * time.Millisecond)
		}
		before, mode, err := statStamp(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		old, err := os.ReadFile(path)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if mid, _, err := statStamp(path); err != nil || !mid.equal(before) {
			continue
		}
		out, err := transform(old)
		if err != nil {
			return err
		}
		if bytes.Equal(out, old) {
			if now, _, err := statStamp(path); err == nil && now.equal(before) {
				return nil
			}
			continue
		}
		done, err := writeIfUnchanged(path, out, mode, before)
		var re *renameError
		if errors.As(err, &re) {
			renameErr = re.err
			continue
		}
		if err != nil {
			return err
		}
		if done {
			return nil
		}
	}
	if renameErr != nil {
		return renameErr
	}
	return ErrConcurrentWrite
}

func writeIfUnchanged(path string, data []byte, mode fs.FileMode, before stamp) (bool, error) {
	if now, _, err := statStamp(path); err != nil || !now.equal(before) {
		return false, nil
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".csm-*.tmp")
	if err != nil {
		return false, err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(name)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return false, err
	}
	if err := tmp.Chmod(mode); err != nil {
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	// Last check right before the rename.
	if now, _, err := statStamp(path); err != nil || !now.equal(before) {
		return false, nil
	}
	if err := rename(name, path); err != nil {
		return false, &renameError{err}
	}
	ok = true
	return true, nil
}
