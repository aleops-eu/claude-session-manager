# Move Session Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Re-home selected sessions to an existing folder (no files on disk move), undoable, in GUI and CLI.

**Architecture:** New `move-session` op in `core/ops` beside the folder move, reusing `backup`, the journal pattern of `moveTx`, `transcript` and `sharedfile` rewriters. uiapi exposes it via the existing plan registry / `Apply`; GUI adds a dialog; CLI adds `csm mv-session`.

**Tech Stack:** Go 1.27, cobra, Wails v2, React 18 + TS + Vitest.

**Spec:** `docs/superpowers/specs/2026-12-27-move-session-design.md`

## Global Constraints
- Op names: `move-session`, restore op `restore-move-session`; backup manifest `Op: "move-session"`.
- Only `cwd` values / history `project` values equal (by `paths.SamePathKey`) to the old root are rewritten to the destination; everything else unchanged.
- Destination must exist and be a directory; project files on disk are never moved, created or deleted. `~/.claude.json` and `projects/<enc>/memory` are not touched.
- Sessions are identified by `session.Session.Key()` where the codebase already does so (copies of one id can exist in different projects).
- Every change is preceded by a backup; failures roll back completed steps.
- UI strings in en and ru (formal Russian). wailsjs bindings committed; regenerate with `(cd gui && ../bin/wails generate module)` and revert unrelated `wailsjs/runtime` churn.
- Tests never touch the real `~/.claude`, `~/.claude.json`, tool folder or Trash (`testfix`, `t.TempDir`, `t.Setenv`). Tests must pass on Windows (no unix-mode asserts, use `filepath`, JSON-escape paths when matching JSON).
- Commit trailer: `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus
- Moving a session whose sibling `<id>/` dir exists — it must travel too, and restore must bring it back.
- A transcript with cwds both equal to the root and in subfolders (`/Users/a/Downloads` and `/Users/a/Downloads/alacritty`): only the first is rewritten.
- Restore after the user continued the session in the new folder: blocked with a clear message, nothing deleted.
- Two selected sessions from different old roots into one destination: both move; history lines of each rewritten from its own old root.
- After the move, `session.Scan` reports the session with `Root == dest` (pickRoot finds the rewritten cwd).

---

### Task 1: core `move-session` op with backup and restore

**Files:**
- Modify: `core/transcript/rewrite.go`, `core/sharedfile/history.go`, `core/backup/backup.go` (manifest field), `core/ops/restore.go`
- Create: `core/ops/movesession.go`, `core/ops/movesession_test.go`, tests for the new rewriters next to existing ones

**Interfaces:**
- Produces:
  - `transcript.RewriteCwdExact(path, oldRoot, newRoot string) (int, error)` — rewrites `cwd` values whose `paths.SamePathKey` equals oldRoot's; preserves line bytes otherwise (same atomic-write approach as `RewriteCwdPrefix`).
  - `sharedfile.RewriteHistoryProjectExact(path string, ids map[string]bool, oldRoot, newRoot string) error` — same guarded-rewrite approach as `RewriteHistoryProject`, exact match only.
  - `backup.Manifest.MoveSession *MoveSessionInfo \`json:"moveSession,omitempty"\``; `type MoveSessionInfo struct{ Dest string; Sessions []MovedSession }`; `type MovedSession struct{ ID, OldRoot string; Files []MovedFile }`; `type MovedFile struct{ From, To string; IsDir bool; Size int64; ModTime time.Time }` (Size/ModTime recorded for the transcript after the move; zero for dirs).
  - `ops.PlanMoveSession(env Env, ids []string, dest string) (Plan, error)` — `Op: "move-session"`, `NewRoot: dest` (abs, cleaned), `Affected` = the selected sessions (Locked), `Blockers` per the spec list.
  - `ops.ApplyMoveSession(env Env, p Plan) (*backup.Manifest, error)` — re-checks blockers, backs up, then per session: mkdir dest project dir, rename transcript and sibling dir, `RewriteCwdExact`, then history rewrite; journaled with undo on failure (`*RollbackError` if undo fails, as in `ApplyMove`).
  - `PlanRestore` handles `m.Op == "move-session"` → plan `Op: "restore-move-session"`; `ApplyRestore` handles it.

- [ ] **Step 1: Write failing tests**
  - `TestRewriteCwdExact`: lines with cwd = root, cwd = root/sub, other dir → only the first changed; non-cwd lines byte-identical.
  - `TestRewriteHistoryProjectExact`: only lines with matching session id AND project == old root change.
  - `TestMoveSession_Basic` (testfix: two sessions in rootA, one moved to existing rootB): transcript now in `projects/<enc(rootB)>/`, the other session untouched, sibling `<id>/` dir moved, rescanned session has `Root == rootB`, history lines rewritten, project files on disk unchanged, backup manifest has op `move-session`.
  - `TestMoveSession_NestedCwdKept`.
  - `TestMoveSession_Blockers`: missing dest, dest is a file, dest == current root, running session, id already in dest project dir.
  - `TestMoveSession_TwoRoots`: sessions from rootA and rootC into rootB.
  - `TestMoveSession_RollbackOnFailure`: inject a failure in the history step (use a package var seam like existing move tests) → transcript back in place, no partial files.
  - `TestRestoreMoveSession`: move then restore → original layout and bytes; restore blocked when the moved transcript changed (append a line) and when the old path is occupied.
