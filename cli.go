package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// 控制台模式：--cli / --list / --watch / --help（跨平台，macOS / Linux 也能用）

// ---------------------------------------------------------------- 控制台输出

func printReport(r Result) {
	if r.Err != "" {
		fmt.Println("XX " + r.Err)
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
		dur = "刚刚开始"
	}
	fmt.Println(line)
	fmt.Printf("  当前公网 IP   %s\n", r.IP)
	fmt.Printf("  归属          %s\n", geoText(r.Geo))
	fmt.Printf("  本次使用      %s   首次检测 %s\n", dur, fmtTS(r.Start))
	fmt.Printf("  检测结果      %s %s  %s\n", tag, key, sub)
	note := ""
	if r.Checks > 1 {
		note += fmt.Sprintf(" · 第 %d 次观测", r.Checks)
	}
	if r.GapBefore > 900 && !r.NewSess {
		note += fmt.Sprintf(" · 程序停跑 %s（期间 IP 未变）", fmtDurShort(r.GapBefore))
	}
	fmt.Printf("  累计          %d 个不同 IP / %d 段使用记录   %s\n", r.TotalIPs, r.TotalSess, note)
	fmt.Println(line)
	_ = mark
}

func cmdList() {
	storeMu.Lock()
	defer storeMu.Unlock()
	s := store
	if len(s.Sessions) == 0 {
		fmt.Println("还没有任何记录。先跑一次 --cli。")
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
	fmt.Printf("共 %d 个 IP，按最近使用排序：\n", len(keys))
	fmt.Printf("%-18s%-8s%-18s%s\n", "IP", "次数", "累计时长", "最近区间")
	for _, k := range keys {
		a := m[k]
		flag := ""
		if a.count > 1 {
			flag = "  多次"
		}
		fmt.Printf("%-18s%-8d%-18s%s → %s%s\n", a.ip, a.count, fmtDurShort(a.total),
			fmtTS(a.first), fmtTS(a.last), flag)
	}
}

func cmdWatch(sec int) {
	fmt.Printf("%s 监控中，每 %ds 检测一次，Ctrl+C 退出\n", appName, sec)
	var lastIP string
	for {
		r := check()
		if r.Err != "" {
			fmt.Println("[" + fmtTimeOnly(time.Now().Unix()) + "] 检测失败：" + r.ErrDetail)
		} else if r.IP != lastIP {
			key, sub, used := r.verdict()
			tag := "新 IP"
			if lastIP == "" {
				tag = "启动"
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
			fmt.Printf("[%s] %s 已用 %s\n", fmtTimeOnly(time.Now().Unix()), r.IP, fmtDur(r.TS-r.Start))
		}
		time.Sleep(time.Duration(sec) * time.Second)
	}
}
