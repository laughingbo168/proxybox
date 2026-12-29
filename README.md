# proxybox

English | [简体中文](README.zh-CN.md)

A lightweight **hybrid proxy** tool: one port serves both **HTTP CONNECT** and **SOCKS5** simultaneously. Run the proxy on machine A (which has internet access), and point machine B's traffic at A to reach the outside world.

- Pure Go standard library, **zero third-party dependencies**
- Single-port dual protocol, auto-detected by the first byte
- Authentication, cross-platform cross-compilation, TUN full-traffic mode

## Features

| Capability | Description |
|------|------|
| Hybrid port | One TCP port serves both HTTP CONNECT and SOCKS5 |
| SOCKS5 | RFC 1928 handshake + RFC 1929 username/password auth |
| CONNECT | TCP tunnel (IPv4 / domain / IPv6) |
| UDP ASSOCIATE | UDP relay (IPv4 / domain / IPv6), supports TUN full traffic |
| HTTP CONNECT | Tunnel + Basic auth |
| Auth | SOCKS5 username/password / HTTP Basic, constant-time comparison |
| Cross-platform | linux / darwin / windows × amd64 / arm64 |
| Shadowsocks | aes-256-gcm AEAD (SIP004), encrypted B↔A link |

## Architecture

```
┌──────────────┐  HTTP CONNECT  ┌──────────────────────┐   TCP/UDP  ┌────────────────┐
│  Machine B    │ ─────────────▶ │  Machine A (has WAN) │ ─────────▶ │  Target         │
│  app/system   │ ◀───────────── │  proxybox service     │ ◀───────── │  api.openai.com │
│  tun2socks    │    SOCKS5      │                       │  relay     └────────────────┘
└──────────────┘                 └──────────────────────┘
```

- **A side**: `proxybox`, listens on one TCP port and handles both HTTP CONNECT and SOCKS5 requests
- **B side**: pick any of four access methods — FlClash (GUI), tun2socks (TUN full traffic), system proxy (HTTP), environment variables (HTTP)

TLS is **end-to-end** between B and the target server; A only forwards and cannot see plaintext.

## Quick Start

```bash
# A side: start the proxy (with auth)
PROXY_USER=myuser PROXY_PASS=mypass ./proxybox -listen 0.0.0.0:8888

# B side: choose one access method (see below)
export HTTPS_PROXY="http://myuser:mypass@A_IP:8888"   # environment variable
./scripts/proxy-on.sh A_IP 8888                        # system proxy (macOS)
tun2socks -proxy socks5://myuser:mypass@A_IP:8888 ...  # TUN full traffic
# or use FlClash directly: add a socks5 node pointing at A_IP:8888, enable TUN mode
```

## Directory Layout

```
proxybox/
├── cmd/proxybox/main.go        # entry point
├── internal/proxy/
│   ├── config.go             # config (flags + env vars)
│   ├── auth.go               # auth (HTTP Basic + SOCKS5 username/password)
│   ├── server.go             # port listen + first-byte protocol detection + bidirectional relay
│   ├── http.go               # HTTP CONNECT handling
│   ├── socks5.go             # SOCKS5 handshake/auth/CONNECT
│   └── socks5_udp.go         # SOCKS5 UDP ASSOCIATE relay
├── scripts/
│   ├── build.sh              # cross-compilation script
│   ├── proxy-on.sh           # B side: enable system proxy (macOS)
│   ├── proxy-off.sh          # B side: disable system proxy
│   ├── linux/                # A side startup script + systemd unit
│   ├── macos/                # A side startup script + launchd plist
│   └── windows/              # A side startup/service scripts (bat)
├── Makefile                  # build / build-all / vet / test / clean
└── README.md
```

## Build

```bash
make build           # native architecture
make build-all       # cross-compile linux/darwin/windows × amd64/arm64
make vet             # static check
make test            # run tests
make clean           # remove artifacts
```

Or use Go commands directly:

```bash
go build -o proxybox ./cmd/proxybox       # build
GOOS=linux GOARCH=amd64 go build -o proxybox-linux ./cmd/proxybox   # cross-compile
go test ./...                          # test
```

## A Side: Deployment

Machine A can be a Linux server, macOS, or Windows host. The flow is the same across platforms: build → place → configure → run → daemonize → firewall → verify. Common build and config steps come first, then per-platform daemonization and firewall.

### Common: Build

Build the target-platform binary on any machine:

```bash
make build                                         # current platform
GOOS=linux GOARCH=amd64   go build -trimpath -o proxybox-linux  ./cmd/proxybox
GOOS=darwin GOARCH=arm64  go build -trimpath -o proxybox-darwin ./cmd/proxybox
GOOS=windows GOARCH=amd64 go build -trimpath -o proxybox.exe    ./cmd/proxybox
make build-all                                     # produce all platforms at once
```

