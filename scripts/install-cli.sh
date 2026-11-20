#!/bin/sh
# Symlink the bundled CLI to ~/.local/bin/burrow. Usage: scripts/install-cli.sh [path/to/burrow.app]
set -eu
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
APP="${1:-$ROOT/build/burrow.app}"
SRC="$APP/Contents/Helpers/burrow"
[ -x "$SRC" ] || { echo "not found: $SRC (run scripts/bundle.sh first)" >&2; exit 1; }
mkdir -p "$HOME/.local/bin"
ln -sfn "$SRC" "$HOME/.local/bin/burrow"
echo "linked ~/.local/bin/burrow -> $SRC"
case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) echo "note: ~/.local/bin is not on PATH" >&2;; esac
