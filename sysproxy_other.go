//go:build !windows

package main

import (
	"os"
	"strings"
)

// systemProxySpec 非 Windows 平台：只认环境变量里的 http_proxy / HTTPS_PROXY
// （macOS 的系统代理在面板里手填即可，这里不做 scutil 解析，避免额外进程调用）
func systemProxySpec() string {
	for _, k := range []string{"https_proxy", "HTTPS_PROXY", "http_proxy", "HTTP_PROXY", "all_proxy", "ALL_PROXY"} {
		v := strings.TrimSpace(os.Getenv(k))
		if v == "" {
			continue
		}
		if i := strings.Index(v, "://"); i >= 0 {
			v = v[i+3:]
		}
		v = strings.TrimSuffix(v, "/")
		if i := strings.LastIndex(v, "@"); i >= 0 { // 去掉 user:pass@
			v = v[i+1:]
		}
		if _, _, _, _, _, err := parseProxySpec(v); err == nil {
			return v
		}
	}
	return ""
}