- [ ] **Step 2: Run** `go test ./core/...` — Expected: FAIL (undefined).
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./...` and `GOOS=windows go vet ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(ops): move-session — re-home sessions without moving files`

### Task 2: CLI `csm mv-session`

**Files:**
- Create: `cmd/csm/cmd_mvsession.go`, tests in `cmd/csm/mvsession_test.go`
- Modify: `cmd/csm/main.go` (register command), `cmd/csm/cmd_restore.go` only if restore listing needs the op label

**Interfaces:**
- Consumes: `ops.PlanMoveSession`, `ops.ApplyMoveSession`.
- Produces: `csm mv-session <uid>... <folder> [--dry-run]`; uid prefixes resolved like other commands (`resolve`); folder made absolute against cwd; prints the plan (sessions, from → to, blockers, warnings) in the style of `csm mv`; blockers → exit 2; confirmation via the existing `confirm` (non-TTY without `-y` → exit 4); on success prints `Moved N session(s) to <folder>. Backup: <id>`.

- [ ] **Step 1: Write failing tests**: dry-run changes nothing and prints the plan; `-y` moves (transcript in new project dir, `csm list` shows the new root); missing folder → exit 2; non-TTY without `-y` → exit 4; `csm restore <backup>` undoes it.
- [ ] **Step 2: Run** `go test ./cmd/csm` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./...` — PASS.
- [ ] **Step 5: Commit** `feat(cli): csm mv-session`

### Task 3: uiapi + GUI "Move session…"

**Files:**
- Modify: `internal/uiapi/service.go` (`PlanMoveSession`, `Apply` cases `move-session` / `restore-move-session`), its tests; regenerate bindings; `gui/frontend/src/table/RowMenu.tsx`, bulk bar in `SessionTable.tsx`/`Footer.tsx` (wherever bulk actions live), `TableAction` union, `App.tsx` dialog routing, new `gui/frontend/src/dialogs/MoveSessionDialog.tsx`, `i18n/en.json`, `i18n/ru.json`, `settings/BackupsTab.tsx` op label, tests.

**Interfaces:**
- Consumes: Task 1 ops.
- Produces: `func (s *Service) PlanMoveSession(ids []string, dest string) (PlanDTO, error)` stored in the plan registry like `PlanMove`; `Apply` supports `move-session` and `restore-move-session`.

Behaviour: row menu "Move session…" (single) and bulk "Move session…" (selection) open `MoveSessionDialog`: list of sessions, Choose folder (existing dirs only, `chooseDirectory`), re-plans on folder change (same in-flight/stale-plan guard pattern as `MoveDialog`), shows blockers/warnings, Move button disabled while blocked or planning; on success the usual result toast + reload. Rename labels: `menu.move` → "Move project folder…" / «Перенести папку проекта…», `bulk.move` → "Move project folders to…" / «Перенести папки проектов в…», `move.title` → "Move project folder" / «Перенос папки проекта».

New i18n keys (en / ru):
- `menu.moveSession`: "Move session…" / «Перенести сессию…»
- `bulk.moveSession`: "Move sessions…" / «Перенести сессии…»
- `moveSession.title`: "Move session" / «Перенос сессии»
- `moveSession.hint`: "The session will open from the chosen folder. Files on disk are not moved." / «Сессия будет открываться из выбранной папки. Файлы на диске не перемещаются.»
- `moveSession.to`: "Folder" / «Папка»
- `moveSession.confirm`: "Move" / «Перенести»
- `backups.op.move-session`: "Move session" / «Перенос сессии» (match the existing backups op key pattern)

- [ ] **Step 1: Write failing tests**: uiapi `TestPlanMoveSession_Apply` (plan → apply → List shows new root; restore via `PlanRestore` + `Apply`); vitest: menu item opens the dialog; choosing a folder calls `PlanMoveSession(ids, dir)`; blocked plan disables Move; Move calls `Apply` and reloads; bulk action passes all selected ids; renamed labels render.
- [ ] **Step 2: Run** `go test ./internal/uiapi` and `(cd gui/frontend && npx vitest run)` — FAIL.
- [ ] **Step 3: Implement; regenerate bindings.**
- [ ] **Step 4: Run** `go test ./...`, `(cd gui && go vet ./...)`, `(cd gui/frontend && npx vitest run && npx tsc --noEmit)` — PASS.
- [ ] **Step 5: Commit** `feat(gui): Move session`
