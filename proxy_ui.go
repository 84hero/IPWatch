//go:build windows

package main

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// 代理检测面板：输入本机代理地址、自动扫端口、显示出口 IP 与直连的差别

const proxyChars = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ.:-_/"

// ---------------------------------------------------------------- 交互

func (a *App) openProxy() {
	if a.hidden {
		a.showWindow()
	}
	a.proxyOpen = true
	a.proxyHover = 0
	a.proxyMsg = ""
	a.sysProxy = systemProxySpec()
	if a.proxyBuf == "" {
		switch {
		case a.proxyAddr != "":
			a.proxyBuf = a.proxyAddr
		case a.sysProxy != "":
			a.proxyBuf = a.sysProxy
		}
	}
	a.invalidate()
}

func (a *App) closeProxy() {
	a.proxyOpen = false
	a.proxyHover = 0
	a.proxyMsg = ""
	a.invalidate()
}

func (a *App) proxyHoverAt(x, y int32) int {
	switch {
	case inRect(a.proxyScan, x, y):
		return 1
	case inRect(a.proxySave, x, y):
		return 2
	case inRect(a.proxyCancel, x, y):
		return 3
	case inRect(a.proxyX, x, y):
		return 4
	case inRect(a.proxyField, x, y):
		return 5
	}
	return 0
}

func (a *App) proxyClick(x, y int32) {
	if !inRect(a.proxyPanel, x, y) {
		a.closeProxy() // 点面板外面 = 关掉
		return
	}
	switch a.proxyHoverAt(x, y) {
	case 1:
		a.proxyScanLocal()
	case 2:
		a.proxySaveAndCheck()
	case 3, 4:
		a.closeProxy()
	}
}

// proxyKey 面板里的键盘输入：只收地址字符，Enter 检测，Esc 关闭
func (a *App) proxyKey(wparam uintptr) {
	switch wparam {
	case VK_ESCAPE:
		a.closeProxy()
		return
	case VK_RETURN:
		a.proxySaveAndCheck()
		return
	case VK_BACK:
		if len(a.proxyBuf) > 0 {
			a.proxyBuf = a.proxyBuf[:len(a.proxyBuf)-1]
		}
	case 0x16: // Ctrl+V
		if s := pasteClipboard(); s != "" {
			a.proxyBuf += strings.TrimSpace(s)
		}
	default:
		ch := rune(wparam)
		if ch >= 0x20 && ch < 0x7f && strings.ContainsRune(proxyChars, ch) && len(a.proxyBuf) < 48 {
			a.proxyBuf += string(ch)
		}
	}
	a.proxyMsg = ""
	a.invalidate()
}

// proxySaveAndCheck 保存地址并在后台探测（写盘和网络都不占 UI 线程）
func (a *App) proxySaveAndCheck() {
	host, port, typ, err := parseProxySpec(a.proxyBuf)
	if err != nil {
		a.proxyMsg = T("proxy.bad_addr")
		a.invalidate()
		return
	}
	direct := ""
	if a.last != nil && a.last.Err == "" {
		direct = a.last.IP
	}
	a.proxyBusy = true
	a.proxyMsg = ""
	a.proxyAddr = proxyAddr(host, port)
	a.invalidate()
	go func() {
		setProxySpec(host, port, typ)
		tr("proxy probe begin %s", proxyAddr(host, port))
		st := probeProxy(host, port, typ, direct)
		tr("proxy probe end ok=%v exit=%q", st.OK, st.ExitIP)
		app.proxy = &st
		app.proxyBusy = false
		pPostMessage.Call(app.hwnd, WM_APP_DONE, 0, 0)
	}()
}

// startProxyProbe 按配置里的地址探测一次（启动时 / 点立即检测时顺手刷新）
func (a *App) startProxyProbe() {
	if a.proxyAddr == "" {
		return
	}
	host, port, typ, err := parseProxySpec(a.proxyAddr)
	if err != nil {
		return
	}
	direct := ""
	if a.last != nil && a.last.Err == "" {
		direct = a.last.IP
	}
	a.proxyBusy = true
	a.invalidate()
	go func() {
		st := probeProxy(host, port, typ, direct)
		app.proxy = &st
		app.proxyBusy = false
		pPostMessage.Call(app.hwnd, WM_APP_DONE, 0, 0)
	}()
}

