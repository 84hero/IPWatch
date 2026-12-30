//go:build windows

package main

import (
	"fmt"
	"os"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

// 系统托盘、窗口显隐、关闭行为、按钮动作

// ---------------------------------------------------------------- 托盘

func copyU16(dst []uint16, s string) {
	u := utf16.Encode([]rune(s))
	if len(u) > len(dst)-1 {
		u = u[:len(dst)-1]
	}
	copy(dst, u)
	dst[len(u)] = 0
}

func (a *App) trayTip() string {
	tip := "IPWatch · 正在检测"
	if a.last != nil {
		if a.last.Err != "" {
			tip = "IPWatch · 检测失败"
		} else {
			key, _, _ := a.last.verdict()
			tip = fmt.Sprintf("IPWatch · %s · %s", a.last.IP, key)
		}
	}
	return tip
}

func (a *App) addTray() {
	a.nid = notifyIconData{}
	a.nid.cbSize = uint32(unsafe.Sizeof(a.nid))
	a.nid.hWnd = a.hwnd
	a.nid.uID = 1
	a.nid.uFlags = NIF_MESSAGE | NIF_ICON | NIF_TIP
	a.nid.uCallbackMessage = WM_TRAY
	a.nid.hIcon = a.trayIcon
	copyU16(a.nid.szTip[:], a.trayTip())
	ok, _, _ := pShellNotifyIcon.Call(NIM_ADD, uintptr(unsafe.Pointer(&a.nid)))
	a.trayAdded = ok != 0
}

func (a *App) updateTray() {
	// 注意：Shell_NotifyIcon 不能在窗口过程里直接调，会把自己的消息循环卡死，
	// 所以统一丢给托盘工作线程去做
	a.queueTray(trayOp{kind: 1})
}

func (a *App) removeTray() {
	a.queueTray(trayOp{kind: 3})
}

// trayIconData 每次都新建一份 NOTIFYICONDATA，避免和工作线程抢同一块内存
func (a *App) trayIconData(flags uint32, tip, title, msg string) notifyIconData {
	d := notifyIconData{}
	d.cbSize = uint32(unsafe.Sizeof(d))
	d.hWnd = a.hwnd
	d.uID = 1
	d.uFlags = flags
	d.hIcon = a.trayIcon
	if tip != "" {
		copyU16(d.szTip[:], tip)
	}
	if msg != "" {
		d.dwInfoFlags = 1 // NIIF_INFO
		copyU16(d.szInfoTitle[:], title)
		copyU16(d.szInfo[:], msg)
	}
	return d
}

type trayOp struct {
	kind  int // 1 更新提示，2 气泡，3 删除
	title string
	msg   string
}

var trayCh = make(chan trayOp, 32)

// queueTray 非阻塞投递，窗口过程立刻返回
func (a *App) queueTray(op trayOp) {
	select {
	case trayCh <- op:
	default:
	}
}

func (a *App) startTrayWorker() {
	go func() {
		for op := range trayCh {
			if !a.trayAdded && op.kind != 1 {
				continue
			}
			tr("tray op %d begin", op.kind)
			switch op.kind {
			case 1:
				if !a.trayAdded {
					continue
				}
				d := a.trayIconData(NIF_TIP, a.trayTip(), "", "")
				pShellNotifyIcon.Call(NIM_MODIFY, uintptr(unsafe.Pointer(&d)))
			case 2:
				if !a.trayAdded {
					continue
				}
				d := a.trayIconData(NIF_TIP|NIF_INFO, a.trayTip(), op.title, op.msg)
				pShellNotifyIcon.Call(NIM_MODIFY, uintptr(unsafe.Pointer(&d)))
			case 3:
				if !a.trayAdded {
					continue
				}
				d := a.trayIconData(0, "", "", "")
				pShellNotifyIcon.Call(NIM_DELETE, uintptr(unsafe.Pointer(&d)))
				a.trayAdded = false
			}
			tr("tray op %d end", op.kind)
		}
	}()
}

func (a *App) showWindow() {
	a.hidden = false
	if ic, _, _ := pIsIconic.Call(a.hwnd); ic != 0 {
		pShowWindow.Call(a.hwnd, SW_RESTORE)
	} else {
		pShowWindow.Call(a.hwnd, SW_SHOW)
	}
	pSetForegroundWin.Call(a.hwnd)
	a.invalidate()
}

func (a *App) hideWindow() {
	a.hidden = true
	pShowWindow.Call(a.hwnd, SW_HIDE)
	if debugOn {
		fmt.Fprintln(os.Stderr, "hideWindow called")
	}
	// 第一次收起时提示一下，免得以为程序没了
	if a.trayAdded && !a.tipShown {
		a.tipShown = true
		a.queueTray(trayOp{kind: 2, title: T("tray.tip_title"),
			msg: T("tray.tip_msg")})
	}
}

func (a *App) trayMenu() {
	menu, _, _ := pCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	add := func(id uintptr, text string) {
		pAppendMenu.Call(menu, 0, id, uintptr(unsafe.Pointer(utf16Ptr(text))))
	}
	add(1, T("tray.show"))
	add(2, T("tray.copy"))
	add(3, T("tray.open"))
	add(6, T("tray.proxy"))
	pAppendMenu.Call(menu, 0x800, 0, 0) // MF_SEPARATOR

	// 语言子菜单：当前语言打勾
	langMenu, _, _ := pCreatePopupMenu.Call()
	for i, l := range langOrder {
		flags := uintptr(0)
		if langSetting == l {
			flags = 0x8 // MF_CHECKED
		}
		pAppendMenu.Call(langMenu, flags, uintptr(10+i), uintptr(unsafe.Pointer(utf16Ptr(T("lang."+string(l))))))
	}
	pAppendMenu.Call(menu, 0x10, langMenu, uintptr(unsafe.Pointer(utf16Ptr(T("tray.lang")))))

	// 主题子菜单：当前主题打勾
	themeMenu, _, _ := pCreatePopupMenu.Call()
	for i, t := range []struct {
		key  string
		mode themeMode
	}{{"theme.auto", themeAuto}, {"theme.dark", themeDark}, {"theme.light", themeLight}} {
		flags := uintptr(0)
		if themeSetting == t.mode {
			flags = 0x8
		}
		pAppendMenu.Call(themeMenu, flags, uintptr(20+i), uintptr(unsafe.Pointer(utf16Ptr(T(t.key)))))
	}
	pAppendMenu.Call(menu, 0x10, themeMenu, uintptr(unsafe.Pointer(utf16Ptr(T("tray.theme")))))

	pAppendMenu.Call(menu, 0x800, 0, 0)
	add(5, T("tray.reset"))
	add(4, T("tray.quit"))

	var pt pointT
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForegroundWin.Call(a.hwnd) // 否则菜单点外面不消失
	// 菜单项的点击由 WM_COMMAND 送回来（见 WndProc 的 WM_COMMAND 分支）
	pTrackPopupMenu.Call(menu, TPM_RIGHTBUTTON, uintptr(pt.x), uintptr(pt.y), 0, a.hwnd, 0)
	pDestroyMenu.Call(themeMenu)
	pDestroyMenu.Call(langMenu)
	pDestroyMenu.Call(menu)
	pPostMessage.Call(a.hwnd, 0 /*WM_NULL*/, 0, 0)
}

// requestClose 关闭按钮的行为：没选过就问一次，选过就照上次的选择做
func (a *App) requestClose() {
	switch a.closeAction {
	case "tray":
		a.hideWindow()
	case "quit":
		a.quitApp()
	default:
		a.askOpen = true
		a.askHover = 0
		a.capHover = 0
		a.invalidate()
	}
}

// saveCloseAction 先改内存里的，再丢后台写盘（窗口过程里不做阻塞操作）
func (a *App) saveCloseAction(act string) {
	a.closeAction = act
	go func() {
		storeMu.Lock()
		store.CloseAction = act
		store.cfgDirty = true
		saveStore(store)
		storeMu.Unlock()
	}()
}

// setCloseAction 记住选择并立刻执行
func (a *App) setCloseAction(act string) {
	a.askOpen = false
	a.askHover = 0
	a.saveCloseAction(act)
	if act == "quit" {
		a.quitApp()
		return
	}
	a.hideWindow()
}

// resetCloseAsk 清掉记忆，下次点关闭还会问
func (a *App) resetCloseAsk() {
	a.saveCloseAction("")
}

func (a *App) quitApp() {
	a.askOpen = false
	a.removeTray() // 丢给工作线程删图标
	a.quitting = true
	// 等一小会儿让托盘图标删干净再退出（PostQuitMessage 只能在 UI 线程发）
	pSetTimer.Call(a.hwnd, timerQuit, 150, 0)
}

func (a *App) startCheck() {
	if a.busy {
		return
	}
	a.busy = true
	a.invalidate()
	go func() {
		tr("check begin")
		r := check()
		tr("check end ip=%q err=%q", r.IP, r.Err)
		dbgLog("check done ip=%q err=%q agree=%d/%d", r.IP, r.Err, r.Agree, r.OK)
		app.last = &r
		app.busy = false
		pPostMessage.Call(app.hwnd, WM_APP_DONE, 0, 0)
		tr("post WM_APP_DONE")
	}()
}

func (a *App) copyIP() {
	if a.last == nil || a.last.Err != "" {
		return
	}
	if ok, _, _ := pOpenClipboard.Call(a.hwnd); ok == 0 {
		return
	}
	defer pCloseClipboard.Call()
	pEmptyClipboard.Call()
	u := utf16.Encode([]rune(a.last.IP))
	u = append(u, 0)
	sz := uintptr(len(u) * 2)
	h, _, _ := pGlobalAlloc.Call(GMEM_MOVEABLE, sz)
	if h == 0 {
		return
	}
	ptr, _, _ := pGlobalLock.Call(h)
	if ptr == 0 {
		return
	}
	hdr := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(u))
	copy(hdr, u)
	pGlobalUnlock.Call(h)
	pSetClipboardData.Call(CF_UNICODETEXT, h)
}

func (a *App) openDir() {
	_ = os.MkdirAll(dataDir, 0o755)
	verb, _ := syscall.UTF16PtrFromString("open")
	target, _ := syscall.UTF16PtrFromString(dataDir)
	pShellExecute.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, 1)
}
