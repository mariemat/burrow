# burrow — a session navigator for Claude Code

## Problem
I run dozens to hundreds of Claude Code sessions in parallel. Terminal tabs don't scale.
I can't see which sessions need me, I can't find one by name, I end up browsing tabs,
and old sessions are hard to get back.

## What it is
A native macOS app (Swift) that embeds libghostty, the same approach as cmux. It has one window:
- **Left pane:** every Claude Code session, both live and past.
- **Main area:** the Ghostty terminal of the selected session.
- **Right side (optional):** one or more shells in the same directory, for working with the files and artifacts the session produces.

Usability is the top priority. Everything must be fast, keyboard-driven, and forgiving.

## Data sources

### Live sessions: `~/.claude/sessions/<pid>.json`
Every running Claude Code instance writes this file.

| Field | Use |
|---|---|
| `pid` | Liveness; the process to terminate on import |
| `sessionId` | Resume key |
| `cwd` | Group by directory |
| `name` | Display name |
| `status` | Coarse working (`busy`) vs not working (`idle`) |
| `startedAt` | Age ("started 2h ago") |
| `statusUpdatedAt` | "Idle for 12m" |

burrow watches the directory with FSEvents. A periodic `kill(pid, 0)` check drops stale files left by crashed processes.

### History: `~/.claude/projects/<encoded-cwd>/<sessionId>.jsonl`
These are the transcripts of all past sessions (about 260 here today). burrow reads:
- `cwd`, `sessionId`, and first and last `timestamp` from the message records.
- The title, using the latest `custom-title` (user rename), else `ai-title`, else the first prompt.

burrow indexes this metadata once and then updates it incrementally. It never parses full transcripts for the list.

### Precise state: Claude Code hooks
burrow installs hooks into `~/.claude/settings.json` (opt-in, reversible). Each hook writes a one-line event to burrow's socket or state dir:

| Hook | State |
|---|---|
| `UserPromptSubmit`, `PreToolUse` | **Working** |
| `Notification` (permission / input request) | **Needs approval** |
| `Stop` | **Done, waiting for next prompt** |
| `SessionStart` / `SessionEnd` | Lifecycle |

This replaces the coarse `busy`/`idle` value from the session file.

## Left pane
- **Views:** by directory (tree of cwds, with sessions under each) or flat (by name).
- **Scopes:** Live / History / All. History rows are visually dimmed.
- **Row contents:** name, state badge (working / needs approval / done / ended), cwd in the flat view, and age or last activity.
- **Search:** ⌘P fuzzy-matches name and cwd. A later version adds transcript text.
- **Sort:** name A→Z, started (newest or oldest), or last activity.
- **Filter:** All / Starred / Working / Needs approval / Done.
- **Needs me first:** a toggle that pins "needs approval" sessions to the top.
- **Keyboard:** ↑/↓, Enter to open, ⌘1-9 for starred sessions. Every action is reachable without the mouse.
- **Stars:** mark sessions that matter to me with a star.
  - Toggle with a click on the row's star or with ⌘S.
  - Starred sessions appear in a "Starred" section at the top of every view and scope.
  - A "Starred only" filter is available.
  - A star is keyed by `sessionId`, so it survives the session ending, moving to History, being resumed, and being imported. Stars are stored in burrow's own state (`~/Library/Application Support/burrow/`), not in Claude Code's files.
- **Notifications:** macOS notifications when a session needs approval. Clicking one opens that session.

## Renaming
- Rename inline (double-click or ⌘R) on any session, live or past.
- The name is written back so Claude Code shows it too:
  - **Live in burrow:** send `/rename <name>` to the session.
  - **Past:** append a `custom-title` record to its transcript. This is the same record `/rename` writes.

## Opening a session
1. **Owned by burrow:** focus its terminal.
2. **Live in another terminal (e.g. cmux): import.**
   - A confirmation sheet shows the session name, cwd, pid, and the terminal it runs in. It says: "burrow will close this session in its current terminal and reopen it here. Unsent input there will be lost."
   - On confirm, burrow sends SIGTERM to the old pid, waits for it to exit (SIGKILL after a timeout), then runs `claude --resume <sessionId>` in a new burrow terminal with the original cwd.
   - A "Don't ask again" option is available in the sheet.
   - **Never import a session that is Working without an extra warning.** Killing it mid-tool-call may leave partial edits.
3. **Past session:** run `claude --resume <sessionId>` in its original cwd. If the cwd no longer exists, say so and offer to pick another.

## Companion shells
Same keys and feel as cmux.
- **⌘D** splits a shell to the right of the Claude terminal, in the session's cwd. **⌘⇧D** splits down.
- Splits are repeatable and resizable by dragging the divider.
- **⌘⌥←/→/↑/↓** moves focus between panes.
- **⌘W** closes the focused shell.
- Shells belong to their session:
  - Switching sessions in the left pane swaps the whole layout (Claude terminal plus its shells).
  - Switching back restores the layout exactly, with the shell processes still running.
  - The split layout and shell cwds persist across burrow restarts. Running shell processes don't.
- When a session is imported or resumed, the shell opens in that session's cwd.

## Starting sessions
- "+" or ⌘N starts a new session. It asks for a directory, defaulting to the selected group's cwd, with recent cwds offered as quick picks.

## Non-goals (v1)
- No orchestration, worktrees, or PR flow.
- No support for agents other than Claude Code.
- No remote or cloud sessions.

## Risks / to verify
- The `~/.claude/sessions` and transcript formats are internal to Claude Code and may change. Isolate parsing in one module and keep it tolerant of unknown fields.
- Check that `claude --resume` of a session whose process was just killed resumes cleanly.
- Check that `/rename` from burrow updates the name the session file reports.
