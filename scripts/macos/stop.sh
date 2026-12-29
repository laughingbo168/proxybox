#!/usr/bin/env bash
# proxybox 停止脚本（macOS）——按 pid 文件停止。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PIDFILE="$SCRIPT_DIR/proxybox.pid"

if [[ -f "$PIDFILE" ]]; then
  PID="$(cat "$PIDFILE")"
  if kill -0 "$PID" 2>/dev/null; then
    kill "$PID"
    echo "proxybox 已停止 (pid $PID)"
  else
    echo "proxybox 未运行（残留 pid 文件已清理）"
  fi
  rm -f "$PIDFILE"
else
  echo "未找到 pid 文件 ${PIDFILE}，proxybox 可能未运行"
fi
