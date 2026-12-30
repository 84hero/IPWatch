//go:build windows

package main

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// 窗口过程、消息循环与命中测试

// ---------------------------------------------------------------- 交互

func inRect(r rectT, x, y int32) bool {
	return x >= r.left && x < r.right && y >= r.top && y < r.bottom
}

func (a *App) hitTest(x, y int32) int {
	for i, r := range a.btnRect {
		if inRect(r, x, y) {
			return i
		}
	}
	if inRect(a.minusRect, x, y) {
		return 4
	}
	if inRect(a.plusRect, x, y) {
		return 5
	}
	if inRect(a.boxRect, x, y) {
		return 6
	}
	if !a.hideProxy && inRect(a.proxyBadge, x, y) {
		return 7
	}
	return -1
}

func (a *App) applyInterval(v int) {
	v = clampInterval(v)
	if v == a.interval && !a.editing {
		return
	}
	a.interval = v
	a.countdown = v
	// 写盘丢给后台，别在窗口过程里抢 storeMu（会卡住消息循环）
	go func() {
		storeMu.Lock()
		store.Interval = v
		store.cfgDirty = true
		saveStore(store)
		storeMu.Unlock()
	}()
	a.editing = false
	a.editBuf = strconv.Itoa(v)
	a.invalidate()
}

func (a *App) invalidate() {
	pInvalidateRect.Call(a.hwnd, 0, 0)
}

// setLanguage 切换界面语言：重建字体（字宽变了要重排）、重绘，并把选择写进 config.json
func (a *App) setLanguage(l string) {
	setLang(l)
	savePrefs(string(langSetting), store.Theme)
	a.resetFonts()
	a.layout()
	a.invalidate()
}

// setThemeMode 切换主题：换色板后整窗重绘
func (a *App) setThemeMode(t string) {
	setTheme(t)
	savePrefs(store.Lang, string(themeSetting))
	applyThemeColors()
	a.invalidate()
}

// roundCorners 圆角窗口（WS_POPUP 没有系统边框，靠窗口区域裁出圆角）
func (a *App) roundCorners() {
	r := S(10)
	rgn, _, _ := pCreateRoundRectRgn.Call(0, 0, uintptr(a.w+1), uintptr(a.h+1), uintptr(r*2), uintptr(r*2))
	if rgn != 0 {
		pSetWindowRgn.Call(a.hwnd, rgn, 1)
	}
}

