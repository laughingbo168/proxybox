# proxybox

[English](README.md) | 简体中文

一个轻量的**混合代理**工具：同一端口同时支持 **HTTP CONNECT** 与 **SOCKS5** 两种协议。A 电脑（能访问外网）运行代理服务，B 电脑把流量指向 A 即可访问外网。

- 纯 Go 标准库实现，**零第三方依赖**
- 单端口双协议，按首字节自动识别
- 支持认证、跨平台交叉编译、TUN 全流量模式

## 特性

| 能力 | 说明 |
|------|------|
| 混合端口 | 同一 TCP 端口同时服务 HTTP CONNECT 与 SOCKS5 |
| SOCKS5 | RFC 1928 握手 + RFC 1929 用户名密码认证 |
| CONNECT | TCP 隧道（IPv4 / 域名 / IPv6） |
| UDP ASSOCIATE | UDP 中继（IPv4 / 域名 / IPv6），支持 TUN 全流量 |
| HTTP CONNECT | 隧道 + Basic 认证 |
| 认证 | SOCKS5 用户名密码 / HTTP Basic，恒定时间比较 |
| 跨平台 | linux / darwin / windows × amd64 / arm64 |
| Shadowsocks | aes-256-gcm AEAD（SIP004），加密 B↔A 链路 |

## 架构

```
┌─────────────┐  HTTP CONNECT  ┌──────────────────┐   TCP/UDP  ┌──────────────┐
│   B 电脑     │ ─────────────▶ │  A 电脑(有外网)    │ ─────────▶ │  外网目标      │
│  应用/系统代理 │ ◀───────────── │  proxybox 代理服务   │ ◀───────── │ api.openai.com │
│   tun2socks  │   SOCKS5       │                  │  双向透传   └──────────────┘
└─────────────┘                 └──────────────────┘
```

- **A 端**：`proxybox`，监听一个 TCP 端口，同时处理 HTTP CONNECT 与 SOCKS5 请求
- **B 端**：四种接入方式任选——FlClash（GUI）、tun2socks（TUN 全流量）、系统代理（HTTP）、环境变量（HTTP）

TLS 是 B 与目标服务器**端到端**的，A 只做转发，看不到明文。

## 快速开始

```bash
# A 端：启动代理（带认证）
PROXY_USER=myuser PROXY_PASS=mypass ./proxybox -listen 0.0.0.0:8888

# B 端：任选一种接入方式（详见下文）
export HTTPS_PROXY="http://myuser:mypass@A的IP:8888"   # 环境变量
./scripts/proxy-on.sh A的IP 8888                        # 系统代理(macOS)
tun2socks -proxy socks5://myuser:mypass@A的IP:8888 ...  # TUN 全流量
# 或直接用 FlClash：添加 socks5 节点指向 A 的 IP:8888，开 TUN 模式
```

## 目录结构

```
proxybox/
├── cmd/proxybox/main.go        # 入口
├── internal/proxy/
│   ├── config.go             # 配置（flag + 环境变量）
│   ├── auth.go               # 认证（HTTP Basic + SOCKS5 用户名密码）
│   ├── server.go             # 端口监听 + 首字节协议识别 + 双向转发
│   ├── http.go               # HTTP CONNECT 处理
│   ├── socks5.go             # SOCKS5 握手/认证/CONNECT
│   └── socks5_udp.go         # SOCKS5 UDP ASSOCIATE 中继
├── scripts/
│   ├── build.sh              # 交叉编译脚本
│   ├── proxy-on.sh           # B 端开启系统代理（macOS）
│   ├── proxy-off.sh          # B 端关闭系统代理
│   ├── linux/                # A 端启动脚本 + systemd unit
│   ├── macos/                # A 端启动脚本 + launchd plist
│   └── windows/              # A 端启动/服务脚本（bat）
├── Makefile                  # build / build-all / vet / test / clean
└── README.md
```

## 编译

