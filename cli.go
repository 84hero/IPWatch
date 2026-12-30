package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// 控制台模式：--cli / --list / --watch / --help（跨平台，macOS / Linux 也能用）

// ---------------------------------------------------------------- 控制台输出

// dispW 估算一段文字占几个终端列（中日韩全角算 2 列，其余算 1 列）
func dispW(s string) int {
	w := 0
	for _, r := range s {
		switch {
		case r >= 0x1100 && r <= 0x115F, // 韩文字母
			r >= 0x2E80 && r <= 0xA4CF, // 中日韩部首、假名、汉字
			r >= 0xAC00 && r <= 0xD7A3, // 韩文音节
			r >= 0xF900 && r <= 0xFAFF, // 兼容汉字
			r >= 0xFE30 && r <= 0xFE6F, // 兼容标点
			r >= 0xFF00 && r <= 0xFF60, // 全角 ASCII
			r >= 0xFFE0 && r <= 0xFFE6:
			w += 2
		default:
			w++
		}
	}
	return w
}

// padLabel 按显示宽度右补空格，让四种语言的行首对齐
func padLabel(s string, w int) string {
	n := dispW(s)
	if n >= w {
		return s + " "
	}
	return s + strings.Repeat(" ", w-n)
}

// plural 英文单复数（其他语言不会用到）
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func printReport(r Result) {
	if r.Err != "" {
		fmt.Println("XX " + T("err.detect"))
		fmt.Printf("   %s\n", r.ErrDetail)
		return
	}
	key, sub, used := r.verdict()
	mark, tag := "OK", "✔"
	if used {
		mark, tag = "XX", "✖"
	}
	line := strings.Repeat("─", 58)
	dur := fmtDur(r.TS - r.Start)
	if r.TS-r.Start < 60 {
		dur = T("cli.just_now")
	}
	fmt.Println(line)
	fmt.Printf("  %s%s\n", padLabel(T("cli.cur_ip"), 14), r.IP)
	fmt.Printf("  %s%s\n", padLabel(T("cli.geo"), 14), geoText(r.Geo))
	fmt.Printf("  %s%s   %s %s\n", padLabel(T("cli.session"), 14), dur,
		padLabel(T("cli.first"), 10), fmtTS(r.Start))
	fmt.Printf("  %s%s %s  %s\n", padLabel(T("cli.verdict"), 14), tag, key, sub)
	note := ""
	if r.Checks > 1 {
		note += Tf("hist.observed", r.Checks)
	}
	if r.GapBefore > 900 && !r.NewSess {
		note += " · " + Tf("dur.probe", fmtDurShort(r.GapBefore))
	}
	var totals string
	if curLang == langEN {
		totals = fmt.Sprintf(T("cli.totals_en"), r.TotalIPs, plural(r.TotalIPs, "", "s"),
			r.TotalSess, plural(r.TotalSess, "", "s"), note)
	} else {
		totals = Tf("cli.totals_line", r.TotalIPs, r.TotalSess, note)
	}
	fmt.Printf("  %s%s\n", padLabel(T("cli.total"), 14), totals)
	fmt.Println(line)
	_ = mark
}

