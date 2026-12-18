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
	app, win, view, target unsafe.Pointer

	statusItem, menu unsafe.Pointer

	status    unsafe.Pointer
	intervalV unsafe.Pointer
	ip        unsafe.Pointer
	badge     unsafe.Pointer
	badgeSub  unsafe.Pointer

	useV, firstV, geoV unsafe.Pointer
	line1, line2       unsafe.Pointer

	histIP, histState, histDur, histWhen [histRows]unsafe.Pointer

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
	applyWindowTheme()
	buildContent()
}

// applyWindowTheme 把背景色和深浅色外观套到窗口上（主题切换时也走这里）
func applyWindowTheme() {
	if du.win == nil {
		return
	}
	C.ipw_set_obj(du.win, sel("setBackgroundColor:"), ipwColor(curPalette().BG, 1))
	C.ipw_set_appearance(du.win, boolInt(darkNow))
}

// buildContent 铺内容区。换语言 / 换主题时整块重建，文案与配色都重新取，避免逐控件改。
func buildContent() {
	view := C.ipw_view(0, 0, C.double(winW), C.double(winH))
	du.view = view
	C.ipw_set_obj(du.win, sel("setContentView:"), view)
	C.ipw_set_obj(du.win, sel("setDelegate:"), du.target)

	add := func(v unsafe.Pointer) { C.ipw_add(view, v) }

	add(newLabel(T("app.name"), 11, 2, true, pad, 6, 200, 18))

	// 右上角：检测间隔 [− N +] 秒 + 状态文字
	du.status = newLabel("", 11, 0, false, winW-pad-250, 8, 250, 18)
	C.ipw_set_int(du.status, sel("setAlignment:"), C.long(1)) // 右对齐
	add(du.status)
	add(newLabel(T("unit.second"), 11, 0, false, winW-pad-282, 8, 18, 18))
	add(newButton("+", "onPlus:", winW-pad-308, 6, 24, 22))
	du.intervalV = newLabel(strconv.Itoa(du.interval), 13, 1, true, winW-pad-358, 9, 46, 18)
	C.ipw_set_int(du.intervalV, sel("setAlignment:"), C.long(1))
	add(du.intervalV)
	add(newButton("−", "onMinus:", winW-pad-388, 6, 24, 22))
	add(newLabel(T("top.interval"), 11, 0, false, winW-pad-462, 9, 72, 18))

	// 大号 IP
	du.ip = newLabel("—", 40, 2, true, pad, 32, winW-pad*2, 56)
	add(du.ip)

	// 徽章 + 补充说明
	du.badge = newLabel(T("badge.waiting"), 15, 2, false, pad, 94, 260, 24)
	add(du.badge)
	du.badgeSub = newLabel("", 12, 0, false, pad+266, 98, winW-pad*2-266, 20)
	add(du.badgeSub)

	// 三张指标卡
	cards := []struct {
		label string
		x, w  float64
	}{{T("card.use"), pad, 320}, {T("card.first"), pad + 332, 320}, {T("card.geo"), pad + 664, winW - pad*2 - 664}}
	vals := make([]unsafe.Pointer, 3)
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
	add(newLabel(T("hist.title"), 11, 0, false, pad, 294, 200, 16))
	cols := []struct {
		title string
		x, w  float64
	}{{T("hist.col_ip"), pad, 170}, {T("hist.col_state"), pad + 170, 120},
		{T("hist.col_dur"), pad + 290, 120}, {T("hist.col_when"), pad + 410, 400}}
	for _, c := range cols {
		add(newLabel(c.title, 11, 0, false, c.x, 316, c.w, 16))
	}
	for i := 0; i < histRows; i++ {
		y := 338.0 + float64(i)*26
		du.histIP[i] = newLabel("", 12, 0, true, cols[0].x, y, 170, 18)
		du.histState[i] = newLabel("", 12, 0, false, cols[1].x, y, 120, 18)
		du.histDur[i] = newLabel("", 12, 0, true, cols[2].x, y, 120, 18)
		du.histWhen[i] = newLabel("", 12, 0, false, cols[3].x, y, 400, 18)
		for _, l := range []unsafe.Pointer{du.histIP[i], du.histState[i], du.histDur[i], du.histWhen[i]} {
			add(l)
		}
	}

	// 底部按钮
	by := winH - 20 - 36
	add(newButton(T("btn.detect"), "onDetect:", pad, by, 120, 36))
	add(newButton(T("btn.copy"), "onCopy:", pad+128, by, 96, 36))
	add(newButton(T("btn.open"), "onOpenDir:", pad+232, by, 150, 36))

	refresh()
}

