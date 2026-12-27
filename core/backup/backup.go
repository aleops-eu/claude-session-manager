// Package backup copies files Claude owns into <toolDir>/backups/<ID>/ before
// any destructive operation, together with a manifest.json describing them.
package backup

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Entry struct {
	Orig   string `json:"orig"`
	Stored string `json:"stored"` // relative to the backup directory
	IsDir  bool   `json:"isDir"`
}

type MoveInfo struct {
	OldRoot    string   `json:"oldRoot"`
	NewRoot    string   `json:"newRoot"`
	SessionIDs []string `json:"sessionIds"`
}

// MoveSessionInfo describes a move-session: the sessions re-homed to Dest.
type MoveSessionInfo struct {
	Dest     string         `json:"dest"`
	Sessions []MovedSession `json:"sessions"`
}

// MovedSession is one re-homed session and the Claude files that moved.
type MovedSession struct {
	ID      string      `json:"id"`
	OldRoot string      `json:"oldRoot"`
	Files   []MovedFile `json:"files"`
}

// MovedFile is a transcript or sibling dir moved From → To. Size and ModTime
// are those of the transcript after the move (zero for dirs).
type MovedFile struct {
	From    string    `json:"from"`
	To      string    `json:"to"`
	IsDir   bool      `json:"isDir"`
	Size    int64     `json:"size,omitempty"`
	ModTime time.Time `json:"modTime,omitempty"`
}

type Manifest struct {
	ID           string           `json:"id"`
	Op           string           `json:"op"` // delete | delete-data | move | move-session | rename
	Created      time.Time        `json:"created"`
	ConfigDir    string           `json:"configDir,omitempty"` // Claude folder the backup was taken from
	Entries      []Entry          `json:"entries"`
	HistoryLines []byte           `json:"historyLines,omitempty"`
	Move         *MoveInfo        `json:"move,omitempty"`
	MoveSession  *MoveSessionInfo `json:"moveSession,omitempty"`
	TrashedRoot  string           `json:"trashedRoot,omitempty"`
	Warnings     []string         `json:"warnings,omitempty"` // non-fatal issues of a completed operation
	RestoredAt   *time.Time       `json:"restoredAt,omitempty"`
}

const manifestName = "manifest.json"

func backupsDir(toolDir string) string { return filepath.Join(toolDir, "backups") }

var newID = genID

func genID(now time.Time) (string, error) {
	var b [2]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return now.Format("20060102-150405") + "-" + hex.EncodeToString(b[:]), nil
}

// Create copies the existing paths into a new backup and writes its manifest.
// Missing paths are skipped. A top-level symlink is resolved and its target's
// content copied (Entry.Orig keeps the given path). On any error the partial
// backup is removed.
func Create(toolDir, op, configDir string, paths []string) (m *Manifest, err error) {
	now := time.Now()
	if err = os.MkdirAll(backupsDir(toolDir), 0o755); err != nil {
		return nil, err
	}
	var id, dir string
	for attempt := 0; ; attempt++ {
		id, err = newID(now)
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(backupsDir(toolDir), id)
		err = os.Mkdir(dir, 0o755)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrExist) || attempt >= 4 {
			return nil, err
		}
	}
	// dir was created by this call, so it is safe to remove on failure.
	defer func() {
		if err != nil {
			os.RemoveAll(dir)
			m = nil
		}
	}()
	m = &Manifest{ID: id, Op: op, ConfigDir: configDir, Created: now, Entries: []Entry{}}
	n := 0
	for _, p := range paths {
		st, lerr := os.Lstat(p)
		if errors.Is(lerr, fs.ErrNotExist) {
			continue
		}
		if lerr != nil {
			return nil, lerr
		}
		// A top-level symlink (e.g. a symlinked ~/.claude.json) is backed up
		// by content; links inside directory trees stay links. A dangling
		// link is kept as a link.
		src := p
		if st.Mode()&os.ModeSymlink != 0 {
			if r, rerr := filepath.EvalSymlinks(p); rerr == nil {
				if rst, serr := os.Stat(r); serr == nil {
					src, st = r, rst
				}
			}
		}
		n++
		stored := filepath.Join("files", fmt.Sprintf("%04d", n), filepath.Base(p))
		if err := copyTree(src, filepath.Join(dir, stored)); err != nil {
			return nil, err
		}
		m.Entries = append(m.Entries, Entry{Orig: p, Stored: stored, IsDir: st.IsDir()})
	}
	if err := m.Save(toolDir); err != nil {
		return nil, err
	}
	return m, nil
}

