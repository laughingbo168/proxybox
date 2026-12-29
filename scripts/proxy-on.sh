#!/usr/bin/env bash
# 开启系统 HTTP/HTTPS 代理，指向 A 电脑的 CONNECT 代理服务。
#
# 用法:
#   ./proxy-on.sh <A的IP> [端口] [网络服务名]
#   端口默认 8888；网络服务名默认 Wi-Fi，也可用环境变量 NETWORK_SERVICE 覆盖。
#
# 查看本机所有网络服务名: networksetup -listallnetworkservices
set -euo pipefail

PROXY_IP="${1:?用法: $0 <A的IP> [端口] [网络服务名]}"
PROXY_PORT="${2:-8888}"
SERVICE="${3:-${NETWORK_SERVICE:-Wi-Fi}}"

networksetup -setwebproxy "$SERVICE" "$PROXY_IP" "$PROXY_PORT"
networksetup -setsecurewebproxy "$SERVICE" "$PROXY_IP" "$PROXY_PORT"

echo "已开启系统代理 -> $PROXY_IP:$PROXY_PORT (网络服务: $SERVICE)"
echo "提示: 若代理服务开启了认证，请在 A 端代理前加密码，或改用环境变量 HTTPS_PROXY 方式。"
