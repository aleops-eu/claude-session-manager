# Claude Session Manager

csm is a session manager for Claude Code. It lists, shows, renames, moves and deletes your Claude Code sessions, resumes them in their project folder, and keeps backups so an operation can be undone. It comes as a desktop app (GUI) and a command-line tool (`csm`); run `csm --help` for the commands.

## Install

Download the GUI or the CLI for your platform from [GitHub Releases](https://github.com/aleops-eu/claude-session-manager/releases).

## Profiles

A profile names a Claude folder (a `CLAUDE_CONFIG_DIR`), so you can switch between several of them.

- GUI: pick a profile from the profile button; add and manage them in Settings → App.
- CLI: `csm profile list | use <name> | add <name> <dir> | rename <old> <new> | rm <name>`; `--profile <name>` uses a profile for one run.
- On Windows, when a profile is active, "Open" uses cmd instead of Windows Terminal.

## Updates

- The GUI checks GitHub for a new release and offers it in a banner (Settings → App → Updates).
- `csm update` installs the latest release (`csm update -y` skips the prompt); `csm update --check` exits with code 10 when an update exists. Set `CSM_NO_UPDATE_CHECK=1` to turn off the CLI's daily check.
- Releases are verified with an ed25519-signed checksum file before anything is installed.
- `.deb` installs are updated through the package manager.
