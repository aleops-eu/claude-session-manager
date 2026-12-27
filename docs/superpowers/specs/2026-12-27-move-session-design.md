# Move session — design

## Why
"Move" in csm moves a project folder on disk together with every session
rooted in it. A session started in a broad folder (e.g. `~/Downloads`) cannot
be re-homed: moving `~/Downloads` is refused, and the user does not want to
move the folder anyway — they want *this session* to belong to another,
already existing folder (where its files now live), so that Open /
`claude --resume` work from there.

## Goals
- Re-home one or more selected sessions to an existing folder without
  touching any project files on disk.
- Other sessions of the old folder stay where they are.
- Undoable through the usual backups / Restore.
- GUI and CLI.

## Non-goals
- Moving files on disk (that is the existing project-folder move).
- Moving project memory (`projects/<enc>/memory`) or `~/.claude.json`
  project entries — they belong to the folder, not the session.
- Rewriting paths into subfolders of the old root.

## Approaches
One sensible way: a new operation next to the existing move, reusing its
building blocks (backup, journaled apply, transcript and history rewriters).
Rejected: a mode of the existing folder move — its semantics (everything
under the folder travels) are the opposite.

## Design
**Operation `move-session`** (core/ops), for the selected sessions and an
existing destination folder `dest`:
- Per session: move `projects/<enc(old root)>/<id>.jsonl` and its sibling
  `<id>/` directory (subagents, tool results), if present, into
  `projects/<enc(dest)>/` (created if missing).
- In the moved transcript, `cwd` values equal to the old root (same path key)
  become `dest`; other `cwd` values are left unchanged (history).
- In `history.jsonl`, lines of these session ids whose `project` equals the
  old root become `dest`.
- Blockers: destination missing or not a directory; destination is the
  session's current root; session running; unknown root; unrecognised
  transcript; a file or dir with the same id already in the destination
  project dir.
- Before changing anything: backup of the transcript(s), sibling dirs and
  `history.jsonl` lines touched; the manifest records op `move-session`,
  old root, dest, and per session the new paths and the moved transcript's
  size + mtime after the move.
- Apply is journaled like the folder move: on failure, completed steps are
  undone.

**Restore `restore-move-session`:** blocked if a session is running or its
moved transcript changed since the move (size/mtime differ: the user went on
working in the new place — they can move it back with Move session instead),
or if the old location is occupied. Otherwise remove the moved files, put the
originals back from the backup, and rewrite the history lines back.

**GUI:** row menu gets "Move session…" (ru «Перенести сессию…"); the bulk bar
gets the same for the selection. A dialog shows the sessions, a folder picker
(must exist), blockers and warnings, then applies. The existing "Move…" is
renamed "Move project folder…" («Перенести папку проекта…») and the bulk
"Move to folder…" becomes "Move project folders to…" («Перенести папки
проектов в…»). Backups list shows the op as "Move session" («Перенос
сессии»).

**CLI:** `csm mv-session <id>... <folder>` with `--dry-run` and the global
`-y`; confirmation like other commands; `csm restore` handles it.

## Left to the builder
Dialog layout, exact wording of blockers, test layout.
