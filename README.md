# burrow

Session manager for Claude Code, for Linux, macOS and Windows. It shows a sidebar of live and past sessions next to real terminal panes. You can resume sessions, split companion shells, and see each session's state from Claude Code hooks.

It is built with [Wails](https://wails.io): a Go backend (`desktop/`) and a Vue frontend (`desktop/frontend/`). Each terminal pane is an [xterm.js](https://xtermjs.org) emulator. The Go side runs the pane's shell on a pseudo-terminal (go-pty: Unix pty, or ConPTY on Windows) and streams it to the frontend over a WebSocket.

To commit and push changes, see `CONTRIBUTING.md`.

## Download

Get the latest build from the **[latest release](https://github.com/mariemat/burrow/releases/latest)**. Pick the file for your system:

| System | File |
|---|---|
| macOS (Intel and Apple Silicon) | `Burrow-<version>-macos-universal.zip` |
| Linux (x86-64) | `Burrow-<version>-linux-amd64.tar.gz` |
| Windows | `Burrow-<version>-windows-amd64-installer.exe` (installer) or `Burrow-<version>-windows-amd64.zip` (portable) |

`SHA256SUMS.txt` on the release lists the checksums. All builds are unsigned.

**macOS with Homebrew:**

```sh
brew tap mariemat/tap
brew trust --cask mariemat/tap/burrow
brew install --cask burrow
```

Without Homebrew, unzip and move `Burrow.app` to Applications. The first time, right-click it and choose Open, or run `xattr -dr com.apple.quarantine Burrow.app`.

**Linux:** needs GTK 3 and WebKit2GTK 4.1 (`sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0`). Unpack the archive and run `./Burrow`; keep `burrow-hook` next to it.

**Windows:** SmartScreen may warn about an unknown publisher. Choose "More info", then "Run anyway".

## Build and run

Requires Go 1.26, Node 22 and Wails v2 (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`). On Linux you also need the GTK 3 and WebKit2GTK dev packages. On Windows you need WebView2, which ships with Windows 10 and 11.

```sh
cd desktop/frontend && npm install && cd ..
make              # builds build/bin/Burrow and build/bin/burrow-hook
build/bin/Burrow
```

| Target | What it does |
|---|---|
| `make` | builds for this OS. Adds `-tags webkit2_41` on Linux when only webkit2gtk 4.1 is installed |
| `make test` | runs the Go tests |
| `make vet` | runs `go vet` |
| `make windows` | runs `go vet` for Windows, then builds `Burrow.exe` and `burrow-hook.exe` |
| `make package-windows` | builds the Windows installer `build/bin/Burrow-amd64-installer.exe`, which includes `burrow-hook.exe`. Needs NSIS (`apt install nsis`) |
| `make frontend` | type-checks and builds the frontend only |
| `make install` | Linux: adds Burrow to the app menu and the dock |

`go build` and `go test` need `frontend/dist` because the app embeds it with `go:embed`. Run `make frontend` or `make` once first.

## Hooks

Menu: Settings > "Install Claude Code Hooks…". This adds entries to `~/.claude/settings.json` that point at the absolute path of `burrow-hook`, and it first saves a timestamped backup of the file. Choose the same item again to remove the hooks. Burrow works without hooks, but it then guesses session state less precisely. If you move the app, reinstall the hooks so they point at the new path.

## Keys

Cmd on macOS, Ctrl elsewhere.

| Keys | Action |
|---|---|
| N | new session |
| P | find a session |
| L | focus the session list |
| Esc | focus the terminal |
| R | rename |
| S | star |
| 1–9 | open a starred session |
| D | split right |
| Shift+D | split down |
| Alt+arrows | move pane focus |
| W | close the focused shell |
| Ctrl+Cmd+S | toggle the sidebar |

## Testing aid

`scripts/seed-isolated.sh` (in `desktop/`) creates a throwaway Claude directory with sample sessions and a stub `claude`, so testing never touches your real data. Load it with `eval "$(scripts/seed-isolated.sh)"`, then start the app.

`BURROW_CONTROL_FILE=/path/ctl` makes the app run each command line appended to that file.

Other environment variables:

| Variable | What it sets |
|---|---|
| `BURROW_CLAUDE_DIR` | the Claude data directory |
| `BURROW_STATE_DIR` | Burrow's own state directory |
| `BURROW_SETTINGS_FILE` | the Claude settings file the hooks are installed into |
| `BURROW_CLAUDE_BIN` | the `claude` binary to run |
| `BURROW_HOOK_BIN` | the `burrow-hook` binary |

## Known limitations

- Each pane accepts only one WebSocket client.
- Closing a pane kills its process.
- Not implemented yet: notifications when a session needs approval, OSC 7, and find in page.
- Not tested on Windows yet. The code passes `go vet` for Windows.
