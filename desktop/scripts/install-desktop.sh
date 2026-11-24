#!/usr/bin/env bash
# Linux only: registers Burrow with the desktop (app menu + dock icon) by writing
# ~/.local/share/applications/burrow.desktop and the icon. Run after scripts/build.sh.
# Wayland/GNOME take the dock icon from this file, not from the window.
set -euo pipefail
cd "$(dirname "$0")/.."
root="$(pwd)"
[[ -x build/bin/Burrow ]] || { echo "build first: scripts/build.sh -tags webkit2_41" >&2; exit 1; }

data="${XDG_DATA_HOME:-$HOME/.local/share}"
mkdir -p "$data/applications" "$data/icons/hicolor/512x512/apps"
cp ../assets/logo.png "$data/icons/hicolor/512x512/apps/burrow.png"

cat > "$data/applications/burrow.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=Burrow
Comment=Claude Code session manager
Exec=$root/build/bin/Burrow
Icon=burrow
Terminal=false
Categories=Development;
StartupWMClass=burrow
EOF

command -v update-desktop-database >/dev/null && update-desktop-database "$data/applications" || true
command -v gtk-update-icon-cache >/dev/null && gtk-update-icon-cache -q -t "$data/icons/hicolor" || true
echo "installed: $data/applications/burrow.desktop"
