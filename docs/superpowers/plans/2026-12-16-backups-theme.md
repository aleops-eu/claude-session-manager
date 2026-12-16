# Backup retention, backup deletion, dark dialogs — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make every GUI dialog follow the dark theme, add a configurable backup retention (GUI + CLI), and let users delete backups (to the OS Trash) from the GUI and the CLI.

**Architecture:** Core gets the retention value in `toolconfig` and a `backup.Delete` that moves backup dirs to the Trash through an injectable mover; CLI and `internal/uiapi` call them; the React frontend adds the setting, the delete flow and dark CSS.

**Tech Stack:** Go 1.27, cobra CLI, Wails v2.13 (repo-local `bin/wails`), React 18 + TS + Vitest.

**Spec:** `docs/superpowers/specs/2026-12-16-backups-theme-design.md` (and the base spec `docs/superpowers/specs/2026-12-12-session-manager-design.md` §8 backups).

## Global Constraints

- Default retention 30 days; `0` = keep forever; negative values are rejected with an error; absent key = 30.
- Deleted backups go to the OS Trash via `core/trash.MoveToTrash`; tests never touch the real Trash, ~/.claude, ~/.claude.json or the real tool folder (inject the mover / use temp dirs).
- Only directories that are valid backups of this tool (manifest loads and `manifest.id == dir name`) may be deleted; an id containing a path separator or `..` is rejected.
- Every visible string is an i18n key in en.json and ru.json (Russian uses formal address).
- Commits end with `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>` (implementers) — do not push.

## Review Focus

1. A restore plan stored for a backup that is then deleted must fail cleanly at Apply (the registry is cleared on delete).
2. Deleting while a backup dir is half-written or has a corrupt manifest: it is skipped, not deleted, and reported.
3. Retention `0` must never prune anything, including on CLI startup.
4. Dark theme: no dialog keeps a hard-coded light background or dark-on-dark text (warn/info blocks, list header, buttons, inputs, tabs).
5. "Delete all" deletes exactly the listed valid backups, not foreign files in the backups dir.

---

### Task 1: Core + CLI — retention setting, backup size, backup deletion

**Files:**
- Modify: `core/toolconfig/toolconfig.go` (+ test)
- Modify: `core/backup/backup.go` (+ `core/backup/backup_test.go`)
- Modify: `cmd/csm/main.go` and the CLI command files (+ `cmd/csm/cli_test.go`)

**Interfaces:**
- Produces:
  - `toolconfig.Config.BackupDays *int \`json:"backupDays,omitempty"\``; `func (c Config) EffectiveBackupDays() int` (nil → 30); `func ValidateBackupDays(n int) error` (n < 0 → error).
  - `backup.Prune(toolDir string, maxAge time.Duration)` unchanged; callers skip it when days == 0.
  - `func Size(toolDir, id string) (int64, error)` — total bytes of the backup dir.
  - `type Mover func(path string) error`; `func Delete(toolDir string, ids []string, move Mover) (deleted []string, err error)` — validates each id (no separators/`..`, manifest loads, `m.ID == id`), moves `backups/<id>` with `move`; continues past failures and returns a joined error naming each failed id.
- CLI: startup prune uses `EffectiveBackupDays()` (skip when 0); new `csm backups rm <id>... [-y]` and `csm backups rm --all [-y]`: without `-y` print what would be deleted (count, total size) and exit with the same "confirmation required" code the other destructive commands use; uses `trash.MoveToTrash` (injectable in tests the same way existing CLI tests inject trash).

- [ ] Step 1: failing tests — toolconfig round-trip with/without backupDays, EffectiveBackupDays default 30, ValidateBackupDays(-1) error; backup.Size of a fixture; Delete moves only valid backups (fake mover records paths), rejects `../x` and `a/b`, skips corrupt manifest and reports it, continues after a mover error; CLI: prune skipped when backupDays=0 (old backup survives), `backups rm --all -y` calls the mover for each valid backup, `backups rm id` without `-y` deletes nothing.
- [ ] Step 2: run, see them fail.
- [ ] Step 3: implement.
- [ ] Step 4: `go test ./... && go vet ./...` and `GOOS=windows go vet ./...` pass.
- [ ] Step 5: commit `feat: backup retention setting and backup deletion (core, CLI)`.