// ipwColor 把 0xRRGGBB 变成 NSColor
func ipwColor(c uint32, a float64) unsafe.Pointer {
	r, g, b := rgbF(c)
	return C.ipw_color(C.double(r), C.double(g), C.double(b), C.double(a))
}

// rebuildUI 换语言 / 换主题后重建窗口内容与菜单栏菜单
func rebuildUI() {
	applyWindowTheme()
	buildContent()
	buildStatusMenu()
}

// newLabel 用「左上角原点」的坐标建一个标签
func newLabel(text string, size float64, weight int, mono bool, x, y, w, h float64) unsafe.Pointer {
	t := C.CString(text)
	l := C.ipw_label(t, C.double(size), C.int(weight), boolInt(mono))
	C.free(unsafe.Pointer(t))
	C.ipw_set_rect(l, sel("setFrame:"), C.double(x), C.double(winH-y-h), C.double(w), C.double(h))
	C.ipw_set_obj(l, sel("setTextColor:"), ipwColor(curPalette().FG, 1))
	C.ipw_set_bool(l, sel("setSelectable:"), 1)
	return l
}

func newBox(x, y, w, h float64) unsafe.Pointer {
	p := curPalette()
	return C.ipw_box(C.double(x), C.double(winH-y-h), C.double(w), C.double(h),
		ipwColor(p.Card, 1), ipwColor(p.Line, 1))
}

func newButton(title, action string, x, y, w, h float64) unsafe.Pointer {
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
	du.statusItem = C.ipw_status_item(nil)
	buildStatusMenu()
	t := C.CString("IPWatch")
	C.ipw_status_title(du.statusItem, t)
	C.free(unsafe.Pointer(t))
}

// buildStatusMenu 菜单栏菜单：语言、主题都在这里切，当前项打勾
func buildStatusMenu() {
	menu := C.ipw_menu()
	du.menu = menu

	addItem := func(title, action string, tag int, checked bool) {
		t := C.CString(title)
		mi := C.ipw_menu_item(t, du.target, sel(action))
		C.free(unsafe.Pointer(t))
		if tag >= 0 {
			C.ipw_set_int(mi, sel("setTag:"), C.long(tag))
		}
		if checked {
			C.ipw_set_int(mi, sel("setState:"), C.long(1))
		}
		C.ipw_menu_add(menu, mi)
	}

	addItem(T("tray.show"), "onShow:", -1, false)
	addItem(T("tray.copy"), "onCopy:", -1, false)
	addItem(T("tray.open"), "onOpenDir:", -1, false)
	C.ipw_menu_sep(menu)

	for i, l := range langOrder {
		addItem(T("lang."+string(l)), "onLang:", i, langSetting == l)
	}
	C.ipw_menu_sep(menu)
	for i, th := range []themeMode{themeAuto, themeDark, themeLight} {
		addItem(T("theme."+string(th)), "onTheme:", i, themeSetting == th)
	}
	C.ipw_menu_sep(menu)

	addItem(T("tray.reset"), "onResetAsk:", -1, false)
	addItem(T("tray.quit"), "onQuit:", -1, false)

	if du.statusItem != nil {
		C.ipw_set_obj(du.statusItem, sel("setMenu:"), menu)
	}
}

// applyThemeColors 换主题后重建界面（macOS 侧控件颜色都在创建时给定）
func applyThemeColors() {
	if du.win != nil {
		rebuildUI()
	}
}

