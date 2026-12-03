#!/bin/bash
# 跨平台构建脚本（Linux / macOS）
# 用法: ./build.sh [版本号]

set -euo pipefail
cd "$(dirname "$0")"

VERSION="${1:-1.3.0}"
OUT="release"
mkdir -p "$OUT"

build() {
    local goos=$1 goarch=$2 name=$3
    GOOS="$goos" GOARCH="$goarch" CGO_ENABLED=0 \
        go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$OUT/$name" .
    printf '  %-34s %6s MB\n' "$name" "$(du -m "$OUT/$name" | cut -f1)"
}

echo "构建 vm-mcp-go v$VERSION"
echo ""

build windows amd64 vm-mcp-go-windows-amd64.exe
build windows arm64 vm-mcp-go-windows-arm64.exe
build linux   amd64 vm-mcp-go-linux-amd64
build linux   arm64 vm-mcp-go-linux-arm64
build darwin  amd64 vm-mcp-go-darwin-amd64
build darwin  arm64 vm-mcp-go-darwin-arm64

cp README.md config.example.json "$OUT/"
mkdir -p "$OUT/scripts"
cp scripts/password.ps1 "$OUT/scripts/"

echo ""
echo "完成，输出目录: $OUT"