```bash
make build           # 本机架构
make build-all       # 交叉编译 linux/darwin/windows × amd64/arm64
make vet             # 静态检查
make test            # 运行测试
make clean           # 清理产物
```

或直接使用 Go 命令：

```bash
go build -o proxybox ./cmd/proxybox       # 编译
GOOS=linux GOARCH=amd64 go build -o proxybox-linux ./cmd/proxybox   # 交叉编译
go test ./...                          # 测试
```

## A 端：部署

A 端可以是 Linux 服务器、macOS 或 Windows 主机，三平台流程一致：编译 → 放置 → 配置 → 运行 → 守护 → 防火墙 → 验证。以下先给通用的编译与配置，再按平台说明守护与防火墙。

### 通用：编译

在任意机器上编译出目标平台二进制：

```bash
make build                                         # 当前平台
GOOS=linux GOARCH=amd64   go build -trimpath -o proxybox-linux  ./cmd/proxybox
GOOS=darwin GOARCH=arm64  go build -trimpath -o proxybox-darwin ./cmd/proxybox
GOOS=windows GOARCH=amd64 go build -trimpath -o proxybox.exe    ./cmd/proxybox
make build-all                                     # 一次产出全部平台
```

### 通用：配置认证

认证信息建议用环境变量（避免明文出现在进程列表）。Linux / macOS 用 `export`，Windows 用 `set` 或直接传 `-user -pass`。

> 需要 UDP（TUN 模式 / FlClash TUN）时，启动命令再追加 `-udp-port-range 20000:21000`，并记住该范围用于防火墙放行。

### Linux 部署

1. 上传二进制：

```bash
scp proxybox-linux user@A的IP:/usr/local/bin/proxybox
ssh user@A的IP 'chmod +x /usr/local/bin/proxybox'
```

2. 前台运行（先验证）：

```bash
PROXY_USER=myuser PROXY_PASS=mypass /usr/local/bin/proxybox -listen 0.0.0.0:8888 -udp-port-range 20000:21000
```

看到 `混合代理启动，监听 0.0.0.0:8888` 即成功，Ctrl-C 停掉。

3. 守护与开机自启（systemd），新建 `/etc/systemd/system/proxybox.service`：

```ini
[Unit]
Description=proxybox
After=network.target

[Service]
Type=simple
Environment=PROXY_USER=myuser
Environment=PROXY_PASS=mypass
ExecStart=/usr/local/bin/proxybox -listen 0.0.0.0:8888 -udp-port-range 20000:21000
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now proxybox
sudo systemctl status proxybox
```

> 也可用 `scripts/linux/start.sh` / `scripts/linux/stop.sh` 快速启动与停止（无需 systemd）。

4. 开放端口：

```bash
# ufw (Ubuntu)
sudo ufw allow 8888/tcp
sudo ufw allow 20000:21000/udp

# firewalld (CentOS)
sudo firewall-cmd --permanent --add-port=8888/tcp
sudo firewall-cmd --permanent --add-port=20000-21000/udp
sudo firewall-cmd --reload
```

> 云服务器（阿里云/腾讯云/AWS 等）还需在**安全组**里放行同样的 TCP 端口与 UDP 范围。

### macOS 部署

1. 放置二进制：

```bash
sudo cp proxybox-darwin /usr/local/bin/proxybox
sudo chmod +x /usr/local/bin/proxybox
```

2. 前台运行（先验证）：

```bash
PROXY_USER=myuser PROXY_PASS=mypass /usr/local/bin/proxybox -listen 0.0.0.0:8888 -udp-port-range 20000:21000
```

3. 守护与开机自启（launchd），新建 `~/Library/LaunchAgents/com.example.proxybox.plist`：

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>com.example.proxybox</string>
  <key>ProgramArguments</key>
  <array>
    <string>/usr/local/bin/proxybox</string>
    <string>-listen</string><string>0.0.0.0:8888</string>
    <string>-udp-port-range</string><string>20000:21000</string>
  </array>
  <key>EnvironmentVariables</key>
  <dict>
    <key>PROXY_USER</key><string>myuser</string>
    <key>PROXY_PASS</key><string>mypass</string>
  </dict>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
