# burrow

- The app is the Wails project in `desktop/` (Go backend + Vue frontend). There is no Swift code anymore.
- Build and check through `desktop/Makefile`, e.g. `make -C desktop`, `make -C desktop test`,
  `make -C desktop windows`. It sets PATH (wails), GOOS and the `webkit2_41` tag itself, so don't
  prefix commands with env vars.
- Never quit or relaunch burrow yourself: it hosts the user's live Claude sessions. Ask them to
  quit it and reopen it.
- Commit only when asked; see `CONTRIBUTING.md`.
