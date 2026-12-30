//go:build windows

package main

import (
	"fmt"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// 代理配置面板：类型 / IP / 端口 / 用户名 / 密码 + 自动检测回填 + 导出结果

const proxyChars = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ.:-_/"

// ---------------------------------------------------------------- 字段读写

// proxyBuf 返回第 i 个输入框的缓冲区指针：0 IP / 1 端口 / 2 用户名 / 3 密码
func (a *App) proxyBuf(i int) *string {
	switch i {
	case 0:
		return &a.proxyIP
	case 1:
		return &a.proxyPort
	case 2:
		return &a.proxyUser
	case 3:
		return &a.proxyPass
	}
	return &a.proxyIP
}

func (a *App) proxyFieldLabel(i int) string {
	switch i {
	case 0:
		return T("proxy.host")
	case 1:
		return T("proxy.port")
	case 2:
		return T("proxy.user")
	}
	return T("proxy.pass")
}

func (a *App) proxyFieldPlaceholder(i int) string {
	switch i {
	case 0:
		return "127.0.0.1"
	case 1:
		return "7890"
	case 2:
		return T("proxy.optional")
	}
	return T("proxy.optional")
}

// proxyTypes 面板上三个类型选项的取值
var proxyTypes = [3]string{"auto", "http", "socks5"}

func (a *App) proxyTypeIndex() int {
	for i, t := range proxyTypes {
		if t == a.proxyType {
			return i
		}
	}
	return 0
}

// ---------------------------------------------------------------- 交互

func (a *App) openProxy() {
	if a.hidden {
		a.showWindow()
	}
	a.proxyOpen = true
	a.proxyHover = 0
	a.proxyMsg = ""
	a.proxyFocus = -1
	a.sysProxy = systemProxySpec()
	a.proxyShow = !a.hideProxy

	// 面板每次都按配置回填（配置才是唯一事实，关掉不保存就等于放弃这次修改）
	host, port, typ, user, pass := proxySpec()
	a.proxyType = normalizeProxyType(typ)
	a.proxyUser, a.proxyPass = user, pass
	if port > 0 {
		a.proxyIP = host
		a.proxyPort = strconv.Itoa(port)
	} else {
		a.proxyIP, a.proxyPort = "", ""
		// 没配过但系统里有代理，先把地址填进去，省得手动敲
		if a.sysProxy != "" {
			if h, p, _, u, pw, err := parseProxySpec(a.sysProxy); err == nil {
				a.proxyIP, a.proxyPort = h, strconv.Itoa(p)
				if u != "" || pw != "" {
					a.proxyUser, a.proxyPass = u, pw
				}
			}
		}
	}
	a.invalidate()
}

func (a *App) closeProxy() {
	a.proxyOpen = false
	a.proxyHover = 0
	a.proxyFocus = -1
	a.proxyMsg = ""
	a.invalidate()
}

func (a *App) proxyHoverAt(x, y int32) int {
	for i, r := range a.proxyTypePills {
		if inRect(r, x, y) {
			return 5 + i
		}
	}
	for i, r := range a.proxyFields {
		if inRect(r, x, y) {
			return 8 + i
		}
	}
	switch {
	case inRect(a.proxyShowHit, x, y):
		return 12
	case inRect(a.proxyFill, x, y):
		return 1
	case inRect(a.proxySave, x, y):
		return 2
	case inRect(a.proxyCancel, x, y):
		return 3
	case inRect(a.proxyX, x, y):
		return 4
	}
	return 0
}

func (a *App) proxyClick(x, y int32) {
	if !inRect(a.proxyPanel, x, y) {
		a.closeProxy() // 点面板外面 = 关掉
		return
	}
	h := a.proxyHoverAt(x, y)
	switch {
	case h == 12:
		// 显示开关：点一下就生效（不用等保存），主界面立刻跟着变
		a.proxyShow = !a.proxyShow
		a.hideProxy = !a.proxyShow
		setProxyHidden(a.hideProxy)
		if !a.hideProxy {
			a.startProxyProbe()
		}
		a.invalidate()
	case h >= 8 && h <= 11:
		a.proxyFocus = h - 8
		a.proxyMsg = ""
		a.invalidate()
	case h >= 5:
		a.proxyType = proxyTypes[h-5]
		a.proxyFocus = -1
		a.proxyMsg = ""
		a.invalidate()
	case h == 1:
		a.proxyAutoFill()
	case h == 2:
		a.proxySaveAndCheck()
	case h == 3, h == 4:
		a.closeProxy()
	default:
		a.proxyFocus = -1
		a.invalidate()
	}
}

// proxyKey 面板里的键盘输入：Tab 换栏，Enter 保存并检测，Esc 关闭，Ctrl+V 粘贴
func (a *App) proxyKey(wparam uintptr) {
	switch wparam {
	case VK_ESCAPE:
		a.closeProxy()
		return
	case VK_RETURN:
		a.proxySaveAndCheck()
		return
	case 0x09: // Tab
		if a.proxyFocus < 0 {
			a.proxyFocus = 0
		} else {
			a.proxyFocus = (a.proxyFocus + 1) % 4
		}
		a.invalidate()
		return
	case 0x16: // Ctrl+V
		if a.proxyFocus >= 0 {
			if s := pasteClipboard(); s != "" {
				*a.proxyBuf(a.proxyFocus) += strings.TrimSpace(s)
			}
		}
		a.proxyMsg = ""
		a.invalidate()
		return
	}

	if a.proxyFocus < 0 {
		return
	}
	buf := a.proxyBuf(a.proxyFocus)
	if wparam == VK_BACK {
		if len(*buf) > 0 {
			*buf = (*buf)[:len(*buf)-1]
		}
		a.proxyMsg = ""
		a.invalidate()
		return
	}

	ch := rune(wparam)
	if ch < 0x20 || ch >= 0x7f || len(*buf) >= 64 {
		return
	}
	// IP / 端口只收地址字符；用户名密码是代理自己的账号，收全部可见 ASCII
	if a.proxyFocus <= 1 && !strings.ContainsRune(proxyChars, ch) {
		return
	}
	*buf += string(ch)
	a.proxyMsg = ""
	a.invalidate()
}

// proxySaveAndCheck 保存配置并在后台探测（写盘和网络都不占 UI 线程）
func (a *App) proxySaveAndCheck() {
	host := strings.TrimSpace(a.proxyIP)
	if host == "" {
		host = "127.0.0.1"
	}
	port, err := strconv.Atoi(strings.TrimSpace(a.proxyPort))
	if err != nil || port <= 0 || port > 65535 {
		a.proxyMsg = T("proxy.bad_port")
		a.invalidate()
		return
	}
	typ := normalizeProxyType(a.proxyType)
	user := strings.TrimSpace(a.proxyUser)
	pass := a.proxyPass

	a.proxyBusy = true
	a.proxyFocus = -1
	a.proxyMsg = ""
	a.proxyAddr = proxyAddr(host, port)
	// 显示开关跟着这次的勾选一起落地
	a.hideProxy = !a.proxyShow
	setProxyHidden(a.hideProxy)
	a.invalidate()

	direct := ""
	if a.last != nil && a.last.Err == "" {
		direct = a.last.IP
	}
	go func() {
		setProxySpec(host, port, typ, user, pass)
		tr("proxy probe begin %s", proxyAddr(host, port))
		st := probeProxy(host, port, typ, user, pass, direct)
		tr("proxy probe end ok=%v exit=%q", st.OK, st.ExitIP)
		app.proxy = &st
		app.proxyBusy = false
		pPostMessage.Call(app.hwnd, WM_APP_DONE, 0, 0)
	}()
}

// startProxyProbe 按配置里的地址探测一次（启动时 / 点立即检测时顺手刷新）
func (a *App) startProxyProbe() {
	if a.hideProxy {
		return // 勾了「不显示」就不探测，省得白跑网络
	}
	if a.proxyAddr == "" {
		return
	}
	host, port, typ, user, pass := proxySpec()
	if port <= 0 {
		return
	}
	direct := ""
	if a.last != nil && a.last.Err == "" {
		direct = a.last.IP
	}
	a.proxyBusy = true
	a.invalidate()
	go func() {
		st := probeProxy(host, port, typ, user, pass, direct)
		app.proxy = &st
		app.proxyBusy = false
		pPostMessage.Call(app.hwnd, WM_APP_DONE, 0, 0)
	}()
}

// probeIfStale 代理结果超过一分钟就顺手刷一次
func (a *App) probeIfStale() {
	if a.hideProxy {
		return
	}
	if a.proxyAddr == "" || a.proxyBusy {
		return
	}
	if a.proxy != nil && time.Since(time.Unix(a.proxy.CheckedAt, 0)) < time.Minute {
		return
	}
	a.startProxyProbe()
}

// proxyAutoFill 扫本机常见端口，找到就回填类型/地址/端口，并直接测一次
func (a *App) proxyAutoFill() {
	if a.proxyBusy {
		return
	}
	a.proxyBusy = true
	a.proxyMsg = T("proxy.scanning")
	a.invalidate()

	user := strings.TrimSpace(a.proxyUser)
	pass := a.proxyPass
	go func() {
		list := scanLocalProxies()
		if len(list) == 0 {
			app.proxyMsg = T("proxy.scanned_none")
			app.proxyBusy = false
			pPostMessage.Call(app.hwnd, WM_APP_DONE, 0, 0)
			return
		}
		best := list[0]
		host, port, _, _, _, _ := parseProxySpec(best.Addr)
		var addrs []string
		for _, st := range list {
			addrs = append(addrs, st.Addr)
		}

		// 回填（用户已经手动指定过类型就不改，只有「自动」时才按识别结果填）
		app.proxyIP = host
		app.proxyPort = strconv.Itoa(port)
		if app.proxyType == "" || app.proxyType == "auto" {
			app.proxyType = normalizeProxyType(best.Type)
		}
		app.proxyAddr = best.Addr
		app.proxyMsg = Tf("proxy.scanned", len(list), strings.Join(addrs, ", "))
		app.invalidate()

		// 顺手测一次（找到的端口通常就是正在用的那个）
		typ := app.proxyType
		direct := ""
		if app.last != nil && app.last.Err == "" {
			direct = app.last.IP
		}
		setProxySpec(host, port, typ, user, pass)
		st := probeProxy(host, port, typ, user, pass, direct)
		app.proxy = &st
		app.proxyBusy = false
		pPostMessage.Call(app.hwnd, WM_APP_DONE, 0, 0)
	}()
}

// pasteClipboard 读剪贴板里的文字（代理地址 / 账号一般是复制来的）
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

// paintProxy 代理配置面板（坐标用整窗客户区坐标，含标题栏偏移）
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

	// ---- 类型
	a.text(hdc, a.fLabel, colMuted, px+S(20), a.proxyTypePills[0].top+S(7), T("proxy.type"))
	labels := [3]string{T("proxy.type_auto"), "HTTP", "SOCKS5"}
	sel := a.proxyTypeIndex()
	for i, r := range a.proxyTypePills {
		bg, fg := colCard, colMuted
		if i == sel {
			bg, fg = colAccent, colAccentFG
		} else if a.proxyHover == 5+i {
			bg = colHover
		}
		fillRound(hdc, r, S(6), bg)
		if i != sel {
			strokeRect(hdc, r, colLine, 1)
		}
		lw := a.textW(hdc, a.fLabel, labels[i])
		a.text(hdc, a.fLabel, fg, r.left+(r.right-r.left-lw)/2, r.top+S(7), labels[i])
	}

	// ---- 「在主界面显示」勾选（和类型同一行，靠右）
	{
		label := T("proxy.show")
		lw := a.textW(hdc, a.fLabel, label)
		boxW := a.proxyShowBox.right - a.proxyShowBox.left
		bx := a.proxyPanel.right - S(20) - lw - S(8) - boxW
		by := a.proxyShowBox.top
		box := rectT{bx, by, bx + boxW, by + boxW}
		bg := colCard
		if a.proxyHover == 12 {
			bg = colHover
		}
		fillRound(hdc, box, S(4), bg)
		if a.proxyShow {
			fillRound(hdc, box, S(4), colAccent)
			cw := a.textW(hdc, a.fLabel, "✓")
			a.text(hdc, a.fLabel, colAccentFG, bx+(boxW-cw)/2, by, "✓")
		} else {
			strokeRect(hdc, box, colLine, 1)
		}
		lcolor := colMuted
		if a.proxyHover == 12 {
			lcolor = colFG
		}
		a.text(hdc, a.fLabel, lcolor, bx+boxW+S(8), by+S(1), label)
	}

	// ---- 四个输入框
	for i, r := range a.proxyFields {
		a.text(hdc, a.fLabel, colMuted, px+S(20), r.top+S(8), a.proxyFieldLabel(i))
		fillRound(hdc, r, S(6), colCard)
		strokeRect(hdc, r, colLine, 1)

		val := *a.proxyBuf(i)
		shown := val
		if i == 3 && val != "" { // 密码不明文显示
			shown = strings.Repeat("*", len([]rune(val)))
		}
		if shown == "" {
			a.text(hdc, a.fVal, colDim, r.left+S(12), r.top+S(6), a.proxyFieldPlaceholder(i))
		} else {
			a.text(hdc, a.fVal, colFG, r.left+S(12), r.top+S(6), shown)
		}
		if a.proxyFocus == i {
			cx := r.left + S(12) + a.textW(hdc, a.fVal, shown)
			fillRectColor(hdc, rectT{cx + S(1), r.top + S(6), cx + S(2), r.bottom - S(6)}, colAccent)
		}
	}

	// ---- 结果三行
	ry := a.proxyFields[3].bottom + S(16)
	clip := rectT{px + S(20), ry - S(4), a.proxyPanel.right - S(20), ry + S(96)}
	if st := a.proxy; st != nil {
		color, state := colGreen, T("proxy.usable")
		if !st.OK {
			color, state = colRed, T("proxy.unusable")
		}
		l1 := fmt.Sprintf("%s · %s · %s", st.Addr, Tf("proxy.lat", st.Latency), state)
		if st.Type != "" {
			l1 = fmt.Sprintf("%s · %s · %s · %s", st.Addr, strings.ToUpper(st.Type),
				Tf("proxy.lat", st.Latency), state)
		}
		a.textClip(hdc, a.fVal, color, clip, px+S(20), ry, l1)
		if st.OK {
			l2 := st.DirectIP + " → " + st.ExitIP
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

	// ---- 按钮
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
	btn(a.proxyFill, T("proxy.fill"), 1, false)
	btn(a.proxyCancel, T("proxy.cancel"), 3, false)
	btn(a.proxySave, T("proxy.save"), 2, true)
}
