//go:build darwin && cgo

package main

/*
#cgo darwin LDFLAGS: -framework Cocoa
#include <stdlib.h>
#include "darwin_glue.h"
*/
import "C"

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"time"
	"unsafe"
)

// macOS 原生界面（AppKit）：普通窗口 + 菜单栏图标，控件全部是系统原生控件。
// 记录、判定、检测逻辑复用 store.go / net.go，和 Windows 版共用同一套数据文件。

const (
	winW = 880.0
	winH = 660.0
	pad  = 22.0

	histRows = 7
)

type dui struct {
	app, win, view, target C.id

	status    C.id
	intervalV C.id
	ip        C.id
	badge     C.id
	badgeSub  C.id

	useV, firstV, geoV C.id
	line1, line2       C.id

	histIP, histState, histDur, histWhen [histRows]C.id

	interval  int
	countdown int
	busy      bool
	last      *Result
	closeAct  string

	results chan Result
}

var du = &dui{results: make(chan Result, 1)}

// 选择器字符串只建一次（每秒刷新都在用，别次次 CString）
var selCache = map[string]*C.char{}

func sel(s string) *C.char {
	if p, ok := selCache[s]; ok {
		return p
	}
	p := C.CString(s)
	selCache[s] = p
	return p
}

func attachConsole() {}

// ---------------------------------------------------------------- 入口

func runGUI() {
	// AppKit 的 run loop、窗口、定时器和 Windows 的消息循环一样必须钉在主线程上，
	// 否则 Go 调度器一挪线程，界面就「活着但点不动」。
	runtime.LockOSThread()

	du.interval = store.Interval
	du.countdown = du.interval
	du.closeAct = store.CloseAction

	if C.ipw_register_target() == 0 {
		fmt.Fprintln(os.Stderr, "窗口类注册失败")
		os.Exit(1)
	}

	app := C.ipw_app()
	du.app = app
	C.ipw_set_policy(app, C.long(0)) // NSApplicationActivationPolicyRegular

	target := C.ipw_new_target()
	du.target = target
	C.ipw_set_app_delegate(app, target)

	buildWindow()
	buildStatusItem()

	C.ipw_activate(app)
	C.ipw_show(du.win)

	C.ipw_timer(1.0, target, sel("onTick:"))
	C.ipw_timer(0.5, target, sel("onDetect:"))

	C.ipw_run(app)
}

