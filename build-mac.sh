#!/bin/bash
# 本机 Mac 编译脚本（不需要 Wails CLI）。需要 Go 1.26、Node.js 和 Xcode 命令行工具。
# 产物：build/bin/ElemeAgent.app
set -euo pipefail
cd "$(dirname "$0")"
(cd frontend && npm ci --ignore-scripts --no-fund && npm run build)
export CGO_ENABLED=1
export CGO_CFLAGS="-mmacosx-version-min=11.0"
export CGO_LDFLAGS="-framework UniformTypeIdentifiers -mmacosx-version-min=11.0"
APP=build/bin/ElemeAgent.app
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
go build -trimpath -buildvcs=false -tags desktop,production -ldflags "-w -s" -o "$APP/Contents/MacOS/eleme-agent" .
cp build/darwin/Info.mac-local.plist "$APP/Contents/Info.plist"
cp build/darwin/iconfile.icns "$APP/Contents/Resources/iconfile.icns"
codesign --force --deep -s - "$APP"
echo "完成：$PWD/$APP"
