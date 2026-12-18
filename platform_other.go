//go:build !windows && (!darwin || !cgo)

package main

import "fmt"

// 没有图形界面的平台：命令行版本。
// 记录格式、判定逻辑、检测逻辑与 Windows / macOS 图形版完全一致，数据文件也能互通。
//
// 注意 macOS 默认走 gui_darwin.go 的原生界面；只有用 CGO_ENABLED=0 编译时才落到这里。

func attachConsole() {}

// runGUI 在没有界面的平台上退化成「打印一次命令行报告」。
func runGUI() {
	fmt.Println("这个平台没有图形界面，已直接输出一次报告。")
	fmt.Println("可用参数：--cli（看一次）、--watch（常驻监控）、--list（历史汇总）。")
	fmt.Println()
	printReport(check())
}