var wndProcCB = syscall.NewCallback(func(hwnd, msg, wparam, lparam uintptr) uintptr {
	a := app
	switch msg {
	case WM_PAINT:
		var ps paintStruct
		hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		a.paint(hdc)
		pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case WM_ERASEBKGND:
		return 1
	case WM_SIZE:
		if a.fLabel == 0 || wparam == 1 { // 1 = SIZE_MINIMIZED
			return 0
		}
		var cr rectT
		pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&cr)))
		if cr.right != a.w || cr.bottom != a.h {
			a.w, a.h = cr.right, cr.bottom
			a.layout()
			a.roundCorners()
			a.invalidate()
		}
		return 0
	case WM_GETMINMAXINFO:
		s := a.scale
		if s <= 0 {
			s = 1
		}
		mmi := (*minmaxInfo)(unsafe.Pointer(lparam))
		mmi.ptMinTrackSize.x = int32(float64(776) * s)
		mmi.ptMinTrackSize.y = int32(float64(639) * s)
		return 0
	case WM_TIMER:
		if wparam == timerQuit {
			pPostQuitMessage.Call(0)
			return 0
		}
		a.countdown--
		atomic.StoreInt64(&beat, time.Now().UnixNano())
		tr("timer cd=%d hidden=%v busy=%v", a.countdown, a.hidden, a.busy)
		if a.countdown <= 0 {
			a.countdown = a.interval
			a.startCheck()
		}
		if !a.hidden {
			a.invalidate()
		}
		return 0
	case WM_APP_DONE:
		a.updateTray()
		if !a.hidden {
			a.invalidate()
		}
		return 0
	case WM_TRAY:
		if debugOn {
			fmt.Fprintf(os.Stderr, "WM_TRAY lparam=%#x hidden=%v\n", lparam, a.hidden)
		}
		switch lparam & 0xffff {
		case WM_LBUTTONUP, WM_LBUTTONDBLCLK:
			if a.hidden {
				a.showWindow()
			} else {
				a.hideWindow()
			}
		case WM_RBUTTONUP:
			a.trayMenu()
		}
		return 0
	case WM_NCHITTEST:
		var pt pointT
		pt.x = int32(int16(lparam & 0xffff))
		pt.y = int32(int16((lparam >> 16) & 0xffff))
		pScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
		if pt.y < a.capH {
			// 标题栏按钮区交回客户区自己处理，其余当系统标题栏（可拖动）
			if inRect(a.capMin, pt.x, pt.y) || inRect(a.capClose, pt.x, pt.y) {
				return HTCLIENT
			}
			return HTCAPTION
		}
		return HTCLIENT
	case WM_SYSCOMMAND:
		if wparam&0xfff0 == SC_MAXIMIZE {
			return 0 // 禁止最大化
		}
	case WM_MOUSEMOVE:
		x, y := int32(int16(lparam&0xffff)), int32(int16((lparam>>16)&0xffff))
		if a.proxyOpen {
			h := a.proxyHoverAt(x, y)
			if h != a.proxyHover {
				a.proxyHover = h
				a.invalidate()
			}
			return 0
		}
		if a.askOpen {
			h := 0
			switch {
			case inRect(a.askTray, x, y):
				h = 1
			case inRect(a.askQuit, x, y):
				h = 2
			case inRect(a.askX, x, y):
				h = 3
			}
			if h != a.askHover {
				a.askHover = h
				a.invalidate()
			}
			return 0
		}
		if y < a.capH {
			h := 0
			if inRect(a.capMin, x, y) {
				h = 1
			}
			if inRect(a.capClose, x, y) {
				h = 2
			}
			if h != a.capHover {
				a.capHover = h
				a.invalidate()
			}
			if a.hover != -1 {
				a.hover = -1
				a.invalidate()
			}
			return 0
		}
		h := a.hitTest(x, y-a.capH)
		if h != a.hover || a.capHover != 0 {
			a.hover = h
			a.capHover = 0
			a.invalidate()
		}
		return 0
	case WM_LBUTTONUP:
		x, y := int32(int16(lparam&0xffff)), int32(int16((lparam>>16)&0xffff))
		if a.proxyOpen {
			a.proxyClick(x, y)
			return 0
		}
		if a.askOpen {
			switch {
			case inRect(a.askTray, x, y):
				a.setCloseAction("tray")
			case inRect(a.askQuit, x, y):
				a.setCloseAction("quit")
			case !inRect(a.askPanel, x, y):
				a.askOpen = false // 点面板外面 = 算了，不关了
				a.askHover = 0
				a.invalidate()
			case inRect(a.askX, x, y):
				a.askOpen = false
				a.askHover = 0
				a.invalidate()
			}
			return 0
		}
		if inRect(a.capClose, x, y) {
			a.requestClose()
			return 0
		}
		if inRect(a.capMin, x, y) {
			pShowWindow.Call(hwnd, SW_MINIMIZE)
			return 0
		}
		switch a.hitTest(x, y-a.capH) {
		case 0:
			a.countdown = a.interval
			a.startCheck()
			a.probeIfStale()
		case 1:
			a.copyIP()
		case 2:
			a.openDir()
		case 4:
			a.applyInterval(a.interval - 5)
		case 5:
			a.applyInterval(a.interval + 5)
		case 6:
			a.editing = true
			a.editBuf = strconv.Itoa(a.interval)
			a.invalidate()
		case 3, 7:
			a.openProxy()
		default:
			if a.editing {
				if v, err := strconv.Atoi(a.editBuf); err == nil {
					a.applyInterval(v)
				} else {
					a.editing = false
					a.invalidate()
				}
			}
		}
		return 0
	case WM_MOUSEWHEEL:
		if a.askOpen {
			return 0
		}
		delta := int16((wparam >> 16) & 0xffff)
		if a.hover == 6 || a.hover == 4 || a.hover == 5 {
			step := 5
			if a.interval >= 60 {
				step = 30
			}
			if delta > 0 {
				a.applyInterval(a.interval + step)
			} else {
				a.applyInterval(a.interval - step)
			}
		}
		return 0
	case WM_CHAR:
		if a.proxyOpen {
			a.proxyKey(wparam)
			return 0
		}
		if a.askOpen {
			if wparam == VK_ESCAPE {
				a.askOpen = false
				a.askHover = 0
				a.invalidate()
			}
			return 0
		}
		if !a.editing {
			return 0
		}
		ch := rune(wparam)
		switch {
		case ch >= '0' && ch <= '9':
			if len(a.editBuf) < 4 {
				if a.editBuf == "0" {
					a.editBuf = ""
				}
				a.editBuf += string(ch)
			}
		case wparam == VK_BACK:
			if len(a.editBuf) > 0 {
				a.editBuf = a.editBuf[:len(a.editBuf)-1]
			}
		case wparam == VK_RETURN:
			if v, err := strconv.Atoi(a.editBuf); err == nil {
				a.applyInterval(v)
			} else {
				a.editing = false
			}
		case wparam == VK_ESCAPE:
			a.editing = false
		}
		a.invalidate()
		return 0
	case WM_CLOSE:
		if debugOn {
			fmt.Fprintf(os.Stderr, "WM_CLOSE trayAdded=%v hidden=%v\n", a.trayAdded, a.hidden)
		}
		if a.trayAdded {
			a.requestClose() // 第一次会问「收进托盘」还是「退出」
			return 0
		}
		pPostQuitMessage.Call(0)
		return 0
	case WM_DESTROY:
		a.removeTray()
		pPostQuitMessage.Call(0)
	case WM_COMMAND: // 托盘菜单如果走命令消息这条路也能响应
		switch wparam & 0xffff {
		case 1:
			a.showWindow()
		case 2:
			a.copyIP()
		case 3:
			a.openDir()
		case 5:
			a.resetCloseAsk()
		case 6:
			a.openProxy()
		case 4:
			a.quitApp()
		case 10, 11, 12, 13: // 语言：中文 / English / 日本語 / 한국어
			a.setLanguage(string(langOrder[(wparam&0xffff)-10]))
		case 20, 21, 22: // 主题：自动 / 暗黑 / 明亮
			mode := []string{"auto", "dark", "light"}[(wparam&0xffff)-20]
			a.setThemeMode(mode)
		}
		return 0
	}
	ret, _, _ := pDefWindowProc.Call(hwnd, msg, wparam, lparam)
	return ret
})

