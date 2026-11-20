#!/bin/sh
# Generate build/AppIcon.icns from assets/logo.png using sips + iconutil (no Xcode needed).
set -eu
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SRC="$ROOT/assets/logo.png"
OUT="${1:-$ROOT/build/AppIcon.icns}"
SET="$(mktemp -d)/AppIcon.iconset"
mkdir -p "$SET" "$(dirname "$OUT")"
for s in 16 32 128 256 512; do
  sips -z $s $s "$SRC" --out "$SET/icon_${s}x${s}.png" >/dev/null
  d=$((s * 2))
  sips -z $d $d "$SRC" --out "$SET/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$SET" -o "$OUT"
rm -rf "$(dirname "$SET")"
echo "icon: $OUT"
