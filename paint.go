//go:build windows

package main

import (
	"fmt"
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
		return "正在查询公网 IP…"
	}
	return fmt.Sprintf("每 %ds 自动检测 · 下次 %ds", a.interval, a.countdown)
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
	secW := measure(a.fLabel, "秒")
	a.secX = statusX - S(14) - secW
	plusRight := a.secX - S(6)
	a.plusRect = rectT{plusRight - S(18), S(14), plusRight, S(14) + boxH}
	a.boxRect = rectT{a.plusRect.left - S(4) - boxW, S(14), a.plusRect.left - S(4), S(14) + boxH}
	a.minusRect = rectT{a.boxRect.left - S(18), S(14), a.boxRect.left, S(14) + boxH}

	// 三个按钮（底部，内容区高度要扣掉标题栏）
	bw, bh := S(104), S(36)
	bx := pad
	by := a.h - a.capH - S(20) - bh
	a.btnRect[0] = rectT{bx, by, bx + bw, by + bh}
	bx += bw + S(8)
	a.btnRect[1] = rectT{bx, by, bx + S(84), by + bh}
	bx += S(84) + S(8)
	a.btnRect[2] = rectT{bx, by, bx + S(118), by + bh}

	// 关闭询问弹层：居中面板 + 两个按钮
	pw, ph := S(452), S(212)
	px := (a.w - pw) / 2
	py := a.capH + (a.h-a.capH-ph)/2
	a.askPanel = rectT{px, py, px + pw, py + ph}
	qw, qh := S(126), S(36)
	a.askQuit = rectT{px + pw - S(20) - qw, py + ph - S(20) - qh, px + pw - S(20), py + ph - S(20)}
	a.askTray = rectT{a.askQuit.left - S(10) - qw, a.askQuit.top, a.askQuit.left - S(10), a.askQuit.bottom}
	a.askX = rectT{px + pw - S(32), py + S(8), px + pw - S(8), py + S(32)}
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
	lbl := "检测间隔"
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
	a.text(mem, a.fLabel, colMuted, a.secX, S(19), "秒")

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
		badgeText := "● 检测失败"
		br := rectT{pad + S(20), S(126), pad + S(20) + S(120), S(126) + S(30)}
		fillRound(mem, br, S(6), colRedB)
		a.text(mem, a.fBadge, colRed, br.left+S(12), br.top+S(4), badgeText)
		a.text(mem, a.fLabel, colMuted, br.right+S(12), S(133), "换个网络或稍后再试")
	} else {
		badgeText := "等待检测"
		br := rectT{pad + S(20), S(126), pad + S(20) + S(96), S(126) + S(30)}
		fillRound(mem, br, S(6), colLine)
		a.text(mem, a.fBadge, colMuted, br.left+S(12), br.top+S(4), badgeText)
	}

	// ---- 三个指标卡
	top := S(200)
	ch := S(96)
	gap := S(8)
	cw := (innerW - gap*2) / 3
	titles := []string{"本次使用时长", "首次检测", "归属"}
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
		a.textClip(mem, font, colFG, clip, r.left+S(14), r.top+S(40), val)
	}

	// ---- 两行说明
	my := top + ch + S(18)
	if a.last != nil && a.last.Err == "" {
		l1 := fmt.Sprintf("上次检测 %s · %d/%d 个源一致 · 只跟踪 IPv4",
			fmtTimeOnly(a.last.TS), a.last.Agree, a.last.OK)
		a.text(mem, a.fLabel, colMuted, pad, my, l1)
		l2 := fmt.Sprintf("%d 个不同 IP · %d 段记录", a.last.TotalIPs, a.last.TotalSess)
		if a.last.Checks > 1 {
			l2 += fmt.Sprintf(" · 第 %d 次观测", a.last.Checks)
		}
		a.text(mem, a.fLabel, colDim, pad, my+S(20), l2)
	} else if a.last != nil && a.last.Err != "" {
		a.text(mem, a.fLabel, colRed, pad, my, a.last.Err)
		a.text(mem, a.fLabel, colDim, pad, my+S(20), a.last.ErrDetail)
	}

	// ---- 历史表
	ty := my + S(48)
	a.text(mem, a.fLabel, colMuted, pad, ty, "最近记录")
	headY := ty + S(22)
	colIP := pad
	colState := pad + S(178)
	colDur := pad + S(310)
	colWhen := pad + S(440)
	a.text(mem, a.fLabel, colMuted, colIP, headY, "IP")
	a.text(mem, a.fLabel, colMuted, colState, headY, "状态")
	a.text(mem, a.fLabel, colMuted, colDur, headY, "使用时长")
	a.text(mem, a.fLabel, colMuted, colWhen, headY, "起止时间")

	rowY := headY + S(22)
	maxRows := int((a.btnRect[0].top - S(16) - rowY) / S(26))
	if maxRows < 0 {
		maxRows = 0
	}
	for i, row := range history(maxRows) {
		y := rowY + int32(i)*S(26)
		state, color := "仅此一次", colGreen
		if row.Count > 1 {
			state, color = fmt.Sprintf("用过 · 第 %d 次", row.Count), colRed
		}
		a.text(mem, a.fRow, colFG, colIP, y, row.IP)
		a.text(mem, a.fRow, color, colState, y, state)
		a.text(mem, a.fRow, colFG, colDur, y, fmtDur(row.End-row.Start))
		when := fmtTS(row.Start) + " → " + fmtTimeOnly(row.End)
		a.text(mem, a.fRow, colMuted, colWhen, y, when)
	}

	// ---- 按钮
	labels := []string{"立即检测", "复制 IP", "打开数据目录"}
	for i, lab := range labels {
		r := a.btnRect[i]
		bg, fg := colLine, colFG
		if i == 0 {
			bg, fg = colAccent, rgb(0x0b, 0x11, 0x18)
		}
		if a.hover == i {
			if i == 0 {
				bg = rgb(0x6b, 0xb4, 0xff)
			} else {
				bg = rgb(0x2d, 0x35, 0x43)
			}
		}
		fillRound(mem, r, S(6), bg)
		tw := a.textW(mem, a.fBtn, lab)
		a.text(mem, a.fBtn, fg, r.left+(r.right-r.left-tw)/2, r.top+S(8), lab)
	}

	pSetViewportOrgEx.Call(mem, 0, 0, 0)
	if a.askOpen {
		a.paintAsk(mem)
	}
	pBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), mem, 0, 0, SRCCOPY)
}

