#!/usr/bin/env bash
# 关闭系统 HTTP/HTTPS 代理。
#
# 用法:
#   ./proxy-off.sh [网络服务名]
#   网络服务名默认 Wi-Fi，也可用环境变量 NETWORK_SERVICE 覆盖。
set -euo pipefail

SERVICE="${1:-${NETWORK_SERVICE:-Wi-Fi}}"

networksetup -setwebproxystate "$SERVICE" off
networksetup -setsecurewebproxystate "$SERVICE" off

echo "已关闭系统代理 (网络服务: $SERVICE)"
