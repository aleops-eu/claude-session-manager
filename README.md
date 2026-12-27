# csm

**A simple manager for your Claude Code sessions.**

Every time you talk to Claude Code, it saves the conversation as a session. After a few weeks there are hundreds of them, spread across projects, some for folders you have long since moved or deleted. csm shows them all in one list and lets you tidy them up without editing files by hand.

It comes as a desktop app for macOS, Windows and Linux, and as a command-line tool. The interface is in English and Russian.

> csm is an independent open-source project. It is not made by or affiliated with Anthropic.

## What it does

- **See every session** in one table: name, project folder, model, size, when it was used. Search, sort, and filter to find the ones whose folder is gone or that are running right now.
- **Pick up where you left off.** Open a session and it resumes in a terminal, in the right folder.
- **Rename** sessions so you can find them later.
- **Move a project folder** together with its sessions, so Claude still finds them after the move.
- **Delete** sessions you no longer need, optionally together with the project folder. Folders go to the Trash, never straight to oblivion.
- **Undo.** Every change makes a backup first, and you can restore it. Old backups are cleaned up after 30 days (you can change that).
- **Claude Code settings** that control how long sessions are kept, with a preview of what a cleanup would delete.
- **Profiles.** If you use several Claude folders (for example a work and a personal account), switch between them in one click, the way you switch Google accounts.
- **Updates itself.** When a new version is out, the app offers it; one click and it is installed.

## Install

Download the file for your system from the [Releases page](https://github.com/aleops-eu/claude-session-manager/releases/latest):

| System | Desktop app | Command-line tool |
|---|---|---|
| macOS | `csm-gui_…_macos_universal.dmg` | `csm_…_darwin_arm64.tar.gz` (Apple Silicon) or `…_darwin_amd64.tar.gz` (Intel) |
| Windows | `csm-gui_…_windows_amd64_setup.exe` (or `arm64`) | `csm_…_windows_amd64.zip` |
| Linux | `csm-gui_…_linux_amd64.AppImage` or `.deb` | `csm_…_linux_amd64.tar.gz` |

- **macOS:** open the `.dmg` and drag csm to Applications. The app is signed and notarized by Apple.
- **Windows:** run the installer. It is not code-signed yet, so Windows SmartScreen may warn you the first time: click "More info", then "Run anyway".
- **Linux:** make the AppImage executable (`chmod +x csm-gui_*.AppImage`) and run it, or install the `.deb`.
- **Command-line tool:** unpack the archive and put `csm` somewhere on your `PATH`.

You need [Claude Code](https://docs.claude.com/en/docs/claude-code) installed for "Open" to work. Everything else works on the session files alone.

## Using the command line

```sh
csm list                      # all sessions, newest first
csm list --filter missing     # sessions whose project folder is gone
csm show <id>                 # details of one session
csm open <id>                 # resume it in its project folder
csm rename <id> "New name"
csm mv <id> <new-folder>      # move its project folder; sessions follow
csm mv-session <id> <folder>   # move only the session; project files stay put
csm rm <id>                   # delete a session (a backup is made first)
csm rm <id> --with-data       # …and move its project folder to the Trash
csm restore --list            # see backups
csm restore <backup-id>       # undo
```

You only need the first few characters of a session id. Every command that changes something shows what it will do and asks first; add `--dry-run` to only look, or `-y` to skip the question. `csm --help` lists everything.

### Profiles

```sh
csm profile add work ~/.claude-work   # remember a Claude folder under a name
csm profile use work                  # switch to it
csm profile list
csm --profile work list               # use a profile just for one command
```

In the app, click the profile name at the top of the window.

### Updates

The app checks for a new version once a day and shows a banner when there is one. You can turn this off in Settings → App → Updates.

On the command line:

```sh
csm update           # install the latest version
csm update --check   # only check (exit code 10 means an update is available)
```

Set `CSM_NO_UPDATE_CHECK=1` to stop the daily reminder. If you installed the `.deb`, update it with your package manager.

Updates are only installed if they are signed with the project's key and their checksums match, so a tampered download is rejected.

## Is it safe?

csm edits files Claude Code relies on, so it is careful:

- it backs up everything it changes before changing it;
- it refuses to touch a session that is running right now;
- it moves folders to the Trash instead of deleting them;
- it never sends your data anywhere — the only network request is the update check to GitHub.

## License

[MIT](LICENSE)