func runGUI() {
	// 关键：窗口、消息队列、定时器都是「按线程」的。不锁线程的话 Go 调度器可能在
	// 两次 syscall 之间把这个 goroutine 挪到别的 OS 线程上，于是 GetMessage 在一个
	// 没有窗口、没有定时器的线程上死等 —— 窗口看着还在、按钮点不动、外部 SendMessage
	// 一律超时，也就是「假死」。所以整个 GUI 必须钉死在一个线程上，永不迁移。
	runtime.LockOSThread()

	app.interval = store.Interval
	app.countdown = app.interval
	app.closeAction = store.CloseAction
	app.editBuf = strconv.Itoa(app.interval)
	startThemeWatcher(app.invalidate) // 主题 auto 时跟随系统深浅色

	hInst, _, _ := pGetModuleHandle.Call(0)
	className := utf16Ptr("IPWatchWnd")
	cursor, _, _ := pLoadCursor.Call(0, 32512) // IDC_ARROW

	wc := wndClassEx{
		size:      uint32(unsafe.Sizeof(wndClassEx{})),
		wndProc:   wndProcCB,
		instance:  hInst,
		cursor:    cursor,
		className: className,
	}
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))

	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)

	// WS_POPUP|WS_SYSMENU + 自绘标题栏：系统边框一个按钮都不画，最大化从根上没有入口
	style := uintptr(WS_POPUP | WS_SYSMENU)
	title := utf16Ptr(appName)

	// 客户区 = 内容 880x660 + 自绘标题栏 32，窗口边框为 0 所以尺寸直接相等
	const clientW, clientH = int32(880), int32(660)
	const capBase = int32(32)
	winW, winH := clientW, clientH+capBase
	x := (int32(sw) - winW) / 2
	y := (int32(sh) - winH) / 2
	if y < 30 {
		y = 30
	}

	hwnd, _, _ := pCreateWindowEx.Call(WS_EX_APPWINDOW, uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)), style,
		uintptr(x), uintptr(y), uintptr(winW), uintptr(winH), 0, 0, hInst, 0)
	app.hwnd = hwnd
	dbgLog("window created hwnd=%v", hwnd)

	// 窗口图标（资源由 rsrc_windows_amd64.syso 提供）
	ic, _, _ := pLoadImage.Call(hInst, 1, 1 /*IMAGE_ICON*/, 0, 0, 0x8000|0x0040)
	if ic == 0 {
		name := utf16Ptr("APP")
		ic, _, _ = pLoadImage.Call(hInst, uintptr(unsafe.Pointer(name)), 1, 0, 0, 0x8000|0x0040)
	}
	app.hIcon = ic
	// 托盘用小号图标（16px），跟标题栏一致
	app.trayIcon = ic
	if sm, _, _ := pLoadImage.Call(hInst, 1, 1, 16, 16, 0x8000); sm != 0 {
		app.trayIcon = sm
	}

	app.scale = 1.0
	if dpi, _, _ := pGetDpiForWindow.Call(hwnd); dpi > 96 {
		app.scale = float64(dpi) / 96.0
		winW = int32(float64(clientW)*app.scale + 0.5)
		winH = int32(float64(clientH)*app.scale+0.5) + S(capBase)
		pSetWindowPos.Call(hwnd, 0, uintptr((int32(sw)-winW)/2), uintptr(max32(0, (int32(sh)-winH)/2-30)),
			uintptr(winW), uintptr(winH), 0x0004|0x0010) // SWP_NOZORDER|SWP_NOACTIVATE
	}
	app.initFonts()

	// 圆角 + 深色（无系统标题栏，靠 DWM 圆角吃掉四角）
	round := int32(DWMWCP_ROUND)
	pDwmSetAttr.Call(hwnd, DWMWA_CORNER_PREF, uintptr(unsafe.Pointer(&round)), 4)

	dbgLog("fonts ok")
	pShowWindow.Call(hwnd, 1)
	pUpdateWindow.Call(hwnd)

	// 客户区尺寸 → 布局
	var cr rectT
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&cr)))
	app.w, app.h = cr.right, cr.bottom
	app.layout()
	app.roundCorners()
	app.startTrayWorker()
	app.addTray()
	if traceOn {
		atomic.StoreInt64(&beat, time.Now().UnixNano())
		startWatchdog()
	}

	if debugOn {
		fmt.Fprintf(os.Stderr, "client=%dx%d minus=%v box=%v plus=%v statusX=%d secX=%d btn=%v\n",
			app.w, app.h, app.minusRect, app.boxRect, app.plusRect, app.statusX, app.secX, app.btnRect)
		fmt.Fprintf(os.Stderr, "tray added=%v icon=%v\n", app.trayAdded, app.trayIcon)
	}

	pSetTimer.Call(hwnd, 1, 1000, 0)
	app.hideProxy = proxyHidden()
	go func() {
		time.Sleep(150 * time.Millisecond)
		app.startCheck()
	}()
	// 配置过代理且没勾「不显示」的话，启动时顺手探一次（只影响状态那一小块）
	if host, port, _, _, _ := proxySpec(); port > 0 {
		app.proxyAddr = proxyAddr(host, port)
		if !app.hideProxy {
			go func() {
				time.Sleep(800 * time.Millisecond)
				app.startProxyProbe()
			}()
		}
	}

	var m msgT
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}
