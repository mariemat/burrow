#!/bin/sh
# Download the prebuilt GhosttyKit.xcframework (manaflow-ai/ghostty fork, pinned) into vendor/.
set -eu
SHA="ef4f1570d62117ebc51e3b0f07ad4f34032267b6"
URL="https://github.com/manaflow-ai/ghostty/releases/download/xcframework-${SHA}-crashsubdir-cmux-crash-sentry-off-noi18n-v2/GhosttyKit.xcframework.tar.gz"
SUM="ae38ade4e1c7e4d6ce21b8d7c16e9a95c346005848b4e2daa2afb6f56084c024"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DEST="$ROOT/vendor/GhosttyKit.xcframework"
STAMP="$ROOT/vendor/.ghosttykit-$SUM"

if [ -d "$DEST" ] && [ -f "$STAMP" ]; then echo "GhosttyKit already present ($SHA)"; exit 0; fi

TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
echo "Downloading GhosttyKit ($SHA)..."
curl -fL --retry 3 -o "$TMP/gk.tar.gz" "$URL"
echo "$SUM  $TMP/gk.tar.gz" | shasum -a 256 -c -
mkdir -p "$TMP/x" "$ROOT/vendor"
tar -xzf "$TMP/gk.tar.gz" -C "$TMP/x"
rm -rf "$DEST"; rm -f "$ROOT"/vendor/.ghosttykit-*
mv "$TMP/x/GhosttyKit.xcframework" "$DEST"
# cmux refreshes the archive index (Xcode 26 symbol resolution quirk); harmless otherwise.
for a in "$DEST"/macos-*/*.a; do xcrun ranlib "$a" 2>/dev/null || true; done
touch "$STAMP"
echo "GhosttyKit ready at $DEST"
