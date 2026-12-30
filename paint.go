//go:build windows

package main

import (
	"strconv"
	"time"
	"unsafe"
)

// 界面绘制（双缓冲 GDI）：主界面 / 标题栏 / 关闭询问

// ---------------------------------------------------------------- 绘制

// measure 用屏幕 DC 量一段文字的像素宽（用于右对齐排版）
func measure(font uintptr, s string) int32 {
	if font == 0 || s == "" {
		return 0
	}
	hdc, _, _ := pGetDC.Call(0)
	if hdc == 0 {
		return 0
	}
	defer pReleaseDC.Call(0, hdc)
	old, _, _ := pSelectObject.Call(hdc, font)
	var sz sizeT
	pGetTextExtent.Call(hdc, uintptr(unsafe.Pointer(utf16Ptr(s))), uintptr(u16len(s)),
		uintptr(unsafe.Pointer(&sz)))
	pSelectObject.Call(hdc, old)
	return sz.cx
}

func (a *App) statusText() string {
	if a.busy {
		return T("top.status_busy")
	}
	return Tf("top.status_tick", a.interval, a.countdown)
}

func (a *App) layout() {
	// 与 tkinter 版一致的版式，全部按 scale 缩放
	w := a.w
	pad := S(22)

	// 自绘标题栏：高 32，右侧 [最小化][关闭]，没有最大化
	a.capH = S(32)
	bw := S(46)
	a.capClose = rectT{w - bw, 0, w, a.capH}
	a.capMin = rectT{w - bw*2, 0, w - bw, a.capH}

	// 右上角：状态文字 ← 秒 ← + ← 间隔框 ← − ← 标签，整体贴右边缘
	boxW, boxH := S(46), S(24)
	statusX := w - pad - measure(a.fLabel, a.statusText())
	if statusX < pad+S(300) {
		statusX = pad + S(300)
	}
	a.statusX = statusX
	secW := measure(a.fLabel, T("unit.second"))
	a.secX = statusX - S(14) - secW
	plusRight := a.secX - S(6)
	a.plusRect = rectT{plusRight - S(18), S(14), plusRight, S(14) + boxH}
	a.boxRect = rectT{a.plusRect.left - S(4) - boxW, S(14), a.plusRect.left - S(4), S(14) + boxH}
	a.minusRect = rectT{a.boxRect.left - S(18), S(14), a.boxRect.left, S(14) + boxH}

	// 四个按钮（底部，内容区高度要扣掉标题栏）
	bw, bh := S(104), S(36)
	bx := pad
	by := a.h - a.capH - S(20) - bh
	a.btnRect[0] = rectT{bx, by, bx + bw, by + bh}
	bx += bw + S(8)
	a.btnRect[1] = rectT{bx, by, bx + S(84), by + bh}
	bx += S(84) + S(8)
	a.btnRect[2] = rectT{bx, by, bx + S(118), by + bh}
	bx += S(118) + S(8)
	a.btnRect[3] = rectT{bx, by, bx + S(112), by + bh}

	// 按钮区右侧那一小块放代理状态（不再占正文里的一行）
	a.proxyBadge = rectT{a.btnRect[3].right + S(12), by, w - pad, by + bh}

	// 关闭询问弹层：居中面板 + 两个按钮
	pw, ph := S(452), S(212)
	px := (a.w - pw) / 2
	py := a.capH + (a.h-a.capH-ph)/2
	a.askPanel = rectT{px, py, px + pw, py + ph}
	qw, qh := S(126), S(36)
	a.askQuit = rectT{px + pw - S(20) - qw, py + ph - S(20) - qh, px + pw - S(20), py + ph - S(20)}
	a.askTray = rectT{a.askQuit.left - S(10) - qw, a.askQuit.top, a.askQuit.left - S(10), a.askQuit.bottom}
	a.askX = rectT{px + pw - S(32), py + S(8), px + pw - S(8), py + S(32)}

	// 主界面「代理」状态已经挪到按钮区右侧（见 proxyBadge），正文区不再留空行

	// 代理配置面板：类型（三个选项） + IP / 端口 / 用户名 / 密码 四行输入
	ppw, pph := S(620), S(420)
	ppx := (a.w - ppw) / 2
	ppy := a.capH + (a.h-a.capH-pph)/2
	a.proxyPanel = rectT{ppx, ppy, ppx + ppw, ppy + pph}

	pillW, pillH, pillGap := S(80), S(28), S(8)
	px0 := ppx + S(88)
	for i := int32(0); i < 3; i++ {
		x := px0 + i*(pillW+pillGap)
		a.proxyTypePills[i] = rectT{x, ppy + S(52), x + pillW, ppy + S(52) + pillH}
	}

	fx0 := ppx + S(88)
	fx1 := ppx + ppw - S(20)
	for i := int32(0); i < 4; i++ {
		y := ppy + S(92) + i*S(40)
		a.proxyFields[i] = rectT{fx0, y, fx1, y + S(30)}
	}

	btnY := ppy + pph - S(20) - S(36)
	a.proxyFill = rectT{ppx + S(20), btnY, ppx + S(20) + S(196), btnY + S(36)}
	a.proxyCancel = rectT{a.proxyFill.right + S(10), btnY, a.proxyFill.right + S(10) + S(94), btnY + S(36)}
	a.proxySave = rectT{ppx + ppw - S(20) - S(136), btnY, ppx + ppw - S(20), btnY + S(36)}
	a.proxyX = rectT{ppx + ppw - S(32), ppy + S(8), ppx + ppw - S(8), ppy + S(32)}

	// 「在主界面显示」勾选：放在类型这一行的右侧，方框位置按文字宽度在绘制时算
	sz := S(16)
	a.proxyShowBox = rectT{ppx + S(440), ppy + S(52) + (pillH-sz)/2, ppx + S(440) + sz, ppy + S(52) + (pillH-sz)/2 + sz}
	a.proxyShowHit = rectT{ppx + S(392), ppy + S(46), ppx + ppw - S(20), ppy + S(88)}
}