### Task 2: uiapi — sizes, retention in tool config, DeleteBackups

**Files:**
- Modify: `internal/uiapi/backups.go`, `internal/uiapi/settings.go`, `internal/uiapi/service.go`, `internal/uiapi/dto.go` (+ tests)
- Regenerate: `gui/frontend/wailsjs/` (`cd gui && ../bin/wails generate module`; revert unrelated runtime churn)

**Interfaces:**
- Consumes Task 1.
- Produces:
  - `BackupDTO.Size int64 \`json:"size"\``.
  - `func (s *Service) DeleteBackups(ids []string) (DeleteBackupsResult, error)` with `DeleteBackupsResult{Deleted []string \`json:"deleted"\`; Error string \`json:"error"\`}`; uses an injectable mover (default `trash.MoveToTrash`, test hook like `SetTrashForTest`); clears the plan registry afterwards.
  - `SetToolConfig` validates `BackupDays` via `toolconfig.ValidateBackupDays` and returns the error; `New` prunes with `EffectiveBackupDays()` (skip when 0).
  - Size computation runs outside `s.mu` (same pattern as the delete-with-data folder size).
- [ ] Step 1: failing tests — Backups returns sizes; DeleteBackups deletes via fake mover and a previously stored restore plan for that backup now fails at Apply with "plan expired"; SetToolConfig(-1 days) returns error and file unchanged; New with backupDays=0 keeps an old backup.
- [ ] Step 2: run, see them fail. Step 3: implement. Step 4: root `go test ./... && go vet ./...`; regenerate wailsjs; `cd gui && go vet ./...`.
- [ ] Step 5: commit `feat(uiapi): backup sizes, retention setting, DeleteBackups`.

### Task 3: Frontend — dark dialogs, retention field, delete backups

**Files:**
- Modify: `gui/frontend/src/dialogs/dialogs.css`, `gui/frontend/src/settings/settings.css`, `gui/frontend/src/details/details.css` (dark rules via `@media (prefers-color-scheme: dark)` using the table's palette in `gui/frontend/src/table/table.css`)
- Modify: `gui/frontend/src/settings/AppTab.tsx`, `gui/frontend/src/settings/BackupsTab.tsx`, `gui/frontend/src/api.ts`, i18n en/ru (+ `settings.test.tsx`)

**Interfaces:** Consumes Task 2 (`size`, `DeleteBackups`, `backupDays`).

- [ ] Step 1: failing tests — App tab shows "Keep backups, days" with 30 when unset, saves 7 via SetToolConfig({..., backupDays: 7}), shows Go error for -1, hint shows count and total size; Backups tab shows sizes, Delete selected disabled until a row is ticked, confirmation names count and size, confirm calls DeleteBackups with the ticked ids and reloads the list, Delete all passes every listed id, Cancel calls nothing, buttons disabled while deleting; an error from DeleteBackups is shown.
- [ ] Step 2: run, see them fail. Step 3: implement (confirmation uses the existing `Dialog` component; nested-dialog Escape rules already hold).
- [ ] Step 4: dark CSS for every dialog element (backdrop, panel, warn/info, list header/rows, buttons, inputs/selects, tabs, toast). Verify by reading the CSS: no light-only color remains without a dark override.
- [ ] Step 5: `cd gui/frontend && npm test && npm run build`; `cd gui && ../bin/wails build -clean` once; restore `gui/frontend/dist/.gitkeep`.
- [ ] Step 6: commit `feat(gui): dark dialogs, backup retention setting, delete backups`.
