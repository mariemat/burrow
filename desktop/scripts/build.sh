#!/usr/bin/env bash
# Builds the app and burrow-hook next to the app binary (the app resolves the hook binary at runtime).
# The hook is built first so that `wails build -nsis` can pack it into the Windows installer.
set -euo pipefail
cd "$(dirname "$0")/.."
# Wails derives the .icns/.ico from build/appicon.png.
cp ../assets/logo.png build/appicon.png
ext=""; [[ "${GOOS:-$(go env GOOS)}" == windows ]] && ext=".exe"
mkdir -p build/bin
go build -o "build/bin/burrow-hook${ext}" ./cmd/burrow-hook
wails build "$@"
if [[ -d build/bin/Burrow.app ]]; then cp "build/bin/burrow-hook${ext}" build/bin/Burrow.app/Contents/MacOS/; fi
echo "built: $(ls build/bin)"
