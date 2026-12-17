# Profiles — design

## Why
csm can already point at a non-default Claude folder (Settings → App → Claude
folder), but people with several Claude accounts or config dirs
(`CLAUDE_CONFIG_DIR=~/.claude-work`, …) have to re-pick a folder every time.
Profiles make switching one click, like switching Google accounts.

## Goals
- A profile = a name + a Claude folder. Switch between them from the main
  window header in one click.
- The same profiles in the CLI.
- "Open" (`claude --resume`) must start Claude against the active profile's
  folder (today it ignores a custom folder — bug, fixed here).

## Non-goals
- Per-profile tool settings (language, terminal, backup retention stay global).
- Merged multi-profile session list.
- Creating/initialising Claude folders; a profile only points at one.

## Approaches
One sensible way: store profiles in the tool's own settings.json and treat a
switch exactly like today's Claude-folder change (re-detect, drop session
cache and plans). Alternatives rejected: a profile file per profile (more
files, no gain); keying profiles by path only (users want names).

## Design

**Data (core/toolconfig).** `Config` gains
`Profiles []Profile` (`{Name, ClaudeDir string}`) and `ActiveProfile string`.
- The built-in default profile is implicit: name `""`, shown as
  "Default"/"По умолчанию", folder = `$CLAUDE_CONFIG_DIR` or `~/.claude`
  (today's auto behaviour). It cannot be renamed or removed.
- Names: trimmed, non-empty, ≤ 40 chars, unique case-insensitively, not equal
  to the default's display names. Folder: non-empty absolute path; the same
  folder twice (`paths.SamePathKey`) is rejected. The folder does not have to
  contain sessions yet, but must exist.
- Migration on load: an old non-empty `claudeDir` becomes a profile named after
  the folder's base name (suffix ` 2`, ` 3` on a clash) and is made active;
  `claudeDir` is then dropped on the next save (`omitempty`).
- An `ActiveProfile` naming no profile falls back to the default.
- Removing a profile never touches its folder; removing the active one
  switches to the default.

**Effective folder.**
- GUI: active profile's folder, else `$CLAUDE_CONFIG_DIR`, else `~/.claude`
  (same precedence as today's `claudeDir`).
- CLI: `--profile <name>` > `$CLAUDE_CONFIG_DIR` > active profile > `~/.claude`.
  A shell that sets `CLAUDE_CONFIG_DIR` explicitly wins over the saved choice,
  matching what `claude` itself would use in that shell. (My call.)
  Unknown `--profile` → error, exit 2.

**Launch.** When the effective folder came from a profile (not from the
environment), every launch path sets `CLAUDE_CONFIG_DIR=<folder>` for the
`claude` process: macOS Terminal script, Linux terminal script, Windows
`wt`/`cmd` line, and the custom terminal template's `{cmd}`. Quoting follows
the existing per-platform escaping. Default profile → no variable set.

**GUI.**
- Header switcher (left of the existing header buttons): a pill with the
  active profile's name. Click → dropdown: profiles (check mark on active,
  folder shown dimmed under the name), divider, "Add profile…",
  "Manage profiles…". Selecting one switches immediately and reloads the list.
  With only the default profile the pill still shows, so the feature is
  discoverable.
- Settings → App: the "Claude folder" row is replaced by a "Profiles" list:
  each row name + folder + Rename / Remove; "Add profile" = name field +
  folder picker. "Manage profiles…" opens Settings on this section.
- Switching is serialized with operations by the service lock; a dialog left
  open across a switch fails safely because its plan is cleared (my call —
  no extra "busy" state).
- en + ru strings, formal Russian.

**CLI.**
- Global flag `--profile <name>`.
- `csm profile list` (marks active, shows folder; `--json`),
  `csm profile use <name>` (`default` selects the default),
  `csm profile add <name> <dir>`, `csm profile rename <old> <new>`,
  `csm profile rm <name>`.
- TUI (when it lands) uses the effective folder; no switcher in this work.

**Backups.** All profiles share one backup store. New manifests record
`configDir`. The Backups tab shows which profile (or folder) a backup belongs
to; restoring a backup of another folder is already blocked by the restore
safety check — the message names the profile to switch to.

**Decided after review (my calls).**
- The CLI today ignores the GUI's `claudeDir` (it only reads
  `$CLAUDE_CONFIG_DIR`). After migration the CLI honours the active profile —
  an intended behaviour change: CLI and GUI show the same sessions.
- A profile whose folder later disappears stays in the list; switching to it
  is allowed and shows the same empty list / missing-folder state as a
  missing `CLAUDE_CONFIG_DIR` today. CLI behaves as with a missing
  `CLAUDE_CONFIG_DIR`.
- There is no cross-profile Open: only the active profile's sessions are
  listed, so Open always uses the active folder.

## Left to the builder
Exact component structure, dropdown keyboard handling (must be keyboard- and
Escape-friendly), test layout.
