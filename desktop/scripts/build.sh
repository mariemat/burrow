#!/usr/bin/env bash
# Builds the app and burrow-hook next to the app binary (the app resolves the hook binary at runtime).
set -euo pipefail
cd "$(dirname "$0")/.."
# Same icon as the Swift app; Wails derives the .icns/.ico from build/appicon.png.
cp ../assets/logo.png build/appicon.png
wails build "$@"
ext=""; [[ "${GOOS:-$(go env GOOS)}" == windows ]] && ext=".exe"
go build -o "build/bin/burrow-hook${ext}" ./cmd/burrow-hook
if [[ -d build/bin/Burrow.app ]]; then cp "build/bin/burrow-hook${ext}" build/bin/Burrow.app/Contents/MacOS/; fi
echo "built: $(ls build/bin)"