func (a *App) paint(hdc uintptr) {
	w, h := a.w, a.h
	if w <= 0 || h <= 0 {
		return
	}

	tr("paint enter %dx%d", w, h)
	defer tr("paint exit")

	mem, _, _ := pCreateCompatibleD.Call(hdc)
	bm, _, _ := pCreateCompatibleB.Call(hdc, uintptr(w), uintptr(h))
	oldBM, _, _ := pSelectObject.Call(mem, bm)
	defer func() {
		pSelectObject.Call(mem, oldBM)
		pDeleteObject.Call(bm)
		pDeleteDC.Call(mem)
	}()

	pSetBkMode.Call(mem, 1) // TRANSPARENT
	fillRectColor(mem, rectT{0, 0, w, h}, colBG)

	// 标题栏先画（坐标原点 0,0），内容整体下移 capH
	a.paintCaption(mem)
	pSetViewportOrgEx.Call(mem, 0, uintptr(a.capH), 0)

	pad := S(22)
	innerW := w - pad*2

	// ---- 顶栏
	a.text(mem, a.fTitle, colMuted, pad, S(12), "IPWATCH")

	// 间隔控件：检测间隔 [ − 15 + ] 秒   每 15s 自动检测 · 下次 15s
	lbl := T("top.interval")
	lblW := a.textW(mem, a.fLabel, lbl)
	a.text(mem, a.fLabel, colMuted, a.minusRect.left-S(8)-lblW, S(19), lbl)

	mh := a.minusRect.bottom - a.minusRect.top
	mw := a.minusRect.right - a.minusRect.left
	a.text(mem, a.fBtn, colMuted,
		a.minusRect.left+(mw-a.textW(mem, a.fBtn, "−"))/2, a.minusRect.top+(mh-S(16))/2, "−")
	pw := a.plusRect.right - a.plusRect.left
	a.text(mem, a.fBtn, colMuted,
		a.plusRect.left+(pw-a.textW(mem, a.fBtn, "+"))/2, a.plusRect.top+(mh-S(16))/2, "+")

	boxFill := colCard
	if a.editing {
		boxFill = colLine
	}
	fillRound(mem, a.boxRect, S(6), boxFill)
	valStr := strconv.Itoa(a.interval)
	if a.editing {
		valStr = a.editBuf
		if valStr == "" {
			valStr = " "
		}
	}
	vw := a.textW(mem, a.fVal, valStr)
	boxInner := a.boxRect.right - a.boxRect.left
	a.text(mem, a.fVal, colFG, a.boxRect.left+(boxInner-vw)/2, S(17), valStr)
	a.text(mem, a.fLabel, colMuted, a.secX, S(19), T("unit.second"))

	a.text(mem, a.fLabel, colMuted, a.statusX, S(19), a.statusText())

	// ---- IP 主卡
	card := rectT{pad, S(44), w - pad, S(186)}
	fillRound(mem, card, S(10), colCard)
	strokeRect(mem, card, colLine, 1)

	ipText := "— — — . — — —"
	if a.last != nil && a.last.Err == "" {
		ipText = a.last.IP
	}
	a.text(mem, a.fIP, colFG, pad+S(20), S(62), ipText)

	// 徽章
	now := time.Now().Unix()
	if a.last != nil && a.last.Err == "" {
		key, sub, used := a.last.verdict()
		badgeText := "● " + key
		bw := a.textW(mem, a.fBadge, badgeText)
		bg, fg := colGreenB, colGreen
		if used {
			bg, fg = colRedB, colRed
		}
		br := rectT{pad + S(20), S(126), pad + S(20) + bw + S(24), S(126) + S(30)}
		fillRound(mem, br, S(6), bg)
		a.text(mem, a.fBadge, fg, br.left+S(12), br.top+S(4), badgeText)
		a.text(mem, a.fLabel, colMuted, br.right+S(12), S(133), sub)
	} else if a.last != nil && a.last.Err != "" {
		badgeText := "● " + T("badge.fail")
		br := rectT{pad + S(20), S(126), pad + S(20) + S(120), S(126) + S(30)}
		fillRound(mem, br, S(6), colRedB)
		a.text(mem, a.fBadge, colRed, br.left+S(12), br.top+S(4), badgeText)
		a.text(mem, a.fLabel, colMuted, br.right+S(12), S(133), T("badge.fail_hint"))
	} else {
		badgeText := T("badge.waiting")
		br := rectT{pad + S(20), S(126), pad + S(20) + S(96), S(126) + S(30)}
		fillRound(mem, br, S(6), colLine)
		a.text(mem, a.fBadge, colMuted, br.left+S(12), br.top+S(4), badgeText)
	}

	// ---- 三个指标卡
	top := S(200)
	ch := S(96)
	gap := S(8)
	cw := (innerW - gap*2) / 3
	titles := []string{T("card.use"), T("card.first"), T("card.geo")}
	for i := 0; i < 3; i++ {
		r := rectT{pad + int32(i)*(cw+gap), top, pad + int32(i)*(cw+gap) + cw, top + ch}
		fillRound(mem, r, S(10), colCard)
		strokeRect(mem, r, colLine, 1)
		a.text(mem, a.fLabel, colMuted, r.left+S(14), r.top+S(12), titles[i])

		var val string
		switch i {
		case 0:
			if a.last != nil && a.last.Err == "" {
				val = fmtDur(now - a.last.Start)
			} else {
				val = "—"
			}
		case 1:
			if a.last != nil && a.last.Err == "" {
				val = fmtTS(a.last.Start)
			} else {
				val = "—"
			}
		case 2:
			if a.last != nil {
				val = geoText(a.last.Geo)
			} else {
				val = "—"
			}
		}
		font := a.fVal
		if i == 0 {
			font = a.fBig
		}
		clip := rectT{r.left + S(4), r.top + S(30), r.right - S(8), r.bottom - S(6)}
		// 英文 / 日文 / 韩文的归属地名更长：依次换小一号字体，尽量不截断
		if i > 0 {
			for _, cand := range []uintptr{a.fVal, a.fRow, a.fLabel} {
				font = cand
				if a.textW(mem, cand, val) <= clip.right-clip.left {
					break
				}
			}
		}
		a.textClip(mem, font, colFG, clip, r.left+S(14), r.top+S(40), val)
	}

	// ---- 两行说明
	my := top + ch + S(18)
	if a.last != nil && a.last.Err == "" {
		l1 := Tf("top.sources_agree", fmtTimeOnly(a.last.TS), a.last.Agree, a.last.OK) +
			" · " + T("top.only_ipv4")
		a.text(mem, a.fLabel, colMuted, pad, my, l1)
		l2 := countsText(a.last.TotalIPs, a.last.TotalSess)
		if a.last.Checks > 1 {
			l2 += Tf("hist.observed", a.last.Checks)
		}
		a.text(mem, a.fLabel, colDim, pad, my+S(20), l2)
	} else if a.last != nil && a.last.Err != "" {
		a.text(mem, a.fLabel, colRed, pad, my, T("err.detect"))
		a.text(mem, a.fLabel, colDim, pad, my+S(20), a.last.ErrDetail)
	}

	// ---- 代理状态挪到了按钮区右侧（见下面的 btn 循环之后），正文里不再占行

	// ---- 历史表
	ty := my + S(52)
	a.text(mem, a.fLabel, colMuted, pad, ty, T("hist.title"))
	headY := ty + S(22)
	colIP := pad
	colKind := pad + S(122)
	colState := pad + S(196)
	colDur := pad + S(334)
	colWhen := pad + S(464)
	a.text(mem, a.fLabel, colMuted, colIP, headY, T("hist.col_ip"))
	a.text(mem, a.fLabel, colMuted, colKind, headY, T("hist.col_kind"))
	a.text(mem, a.fLabel, colMuted, colState, headY, T("hist.col_state"))
	a.text(mem, a.fLabel, colMuted, colDur, headY, T("hist.col_dur"))
	a.text(mem, a.fLabel, colMuted, colWhen, headY, T("hist.col_when"))

	rowY := headY + S(22)
	maxRows := int((a.btnRect[0].top - S(16) - rowY) / S(26))
	if maxRows < 0 {
		maxRows = 0
	}
	for i, row := range history(maxRows) {
		y := rowY + int32(i)*S(26)
		state, color := T("hist.once"), colGreen
		if row.Count > 1 {
			state, color = Tf("hist.used", row.Count), colRed
		}
		kind, kcolor := T("kind.direct"), colDim
		if row.Kind == kindProxy {
			kind, kcolor = T("kind.proxy"), colAccent
		}
		a.text(mem, a.fRow, colFG, colIP, y, row.IP)
		a.text(mem, a.fRow, kcolor, colKind, y, kind)
		a.text(mem, a.fRow, color, colState, y, state)
		a.text(mem, a.fRow, colFG, colDur, y, fmtDur(row.End-row.Start))
		when := fmtTS(row.Start) + " → " + fmtTimeOnly(row.End)
		a.text(mem, a.fRow, colMuted, colWhen, y, when)
	}

	// ---- 按钮
	labels := []string{T("btn.detect"), T("btn.copy"), T("btn.open"), T("btn.proxy")}
	for i, lab := range labels {
		r := a.btnRect[i]
		bg, fg := colLine, colFG
		if i == 0 {
			bg, fg = colAccent, colAccentFG
		}
		if a.hover == i {
			if i == 0 {
				bg = colAccentHover
			} else {
				bg = colHover
			}
		}
		fillRound(mem, r, S(6), bg)
		tw := a.textW(mem, a.fBtn, lab)
		a.text(mem, a.fBtn, fg, r.left+(r.right-r.left-tw)/2, r.top+S(8), lab)
	}

	// ---- 代理状态（按钮区右侧两行，点一下打开代理配置）
	if !a.hideProxy {
		l1, l2, kind := proxyBadgeLines(a.proxy, a.proxyBusy)
		color, color2 := colDim, colMuted
		switch kind {
		case "ok":
			color, color2 = colGreen, colFG
		case "warn":
			color, color2 = colMuted, colMuted
		case "err":
			color = colRed
		case "busy":
			color = colMuted
		}
		if a.hover == 7 {
			color, color2 = colAccent, colAccent
		}
		// 行尾对齐；放不下就从尾巴上砍，正常长度都能完整显示
		fit := func(s string, font uintptr) string {
			avail := a.proxyBadge.right - a.proxyBadge.left
			if s == "" || a.textW(mem, font, s) <= avail {
				return s
			}
			r := []rune(s)
			for len(r) > 1 && a.textW(mem, font, string(r)+"…") > avail {
				r = r[:len(r)-1]
			}
			return string(r) + "…"
		}
		l1, l2 = fit(l1, a.fLabel), fit(l2, a.fLabel)
		top := a.proxyBadge.top + S(1)
		if l2 == "" { // 只有一行（未启用 / 检测中 / 不可用）时上下居中
			top = a.proxyBadge.top + S(9)
		}
		a.text(mem, a.fLabel, color, a.proxyBadge.right-a.textW(mem, a.fLabel, l1), top, l1)
		if l2 != "" {
			a.text(mem, a.fLabel, color2, a.proxyBadge.right-a.textW(mem, a.fLabel, l2), top+S(18), l2)
		}
	}

	pSetViewportOrgEx.Call(mem, 0, 0, 0)
	if a.askOpen {
		a.paintAsk(mem)
	}
	if a.proxyOpen {
		a.paintProxy(mem)
	}
	pBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), mem, 0, 0, SRCCOPY)
}