// growRect 把矩形四周各撑开 d 像素
func growRect(r rectT, d int32) rectT {
	return rectT{r.left - d, r.top - d, r.right + d, r.bottom + d}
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
	a.text(hdc, a.fBadge, colFG, px+S(20), a.askPanel.top+S(18), "关闭 IPWatch？")
	a.text(hdc, a.fLabel, colMuted, px+S(20), a.askPanel.top+S(56),
		fmt.Sprintf("收进托盘：继续每 %ds 检测，随时从托盘唤回窗口。", a.interval))
	a.text(hdc, a.fLabel, colMuted, px+S(20), a.askPanel.top+S(80), "直接退出：停止监控（历史记录会保留）。")
	a.text(hdc, a.fLabel, colDim, px+S(20), a.askPanel.top+S(116), "记住这次选择，以后不再询问（托盘菜单可重置）。")

	// 关闭小叉
	xw := a.textW(hdc, a.fBtn, "✕")
	a.text(hdc, a.fBtn, colMuted, a.askX.left+(a.askX.right-a.askX.left-xw)/2,
		a.askX.top+(a.askX.bottom-a.askX.top-S(16))/2, "✕")

	// 收进托盘（主按钮）
	bg, fg := colAccent, rgb(0x0b, 0x11, 0x18)
	if a.askHover == 1 {
		bg = rgb(0x6b, 0xb4, 0xff)
	}
	fillRound(hdc, a.askTray, S(6), bg)
	lbl := "收进托盘"
	tw := a.textW(hdc, a.fBtn, lbl)
	a.text(hdc, a.fBtn, fg, a.askTray.left+(a.askTray.right-a.askTray.left-tw)/2,
		a.askTray.top+(a.askTray.bottom-a.askTray.top-S(17))/2, lbl)

	// 退出
	bg, fg = colLine, colFG
	if a.askHover == 2 {
		bg, fg = colRedB, colRed
	}
	fillRound(hdc, a.askQuit, S(6), bg)
	lbl = "退出程序"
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
