package proxy

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"
)

// Version 是 proxybox 的版本号。
const Version = "1.0.0"

// Config 是代理服务器的运行配置。
type Config struct {
	Listen      string        // 监听地址，如 "0.0.0.0:8888"
	User        string        // 认证用户名，为空则不启用认证
	Pass        string        // 认证密码
	DialTimeout time.Duration // 连接目标地址的超时时间
	UDPPortMin  uint16        // UDP 中继端口范围下限，0 表示随机分配
	UDPPortMax  uint16        // UDP 中继端口范围上限

	SSListen   string // Shadowsocks 监听地址，为空则不启用
	SSPassword string // Shadowsocks 密码
	Quiet      bool   // 静默模式：不记录含目标地址的访问日志
	MaxConns   int    // 最大并发连接数，0 表示不限制
}

// LoadConfig 从命令行参数与环境变量加载配置。
// 认证信息优先取命令行 flag，未指定时回退到 PROXY_USER / PROXY_PASS 环境变量。
func LoadConfig() *Config {
	cfg := &Config{}
	udpRange := ""
	flag.StringVar(&cfg.Listen, "listen", "0.0.0.0:8888", "监听地址")
	flag.StringVar(&cfg.User, "user", os.Getenv("PROXY_USER"), "认证用户名（可改用环境变量 PROXY_USER）")
	flag.StringVar(&cfg.Pass, "pass", os.Getenv("PROXY_PASS"), "认证密码（可改用环境变量 PROXY_PASS）")
	flag.DurationVar(&cfg.DialTimeout, "dial-timeout", 10*time.Second, "连接目标地址的超时时间")
	flag.StringVar(&udpRange, "udp-port-range", "", "UDP 中继端口范围，如 20000:21000（留空则随机分配）")
	flag.StringVar(&cfg.SSListen, "ss-listen", "", "Shadowsocks 监听地址，如 0.0.0.0:8443（留空则不启用）")
	flag.StringVar(&cfg.SSPassword, "ss-password", os.Getenv("PROXY_PASS"), "Shadowsocks 密码（可改用环境变量 PROXY_PASS）")
	flag.BoolVar(&cfg.Quiet, "quiet", false, "静默模式：不记录含目标地址的访问日志")
	flag.IntVar(&cfg.MaxConns, "max-conns", 0, "最大并发连接数，0 表示不限制")
	showVersion := flag.Bool("version", false, "显示版本号并退出")
	flag.Parse()

	if *showVersion {
		fmt.Println("proxybox " + Version)
		os.Exit(0)
	}

	if udpRange != "" {
		min, max, err := parsePortRange(udpRange)
		if err != nil {
			log.Fatalf("无效的 -udp-port-range %q: %v", udpRange, err)
		}
		cfg.UDPPortMin, cfg.UDPPortMax = min, max
	}
	return cfg
}

// parsePortRange 解析 "min:max" 形式的端口范围。
func parsePortRange(s string) (uint16, uint16, error) {
	var min, max int
	if _, err := fmt.Sscanf(s, "%d:%d", &min, &max); err != nil {
		return 0, 0, fmt.Errorf("格式应为 min:max，如 20000:21000")
	}
	if min < 1 || max < min || max > 65535 {
		return 0, 0, fmt.Errorf("端口范围非法（需 1 ≤ min ≤ max ≤ 65535）")
	}
	return uint16(min), uint16(max), nil
}

// AuthEnabled 判断是否启用认证。
func (c *Config) AuthEnabled() bool {
	return c.User != "" && c.Pass != ""
}