// growRect 把矩形四周各撑开 d 像素
func growRect(r rectT, d int32) rectT {
	return rectT{r.left - d, r.top - d, r.right + d, r.bottom + d}
}

// shrinkRect 把矩形四周各收 d 像素
func shrinkRect(r rectT, d int32) rectT {
	return rectT{r.left + d, r.top + d, r.right - d, r.bottom - d}
}

// paintAsk 关闭询问弹层（坐标用整窗客户区坐标，含标题栏偏移）
func (a *App) paintAsk(hdc uintptr) {
	// 假阴影：几圈深色圆角把面板托起来
	for i := int32(6); i >= 1; i-- {
		fillRound(hdc, growRect(a.askPanel, i*2), S(16), colShadow)
	}
	fillRound(hdc, a.askPanel, S(12), colDialog)
	strokeRect(hdc, a.askPanel, colLine, 1)

	px := a.askPanel.left
	a.text(hdc, a.fBadge, colFG, px+S(20), a.askPanel.top+S(18), T("ask.title"))
	a.text(hdc, a.fLabel, colMuted, px+S(20), a.askPanel.top+S(56),
		Tf("ask.line1", a.interval))
	a.text(hdc, a.fLabel, colMuted, px+S(20), a.askPanel.top+S(80), T("ask.line2"))
	a.text(hdc, a.fLabel, colDim, px+S(20), a.askPanel.top+S(116), T("ask.remember"))

	// 关闭小叉
	xw := a.textW(hdc, a.fBtn, "✕")
	a.text(hdc, a.fBtn, colMuted, a.askX.left+(a.askX.right-a.askX.left-xw)/2,
		a.askX.top+(a.askX.bottom-a.askX.top-S(16))/2, "✕")

	// 收进托盘（主按钮）
	bg, fg := colAccent, colAccentFG
	if a.askHover == 1 {
		bg = colAccentHover
	}
	fillRound(hdc, a.askTray, S(6), bg)
	lbl := T("ask.tray")
	tw := a.textW(hdc, a.fBtn, lbl)
	a.text(hdc, a.fBtn, fg, a.askTray.left+(a.askTray.right-a.askTray.left-tw)/2,
		a.askTray.top+(a.askTray.bottom-a.askTray.top-S(17))/2, lbl)

	// 退出
	bg, fg = colLine, colFG
	if a.askHover == 2 {
		bg, fg = colRedB, colRed
	}
	fillRound(hdc, a.askQuit, S(6), bg)
	lbl = T("ask.quit")
	tw = a.textW(hdc, a.fBtn, lbl)
	a.text(hdc, a.fBtn, fg, a.askQuit.left+(a.askQuit.right-a.askQuit.left-tw)/2,
		a.askQuit.top+(a.askQuit.bottom-a.askQuit.top-S(17))/2, lbl)
}

