// IPWatch — 公网 IPv4 使用时间 / 是否用过
//
// 单个 exe，双击即用；命令行加 --cli / --watch / --list。
// 存档在 %USERPROFILE%\.ipwatch\ipwatch.json。

package main

import (
	"fmt"
	"os"
	"strconv"
)

// ---------------------------------------------------------------- 入口

func main() {
	initPaths()
	store = loadStore()

	mode := "gui"
	intervalSet := false
	watchSec := 0
	for i := 1; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--cli":
			mode = "cli"
		case "--list":
			mode = "list"
		case "--watch":
			mode = "watch"
			watchSec = store.Interval
			if i+1 < len(os.Args) {
				if v, err := strconv.Atoi(os.Args[i+1]); err == nil {
					watchSec = v
					i++
				}
			}
		case "--interval":
			if i+1 < len(os.Args) {
				if v, err := strconv.Atoi(os.Args[i+1]); err == nil {
					setInterval(v)
					intervalSet = true
					i++
				}
			}
		case "--help", "-h":
			mode = "help"
		}
	}

	// 只改间隔：设置完就退出，不弹窗
	if intervalSet && mode == "gui" {
		attachConsole()
		fmt.Printf("检测间隔已设为 %d 秒\n", store.Interval)
		return
	}

	if mode == "gui" {
		runGUI()
		return
	}

	attachConsole()
	switch mode {
	case "cli":
		printReport(check())
	case "list":
		cmdList()
	case "watch":
		cmdWatch(watchSec)
	default:
		fmt.Println("IPWatch — 公网 IPv4 使用时间 / 是否用过")
		fmt.Println("  IPWatch.exe              打开窗口")
		fmt.Println("  IPWatch.exe --cli        命令行输出一次")
		fmt.Println("  IPWatch.exe --watch[=N]  控制台常驻监控")
		fmt.Println("  IPWatch.exe --list       历史汇总")
		fmt.Println("  IPWatch.exe --interval N 设置检测间隔")
	}
}
