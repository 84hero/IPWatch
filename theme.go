package main

import (
	"os/exec"
	"strings"
)

// 主题：auto（跟随系统）/ dark（暗黑）/ light（明亮）
//
// 所有颜色集中在 palette 里，Windows 自绘与 macOS 原生控件都取同一份色板，
// 切换主题时只换色板再重绘，不重建窗口。

type themeMode string

const (
	themeAuto  themeMode = "auto"
	themeDark  themeMode = "dark"
	themeLight themeMode = "light"
)

type palette struct {
	BG, Card, Line, FG, Muted, Dim      uint32
	Accent, AccentFG, AccentHover       uint32
	Hover                               uint32
	Green, Red, GreenB, RedB            uint32
	TitleBG, CloseHover, Shadow, Dialog uint32
}

var palDark = palette{
	BG: 0x0e1014, Card: 0x171a21, Line: 0x242a35, FG: 0xe8ecf3, Muted: 0x8b93a1, Dim: 0x6f7a8a,
	Accent: 0x4ea1ff, AccentFG: 0x0b1118, AccentHover: 0x6bb4ff, Hover: 0x2d3543,
	Green: 0x35d07f, Red: 0xff5f6d, GreenB: 0x13301f, RedB: 0x3a1d22,
	TitleBG: 0x12141a, CloseHover: 0xc42b1c, Shadow: 0x07080b, Dialog: 0x1e232c,
}

var palLight = palette{
	BG: 0xf4f6f9, Card: 0xffffff, Line: 0xdde2ea, FG: 0x171a20, Muted: 0x59616f, Dim: 0x8a92a0,
	Accent: 0x2f6fed, AccentFG: 0xffffff, AccentHover: 0x1b5bd6, Hover: 0xe4e9f2,
	Green: 0x0f8a56, Red: 0xd92b39, GreenB: 0xe2f7ec, RedB: 0xfde9eb,
	TitleBG: 0xe9ecf2, CloseHover: 0xe81123, Shadow: 0xc6ccd6, Dialog: 0xffffff,
}

var themeSetting = themeAuto

// darkNow 是当前实际是否暗色（auto 解析后）
var darkNow = true

func normTheme(s string) themeMode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "dark":
		return themeDark
	case "light":
		return themeLight
	}
	return themeAuto
}

func setTheme(s string) {
	themeSetting = normTheme(s)
	switch themeSetting {
	case themeDark:
		darkNow = true
	case themeLight:
		darkNow = false
	default:
		darkNow = systemDark()
	}
}

func curPalette() palette {
	if darkNow {
		return palDark
	}
	return palLight
}

// 把 0xRRGGBB 拆成 0..1 的浮点，macOS 的 CGColor 用
func rgbF(c uint32) (float64, float64, float64) {
	return float64((c>>16)&0xff) / 255, float64((c>>8)&0xff) / 255, float64(c&0xff) / 255
}

// readDefaults 读 macOS 的 defaults（非 darwin 上会因为找不到可执行文件而返回空）
func readDefaults(key string) string {
	out, err := exec.Command("defaults", "read", "-g", key).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
