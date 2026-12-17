# Claude Session Manager

## Updates

- The GUI checks GitHub for a new release and offers it in a banner (Settings → Updates).
- The CLI has `csm update` to install the latest release and `csm update --check`, which exits with code 10 when an update exists. Set `CSM_NO_UPDATE_CHECK=1` to disable the automatic check.
- Releases are verified with an ed25519-signed checksum file before anything is installed.
- `.deb` installs are updated through the package manager.
- On Windows, when a profile is active, "Open" uses cmd instead of Windows Terminal.
