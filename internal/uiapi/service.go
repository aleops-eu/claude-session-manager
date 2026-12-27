package uiapi

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/launch"
	"github.com/alexleyn/csm/core/ops"
	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/session"
	"github.com/alexleyn/csm/core/toolconfig"
	"github.com/alexleyn/csm/core/trash"
)

// Service is the GUI's facade over core.
type Service struct {
	toolDir  string
	cfg      paths.Config
	tool     toolconfig.Config
	run      func(launch.Command) error
	goos     string
	lookPath func(string) (string, error)
	openURL  func(string) // set by the GUI; nil in tests that do not need it
	// sizeOf measures a project folder; partial means the walk was cut short.
	sizeOf func(root string) (size int64, partial bool)
	// moveBackup disposes of a backup folder (the OS Trash; faked in tests).
	moveBackup backup.Mover

	toolConfigErr string // set when settings.json was unreadable at startup

	mu       sync.Mutex
	sessions []session.Session
	plans    *registry
}

// New reads the tool settings, detects Claude's directory and prunes old backups.
func New(toolDir string, run func(launch.Command) error) (*Service, error) {
	// A corrupt settings.json must not stop the app from starting: fall back
	// to defaults, report the problem, and let saving Settings overwrite it.
	tc, tcErr := toolconfig.Load(toolDir)
	if tcErr != nil {
		tc = toolconfig.Config{}
	}
	cfg, err := paths.DetectWith(tc.ActiveDir())
	if err != nil {
		return nil, err
	}
	if tcErr == nil { // unknown retention (corrupt settings): never prune
		_ = backup.Prune(toolDir, tc.EffectiveBackupDays())
	}
	svc := &Service{
		toolDir: toolDir, cfg: cfg, tool: tc, run: run,
		moveBackup: trash.MoveToTrash, goos: runtime.GOOS, lookPath: exec.LookPath, plans: newRegistry(),
		sizeOf: func(root string) (int64, bool) { return dirSizeCapped(root, sizeMaxEntries, sizeMaxTime) },
	}
	if tcErr != nil {
		svc.toolConfigErr = tcErr.Error()
	}
	return svc, nil
}

func (s *Service) env() ops.Env {
	return ops.Env{Cfg: s.cfg, ToolDir: s.toolDir, Sessions: s.sessions}
}

func (s *Service) rescan() error {
	ss, err := session.Scan(s.cfg, session.FolderCacheDir(filepath.Join(s.toolDir, "cache"), s.cfg))
	if err != nil {
		return err
	}
	s.sessions = ss
	return nil
}

// List rescans and returns every session with totals.
func (s *Service) List() ListResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncToolLocked()
	res := ListResult{Rows: []Row{}, ConfigDir: s.cfg.ConfigDir}
	res.Home, _ = os.UserHomeDir()
	res.ToolConfigError = s.toolConfigErr
	if err := s.rescan(); err != nil {
		res.Error = err.Error()
		return res
	}
	for _, ss := range s.sessions {
		res.Rows = append(res.Rows, toRow(ss))
		res.TotalSize += ss.Size
		if ss.RootMissing {
			res.Missing++
		}
		if ss.Running {
			res.Running++
		}
	}
	res.Total = len(res.Rows)
	return res
}

// findLocked resolves a row Key (or an id only one session has).
func (s *Service) findLocked(key string) (session.Session, error) {
	return session.Find(s.sessions, key)
}

// Details returns the long-form metadata of a session from the last scan.
func (s *Service) Details(id string) (Details, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss, err := s.findLocked(id)
	if err != nil {
		return Details{}, err
	}
	return Details{
		Row: toRow(ss), Cwds: nonNil(ss.Meta.Cwds), Models: nonNil(ss.Meta.Models),
		GitBranch: ss.Meta.GitBranch, Version: ss.Meta.Version, ProjectDir: ss.ProjectDir,
		RemoteURL: ss.Meta.RemoteURL,
	}, nil
}

func nonNil(a []string) []string {
	if a == nil {
		return []string{}
	}
	return a
}

// PlanRename plans renaming a session.
func (s *Service) PlanRename(id, name string) (PlanDTO, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := ops.PlanRename(s.env(), id, name)
	if err != nil {
		return PlanDTO{}, err
	}
	return toPlanDTO(s.plans.put(p), p), nil
}

// PlanDelete plans deleting sessions from Claude's storage.
func (s *Service) PlanDelete(ids []string) (PlanDTO, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := ops.PlanDelete(s.env(), ids)
	if err != nil {
		return PlanDTO{}, err
	}
	return toPlanDTO(s.plans.put(p), p), nil
}

// PlanDeleteWithData plans trashing project folders and deleting their sessions.
// Folder sizes are measured after the lock is released and the walk is capped,
// so a huge or blocked folder (for example a home directory) cannot freeze the app.
func (s *Service) PlanDeleteWithData(ids []string) ([]PlanDTO, error) {
	s.mu.Lock()
	ps, err := ops.PlanDeleteWithDataMany(s.env(), ids)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	out := make([]PlanDTO, 0, len(ps))
	for _, p := range ps {
		out = append(out, toPlanDTO(s.plans.put(p), p))
	}
	sizeOf := s.sizeOf
	s.mu.Unlock()
	for i, p := range ps {
		if len(p.Blockers) > 0 {
			continue
		}
		out[i].FolderSize, out[i].FolderSizePartial = sizeOf(p.Root)
	}
	return out, nil
}

const (
	sizeMaxEntries = 200_000
	sizeMaxTime    = 2 * time.Second
)