// paintCaption 自绘标题栏：图标 + 名称 + [−][✕]，没有任何最大化入口
func (a *App) paintCaption(hdc uintptr) {
	w, capH := a.w, a.capH
	fillRectColor(hdc, rectT{0, 0, w, capH}, colTitleBG)
	// 底部分隔线
	fillRectColor(hdc, rectT{0, capH - S(1), w, capH}, colLine)

	if a.hIcon != 0 {
		pDrawIconEx.Call(hdc, uintptr(S(12)), uintptr((capH-S(16))/2), a.hIcon,
			uintptr(S(16)), uintptr(S(16)), 0, 0, 3 /*DI_NORMAL*/)
	}
	a.text(hdc, a.fCap, colFG, S(38), (capH-S(15))/2, "IPWatch")

	// 按钮
	if a.capHover == 1 {
		fillRectColor(hdc, a.capMin, colLine)
	}
	if a.capHover == 2 {
		fillRectColor(hdc, a.capClose, colCloseHover)
	}
	gw := a.textW(hdc, a.fBtn, "—")
	a.text(hdc, a.fBtn, colFG, a.capMin.left+(a.capMin.right-a.capMin.left-gw)/2, (capH-S(16))/2, "—")
	cw := a.textW(hdc, a.fBtn, "✕")
	a.text(hdc, a.fBtn, colFG, a.capClose.left+(a.capClose.right-a.capClose.left-cw)/2, (capH-S(16))/2, "✕")
}
