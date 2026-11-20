# TODO

## Sessions survive a burrow restart (PTY host process)

**Today:** terminals (PTYs) belong to the burrow process.
- Quitting or crashing burrow ends the Claude sessions. Sometimes it orphans them instead, and they then show up as "live elsewhere" to import.
- On reopen, burrow runs `claude --resume <id>`. The conversation is kept, but the screen is repainted, in-flight work is interrupted, and companion shells start fresh.
- cmux behaves the same way: it restores the layout and runs `claude --resume` (`restore-session`, `autoResumeAgentSessions`).

**Goal:** Claude sessions and companion shells keep running while burrow is closed. After a burrow restart, crash or update, burrow reattaches and everything is exactly where it was, including mid-task.

**Idea:**
- A small `burrow-ptyd` host process (launchd agent, or spawned on first launch and detached) owns the PTYs and child processes.
- It talks to burrow over a Unix socket in `~/Library/Application Support/burrow/`.
- It keeps a scrollback/screen buffer per PTY, so a reattach can repaint the current screen.
- Burrow's Ghostty surfaces become clients. The surface I/O is fed from the socket instead of a local PTY. Check the fork's `io_mode` / `io_write_cb` / `pty_tee_cb` surface config fields (see docs/ghostty-integration.md).
- On startup, burrow lists the daemon's live PTYs and maps them back to sessions and layouts.

**Out of scope:** surviving a Mac reboot. Nothing survives that, not even tmux. Burrow keeps falling back to `claude --resume` in the original cwd with the saved layout.

**Alternative (cheaper):** run each pane inside tmux, dtach or abduco and reattach on start. This is less work but adds an external dependency and terminal-in-terminal quirks.

**Also fixes:** orphaned Claude processes on quit, and the quit hang while a confirmation sheet is open.