func buildWindow() {
	title := C.CString("IPWatch")
	win := C.ipw_window(C.double(winW), C.double(winH), title)
	C.free(unsafe.Pointer(title))
	du.win = win

	C.ipw_set_obj(win, sel("setBackgroundColor:"), C.ipw_color(0.043, 0.055, 0.075, 1))

	view := C.ipw_view(0, 0, C.double(winW), C.double(winH))
	du.view = view
	C.ipw_set_obj(win, sel("setContentView:"), view)
	C.ipw_set_obj(win, sel("setDelegate:"), du.target)

	add := func(v C.id) { C.ipw_add(view, v) }

	add(newLabel("IPWATCH", 11, 2, true, pad, 6, 200, 18))

	// 右上角：检测间隔 [− N +] 秒 + 状态文字
	du.status = newLabel("", 11, 0, false, winW-pad-250, 8, 250, 18)
	C.ipw_set_int(du.status, sel("setAlignment:"), C.long(1)) // 右对齐
	add(du.status)
	add(newLabel("秒", 11, 0, false, winW-pad-282, 8, 18, 18))
	add(newButton("+", "onPlus:", winW-pad-308, 6, 24, 22))
	du.intervalV = newLabel(strconv.Itoa(du.interval), 13, 1, true, winW-pad-358, 9, 46, 18)
	C.ipw_set_int(du.intervalV, sel("setAlignment:"), C.long(1))
	add(du.intervalV)
	add(newButton("−", "onMinus:", winW-pad-388, 6, 24, 22))
	add(newLabel("检测间隔", 11, 0, false, winW-pad-462, 9, 72, 18))

	// 大号 IP
	du.ip = newLabel("—", 40, 2, true, pad, 32, winW-pad*2, 56)
	add(du.ip)

	// 徽章 + 补充说明
	du.badge = newLabel("正在检测…", 15, 2, false, pad, 94, 260, 24)
	add(du.badge)
	du.badgeSub = newLabel("", 12, 0, false, pad+266, 98, winW-pad*2-266, 20)
	add(du.badgeSub)

	// 三张指标卡
	cards := []struct {
		label string
		x, w  float64
	}{{"本次使用时长", pad, 320}, {"首次检测", pad + 332, 320}, {"归属", pad + 664, winW - pad*2 - 664}}
	vals := make([]C.id, 3)
	for i, c := range cards {
		add(newBox(c.x, 148, c.w, 86))
		add(newLabel(c.label, 11, 0, false, c.x+14, 158, c.w-28, 16))
		size, weight, mono := 24.0, 2, true
		if i > 0 {
			size, weight, mono = 15.0, 0, false
		}
		vals[i] = newLabel("—", size, weight, mono, c.x+14, 182, c.w-28, 32)
		add(vals[i])
	}
	du.useV, du.firstV, du.geoV = vals[0], vals[1], vals[2]

	// 两行说明
	du.line1 = newLabel("", 12, 0, false, pad, 246, winW-pad*2, 18)
	add(du.line1)
	du.line2 = newLabel("", 12, 0, false, pad, 266, winW-pad*2, 18)
	add(du.line2)

	// 历史表
	add(newLabel("最近记录", 11, 0, false, pad, 294, 200, 16))
	cols := []struct {
		title string
		x, w  float64
	}{{"IP", pad, 170}, {"状态", pad + 170, 120}, {"使用时长", pad + 290, 120}, {"起止时间", pad + 410, 400}}
	for _, c := range cols {
		add(newLabel(c.title, 11, 0, false, c.x, 316, c.w, 16))
	}
	for i := 0; i < histRows; i++ {
		y := 338.0 + float64(i)*26
		du.histIP[i] = newLabel("", 12, 0, true, cols[0].x, y, 170, 18)
		du.histState[i] = newLabel("", 12, 0, false, cols[1].x, y, 120, 18)
		du.histDur[i] = newLabel("", 12, 0, true, cols[2].x, y, 120, 18)
		du.histWhen[i] = newLabel("", 12, 0, false, cols[3].x, y, 400, 18)
		for _, l := range []C.id{du.histIP[i], du.histState[i], du.histDur[i], du.histWhen[i]} {
			add(l)
		}
	}

	// 底部按钮
	by := winH - 20 - 36
	add(newButton("立即检测", "onDetect:", pad, by, 104, 36))
	add(newButton("复制 IP", "onCopy:", pad+112, by, 84, 36))
	add(newButton("打开数据目录", "onOpenDir:", pad+204, by, 118, 36))

	refresh()
}

// newLabel 用「左上角原点」的坐标建一个标签
func newLabel(text string, size float64, weight int, mono bool, x, y, w, h float64) C.id {
	t := C.CString(text)
	l := C.ipw_label(t, C.double(size), C.int(weight), boolInt(mono))
	C.free(unsafe.Pointer(t))
	C.ipw_set_rect(l, sel("setFrame:"), C.double(x), C.double(winH-y-h), C.double(w), C.double(h))
	C.ipw_set_obj(l, sel("setTextColor:"), C.ipw_color(0.88, 0.91, 0.95, 1))
	C.ipw_set_bool(l, sel("setSelectable:"), 1)
	return l
}

func newBox(x, y, w, h float64) C.id {
	return C.ipw_box(C.double(x), C.double(winH-y-h), C.double(w), C.double(h),
		C.ipw_color(0.075, 0.09, 0.115, 1), C.ipw_color(0.16, 0.19, 0.24, 1))
}

func newButton(title, action string, x, y, w, h float64) C.id {
	t := C.CString(title)
	b := C.ipw_button(t, du.target, sel(action), C.double(x), C.double(winH-y-h), C.double(w), C.double(h))
	C.free(unsafe.Pointer(t))
	return b
}

