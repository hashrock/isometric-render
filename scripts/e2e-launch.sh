#!/bin/sh
# Builds the editor with the automation plugin, wraps it in a minimal .app
# so macOS activates it like a normal app, and launches it listening on
# $1 (a socket path), opening scene $2.
set -e
SOCK=${1:?socket path}
SCENE=${2:-}
cd "$(dirname "$0")/.."
APP=build/IsoForgeE2E.app
mkdir -p $APP/Contents/MacOS
go build -tags e2e -o $APP/Contents/MacOS/isoforge .
cat > $APP/Contents/Info.plist <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>isoforge</string>
<key>CFBundleIdentifier</key><string>com.hashrock.isoforge.e2e</string>
<key>CFBundleName</key><string>IsoForge E2E</string>
<key>CFBundlePackageType</key><string>APPL</string>
</dict></plist>
PLIST
pkill -f IsoForgeE2E.app || true
if [ -n "$SCENE" ]; then SCENE=$(cd "$(dirname "$SCENE")" && pwd)/$(basename "$SCENE"); fi
open -n $APP --env MYGO_UNCAPPED="${MYGO_UNCAPPED:-}" --env MYGO_AUTOMATION="$SOCK" --env ISO_DEBUG="${ISO_DEBUG:-}" --stderr "$PWD/out/e2e.log" --args $SCENE
