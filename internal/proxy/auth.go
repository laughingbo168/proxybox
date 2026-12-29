package proxy

import (
	"crypto/subtle"
	"encoding/base64"
	"strings"
	"time"
)

// authFailDelay 是认证失败后的延迟，用于减缓暴力破解。
const authFailDelay = 500 * time.Millisecond

// authorizeBasic 校验 HTTP Basic 认证（Proxy-Authorization 头）。
func (c *Config) authorizeBasic(proxyAuth string) bool {
	if !c.AuthEnabled() {
		return true
	}
	const prefix = "Basic "
	if !strings.HasPrefix(proxyAuth, prefix) {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(proxyAuth[len(prefix):]))
	if err != nil {
		return false
	}
	user, pass, ok := strings.Cut(string(raw), ":")
	if !ok {
		return false
	}
	return c.checkUserPass(user, pass)
}

// checkUserPass 用恒定时间比较用户名与密码，避免时序侧信道。
func (c *Config) checkUserPass(user, pass string) bool {
	userOK := subtle.ConstantTimeCompare([]byte(user), []byte(c.User)) == 1
	passOK := subtle.ConstantTimeCompare([]byte(pass), []byte(c.Pass)) == 1
	return userOK && passOK
}
