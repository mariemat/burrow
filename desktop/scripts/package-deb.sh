#!/usr/bin/env bash
# Linux only: packages build/bin/Burrow and build/bin/burrow-hook as a .deb (Debian, Ubuntu and derivatives).
# Usage: scripts/package-deb.sh <version> [outdir]   (run after scripts/build.sh -tags webkit2_41)
set -euo pipefail
cd "$(dirname "$0")/.."
ver="${1:?usage: package-deb.sh <version> [outdir]}"
out="${2:-build/bin}"
[[ "$ver" =~ ^[0-9] ]] || ver="0~$ver"   # dpkg versions must start with a digit (dev builds)
[[ -x build/bin/Burrow && -x build/bin/burrow-hook ]] || { echo "build first: scripts/build.sh -tags webkit2_41" >&2; exit 1; }

pkg="$(mktemp -d)"; trap 'rm -rf "$pkg"' EXIT
chmod 755 "$pkg"
# The app looks for burrow-hook next to its own executable, so both live in /usr/lib/burrow.
install -Dm755 build/bin/Burrow "$pkg/usr/lib/burrow/Burrow"
install -Dm755 build/bin/burrow-hook "$pkg/usr/lib/burrow/burrow-hook"
install -d "$pkg/usr/bin"; ln -s ../lib/burrow/Burrow "$pkg/usr/bin/burrow"
install -Dm644 ../assets/logo.png "$pkg/usr/share/icons/hicolor/512x512/apps/burrow.png"
install -Dm644 /dev/stdin "$pkg/usr/share/applications/burrow.desktop" <<DESK
[Desktop Entry]
Type=Application
Name=Burrow
Comment=Claude Code session manager
Exec=burrow
Icon=burrow
Terminal=false
Categories=Development;
StartupWMClass=burrow
DESK

size="$(du -sk "$pkg" | cut -f1)"
install -Dm644 /dev/stdin "$pkg/DEBIAN/control" <<CTRL
Package: burrow
Version: $ver
Architecture: amd64
Maintainer: mariemat <noreply@users.noreply.github.com>
Installed-Size: $size
Depends: libgtk-3-0t64 | libgtk-3-0, libwebkit2gtk-4.1-0
Recommends: git, wl-clipboard, xclip
Section: devel
Priority: optional
Homepage: https://github.com/mariemat/burrow
Description: Session manager for Claude Code
 Keeps live and past Claude Code sessions in one window, with real
 terminal panes, splits and session state. Requires the claude CLI.
CTRL

mkdir -p "$out"
dpkg-deb --root-owner-group --build "$pkg" "$out/burrow_${ver}_amd64.deb" >/dev/null
echo "built: $out/burrow_${ver}_amd64.deb"
