# burrow

Native macOS session manager for Claude Code: a sidebar of live and past sessions next to real Ghostty terminal surfaces (resume, split companion shells, hook-driven state, approval notifications). See `SPEC.md`.

To commit and push changes, see `CONTRIBUTING.md`.

## Build and run

Requires macOS 14+, Command Line Tools with Swift 6 (no Xcode needed).

```sh
make                         # release build of build/burrow.app (`make debug` for debug, `make run` to also open it)
open build/burrow.app
```

Use `make` rather than `swift build`: only the bundle script refreshes `build/burrow.app`, which is what the Dock icon launches.

`bundle.sh` fetches the pinned GhosttyKit.xcframework into `vendor/` (sha256 verified, gitignored), builds, assembles `build/burrow.app` (icon, Info.plist, `burrow-hook` in `Contents/MacOS`), and codesigns it with the local dev identity `burrow-dev` (create once with `scripts/make-dev-cert.sh`; a stable signature keeps macOS privacy approvals across rebuilds). **Dev only**: for any build you distribute, set `BURROW_SIGN_IDENTITY` to a real identity (e.g. Developer ID). `swift test` runs the BurrowCore tests.

## CLI: import cmux names

Workspace names you give in cmux live only in cmux; Claude Code sessions there keep auto names like `empty-96`. `burrow import-cmux-names` copies each cmux workspace name onto the Claude session running in it, using the same transcript record `/rename` writes. Details: [docs/cmux-import.md](docs/cmux-import.md).

```sh
scripts/bundle.sh && scripts/install-cli.sh   # links ~/.local/bin/burrow
burrow import-cmux-names --dry-run            # preview first
burrow import-cmux-names                      # shows the plan, asks y/N
```

## Hooks

Menu: Session > "Install Claude Code hooks". Adds entries to `~/.claude/settings.json` (timestamped backup first) pointing at the absolute path of the bundled `burrow-hook`. Run it again to remove. Without hooks burrow still works but state is inferred coarsely. Measured warm latency of `burrow-hook`: about 21 ms median, versus about 17 ms for `/usr/bin/true` (process spawn floor), so no rewrite was needed. Move the app, then reinstall hooks to refresh the path.

## Keys

⌘N new session, ⌘P search, ↑/↓/Enter navigate, ⌘1-9 starred, ⌘S star, ⌘R rename, ⌘D / ⌘⇧D split right/down, ⌘⌥arrows move pane focus, ⌘W close focused shell. Optional extra Ghostty config: `~/.config/burrow/ghostty.conf`.

## Testing aid

`BURROW_CONTROL_FILE=/path/ctl` makes the app execute one command per line appended to that file (results in `ctl.out`): `new open select splitright splitdown closeshell focus type enter keys keycmd search scope group star rename import state rows quit`. Other env: `BURROW_CLAUDE_DIR`, `BURROW_STATE_DIR`, `BURROW_SETTINGS_FILE`, `BURROW_NO_ACTIVATE`.

## Known limitations

- Panes start a login shell and type `claude --resume ID` (not `exec`), so a pane stays a shell after claude exits.
- Quitting burrow (with a modal sheet open, quit may need the sheet dismissed) can leave claude processes running; they show as live elsewhere and are moved back on open. Layouts are restored when a session is reopened.
- Import-from-elsewhere terminates the old process (SIGTERM) and resumes in a new pane; unsent input there is lost.
- Dev builds are signed with a self-signed `burrow-dev` identity (not distributable); notifications need the app to have been granted permission on first launch.
- No tabs/multiple windows; no drag-reordering of panes; text selection/IME follow Ghostty defaults, lightly tested.
