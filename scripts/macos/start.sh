#!/usr/bin/env bash
# proxybox 启动脚本（macOS）——后台运行 + pid 文件（快速测试用，生产建议 launchd）。
# 用法：脚本与 proxybox 二进制放在同一目录，改好下面配置后直接运行。
set -euo pipefail

# ================= 在此配置 =================
LISTEN="0.0.0.0:8888"
UDP_RANGE="20000:21000"   # 不需要 UDP 时改为 ""
USER="myuser"             # 认证用户名，两者都非空才启用认证
PASS="mypass"             # 认证密码
# ===========================================

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PIDFILE="$SCRIPT_DIR/proxybox.pid"
LOGFILE="$SCRIPT_DIR/proxybox.log"

# 自动探测二进制：优先 PROXY_BIN，其次同目录 proxybox，再按 OS/架构匹配 proxybox-<os>-<arch>，最后兜底任意 proxybox-*。
find_bin() {
  [[ -n "${PROXY_BIN:-}" ]] && { echo "$PROXY_BIN"; return 0; }
  [[ -x "$SCRIPT_DIR/proxybox" ]] && { echo "$SCRIPT_DIR/proxybox"; return 0; }
  local os arch
  case "$(uname -s)" in Linux) os=linux;; Darwin) os=darwin;; *) os=;; esac
  case "$(uname -m)" in x86_64|amd64) arch=amd64;; aarch64|arm64) arch=arm64;; *) arch=;; esac
  [[ -n "$os" && -n "$arch" && -x "$SCRIPT_DIR/proxybox-${os}-${arch}" ]] && { echo "$SCRIPT_DIR/proxybox-${os}-${arch}"; return 0; }
  local f
  for f in "$SCRIPT_DIR"/proxybox-*; do
    [[ -e "$f" && -x "$f" ]] && { echo "$f"; return 0; }
  done
  return 1
}

BIN="$(find_bin)" || { echo "找不到可执行文件 proxybox / proxybox-*（目录: $SCRIPT_DIR）" >&2; exit 1; }

if [[ ! -x "$BIN" ]]; then
  echo "找不到可执行文件: $BIN" >&2
  exit 1
fi

if [[ -f "$PIDFILE" ]] && kill -0 "$(cat "$PIDFILE")" 2>/dev/null; then
  echo "proxybox 已在运行 (pid $(cat "$PIDFILE"))"
  exit 1
fi

ARGS=(-listen "$LISTEN")
[[ -n "$UDP_RANGE" ]] && ARGS+=(-udp-port-range "$UDP_RANGE")
[[ -n "$USER" && -n "$PASS" ]] && ARGS+=(-user "$USER" -pass "$PASS")

nohup "$BIN" "${ARGS[@]}" >> "$LOGFILE" 2>&1 &
echo $! > "$PIDFILE"
echo "proxybox 已启动 (pid $(cat "$PIDFILE"))，监听 ${LISTEN}，日志 ${LOGFILE}"