</dict>
</plist>
```

```bash
launchctl load ~/Library/LaunchAgents/com.example.proxybox.plist
```

> 也可用 `scripts/macos/start.sh` / `scripts/macos/stop.sh` 快速启动与停止。

4. 防火墙：macOS 应用层防火墙默认不阻挡入站连接，通常无需额外配置；若开启了「阻止所有传入连接」，请在系统设置 → 网络中放行 proxybox。

### Windows 部署

1. 放置二进制：把 `proxybox.exe` 放到 `C:\proxybox\` 下。

2. 前台运行（先验证），在 cmd 里：

```bat
set PROXY_USER=myuser
set PROXY_PASS=mypass
C:\proxybox\proxybox.exe -listen 0.0.0.0:8888 -udp-port-range 20000:21000
```

3. 守护与开机自启（任务计划程序），管理员 cmd 里执行：

```bat
schtasks /create /tn "proxybox" /tr "C:\proxybox\proxybox.exe -listen 0.0.0.0:8888 -udp-port-range 20000:21000 -user myuser -pass mypass" /sc onstart /ru SYSTEM /rl highest
```

> 任务计划里不便传环境变量，故用 `-user -pass` 直接传参；也可用 `setx PROXY_USER myuser /M` 写入系统环境变量后省略。
>
> 该步骤已封装为 `scripts/windows/install-service.bat`（卸载用 `uninstall-service.bat`），可直接运行。

4. 开放端口，管理员 cmd 里执行：

```bat
netsh advfirewall firewall add rule name="proxybox TCP" dir=in action=allow protocol=TCP localport=8888
netsh advfirewall firewall add rule name="proxybox UDP" dir=in action=allow protocol=UDP localport=20000-21000
```

### 验证（三平台通用）

从 B 端（或 A 本机）验证：

```bash
# SOCKS5（TCP）
curl -sS --socks5-hostname myuser:mypass@A的IP:8888 https://example.com -o /dev/null -w "%{http_code}\n"

# HTTP CONNECT（TCP）
curl -sS -x http://myuser:mypass@A的IP:8888 https://example.com -o /dev/null -w "%{http_code}\n"
```

两者都输出 `200` 即部署成功。

### 参数说明

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `-listen` | `0.0.0.0:8888` | 监听地址（TCP） |
| `-user` / `-pass` | 取自 `PROXY_USER` / `PROXY_PASS` | 认证，两者都非空才启用 |
| `-dial-timeout` | `10s` | 连接目标超时 |
| `-udp-port-range` | 空（随机） | UDP 中继端口范围，如 `20000:21000` |
| `-ss-listen` | 空（不启用） | Shadowsocks 监听地址，如 `0.0.0.0:8443` |
| `-ss-password` | 取自 `PROXY_PASS` | Shadowsocks 密码 |
| `-quiet` | `false` | 静默模式：不记录目标地址 |
| `-max-conns` | `0`（不限制） | 最大并发连接数 |
| `-version` | — | 显示版本号并退出 |

## Shadowsocks（加密链路）

当 B 端处于不可信网络（公共 Wi-Fi 等）时，建议用 Shadowsocks 加密 B↔A 之间的链路。proxybox 内置 ss 服务器（aes-256-gcm，SIP004 AEAD），在独立端口监听：

```bash
# A 端：额外启动 Shadowsocks（独立端口）
./proxybox -listen 0.0.0.0:8888 -ss-listen 0.0.0.0:8443 -ss-password mysecret
```

B 端在 FlClash 中添加 ss 节点：

```yaml
proxies:
  - name: "A-ss"
    type: ss
    server: A的IP
    port: 8443
    cipher: aes-256-gcm
    password: "mysecret"
    udp: true            # TUN 模式需要