// probeIfStale 代理结果超过一分钟就顺手刷一次
func (a *App) probeIfStale() {
	if a.proxyAddr == "" || a.proxyBusy {
		return
	}
	if a.proxy != nil && time.Since(time.Unix(a.proxy.CheckedAt, 0)) < time.Minute {
		return
	}
	a.startProxyProbe()
}

// proxyScanLocal 扫本机常见端口，找到就把地址填进输入框并直接检测
func (a *App) proxyScanLocal() {
	if a.proxyBusy {
		return
	}
	a.proxyBusy = true
	a.proxyMsg = T("proxy.scanning")
	a.invalidate()
	go func() {
		list := scanLocalProxies()
		if len(list) == 0 {
			app.proxyMsg = T("proxy.scanned_none")
			app.proxyBusy = false
			pPostMessage.Call(app.hwnd, WM_APP_DONE, 0, 0)
			return
		}
		var addrs []string
		for _, st := range list {
			addrs = append(addrs, st.Addr)
		}
		best := list[0]
		app.proxyBuf = best.Addr
		app.proxyMsg = Tf("proxy.scanned", len(list), strings.Join(addrs, ", "))
		app.proxyBusy = false
		pPostMessage.Call(app.hwnd, WM_APP_DONE, 0, 0)

		// 顺手对第一个候选做完整探测
		app.proxyBusy = true
		direct := ""
		if app.last != nil && app.last.Err == "" {
			direct = app.last.IP
		}
		host, port, _, _ := parseProxySpec(best.Addr)
		st := probeProxy(host, port, "", direct)
		app.proxy = &st
		app.proxyBusy = false
		pPostMessage.Call(app.hwnd, WM_APP_DONE, 0, 0)
	}()
}

// pasteClipboard 读剪贴板里的文字（代理地址一般是复制来的）
func pasteClipboard() string {
	if r, _, _ := pIsClipboardFmtAvailable.Call(CF_UNICODETEXT); r == 0 {
		return ""
	}
	if ok, _, _ := pOpenClipboard.Call(app.hwnd); ok == 0 {
		return ""
	}
	defer pCloseClipboard.Call()
	h, _, _ := pGetClipboardData.Call(CF_UNICODETEXT)
	if h == 0 {
		return ""
	}
	ptr, _, _ := pGlobalLock.Call(h)
	if ptr == 0 {
		return ""
	}
	defer pGlobalUnlock.Call(h)
	var buf []uint16
	base := unsafe.Pointer(ptr)
	for i := uintptr(0); i < 1024; i++ {
		c := *(*uint16)(unsafe.Add(base, i*2))
		if c == 0 {
			break
		}
		buf = append(buf, c)
	}
	return syscall.UTF16ToString(buf)
}

// ---------------------------------------------------------------- 绘制