### Common: Configure Auth

Prefer environment variables for credentials (to avoid plaintext in the process list). On Linux/macOS use `export`; on Windows use `set` or pass `-user -pass` directly.

> When you need UDP (TUN mode / FlClash TUN), append `-udp-port-range 20000:21000` to the startup command and remember that range for the firewall.

### Linux Deployment

1. Upload the binary:

```bash
scp proxybox-linux user@A_IP:/usr/local/bin/proxybox
ssh user@A_IP 'chmod +x /usr/local/bin/proxybox'
```

2. Run in the foreground (verify first):

```bash
PROXY_USER=myuser PROXY_PASS=mypass /usr/local/bin/proxybox -listen 0.0.0.0:8888 -udp-port-range 20000:21000
```

You should see `混合代理启动，监听 0.0.0.0:8888`; stop with Ctrl-C.

3. Daemonize and enable on boot (systemd). Create `/etc/systemd/system/proxybox.service`:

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

> You can also use `scripts/linux/start.sh` / `scripts/linux/stop.sh` for quick start/stop (no systemd).

4. Open ports:

```bash
# ufw (Ubuntu)
sudo ufw allow 8888/tcp
sudo ufw allow 20000:21000/udp

# firewalld (CentOS)
sudo firewall-cmd --permanent --add-port=8888/tcp
sudo firewall-cmd --permanent --add-port=20000-21000/udp
sudo firewall-cmd --reload
```

> On cloud servers (Alibaba Cloud / Tencent Cloud / AWS, etc.), also allow the same TCP port and UDP range in the **security group**.

### macOS Deployment

1. Place the binary:

```bash
sudo cp proxybox-darwin /usr/local/bin/proxybox
sudo chmod +x /usr/local/bin/proxybox
```

2. Run in the foreground (verify first):

```bash
PROXY_USER=myuser PROXY_PASS=mypass /usr/local/bin/proxybox -listen 0.0.0.0:8888 -udp-port-range 20000:21000
```

3. Daemonize and enable on boot (launchd). Create `~/Library/LaunchAgents/com.example.proxybox.plist`:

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

> You can also use `scripts/macos/start.sh` / `scripts/macos/stop.sh` for quick start/stop.

4. Firewall: the macOS application firewall does not block inbound connections by default, so usually no extra config is needed. If you enabled "Block all incoming connections", allow proxybox in System Settings → Network.

### Windows Deployment

1. Place the binary: put `proxybox.exe` under `C:\proxybox\`.

2. Run in the foreground (verify first), in cmd:

```bat
set PROXY_USER=myuser
set PROXY_PASS=mypass
C:\proxybox\proxybox.exe -listen 0.0.0.0:8888 -udp-port-range 20000:21000
```

3. Daemonize and enable on boot (Task Scheduler), run in an elevated cmd:

```bat
schtasks /create /tn "proxybox" /tr "C:\proxybox\proxybox.exe -listen 0.0.0.0:8888 -udp-port-range 20000:21000 -user myuser -pass mypass" /sc onstart /ru SYSTEM /rl highest
```

> Task Scheduler makes it awkward to pass environment variables, so use `-user -pass` directly; alternatively write system env vars with `setx PROXY_USER myuser /M` and omit them.
>
> This step is wrapped in `scripts/windows/install-service.bat` (uninstall with `uninstall-service.bat`).

4. Open ports, in an elevated cmd:

```bat
netsh advfirewall firewall add rule name="proxybox TCP" dir=in action=allow protocol=TCP localport=8888
netsh advfirewall firewall add rule name="proxybox UDP" dir=in action=allow protocol=UDP localport=20000-21000
```

### Verify (all platforms)

Verify from machine B (or A itself):

```bash
# SOCKS5 (TCP)
curl -sS --socks5-hostname myuser:mypass@A_IP:8888 https://example.com -o /dev/null -w "%{http_code}\n"