// ---------------------------------------------------------------- 刷新

func (u *dui) statusText() string {
	if u.busy {
		return T("top.status_busy")
	}
	return Tf("top.status_tick", u.interval, u.countdown)
}

func refresh() {
	p := curPalette()
	setText(du.status, du.statusText())
	setText(du.intervalV, strconv.Itoa(du.interval))

	r := du.last
	if r == nil {
		setColorF(du.badge, p.Muted)
		setText(du.badge, T("badge.waiting"))
		setText(du.badgeSub, "")
		return
	}
	if r.Err != "" {
		setColorF(du.badge, p.Red)
		setText(du.badge, "● "+T("badge.fail"))
		setText(du.badgeSub, r.ErrDetail)
		setText(du.line1, T("err.detect"))
		setText(du.line2, "")
		return
	}

	setText(du.ip, r.IP)
	key, sub, used := r.verdict()
	setText(du.badge, "● "+key)
	if used {
		setColorF(du.badge, p.Red)
	} else {
		setColorF(du.badge, p.Green)
	}
	setText(du.badgeSub, sub)
	setColorF(du.badgeSub, p.Muted)

	setText(du.useV, fmtDur(r.End-r.Start))
	setText(du.firstV, fmtTS(r.Start))
	setText(du.geoV, geoText(r.Geo))

	setText(du.line1, Tf("top.sources_agree", fmtTimeOnly(r.TS), r.Agree, r.OK)+" · "+T("top.only_ipv4"))
	l2 := countsText(r.TotalIPs, r.TotalSess)
	if r.Checks > 1 {
		l2 += Tf("hist.observed", r.Checks)
	}
	setText(du.line2, l2)
	setColorF(du.line1, p.Muted)
	setColorF(du.line2, p.Dim)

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
		state, repeated := T("hist.once"), false
		if row.Count > 1 {
			state, repeated = Tf("hist.used", row.Count), true
		}
		if repeated {
			setColorF(du.histState[i], p.Red)
		} else {
			setColorF(du.histState[i], p.Green)
		}
		setColorF(du.histWhen[i], p.Muted)
		setText(du.histIP[i], row.IP)
		setText(du.histState[i], state)
		setText(du.histDur[i], fmtDur(row.End-row.Start))
		setText(du.histWhen[i], fmtTS(row.Start)+" → "+fmtTimeOnly(row.End))
	}
}

func setText(l unsafe.Pointer, s string) {
	t := C.CString(s)
	C.ipw_set_str(l, sel("setStringValue:"), t)
	C.free(unsafe.Pointer(t))
}

func setColor(l unsafe.Pointer, r, g, b float64) {
	C.ipw_set_obj(l, sel("setTextColor:"), C.ipw_color(C.double(r), C.double(g), C.double(b), 1))
}

// setColorF 直接按色板里的 0xRRGGBB 着色
func setColorF(l unsafe.Pointer, c uint32) {
	C.ipw_set_obj(l, sel("setTextColor:"), ipwColor(c, 1))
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

	t := C.CString(T("ask.title"))
	m := C.CString(Tf("ask.line1_mac", u.interval) + "\n" + T("ask.line2"))
	b1 := C.CString(T("ask.tray_mac"))
	b2 := C.CString(T("ask.quit"))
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
	case 11: // 语言：菜单项 tag = 0..3
		i := int(C.ipw_last_tag())
		if i >= 0 && i < len(langOrder) {
			setLang(string(langOrder[i]))
			savePrefs(string(langSetting), store.Theme)
			rebuildUI()
		}
	case 12: // 主题：菜单项 tag = 0..2
		i := int(C.ipw_last_tag())
		modes := []themeMode{themeAuto, themeDark, themeLight}
		if i >= 0 && i < len(modes) {
			setTheme(string(modes[i]))
			savePrefs(store.Lang, string(themeSetting))
			rebuildUI()
		}
	}
}

//export ipwShouldCloseGo
func ipwShouldCloseGo() C.int {
	if du.closeRequested() {
		return 1
	}
	return 0
}