func (a *App) paintProxy(hdc uintptr) {
	for i := int32(6); i >= 1; i-- {
		fillRound(hdc, growRect(a.proxyPanel, i*2), S(16), colShadow)
	}
	fillRound(hdc, a.proxyPanel, S(12), colDialog)
	strokeRect(hdc, a.proxyPanel, colLine, 1)

	px := a.proxyPanel.left
	a.text(hdc, a.fBadge, colFG, px+S(20), a.proxyPanel.top+S(18), T("proxy.title"))

	// 关闭小叉
	xw := a.textW(hdc, a.fBtn, "✕")
	xcolor := colMuted
	if a.proxyHover == 4 {
		xcolor = colFG
	}
	a.text(hdc, a.fBtn, xcolor, a.proxyX.left+(a.proxyX.right-a.proxyX.left-xw)/2,
		a.proxyX.top+(a.proxyX.bottom-a.proxyX.top-S(16))/2, "✕")

	// 输入框
	a.text(hdc, a.fLabel, colMuted, px+S(20), a.proxyPanel.top+S(50), T("proxy.field"))
	fillRound(hdc, a.proxyField, S(6), colCard)
	strokeRect(hdc, a.proxyField, colLine, 1)
	if a.proxyBuf == "" {
		a.text(hdc, a.fVal, colDim, a.proxyField.left+S(12), a.proxyField.top+S(9), T("proxy.hint_empty"))
	} else {
		a.text(hdc, a.fVal, colFG, a.proxyField.left+S(12), a.proxyField.top+S(9), a.proxyBuf)
	}
	cx := a.proxyField.left + S(12) + a.textW(hdc, a.fVal, a.proxyBuf)
	fillRectColor(hdc, rectT{cx + S(1), a.proxyField.top + S(9), cx + S(2), a.proxyField.bottom - S(9)}, colAccent)

	// 提示：系统代理 / 常见端口
	hint := T("proxy.hint")
	if a.sysProxy != "" {
		hint = Tf("proxy.sys", a.sysProxy) + " · " + hint
	}
	a.textClip(hdc, a.fLabel, colDim,
		rectT{px + S(20), a.proxyPanel.top + S(116), a.proxyPanel.right - S(20), a.proxyPanel.top + S(138)},
		px+S(20), a.proxyPanel.top+S(118), hint)

	// 结果
	ry := a.proxyPanel.top + S(148)
	clip := rectT{px + S(20), 0, a.proxyPanel.right - S(20), a.h}
	clip.top = ry - S(4)
	clip.bottom = ry + S(90)
	if st := a.proxy; st != nil {
		color, state := colGreen, T("proxy.usable")
		if !st.OK {
			color, state = colRed, T("proxy.unusable")
		}
		l1 := fmt.Sprintf("%s · %s · %s", st.Addr, Tf("proxy.lat", st.Latency), state)
		if st.Type != "" {
			l1 = fmt.Sprintf("%s · %s · %s · %s", st.Addr, strings.ToUpper(st.Type), Tf("proxy.lat", st.Latency), state)
		}
		a.textClip(hdc, a.fVal, color, clip, px+S(20), ry, l1)
		if st.OK {
			l2 := st.ExitIP
			if g := geoText(st.ExitGeo); g != "—" {
				l2 += " · " + g
			}
			a.textClip(hdc, a.fRow, colFG, clip, px+S(20), ry+S(24), l2)
			tail, tc := T("proxy.diff"), colGreen
			if st.Same {
				tail, tc = T("proxy.same"), colMuted
			}
			a.textClip(hdc, a.fLabel, tc, clip, px+S(20), ry+S(48), tail)
		} else if st.Err != "" {
			a.textClip(hdc, a.fLabel, colRed, clip, px+S(20), ry+S(24), st.Err)
		}
	}
	if a.proxyBusy {
		a.text(hdc, a.fLabel, colMuted, px+S(20), ry+S(72), T("proxy.busy"))
	} else if a.proxyMsg != "" {
		a.textClip(hdc, a.fLabel, colMuted, clip, px+S(20), ry+S(72), a.proxyMsg)
	}

	// 底部说明
	a.textClip(hdc, a.fLabel, colDim,
		rectT{px + S(20), a.proxyPanel.top + S(252), a.proxyPanel.right - S(20), a.proxyPanel.top + S(276)},
		px+S(20), a.proxyPanel.top+S(254), T("proxy.note"))

	// 按钮
	btn := func(r rectT, label string, hover int, accent bool) {
		bg, fg := colLine, colFG
		if accent {
			bg, fg = colAccent, colAccentFG
			if a.proxyHover == hover {
				bg = colAccentHover
			}
		} else if a.proxyHover == hover {
			bg = colHover
		}
		fillRound(hdc, r, S(6), bg)
		tw := a.textW(hdc, a.fBtn, label)
		a.text(hdc, a.fBtn, fg, r.left+(r.right-r.left-tw)/2, r.top+(r.bottom-r.top-S(17))/2, label)
	}
	btn(a.proxyScan, T("proxy.scan"), 1, false)
	btn(a.proxyCancel, T("proxy.cancel"), 3, false)
	btn(a.proxySave, T("proxy.save"), 2, true)
}