// dirSizeCapped sums file sizes under root, ignoring errors. It stops after
// maxEntries entries or when timeout elapses and then reports partial=true,
// meaning the size is a lower bound.
func dirSizeCapped(root string, maxEntries int, timeout time.Duration) (n int64, partial bool) {
	if root == "" {
		return 0, false
	}
	deadline := time.Now().Add(timeout)
	seen := 0
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		seen++
		if seen > maxEntries || !time.Now().Before(deadline) {
			partial = true
			return fs.SkipAll
		}
		if !d.IsDir() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n, partial
}

// PlanMove plans moving a session's project folder to newRoot.
func (s *Service) PlanMove(id, newRoot string) (PlanDTO, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := ops.PlanMove(s.env(), id, newRoot)
	if err != nil {
		return PlanDTO{}, err
	}
	return toPlanDTO(s.plans.put(p), p), nil
}

// PlanMoveInto plans moving the selected sessions' projects into parent.
func (s *Service) PlanMoveInto(ids []string, parent string) ([]PlanDTO, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ps, err := ops.PlanMoveInto(s.env(), ids, parent)
	if err != nil {
		return nil, err
	}
	out := make([]PlanDTO, 0, len(ps))
	for _, p := range ps {
		out = append(out, toPlanDTO(s.plans.put(p), p))
	}
	return out, nil
}

// PlanMoveSession plans re-homing the selected sessions to the existing
// folder dest without moving any project files.
func (s *Service) PlanMoveSession(ids []string, dest string) (PlanDTO, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := ops.PlanMoveSession(s.env(), ids, dest)
	if err != nil {
		return PlanDTO{}, err
	}
	return toPlanDTO(s.plans.put(p), p), nil
}

// Apply runs a stored plan once; the plan is dropped before it executes.
func (s *Service) Apply(r ApplyRequest) ApplyResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.plans.take(r.PlanID)
	if !ok {
		return ApplyResult{Error: "plan expired, please retry"}
	}
	env := s.env()
	consent := ops.Consent{Sessions: map[string]bool{}, IncludeMemory: r.IncludeMemory}
	for _, id := range r.Consented {
		consent.Sessions[id] = true
	}
	res := ApplyResult{Warnings: append([]string{}, p.Warnings...)}
	var m *backup.Manifest
	var err error
	switch p.Op {
	case "rename":
		err = ops.ApplyRename(env, p, r.Name)
	case "delete":
		m, err = ops.ApplyDelete(env, p, consent)
	case "delete-data":
		m, err = ops.ApplyDeleteWithData(env, p, consent)
	case "move":
		m, err = ops.ApplyMove(env, p, consent)
	case "move-session":
		m, err = ops.ApplyMoveSession(env, p)
	case "restore-delete", "restore-delete-data", "restore-move", "restore-move-session":
		err = ops.ApplyRestore(env, p, consent)
	default:
		err = fmt.Errorf("unsupported operation %q", p.Op)
	}
	if m != nil {
		res.BackupID = m.ID
		res.Warnings = append(res.Warnings, m.Warnings...)
	}
	if err != nil {
		res.Error = err.Error() // a RollbackError's text names the backup
		res.Blocked = errors.Is(err, ops.ErrBlocked)
	}
	_ = s.rescan()
	return res
}

func (s *Service) rootOf(key string) (session.Session, error) {
	ss, err := s.findLocked(key)
	if err != nil {
		return ss, err
	}
	if ss.Root == "" {
		return ss, errors.New("project folder is unknown")
	}
	if st, err := os.Stat(ss.Root); err != nil || !st.IsDir() {
		return ss, fmt.Errorf("project folder %s is missing", ss.Root)
	}
	return ss, nil
}

// Open resumes the session in a terminal at its project folder.
func (s *Service) Open(id string) error {
	return s.open(id, launch.TerminalCommand)
}

// OpenRemote resumes the session with Remote Control turned on, so it can be
// continued from claude.ai or the Claude app.
func (s *Service) OpenRemote(id string) error {
	return s.open(id, launch.TerminalCommandRemote)
}

type terminalFunc func(goos, dir, sessionID, template, configDir string, lookPath func(string) (string, error)) (launch.Command, error)

func (s *Service) open(id string, build terminalFunc) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss, err := s.rootOf(id)
	if err != nil {
		return err
	}
	tmpl := s.tool.Terminal
	if s.goos == "linux" && tmpl == "" {
		tmpl = os.Getenv("TERMINAL")
	}
	cfgDir := ""
	if s.cfg.Explicit {
		cfgDir = s.cfg.ConfigDir
	}
	c, err := build(s.goos, ss.Root, ss.ID, tmpl, cfgDir, s.lookPath)
	if err != nil {
		return err
	}
	return s.run(c)
}

// SetURLOpener sets how s opens links in the browser. It is a function, not a
// method, so the GUI does not expose it to the frontend.
func SetURLOpener(s *Service, open func(string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.openURL = open
}

// OpenRemoteLink opens the session's Remote Control page on claude.ai, as
// recorded in its transcript. The URL never comes from the caller.
func (s *Service) OpenRemoteLink(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss, err := s.findLocked(id)
	if err != nil {
		return err
	}
	u := ss.Meta.RemoteURL
	if !strings.HasPrefix(u, "https://claude.ai/") {
		return errors.New("this session has no Remote Control link")
	}
	if s.openURL == nil {
		return errors.New("cannot open links here")
	}
	s.openURL(u)
	return nil
}

// Reveal shows the session's project folder in the file manager.
func (s *Service) Reveal(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss, err := s.rootOf(id)
	if err != nil {
		return err
	}
	return s.run(launch.RevealCommand(s.goos, ss.Root))
}
