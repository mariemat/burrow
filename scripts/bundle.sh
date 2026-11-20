#!/bin/sh
# Build burrow.app by hand (no Xcode): swift build -> Contents/{MacOS,Resources,Info.plist} -> codesign.
# Usage: scripts/bundle.sh [debug|release]   (default: release). Output: build/burrow.app
set -eu
CONFIG="${1:-release}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
"$ROOT/scripts/fetch-ghosttykit.sh"
swift build -c "$CONFIG" --product Burrow
swift build -c "$CONFIG" --product burrow-hook
swift build -c "$CONFIG" --product burrow-cli
BIN="$(swift build -c "$CONFIG" --show-bin-path)"

APP="$ROOT/build/burrow.app"
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources" "$APP/Contents/Helpers"
cp "$BIN/Burrow" "$APP/Contents/MacOS/burrow"
cp "$BIN/burrow-hook" "$APP/Contents/MacOS/burrow-hook"
cp "$BIN/burrow-cli" "$APP/Contents/Helpers/burrow"
"$ROOT/scripts/make-icon.sh" "$APP/Contents/Resources/AppIcon.icns"

# Optional: terminfo + shell integration + themes from an installed upstream Ghostty.app (MIT).
GH=/Applications/Ghostty.app/Contents/Resources
if [ -d "$GH/ghostty" ] && [ -d "$GH/terminfo" ]; then
  cp -R "$GH/ghostty" "$APP/Contents/Resources/ghostty"
  cp -R "$GH/terminfo" "$APP/Contents/Resources/terminfo"
else
  echo "note: /Applications/Ghostty.app not found; bundling without terminfo/shell-integration (TERM=xterm-256color)"
fi

cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleExecutable</key><string>burrow</string>
  <key>CFBundleIdentifier</key><string>com.mmarie.burrow</string>
  <key>CFBundleName</key><string>burrow</string>
  <key>CFBundleDisplayName</key><string>burrow</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>0.1.0</string>
  <key>CFBundleVersion</key><string>$(date +%Y%m%d%H%M%S)</string>
  <key>CFBundleIconFile</key><string>AppIcon</string>
  <key>LSMinimumSystemVersion</key><string>14.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSPrincipalClass</key><string>NSApplication</string>
  <key>LSApplicationCategoryType</key><string>public.app-category.developer-tools</string>
</dict></plist>
PLIST

# Sign, no sandbox (burrow spawns ptys and reads ~/.claude). Default identity "burrow-dev" is a
# local self-signed cert in its own keychain (scripts/make-dev-cert.sh; no password prompts): stable across rebuilds so macOS privacy
# approvals stick. DEV ONLY. For a build you hand to anyone else, sign with a real identity:
#   BURROW_SIGN_IDENTITY="Developer ID Application: ..." scripts/bundle.sh release
IDENTITY="${BURROW_SIGN_IDENTITY:-burrow-dev}"
KCARGS=""
if [ "$IDENTITY" = burrow-dev ]; then
  KC="$HOME/Library/Keychains/burrow-dev.keychain-db"
  security unlock-keychain -p burrow-dev "$KC" 2>/dev/null && KCARGS="--keychain $KC"
fi
if [ "$IDENTITY" != "-" ] && ! security find-certificate -c "$IDENTITY" ${KC:-} >/dev/null 2>&1; then
  echo "warning: signing identity '$IDENTITY' not found (run scripts/make-dev-cert.sh); falling back to ad-hoc,"
  echo "         macOS will re-ask privacy prompts after every rebuild"
  IDENTITY=-
fi
codesign --force --sign "$IDENTITY" $KCARGS --deep "$APP"
[ "$IDENTITY" = burrow-dev ] && echo "note: signed with DEV identity 'burrow-dev'; not for distribution (set BURROW_SIGN_IDENTITY)"
# macOS caches icons aggressively: the timestamped CFBundleVersion above plus a forced
# LaunchServices re-register make a new icon show up without manual cache clearing.
/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister -f "$APP" 2>/dev/null || true
touch "$APP"
echo "built: $APP"