```

其余（TUN 模式、分流规则）与 socks5 节点完全一致。

## B 端：接入方式（四选一）

### 方式一：FlClash（GUI 客户端，推荐）

FlClash 是 Clash Meta 内核的图形客户端，本机已装的话最省事。把 A 端 proxybox 加为一个 SOCKS5 节点即可，无需命令行。

在 FlClash 的配置里添加节点（`server` 填 A 的 IP）：

```yaml
proxies:
  - name: "A-proxy"
    type: socks5
    server: A的IP
    port: 8888
    username: "myuser"   # 无认证则删除这两行
    password: "mypass"
    udp: true            # 走 UDP ASSOCIATE，TUN 模式需要

proxy-groups:
  - name: "PROXY"
    type: select
    proxies: ["A-proxy"]

rules:
  - MATCH,PROXY
```

然后在 FlClash 里：

- 开 **TUN 模式**：全机流量（含 UDP/DNS）走代理，体验等同真 VPN
- 或开 **系统代理**：仅浏览器等遵守系统代理的程序走代理

> 也可用 `type: http`（HTTP CONNECT）节点，但不支持 UDP；TUN 模式建议用 `socks5`。

### 方式二：tun2socks（TUN 模式，全流量无感知）

让 B 电脑**所有流量**（含 UDP/DNS/游戏等非 HTTP 应用）走代理，体验最接近真 VPN。

1. 安装 [tun2socks](https://github.com/xjasonlyu/tun2socks)（或用同类 hev-socks5-tunnel 等）
2. 启动，把 TUN 流量转发到 A 端的 SOCKS5 端口：

```bash
# tun2socks 示例
tun2socks -device tun://tun0 \
  -proxy socks5://myuser:mypass@A的IP:8888
```

3. 配置路由让流量进入 TUN 设备（tun2socks 通常会自动配置）

> 本工具同时支持 SOCKS5 的 TCP CONNECT 与 UDP ASSOCIATE，可承载 TUN 模式下的 TCP 与 UDP 流量；DNS 可用 tun2socks 的 fake-ip 模式由 A 端解析，也可直接走 UDP 转发。

### 方式三：系统代理（无感知，日常够用）

```bash
# 开启
./scripts/proxy-on.sh A的IP 8888

# 关闭
./scripts/proxy-off.sh
```

脚本会调用 `networksetup` 修改 macOS 系统代理，**所有遵守系统代理的程序自动生效**。

> 网络服务名默认 `Wi-Fi`，如不同请用 `networksetup -listallnetworkservices` 查看，并作为第三参数传入，或用环境变量 `NETWORK_SERVICE` 覆盖。

### 方式四：环境变量（仅某个程序走代理）

适合只想让 Codex 等单个工具走代理：

```bash
# 无认证
export HTTPS_PROXY="http://A的IP:8888"
export HTTP_PROXY="http://A的IP:8888"

# 带认证
export HTTPS_PROXY="http://myuser:mypass@A的IP:8888"

codex
```

或只对 codex 生效（shell 函数）：

```bash
codex() {
  HTTPS_PROXY="http://A的IP:8888" \
  HTTP_PROXY="http://A的IP:8888" \
  command codex "$@"
}
```

## 协议与限制

- **混合端口**：根据连接首字节自动识别——`0x05` 走 SOCKS5，其余走 HTTP CONNECT
- **SOCKS5**：RFC 1928 握手 + RFC 1929 用户名密码认证 + CONNECT（IPv4/域名/IPv6）+ UDP ASSOCIATE
- **HTTP**：CONNECT 隧道 + Basic 认证
- **UDP**：按目标地址复用 socket，60s 空闲自动回收；仅接受与 TCP 控制连接同源的 UDP 数据报
- **认证**：密码建议走环境变量而非命令行，避免出现在进程列表中
- **DNS**：系统代理/环境变量模式下，DNS 由 B 本地解析（对本地 DNS 可见）；TUN 模式或 `udp: true` 节点下，DNS 走中继由 A 解析