func copyTree(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	st, err := os.Lstat(src)
	if err != nil {
		return err
	}
	switch {
	case st.Mode()&os.ModeSymlink != 0:
		t, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(t, dst)
	case st.IsDir():
		if err := os.Mkdir(dst, 0o700); err != nil {
			return err
		}
		ents, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range ents {
			if err := copyTree(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
				return err
			}
		}
		if err := os.Chmod(dst, st.Mode().Perm()); err != nil {
			return err
		}
		return os.Chtimes(dst, st.ModTime(), st.ModTime())
	case st.Mode().IsRegular():
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		if err := out.Close(); err != nil {
			return err
		}
		if err := os.Chmod(dst, st.Mode().Perm()); err != nil {
			return err
		}
		return os.Chtimes(dst, st.ModTime(), st.ModTime())
	default:
		return fmt.Errorf("backup: unsupported file type: %s", src)
	}
}

// Save (over)writes the manifest of an existing backup.
func (m *Manifest) Save(toolDir string) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Join(backupsDir(toolDir), m.ID)
	tmp := filepath.Join(dir, manifestName+".tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dir, manifestName)); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func Load(toolDir, id string) (*Manifest, error) {
	data, err := os.ReadFile(filepath.Join(backupsDir(toolDir), id, manifestName))
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("backup %s: bad manifest: %w", id, err)
	}
	return &m, nil
}

// List returns valid backups, newest first; dirs with a bad manifest are skipped.
func List(toolDir string) ([]Manifest, error) {
	ents, err := os.ReadDir(backupsDir(toolDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Manifest
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		m, err := Load(toolDir, e.Name())
		if err != nil || m.ID != e.Name() {
			continue
		}
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out, nil
}

// Prune removes backups whose valid manifest is older than days days; days <= 0
// keeps everything. Dirs with a missing or corrupt manifest are left untouched.
func Prune(toolDir string, days int) error {
	if days <= 0 {
		return nil
	}
	ents, err := os.ReadDir(backupsDir(toolDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	cutoff := time.Now().AddDate(0, 0, -days)
	var firstErr error
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		m, err := Load(toolDir, e.Name())
		if err != nil || m.ID != e.Name() || !m.Created.Before(cutoff) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(backupsDir(toolDir), e.Name())); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Size returns the total bytes of the files in backup id.
func Size(toolDir, id string) (int64, error) {
	if err := checkID(id); err != nil {
		return 0, err
	}
	var total int64
	err := filepath.WalkDir(filepath.Join(backupsDir(toolDir), id), func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	return total, err
}

func checkID(id string) error {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, `/\:`) || strings.Contains(id, "..") {
		return fmt.Errorf("invalid backup id")
	}
	return nil
}

// Mover disposes of a path (normally by moving it to the OS trash).
type Mover func(path string) error

// Delete moves the given backups out with move. Only directories holding a
// valid manifest whose id matches the directory name are touched. It carries
// on past failures and returns a joined error naming each failed id.
func Delete(toolDir string, ids []string, move Mover) (deleted []string, err error) {
	var errs []error
	for _, id := range ids {
		if e := checkID(id); e != nil {
			errs = append(errs, fmt.Errorf("%q: %w", id, e))
			continue
		}
		m, e := Load(toolDir, id)
		if e != nil {
			errs = append(errs, fmt.Errorf("%s: %w", id, e))
			continue
		}
		if m.ID != id {
			errs = append(errs, fmt.Errorf("%s: manifest id mismatch", id))
			continue
		}
		if e := move(filepath.Join(backupsDir(toolDir), id)); e != nil {
			errs = append(errs, fmt.Errorf("%s: %w", id, e))
			continue
		}
		deleted = append(deleted, id)
	}
	return deleted, errors.Join(errs...)
}
