//go:build !windows && (!darwin || !cgo)

package main

import "fmt"

// 没有图形界面的平台：命令行版本。
// 记录格式、判定逻辑、检测逻辑与 Windows / macOS 图形版完全一致，数据文件也能互通。
//
// 注意 macOS 默认走 gui_darwin.go 的原生界面；只有用 CGO_ENABLED=0 编译时才落到这里。

func attachConsole() {}

// applyThemeColors 无界面平台没有颜色可改
func applyThemeColors() {}

// startThemeWatcher 无界面平台不需要跟随系统外观
func startThemeWatcher(onChange func()) {}

// runGUI 在没有界面的平台上退化成「打印一次命令行报告」。
func runGUI() {
	fmt.Println(T("cli.no_gui"))
	fmt.Println(T("cli.hint_args"))
	fmt.Println()
	printReport(check())
}