# HTTP CONNECT (TCP)
curl -sS -x http://myuser:mypass@A_IP:8888 https://example.com -o /dev/null -w "%{http_code}\n"
```

Both printing `200` means the deployment is working.

### Options

| Option | Default | Description |
|------|--------|------|
| `-listen` | `0.0.0.0:8888` | Listen address (TCP) |
| `-user` / `-pass` | from `PROXY_USER` / `PROXY_PASS` | Auth; enabled only when both are non-empty |
| `-dial-timeout` | `10s` | Dial timeout to the target |
| `-udp-port-range` | empty (random) | UDP relay port range, e.g. `20000:21000` |
| `-ss-listen` | empty (disabled) | Shadowsocks listen address, e.g. `0.0.0.0:8443` |
| `-ss-password` | from `PROXY_PASS` | Shadowsocks password |
| `-quiet` | `false` | Don't log target addresses |
| `-max-conns` | `0` (unlimited) | Max concurrent connections |
| `-version` | — | Print version and exit |

## Shadowsocks (Encrypted Link)

When machine B sits on an untrusted network (public Wi-Fi, etc.), use Shadowsocks to encrypt the B↔A link. proxybox has a built-in ss server (aes-256-gcm, SIP004 AEAD) on a separate port:

```bash
# A side: also start Shadowsocks on a separate port
./proxybox -listen 0.0.0.0:8888 -ss-listen 0.0.0.0:8443 -ss-password mysecret
```

On machine B, add an ss node in FlClash:

```yaml
proxies:
  - name: "A-ss"
    type: ss
    server: A_IP
    port: 8443
    cipher: aes-256-gcm
    password: "mysecret"
    udp: true            # required for TUN mode
```

Everything else (TUN mode, rules) works exactly like a socks5 node.

## B Side: Access Methods (choose one of four)

### Method 1: FlClash (GUI client, recommended)

FlClash is a graphical client based on the Clash Meta core — easiest if it's already installed. Just add A's proxybox as a SOCKS5 node; no command line needed.

Add a node in the FlClash config (`server` is A's IP):

```yaml
proxies:
  - name: "A-proxy"
    type: socks5
    server: A_IP
    port: 8888
    username: "myuser"   # remove these two lines if no auth
    password: "mypass"
    udp: true            # uses UDP ASSOCIATE, required for TUN mode

proxy-groups:
  - name: "PROXY"
    type: select
    proxies: ["A-proxy"]

rules:
  - MATCH,PROXY
```

Then in FlClash:

- Enable **TUN mode**: all machine traffic (including UDP/DNS) goes through the proxy, equivalent to a real VPN
- Or enable **system proxy**: only apps that respect the system proxy go through it

> You can also use a `type: http` (HTTP CONNECT) node, but it doesn't support UDP; use `socks5` for TUN mode.

### Method 2: tun2socks (TUN mode, full traffic, transparent)

Route **all traffic** of machine B (including UDP/DNS/games and other non-HTTP apps) through the proxy — the closest experience to a real VPN.

1. Install [tun2socks](https://github.com/xjasonlyu/tun2socks) (or similar, e.g. hev-socks5-tunnel)
2. Start it, forwarding TUN traffic to A's SOCKS5 port:

```bash
# tun2socks example
tun2socks -device tun://tun0 \
  -proxy socks5://myuser:mypass@A_IP:8888
```

3. Configure routing so traffic enters the TUN device (tun2socks usually does this automatically)

> This tool supports both SOCKS5 TCP CONNECT and UDP ASSOCIATE, so it can carry both TCP and UDP traffic in TUN mode; DNS can be resolved on A via tun2socks's fake-ip mode, or forwarded directly over UDP.

### Method 3: System Proxy (transparent, enough for daily use)

```bash
# enable
./scripts/proxy-on.sh A_IP 8888

# disable
./scripts/proxy-off.sh
```

The script calls `networksetup` to change the macOS system proxy, and **all apps that respect the system proxy take effect automatically**.

> The network service name defaults to `Wi-Fi`. If yours differs, check with `networksetup -listallnetworkservices` and pass it as the third argument, or override with the `NETWORK_SERVICE` environment variable.

### Method 4: Environment Variables (only a single program)

For routing just one tool (e.g. Codex) through the proxy:

```bash
# no auth
export HTTPS_PROXY="http://A_IP:8888"
export HTTP_PROXY="http://A_IP:8888"

# with auth
export HTTPS_PROXY="http://myuser:mypass@A_IP:8888"

codex
```

Or scope it to codex only (shell function):

```bash
codex() {
  HTTPS_PROXY="http://A_IP:8888" \
  HTTP_PROXY="http://A_IP:8888" \
  command codex "$@"
}
```

## Protocols & Limitations

- **Hybrid port**: auto-detected by the connection's first byte — `0x05` goes to SOCKS5, everything else to HTTP CONNECT
- **SOCKS5**: RFC 1928 handshake + RFC 1929 username/password auth + CONNECT (IPv4/domain/IPv6) + UDP ASSOCIATE
- **HTTP**: CONNECT tunnel + Basic auth
- **UDP**: sockets are reused per target address and reclaimed after 60s idle; only UDP datagrams from the same source as the TCP control connection are accepted
- **Auth**: prefer environment variables over the command line to avoid passwords appearing in the process list
- **DNS**: in system-proxy / env-var mode, DNS is resolved locally on B (visible to the local DNS server). In TUN mode or with a `udp: true` node, DNS goes through the relay and is resolved by A
