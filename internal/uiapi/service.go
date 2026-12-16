package uiapi

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/launch"
	"github.com/alexleyn/csm/core/ops"
	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/session"
	"github.com/alexleyn/csm/core/toolconfig"
)

const backupMaxAge = 30 * 24 * time.Hour

// Service is the GUI's facade over core.
type Service struct {
	toolDir  string
	cfg      paths.Config
	tool     toolconfig.Config
	run      func(launch.Command) error
	goos     string
	lookPath func(string) (string, error)

	mu       sync.Mutex
	sessions []session.Session
	plans    *registry
}

// New reads the tool settings, detects Claude's directory and prunes old backups.
func New(toolDir string, run func(launch.Command) error) (*Service, error) {
	tc, err := toolconfig.Load(toolDir)
	if err != nil {
		return nil, err
	}
	cfg, err := paths.DetectWith(tc.ClaudeDir)
	if err != nil {
		return nil, err
	}
	_ = backup.Prune(toolDir, backupMaxAge)
	return &Service{
		toolDir: toolDir, cfg: cfg, tool: tc, run: run,
		goos: runtime.GOOS, lookPath: exec.LookPath, plans: newRegistry(),
	}, nil
}

func (s *Service) env() ops.Env {
	return ops.Env{Cfg: s.cfg, ToolDir: s.toolDir, Sessions: s.sessions}
}

func (s *Service) rescan() error {
	ss, err := session.Scan(s.cfg, filepath.Join(s.toolDir, "cache"))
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
	res := ListResult{Rows: []Row{}, ConfigDir: s.cfg.ConfigDir}
	res.Home, _ = os.UserHomeDir()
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

func (s *Service) findLocked(id string) (session.Session, bool) {
	for _, ss := range s.sessions {
		if ss.ID == id {
			return ss, true
		}
	}
	return session.Session{}, false
}

// Details returns the long-form metadata of a session from the last scan.
func (s *Service) Details(id string) (Details, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss, ok := s.findLocked(id)
	if !ok {
		return Details{}, fmt.Errorf("session %s not found", id)
	}
	return Details{
		Row: toRow(ss), Cwds: nonNil(ss.Meta.Cwds), Models: nonNil(ss.Meta.Models),
		GitBranch: ss.Meta.GitBranch, Version: ss.Meta.Version, ProjectDir: ss.ProjectDir,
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
func (s *Service) PlanDeleteWithData(ids []string) ([]PlanDTO, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ps, err := ops.PlanDeleteWithDataMany(s.env(), ids)
	if err != nil {
		return nil, err
	}
	out := make([]PlanDTO, 0, len(ps))
	for _, p := range ps {
		d := toPlanDTO(s.plans.put(p), p)
		d.FolderSize = dirSize(p.Root)
		out = append(out, d)
	}
	return out, nil
}

// dirSize sums file sizes under root, ignoring errors.
func dirSize(root string) int64 {
	if root == "" {
		return 0
	}
	var n int64
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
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
	case "restore-delete", "restore-delete-data", "restore-move":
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

func (s *Service) rootOf(id string) (string, error) {
	ss, ok := s.findLocked(id)
	if !ok {
		return "", fmt.Errorf("session %s not found", id)
	}
	if ss.Root == "" {
		return "", errors.New("project folder is unknown")
	}
	if st, err := os.Stat(ss.Root); err != nil || !st.IsDir() {
		return "", fmt.Errorf("project folder %s is missing", ss.Root)
	}
	return ss.Root, nil
}

// Open resumes the session in a terminal at its project folder.
func (s *Service) Open(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	root, err := s.rootOf(id)
	if err != nil {
		return err
	}
	tmpl := s.tool.Terminal
	if s.goos == "linux" && tmpl == "" {
		tmpl = os.Getenv("TERMINAL")
	}
	c, err := launch.TerminalCommand(s.goos, root, id, tmpl, s.lookPath)
	if err != nil {
		return err
	}
	return s.run(c)
}

// Reveal shows the session's project folder in the file manager.
func (s *Service) Reveal(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	root, err := s.rootOf(id)
	if err != nil {
		return err
	}
	return s.run(launch.RevealCommand(s.goos, root))
}
