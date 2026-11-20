# Embedding libghostty (GhosttyKit) in burrow

Verified 2026-11-16 by reading the sources. API references are to **manaflow-ai/ghostty @ ef4f1570d62117ebc51e3b0f07ad4f34032267b6**, which is the commit cmux main pins, and whose prebuilt xcframework we use. Its `include/ghostty.h` is byte-identical to the header in the extracted xcframework (diffed). Upstream `ghostty-org/ghostty` main (1.4.1-dev) has a different header, so do not code against it. cmux itself was at b28b99a. "UNVERIFIED" marks things I did not test.

## 1. Getting GhosttyKit (primary path: prebuilt, no Xcode, no zig)
- cmux's `scripts/ensure-ghosttykit.sh` downloads the prebuilt `GhosttyKit.xcframework.tar.gz` from
  `https://github.com/manaflow-ai/ghostty/releases/download/xcframework-<ghostty-sha>-<build-key>/GhosttyKit.xcframework.tar.gz`.
  The tarball's sha256 is pinned in cmux's `scripts/ghosttykit-checksums.txt`.
- burrow should do the same: a `scripts/fetch-ghosttykit.sh` with the URL and SHA-256 hard-coded (the coordinator already verified `ae38ade4...6c024` for ef4f157). It should `curl`, `shasum -a 256 -c`, extract to `Vendor/GhosttyKit.xcframework` (gitignored), and then run `xcrun ranlib` on the `.a`. cmux does that ranlib step "because Xcode 26 can fail to resolve symbols until the index is refreshed". UNVERIFIED whether it matters for SwiftPM with CLT.
- **Contents** of the xcframework: `macos-arm64_x86_64/ghostty-internal.a` plus `Headers/{ghostty.h,module.modulemap}` (also iOS slices; ignore them).
- **Metal shaders are precompiled into the `.a`** (`src/renderer/metal/shaders.zig` does `@embedFile("ghostty_metallib")`). The consumer needs no Metal toolchain and no `.metal` files.
- **Link**: a SwiftPM `.binaryTarget(path:)` plus linker settings for Metal, MetalKit, QuartzCore, Carbon, AppKit, IOSurface, CoreText, and `c++` (the coordinator's smoke test confirmed this builds with only the CLT). `import GhosttyKit` works through the modulemap.
- **Fallback: build from source.** The pinned fork needs **Zig 0.16.0** (its `build.zig.zon`). Upstream main needs 0.17.1, so brew's zig will NOT match the fork pin. You also need Xcode 26 and the Metal toolchain.
  `cd ghostty && zig build -Demit-macos-app=false -Demit-xcframework=true -Dxcframework-target=universal -Doptimize=ReleaseFast -Dsentry=false -Di18n=false`
  Output: `ghostty/macos/GhosttyKit.xcframework`. UNVERIFIED: whether 0.16.0 builds at this commit on this machine.
- **cmux structure**: `ghostty` is a submodule of the fork. The project is a plain checked-in `cmux.xcodeproj` (no xcodegen or tuist), with local SwiftPM packages under `Packages/macOS/*`. Deployment target 14.0. burrow (SwiftPM plus a script-made .app) does not need any of that.
- **The fork carries cmux-specific API additions**: `io_mode`/`io_write_cb`/`pty_tee_cb` on the surface config, `ghostty_surface_text_input`, `tmux_control_cb`, and more (`docs/ghostty-fork.md`). Ignore them, but always initialize structs through `ghostty_surface_config_new()` and fill in every field of `ghostty_runtime_config_s`.

## 2. Resources that Xcode/zig normally package (the main SwiftPM gotcha)
The xcframework contains only the library. Ghostty's app bundle also ships files that `zig build` installs to `zig-out/share`. Without them nothing crashes, but you lose some functionality.
- **Resources dir lookup** (`src/os/resourcesdir.zig`): the `GHOSTTY_RESOURCES_DIR` env var if set (release builds), else it walks up from the executable looking for `Contents/Resources/terminfo/78/xterm-ghostty`, and then uses `Contents/Resources/ghostty`. cmux's `scripts/build-app-bundled-resources.sh` copies these in.
- **Without a resources dir**: `src/termio/Exec.zig` logs "terminfo not found" and uses `TERM=xterm-256color`, `COLORTERM=truecolor`, and **no shell integration** (no cwd/title tracking from the shell). That is acceptable for burrow, since claude runs inside. UNVERIFIED but likely fine.
- **If you want the full experience**, bundle `Contents/Resources/ghostty/{shell-integration,themes}` and `Contents/Resources/terminfo/78/xterm-ghostty`.
  - `shell-integration` is plain files in the repo (`src/shell-integration/{bash,zsh,fish,elvish,nushell}`).
  - `themes` and the compiled terminfo are `zig build` outputs. The simplest source is an installed `/Applications/Ghostty.app/Contents/Resources` (MIT-licensed upstream). cmux keeps a checked-in copy at `Resources/ghostty/{terminfo,themes}`, but that sits in a GPL repo, so take it from upstream instead.
- **Config**: `ghostty_config_load_default_files` reads the user's `~/.config/ghostty/config` (and the Application Support path). For a predictable app, create your own config with `ghostty_config_load_file`, or `ghostty_config_load_string` (a fork API; check the header).

## 3. App bundle without Xcode
- Hand-assemble `burrow.app/Contents/{MacOS/burrow,Resources,Info.plist}`. Info.plist: `CFBundleExecutable`, `CFBundleIdentifier`, `LSMinimumSystemVersion`, `NSHighResolutionCapable=true`, and `NSPrincipalClass=NSApplication`. Copy `swift build -c release` output into `MacOS/`. For the icon use a prebuilt `.icns` (`iconutil` ships with macOS). Asset catalogs need `actool`, which is Xcode-only, so avoid them.
- `codesign --force --sign - --options runtime burrow.app` is enough for local use (ad-hoc). Notarization needs a Developer ID. UNVERIFIED whether notarytool is present with CLT only.
- **No sandbox**: do not add `com.apple.security.app-sandbox`. Ghostty's own `Ghostty.entitlements` has none. burrow spawns ptys and reads `~/.claude`.
- When running unbundled (`swift run`), the resources dir lookup finds nothing and the app gets no proper activation policy. Call `NSApp.setActivationPolicy(.regular)` and expect rough edges. Prefer launching the assembled .app.

## 4. Minimal embedding API (`include/ghostty.h`, fork @ ef4f157)
Read **ghostty's own macOS app** in the fork, `macos/Sources/Ghostty/*.swift`, since it is the smallest correct reference (line numbers drift, so search by name). cmux's equivalents are `Sources/GhosttyTerminalView.swift` and `Packages/macOS/CmuxTerminalCore/.../Interop/GhosttyRuntimeCInterop.swift`.

| Need | API | Reference |
|---|---|---|
| Init | `ghostty_init(argc, argv)` once, first | `macos/Sources/App/macOS/main.swift` |
| Config | `ghostty_config_new`, `_load_default_files` (or `_load_file`), `_finalize` | `Ghostty.Config.swift` |
| App | `ghostty_runtime_config_s{userdata, supports_selection_clipboard, wakeup_cb, action_cb, read_clipboard_cb, confirm_read_clipboard_cb, write_clipboard_cb, close_surface_cb, tmux_control_cb}`, then `ghostty_app_new`. **The fork's struct has the extra `tmux_control_cb`.** | `Ghostty.App.swift` (init) |
| Loop | `wakeup_cb` fires on any thread. Hop to main and call `ghostty_app_tick`. Call `ghostty_app_set_focus` on app activate/deactivate. | `Ghostty.App.swift` (`wakeup`, `appTick`) |
| Surface | `surface_cfg = ghostty_surface_config_new()`. Set `platform_tag = GHOSTTY_PLATFORM_MACOS`, `platform.macos.nsview = Unmanaged.passUnretained(view).toOpaque()`, `userdata`, `scale_factor`, then `ghostty_surface_new(app,&cfg)`. Ghostty attaches its own Metal layer to the view. | `Surface View/SurfaceView_AppKit.swift` (init), `SurfaceView.swift` (SurfaceConfiguration) |
| cwd / command | `working_directory`, `command`, `initial_input`, `env_vars`, `wait_after_command` on the surface config (see notes) | `src/apprt/embedded.zig` |
| Size / scale | `ghostty_surface_set_size(w_px,h_px)` from `sizeDidChange`. `ghostty_surface_set_content_scale(x,y)` plus `layer.contentsScale` in `viewDidChangeBackingProperties`. `ghostty_surface_set_display_id`. | `SurfaceView_AppKit.swift` |
| Focus / hidden | `ghostty_surface_set_focus`, `ghostty_surface_set_occlusion` | same |
| Keyboard | NSEvent -> `ghostty_input_key_s` -> `ghostty_surface_key` (returns whether it was consumed). Route keyDown through `interpretKeyEvents`. Also `performKeyEquivalent` and `keyUp`/`flagsChanged`. | `SurfaceView_AppKit.swift` (`keyDown`), `NSEvent+Extension.swift` |
| IME | The view implements `NSTextInputClient`: `setMarkedText` -> `ghostty_surface_preedit`. `insertText` -> `ghostty_surface_text`. `firstRect` -> `ghostty_surface_ime_point`. | `extension Ghostty.SurfaceView: NSTextInputClient` |
| Mouse | `ghostty_surface_mouse_button/_pos/_scroll/_pressure` | `SurfaceView_AppKit.swift` |
| Clipboard | `read_clipboard_cb` must complete via `ghostty_surface_complete_clipboard_request`. `write_clipboard_cb` writes to NSPasteboard. Paste with `ghostty_surface_binding_action(s, "paste_from_clipboard", len)`. The fork has no `ghostty_surface_paste_text`. | `Ghostty.App.swift` (`readClipboard`, `writeClipboard`), `SurfaceView_AppKit.swift` (`paste`) |
| Title / pwd | `action_cb` with `GHOSTTY_ACTION_SET_TITLE` and `GHOSTTY_ACTION_PWD` (target = surface; map `target.target.surface` back to your view via its userdata) | `Ghostty.App.swift` (action switch) |
| Child exit | `close_surface_cb(userdata, processAlive)`. The `GHOSTTY_ACTION_SHOW_CHILD_EXITED` action. Poll `ghostty_surface_process_exited`. See the notes. | `Ghostty.App.swift` (`closeSurface`, `showChildExited`), `src/Surface.zig` (`childExited`) |
| Teardown | `ghostty_surface_free` on close. Free surfaces before `ghostty_app_free`. | `Ghostty.Surface.swift` |
| Extras | `GHOSTTY_ACTION_{COMMAND_FINISHED,RING_BELL,DESKTOP_NOTIFICATION,PROGRESS_REPORT}` | `Ghostty.App.swift` |

Notes on the table.
- **`command` runs via `/bin/sh -c`** (`embedded.zig` says so), so quote the session id (`claude --resume 'UUID'`). Setting `command` also **forces `wait-after-command = true`**: when the process exits, the pane stays ("process exited, press a key") and `close_surface_cb` only fires after a keypress.
- **Plain login shell**: leave `command` nil (Ghostty uses the user's shell).
- **Resume pattern**: start the login shell and set `initial_input = "claude --resume <id>\n"`. When claude quits you land in the shell, which is probably better than a dead pane. If you want the pane to close on exit, use `exec claude --resume <id>\n`. UNVERIFIED whether `initial_input` is robust against slow shell startup.
- **Child-exit signals**:
  - `close_surface_cb` fires when the surface wants to close, for example after the shell exits with wait-after-command off.
  - `SHOW_CHILD_EXITED` only fires for abnormal quick exits (runtime <= `abnormal-command-exit-runtime`).
  - Polling `ghostty_surface_process_exited` is the reliable fallback.
  - burrow's `~/.claude/sessions/<pid>.json` and hooks already tell you when claude itself ended.

## 5. Splits
- **Ghostty's own**: `macos/Sources/Features/Splits/SplitTree.swift` (about 1.4k lines, an immutable value-type tree with zoom, resize, equalize, and focus navigation), `SplitView.swift`, `SplitView.Divider.swift`, `TerminalSplitTreeView.swift` (SwiftUI, holding `Ghostty.SurfaceView`s).
- **cmux**: uses Bonsplit (`vendor/bonsplit`, MIT, a fork of almonk/bonsplit) for tabs and splits, with its own `CmuxPanes` and `CmuxWorkspaces` packages on top. It is overkill for burrow.
- **Recommendation**: use a small model of your own, or copy and trim ghostty's `SplitTree`. Have `Session { claude: SurfaceView, right: [SurfaceView], bottom: [SurfaceView] }` laid out with `NSSplitView`.
  - **The model owns the SurfaceViews, keyed by sessionId.** The detail area hosts the selected session's container NSView, and switching sessions only swaps container views.
  - Do not let SwiftUI identity own a SurfaceView. Wrap it with `NSViewRepresentable` returning the existing instance, or use pure AppKit for the detail area.
  - On switch, call `set_occlusion(true)` plus `set_focus(false)` on the outgoing session's surfaces and the reverse on the incoming ones.
  - The host owns the layout. Do not rely on `ghostty_surface_split`, which emits `GHOSTTY_ACTION_NEW_SPLIT` for the host to handle anyway.

## 6. Licenses
- **Ghostty and the manaflow fork: MIT**. You may copy from `macos/Sources/**`. Keep the copyright notice (Mitchell Hashimoto, Ghostty contributors) in copied files, or in a NOTICE.
- **cmux: GPL-3.0-or-later** for the app, plus BUSL-1.1 for its server directories (`LICENSE`; also `CLA.md` and `THIRD_PARTY_LICENSES.md`). **Do not copy cmux code into burrow unless burrow is GPL-3.0.** Read it for patterns, and prefer copying the MIT ghostty code. The fork's own changes are in the fork repo (MIT).
- **Bonsplit**: MIT, Copyright (c) 2026 Alasdair Monk (upstream). UNVERIFIED whether the manaflow fork changed anything.
- Ghostty's bundled third-party deps have their own licenses. Check `pkg/` and `vendor/` before you redistribute binaries.

## 7. Gotchas
- **One `ghostty_app_t` per process** (ghostty's own comment). Call `ghostty_init` exactly once, early. Create the app and surfaces on the main thread.
- **Surfaces must outlive view hierarchy changes.** Keep strong refs in your model. Removing the NSView from a window does not free the surface, but hidden sessions keep rendering unless you set occlusion. cmux's `CmuxTerminalCore/.../RenderDemandGating.swift` and `TerminalSurfaceRuntimeDisplayLayer.swift` are worth skimming if you see flicker or leaks (not read in depth).
- **Resize in backing pixels** (`convertToBacking`). Scale mismatches give blurry text or a wrong grid.
- **Metal layer**: Ghostty installs its own layer on the NSView. Don't set `wantsLayer`/layer-backed overrides on the host view in ways that fight it, or you get a blank view.
- **Sandbox off** (see section 3). Hardened runtime with ad-hoc signing is fine locally.
- **Minimum macOS**: Ghostty's own project says 13.0, and cmux 14.0. Using 14+ is safe. UNVERIFIED for the prebuilt `.a` itself (check with `otool -l ... | rg minos`).
- **PATH/env**: a Finder-launched GUI app has a bare PATH. A login shell fixes it for shells. For `command`, resolve the absolute path of `claude` yourself (cmux has `AgentExecutableResolver.swift`). Setting `env_vars` per surface is supported.
- **C API is unstable and forked.** Re-diff `include/ghostty.h` on every pin bump, and keep the sha256 and URL pinned in one script.
- **cmux's keyboard workarounds** are listed as tests (`cmuxTests/CJKIMEInputTests.swift`, `GhosttyPhysicalInputFocusReassertionTests.swift`). Read them as a list of known pitfalls.
