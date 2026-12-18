//go:build !windows

package main

import "strings"

// macOS / Linux 的系统语言与外观探测（Windows 的实现在 platform_windows.go）

func systemLang() langCode {
	loc := strings.ToLower(readDefaults("AppleLocale")) // 形如 zh_CN / ja_JP
	switch {
	case strings.HasPrefix(loc, "zh"):
		return langZH
	case strings.HasPrefix(loc, "ja"):
		return langJA
	case strings.HasPrefix(loc, "ko"):
		return langKO
	case loc != "":
		return langEN
	}
	return langEN
}

// systemDark macOS 下 AppleInterfaceStyle=Dark 表示深色模式
func systemDark() bool {
	return readDefaults("AppleInterfaceStyle") == "Dark"
}
