#!/usr/bin/env bash
# 交叉编译脚本：不依赖 make 环境，直接生成各平台二进制到 bin/ 目录。
#
# 用法:
#   ./scripts/build.sh            # 编译本机架构
#   ./scripts/build.sh all        # 交叉编译所有平台
#   ./scripts/build.sh linux      # 仅 Linux (amd64 + arm64)
set -euo pipefail

BINARY="proxybox"
BINDIR="bin"
TARGET="${1:-local}"

mkdir -p "$BINDIR"

build_one() {
  local os="$1" arch="$2" suffix="$3"
  echo ">> 编译 ${os}/${arch}"
  GOOS="$os" GOARCH="$arch" go build -trimpath -o "${BINDIR}/${BINARY}-${suffix}" ./cmd/proxybox
}

case "$TARGET" in
  all)
    build_one linux   amd64 "linux-amd64"
    build_one linux   arm64 "linux-arm64"
    build_one darwin  amd64 "darwin-amd64"
    build_one darwin  arm64 "darwin-arm64"
    build_one windows amd64 "windows-amd64.exe"
    ;;
  linux)
    build_one linux amd64 "linux-amd64"
    build_one linux arm64 "linux-arm64"
    ;;
  darwin|macos)
    build_one darwin amd64 "darwin-amd64"
    build_one darwin arm64 "darwin-arm64"
    ;;
  windows)
    build_one windows amd64 "windows-amd64.exe"
    ;;
  local)
    echo ">> 编译本机架构"
    go build -trimpath -o "${BINDIR}/${BINARY}" ./cmd/proxybox
    ;;
  *)
    echo "未知目标: $TARGET（可选: local|all|linux|darwin|windows）" >&2
    exit 1
    ;;
esac

echo "完成: $BINDIR/"
