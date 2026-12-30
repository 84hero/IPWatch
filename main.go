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

	// 语言 / 主题：先按配置初始化，命令行参数可覆盖
	setLang(store.Lang)
	setTheme(store.Theme)
	applyThemeColors()

	mode := "gui"
	intervalSet := false
	watchSec := 0
	proxyArg := ""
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
		case "--proxy":
			if i+1 < len(os.Args) {
				proxyArg = os.Args[i+1]
				mode = "proxy"
				i++
			}
		case "--proxy-scan":
			mode = "proxyscan"
		case "--interval":
			if i+1 < len(os.Args) {
				if v, err := strconv.Atoi(os.Args[i+1]); err == nil {
					setInterval(v)
					intervalSet = true
					i++
				}
			}
		case "--lang":
			if i+1 < len(os.Args) {
				setLang(os.Args[i+1])
				savePrefs(string(langSetting), store.Theme)
				i++
			}
		case "--theme":
			if i+1 < len(os.Args) {
				setTheme(os.Args[i+1])
				savePrefs(store.Lang, string(themeSetting))
				i++
			}
		case "--help", "-h":
			mode = "help"
		}
	}

	// 只改间隔：设置完就退出，不弹窗
	if intervalSet && mode == "gui" {
		attachConsole()
		fmt.Printf(T("cli.interval_set")+"\n", store.Interval)
		return
	}

	if mode == "gui" {
		runGUI()
		return
	}

	attachConsole()
	switch mode {
	case "cli":
		r := check()
		printReport(r)
		if proxyConfigured() {
			host, port, typ, user, pass := proxySpec()
			printProxyReport(probeProxy(host, port, typ, user, pass, r.IP))
		}
	case "list":
		cmdList()
	case "watch":
		cmdWatch(watchSec)
	case "proxy":
		host, port, typ, user, pass, err := parseProxySpec(proxyArg)
		if err != nil {
			fmt.Println(T("proxy.bad_addr"))
			return
		}
		setProxySpec(host, port, normalizeProxyType(typ), user, pass)
		setProxyHidden(false) // 命令行配的代理默认显示在界面上
		printProxyReport(probeProxy(host, port, typ, user, pass, detectIPv4().ip))
	case "proxyscan":
		cmdProxyScan()
	default:
		fmt.Println(T("cli.title"))
		fmt.Println("  IPWatch.exe              " + T("cli.help_gui"))
		fmt.Println("  IPWatch.exe --cli        " + T("cli.help_cli"))
		fmt.Println("  IPWatch.exe --watch[N]   " + T("cli.help_watch"))
		fmt.Println("  IPWatch.exe --list       " + T("cli.help_list"))
		fmt.Println("  IPWatch.exe --interval N " + T("cli.help_interval"))
		fmt.Println("  IPWatch.exe --proxy 127.0.0.1:7890   " + T("cli.help_proxy"))
		fmt.Println("  IPWatch.exe --proxy-scan             " + T("cli.help_proxy_scan"))
		fmt.Println("  IPWatch.exe --lang zh|en|ja|ko   " + T("cli.help_lang"))
		fmt.Println("  IPWatch.exe --theme auto|dark|light   " + T("cli.help_theme"))
	}
}