func cmdList() {
	storeMu.Lock()
	defer storeMu.Unlock()
	s := store
	if len(s.Sessions) == 0 && len(s.ProxySessions) == 0 {
		fmt.Println(T("cli.no_records"))
		return
	}
	type agg struct {
		ip    string
		count int
		total int64
		first int64
		last  int64
	}
	m := map[string]*agg{}
	var keys []string
	for _, ss := range s.Sessions {
		a := m[ss.IP]
		if a == nil {
			a = &agg{ip: ss.IP, first: ss.Start, last: ss.End}
			m[ss.IP] = a
			keys = append(keys, ss.IP)
		}
		a.count++
		a.total += ss.End - ss.Start
		if ss.Start < a.first {
			a.first = ss.Start
		}
		if ss.End > a.last {
			a.last = ss.End
		}
	}
	sort.Slice(keys, func(i, j int) bool { return m[keys[i]].last > m[keys[j]].last })
	if len(keys) > 0 {
		if curLang == langEN {
			fmt.Printf(T("cli.list_head_en")+"\n", len(keys), plural(len(keys), "", "s"))
		} else {
			fmt.Println(Tf("cli.list_head", len(keys)))
		}
		fmt.Println(T("cli.list_col"))
		for _, k := range keys {
			a := m[k]
			flag := ""
			if a.count > 1 {
				flag = "  " + T("cli.multi")
			}
			fmt.Printf("%-18s%-8d%-18s%s → %s%s\n", a.ip, a.count, fmtDurShort(a.total),
				fmtTS(a.first), fmtTS(a.last), flag)
		}
	}

	// 代理出口记录单独列一段，和直连记录分开看
	if len(s.ProxySessions) > 0 {
		pm := map[string]*agg{}
		var pk []string
		for _, ss := range s.ProxySessions {
			a := pm[ss.IP]
			if a == nil {
				a = &agg{ip: ss.IP, first: ss.Start, last: ss.End}
				pm[ss.IP] = a
				pk = append(pk, ss.IP)
			}
			a.count++
			a.total += ss.End - ss.Start
			if ss.Start < a.first {
				a.first = ss.Start
			}
			if ss.End > a.last {
				a.last = ss.End
			}
		}
		sort.Slice(pk, func(i, j int) bool { return pm[pk[i]].last > pm[pk[j]].last })
		fmt.Println()
		fmt.Println(T("kind.proxy") + " · " + Tf("cli.list_head", len(pk)))
		for _, k := range pk {
			a := pm[k]
			fmt.Printf("%-18s%-8d%-18s%s → %s\n", a.ip, a.count, fmtDurShort(a.total),
				fmtTS(a.first), fmtTS(a.last))
		}
	}
}

func cmdWatch(sec int) {
	fmt.Println(Tf("cli.watch_head", appName, sec))
	var lastIP string
	for {
		r := check()
		if r.Err != "" {
			fmt.Println("[" + fmtTimeOnly(time.Now().Unix()) + "] " + T("cli.watch_fail") + r.ErrDetail)
		} else if r.IP != lastIP {
			key, sub, used := r.verdict()
			tag := T("cli.watch_new")
			if lastIP == "" {
				tag = T("cli.watch_boot")
			}
			mark := "✔"
			if used {
				mark = "✖"
			}
			fmt.Printf("\n== %s ==  %s  @ %s\n", tag, r.IP, fmtTS(r.TS))
			fmt.Printf("           %s\n", geoText(r.Geo))
			fmt.Printf("           %s %s   %s\n", mark, key, sub)
			lastIP = r.IP
		} else {
			fmt.Printf("[%s] %s %s\n", fmtTimeOnly(time.Now().Unix()), r.IP,
				Tf("cli.elapsed", fmtDur(r.TS-r.Start)))
		}
		time.Sleep(time.Duration(sec) * time.Second)
	}
}

// ---------------------------------------------------------------- 代理检测输出

// printProxyReport 打印一次代理探测结果（直连 / 出口 / 是否有区别）
func printProxyReport(st ProxyState) {
	line := strings.Repeat("─", 58)
	fmt.Println(line)
	fmt.Printf("  %s%s\n", padLabel(T("cli.proxy"), 14), proxySummary(st))
	if st.DirectIP != "" {
		fmt.Printf("  %s%s\n", padLabel(T("proxy.direct"), 14), st.DirectIP)
	}
	if st.OK {
		if g := geoText(st.ExitGeo); g != "—" {
			fmt.Printf("  %s%s\n", padLabel(T("cli.geo"), 14), g)
		}
	}
	fmt.Printf("  %s%dms\n", padLabel(T("cli.lat"), 14), st.Latency)
	if st.OK && !st.Same {
		fmt.Printf("  %s%s\n", padLabel(T("cli.total"), 14), T("cli.proxy_recorded"))
	}
	fmt.Println(line)
}

// cmdProxyScan 扫描本机常见代理端口
func cmdProxyScan() {
	list := scanLocalProxies()
	if len(list) == 0 {
		fmt.Println(T("cli.proxy_none"))
		return
	}
	var addrs []string
	for _, st := range list {
		addrs = append(addrs, st.Addr)
	}
	fmt.Println(Tf("proxy.scanned", len(list), strings.Join(addrs, ", ")))
	for _, st := range list {
		fmt.Printf("  %-18s%-8s%4dms\n", st.Addr, strings.ToUpper(st.Type), st.Latency)
	}
}
