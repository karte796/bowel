#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ "$(uname -s)" != Darwin ]]; then echo "macOS required" >&2; exit 1; fi
if ! command -v go >/dev/null && [[ -f ../.bowel-build/env ]]; then source ../.bowel-build/env; fi
export CGO_ENABLED=1
go test . -run 'WiFi|MCPPolicy'
go test ./internal/routes ./internal/settings
go tool mygo build -sign - -skip-dmg
app="build/darwin-$(go env GOARCH)/BowelLocal.app"
plist="$app/Contents/Info.plist"
test "$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$plist")" = com.karte796.bowellocal
/usr/libexec/PlistBuddy -c 'Print :NSLocationUsageDescription' "$plist" >/dev/null
codesign --verify --deep --strict "$app"
ditto -c -k --keepParent "$app" "build/BowelLocal-$(go env GOARCH).zip"
echo "$app"
