# Backup retention, backup deletion, dark dialogs — short design

Approved by the user on 2026-12-16 ("Да").

## Why
Testing v0.2.0-rc.1 the user found: the Settings window (in fact every dialog) stays light in dark mode; backups cannot be removed; the 30-day retention is hidden and fixed.

## Decisions
1. **Dark theme for every dialog** (settings, details, rename, delete, delete-data, move, restore, toast) — follows `prefers-color-scheme` like the table. Bug fix.
2. **Retention setting** in Settings → App: "Keep backups, days", default 30, `0` = keep forever. Stored in the tool's settings.json (`backupDays`, absent = 30). Both GUI and CLI prune with it at startup. Hint next to it: current count and total size of backups.
3. **Delete backups** in Settings → Backups: per-row size and checkbox; "Delete selected" and "Delete all", each with a confirmation naming count and size. Deleted backups go to the OS Trash (consistent with the rest of csm; user accepted the recommendation). CLI: `csm backups rm <id>…` and `csm backups rm --all`, with `-y`.

## Approaches considered
- Delete permanently vs. to Trash → Trash (recoverable; a backup is the last copy of deleted sessions). Cost: space is freed only when the Trash is emptied.
- Retention in Claude Code tab vs. App tab → App tab (it is csm's own data).

## Left to the builder
Exact layout of the hint and buttons; error wording.
