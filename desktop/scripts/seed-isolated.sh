#!/usr/bin/env bash
# Creates an isolated Burrow instance under a mktemp dir (never touches ~/.claude or the real app-support dir).
# Prints `export` lines: eval "$(scripts/seed-isolated.sh)"
set -euo pipefail
R="$(cd "$(mktemp -d)" && pwd -P)"
C="$R/claude"; S="$R/state"
mkdir -p "$C/sessions" "$C/projects" "$S" "$R/proj" "$R/proj2"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
g() { git -C "$1" -c user.name=t -c user.email=t@t -c commit.gpgsign=false "${@:2}"; }
g "$R/proj2" init -q; g "$R/proj2" commit -q --allow-empty -m init
BASE="$(g "$R/proj2" rev-parse HEAD)"
g "$R/proj2" worktree add -q -b worktree-probe "$R/proj2/.claude/worktrees/probe"
mk() { # id cwd prompt extra-line
  local d="$C/projects/-$(basename "$2")"; mkdir -p "$d"
  { printf '{"type":"user","message":{"role":"user","content":"%s"},"timestamp":"%s","cwd":"%s","sessionId":"%s"}\n' "$3" "${5:-2026-11-12T09:20:20.000Z}" "$2" "$1"
    printf '{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"ok"}]},"timestamp":"%s","cwd":"%s","sessionId":"%s"}\n' "${5:-2026-11-12T09:21:20.000Z}" "$2" "$1"
    if [ -n "${4:-}" ]; then printf "%s\n" "$4"; fi; } > "$d/$1.jsonl"
}
A=aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa; B=bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb; D=dddddddd-dddd-4ddd-8ddd-dddddddddddd
mk $A "$R/proj" "Fix the flaky test"
mk $D "$R/proj" "Add a settings page"
mk $B "$R/proj2" "Refactor the parser" "{\"type\":\"worktree-state\",\"worktreeSession\":{\"originalCwd\":\"$R/proj2\",\"worktreePath\":\"$R/proj2/.claude/worktrees/probe\",\"worktreeName\":\"probe\",\"worktreeBranch\":\"worktree-probe\",\"originalHeadCommit\":\"$BASE\",\"sessionId\":\"$B\"}}"
cat > "$R/claude-stub" <<'STUB'
#!/bin/sh
echo "[stub claude] args: $*"; echo "[stub claude] cwd: $(pwd)"; exec sleep 600
STUB
chmod +x "$R/claude-stub"
echo "export BURROW_CLAUDE_DIR='$C' BURROW_STATE_DIR='$S' BURROW_SETTINGS_FILE='$R/settings.json' BURROW_CLAUDE_BIN='$R/claude-stub' BURROW_CONTROL_FILE='$R/ctl' BURROW_ROOT='$R'"