func boolInt(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

func buildStatusItem() {
	menu := C.ipw_menu()
	items := []struct{ title, action string }{
		{"显示 IPWatch", "onShow:"},
		{"复制当前 IP", "onCopy:"},
		{"打开数据目录", "onOpenDir:"},
		{"", ""},
		{"重置关闭询问", "onResetAsk:"},
		{"退出", "onQuit:"},
	}
	for _, it := range items {
		if it.title == "" {
			C.ipw_menu_sep(menu)
			continue
		}
		t := C.CString(it.title)
		mi := C.ipw_menu_item(t, du.target, sel(it.action))
		C.free(unsafe.Pointer(t))
		C.ipw_menu_add(menu, mi)
	}
	item := C.ipw_status_item(menu)
	t := C.CString("IPWatch")
	C.ipw_status_title(item, t)
	C.free(unsafe.Pointer(t))
}

// ---------------------------------------------------------------- 刷新

func (u *dui) statusText() string {
	if u.busy {
		return "正在查询公网 IP…"
	}
	return fmt.Sprintf("每 %ds 自动检测 · 下次 %ds", u.interval, u.countdown)
}

func refresh() {
	setText(du.status, du.statusText())
	setText(du.intervalV, strconv.Itoa(du.interval))

	r := du.last
	if r == nil {
		setColor(du.badge, 0.62, 0.67, 0.74)
		setText(du.badge, "正在检测…")
		setText(du.badgeSub, "")
		return
	}
	if r.Err != "" {
		setColor(du.badge, 0.92, 0.35, 0.35)
		setText(du.badge, "● 检测失败")
		setText(du.badgeSub, r.ErrDetail)
		setText(du.line1, r.Err)
		setText(du.line2, "")
		return
	}

	setText(du.ip, r.IP)
	key, sub, used := r.verdict()
	setText(du.badge, "● "+key)
	if used {
		setColor(du.badge, 0.95, 0.36, 0.36)
	} else {
		setColor(du.badge, 0.36, 0.82, 0.52)
	}
	setText(du.badgeSub, sub)

	setText(du.useV, fmtDur(r.End-r.Start))
	setText(du.firstV, fmtTS(r.Start))
	setText(du.geoV, geoText(r.Geo))

	setText(du.line1, fmt.Sprintf("上次检测 %s · %d/%d 个源一致 · 只跟踪 IPv4",
		fmtTimeOnly(r.TS), r.Agree, r.OK))
	l2 := fmt.Sprintf("%d 个不同 IP · %d 段记录", r.TotalIPs, r.TotalSess)
	if r.Checks > 1 {
		l2 += fmt.Sprintf(" · 第 %d 次观测", r.Checks)
	}
	setText(du.line2, l2)

	rows := history(histRows)
	for i := 0; i < histRows; i++ {
		if i >= len(rows) {
			setText(du.histIP[i], "")
			setText(du.histState[i], "")
			setText(du.histDur[i], "")
			setText(du.histWhen[i], "")
			continue
		}
		row := rows[i]
		state, repeated := "仅此一次", false
		if row.Count > 1 {
			state, repeated = fmt.Sprintf("用过 · 第 %d 次", row.Count), true
		}
		if repeated {
			setColor(du.histState[i], 0.95, 0.36, 0.36)
		} else {
			setColor(du.histState[i], 0.36, 0.82, 0.52)
		}
		setText(du.histIP[i], row.IP)
		setText(du.histState[i], state)
		setText(du.histDur[i], fmtDur(row.End-row.Start))
		setText(du.histWhen[i], fmtTS(row.Start)+" → "+fmtTimeOnly(row.End))
	}
}

func setText(l C.id, s string) {
	t := C.CString(s)
	C.ipw_set_str(l, sel("setStringValue:"), t)
	C.free(unsafe.Pointer(t))
}

func setColor(l C.id, r, g, b float64) {
	C.ipw_set_obj(l, sel("setTextColor:"), C.ipw_color(C.double(r), C.double(g), C.double(b), 1))
}

// ---------------------------------------------------------------- 动作

func (u *dui) detect() {
	if u.busy {
		return
	}
	u.busy = true
	u.countdown = u.interval
	refresh()
	go func() { u.results <- check() }()
}

func (u *dui) tick() {
	select {
	case r := <-u.results:
		u.last = &r
		u.busy = false
		refresh()
	default:
	}
	if u.busy {
		return
	}
	u.countdown--
	if u.last != nil && u.last.Err == "" {
		// 让「本次使用时长」每秒都在跳
		now := time.Now().Unix()
		u.last.End = now
		setText(u.useV, fmtDur(now-u.last.Start))
	}
	if u.countdown <= 0 {
		u.detect()
		return
	}
	setText(u.status, u.statusText())
}

func (u *dui) setInterval(v int) {
	v = clampInterval(v)
	if v == u.interval {
		return
	}
	u.interval = v
	u.countdown = v
	setInterval(v)
	refresh()
}

func (u *dui) copyIP() {
	if u.last == nil || u.last.Err != "" {
		return
	}
	t := C.CString(u.last.IP)
	C.ipw_pasteboard_set(t)
	C.free(unsafe.Pointer(t))
}

func (u *dui) openDir() {
	_ = os.MkdirAll(dataDir, 0o700)
	t := C.CString(dataDir)
	url := C.ipw_msg1(C.ipw_cls(sel("NSURL")), sel("fileURLWithPath:"), C.ipw_str(t))
	C.free(unsafe.Pointer(t))
	ws := C.ipw_msg0(C.ipw_cls(sel("NSWorkspace")), sel("sharedWorkspace"))
	C.ipw_msg1(ws, sel("openURL:"), url)
}

func (u *dui) quit() {
	C.ipw_terminate(u.app)
	os.Exit(0)
}

// closeRequested 处理窗口关闭按钮：第一次问「收进菜单栏」还是「退出」
func (u *dui) closeRequested() bool {
	switch u.closeAct {
	case "quit":
		u.quit()
		return false
	case "tray":
		C.ipw_hide(u.win)
		return false
	}

	t := C.CString("关闭 IPWatch？")
	m := C.CString(fmt.Sprintf("收进菜单栏：继续每 %ds 检测，点菜单栏图标随时唤回窗口。\n直接退出：停止监控（历史记录会保留）。", u.interval))
	b1 := C.CString("收进菜单栏")
	b2 := C.CString("退出程序")
	r := C.ipw_alert(t, m, b1, b2)
	C.free(unsafe.Pointer(t))
	C.free(unsafe.Pointer(m))
	C.free(unsafe.Pointer(b1))
	C.free(unsafe.Pointer(b2))

	if r == 2 {
		u.closeAct = "quit"
		setStoreCloseAction("quit")
		u.quit()
		return false
	}
	u.closeAct = "tray"
	setStoreCloseAction("tray")
	C.ipw_hide(u.win)
	return false
}

func setStoreCloseAction(v string) {
	storeMu.Lock()
	store.CloseAction = v
	store.cfgDirty = true
	saveStore(store)
	storeMu.Unlock()
}

// ---------------------------------------------------------------- AppKit 回调（都在主线程）

//export ipwEventGo
func ipwEventGo(code C.int) {
	switch int(code) {
	case 1:
		du.detect()
	case 2:
		du.copyIP()
	case 3:
		du.openDir()
	case 4:
		du.setInterval(du.interval + 5)
	case 5:
		du.setInterval(du.interval - 5)
	case 6:
		C.ipw_show(du.win)
		C.ipw_activate(du.app)
	case 7:
		du.quit()
	case 8:
		du.closeAct = ""
		setStoreCloseAction("")
		refresh()
	case 9:
		du.tick()
	}
}

//export ipwShouldCloseGo
func ipwShouldCloseGo() C.int {
	if du.closeRequested() {
		return 1
	}
	return 0
}
