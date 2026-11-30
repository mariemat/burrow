# Burrow

A session manager for [Claude Code](https://claude.com/claude-code). Burrow keeps all your Claude Code sessions in one window: a sidebar of live and past sessions next to real terminal panes. Resume a session with one click, split companion shells beside it, and see which sessions are working, idle or waiting for you.

Runs on macOS, Linux and Windows.

![Burrow with a live Claude Code session and the session list](docs/screenshots/main.png)

## Features

- **All your sessions in one place.** Live and past sessions, grouped by project, searchable, with star and rename.
- **Real terminals.** Each session runs the real `claude` CLI in a full terminal pane. Nothing is emulated or wrapped.
- **Splits.** Open companion shells to the right or below a session, and move between panes from the keyboard.
- **Session state at a glance.** With the optional Claude Code hooks, the sidebar shows whether a session is working, idle or waiting for approval.
- **Worktree aware.** Closing a session that used a git worktree tells you about uncommitted work before anything is removed.
- **Image paste.** Paste an image from the clipboard into a pane and Claude Code attaches it.

## Install

Burrow needs the [Claude Code](https://claude.com/claude-code) CLI (`claude`) on your `PATH`.

### macOS

With [Homebrew](https://brew.sh):

```sh
brew tap mariemat/tap
brew trust --cask mariemat/tap/burrow
brew install --cask burrow
```

Or download `Burrow-<version>-macos-universal.zip` from the [latest release](https://github.com/mariemat/burrow/releases/latest) (one build for Intel and Apple Silicon), unzip it and move `Burrow.app` to Applications.

The app is not notarized. The first time you open it, right-click it and choose **Open**, or run `xattr -dr com.apple.quarantine /Applications/Burrow.app`. The Homebrew install does this for you.

### Windows

Download `Burrow-<version>-windows-amd64-installer.exe` from the [latest release](https://github.com/mariemat/burrow/releases/latest) and run it. A portable `Burrow-<version>-windows-amd64.zip` is also there. Windows 10 and 11 are supported; the WebView2 runtime they ship with is required.

The app is not signed, so SmartScreen may warn about an unknown publisher. Choose **More info**, then **Run anyway**.

### Linux

On Debian, Ubuntu and derivatives, download `burrow_<version>_amd64.deb` from the [latest release](https://github.com/mariemat/burrow/releases/latest) and install it. apt pulls in GTK and WebKit2GTK for you, and Burrow appears in your application menu:

```sh
sudo apt install ./burrow_<version>_amd64.deb
```

On other distributions, download `Burrow-<version>-linux-amd64.tar.gz`, unpack it and run `./Burrow`. Keep `burrow-hook` in the same folder. You need GTK 3 and WebKit2GTK 4.1 installed.

### Checking a download

Each release has a `SHA256SUMS.txt` with the checksum of every file.

## Using Burrow

- **New session:** the **+ New** button or `N`, then pick a folder. Burrow starts `claude` there.
- **Resume a past session:** click it in the sidebar.
- **Find a session:** `P`. The Live, History and All tabs filter the list.
- **Split:** `D` opens a shell to the right, `Shift+D` below.

![A session with a companion shell split to the right](docs/screenshots/split.png)

The shortcut modifier is `Cmd` on macOS and `Ctrl` elsewhere.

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

### Session state (hooks)

Burrow works without any setup, but it can show more precise session state if Claude Code reports it. Use **Settings → Install Claude Code Hooks…**. This adds entries to `~/.claude/settings.json` that point at the `burrow-hook` program, after saving a timestamped backup of that file. Choose the same item again to remove them. If you move the app, reinstall the hooks so they point at the new path.

## Known limitations

- Closing a pane kills its process.
- Not yet implemented: notifications when a session needs approval, and find in page.
- The macOS and Windows builds are less tested than the Linux one.

## Development

Burrow is a [Wails](https://wails.io) app: a Go backend in `desktop/` and a Vue frontend in `desktop/frontend/`. Each pane is an [xterm.js](https://xtermjs.org) terminal. The Go side runs the pane's shell on a pseudo-terminal (go-pty: Unix pty, or ConPTY on Windows) and streams it to the frontend over a loopback WebSocket protected by a per-run token.

You need Go 1.26, Node 22 and Wails v2:

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@latest
```

On Linux you also need the GTK 3 and WebKit2GTK development packages (`libgtk-3-dev libwebkit2gtk-4.1-dev` on Debian and Ubuntu). On Windows you need WebView2.

```sh
cd desktop/frontend && npm install && cd ..
make                 # builds build/bin/Burrow and build/bin/burrow-hook
build/bin/Burrow
```

| Target | What it does |
|---|---|
| `make` | builds for this OS. Adds `-tags webkit2_41` on Linux when only webkit2gtk 4.1 is installed |
| `make test` | runs the Go tests |
| `make vet` | runs `go vet` |
| `make windows` | runs `go vet` for Windows, then builds `Burrow.exe` and `burrow-hook.exe` |
| `make package-windows` | builds the Windows installer. Needs NSIS (`apt install nsis`) |
| `make frontend` | type-checks and builds the frontend only |
| `make install` | Linux: adds Burrow to the app menu and the dock |

`go build` and `go test` need `frontend/dist`, which the app embeds with `go:embed`. Run `make frontend` or `make` once first.

### Trying it without touching your sessions

`desktop/scripts/seed-isolated.sh` creates a throwaway Claude directory with sample sessions and a stub `claude`, so testing never touches your real data:

```sh
cd desktop
eval "$(scripts/seed-isolated.sh)"
make && build/bin/Burrow
```

These environment variables point Burrow elsewhere:

| Variable | What it sets |
|---|---|
| `BURROW_CLAUDE_DIR` | the Claude data directory |
| `BURROW_STATE_DIR` | Burrow's own state directory |
| `BURROW_SETTINGS_FILE` | the Claude settings file the hooks are installed into |
| `BURROW_CLAUDE_BIN` | the `claude` binary to run |
| `BURROW_HOOK_BIN` | the `burrow-hook` binary |
| `BURROW_CONTROL_FILE` | a file the app watches; each line appended to it runs as a command |

### Releases

Pushing a tag that starts with `v` (for example `v0.2.0`) runs `.github/workflows/release.yml`. It builds macOS, Linux and Windows and publishes a GitHub release with the files and checksums.

### Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).
