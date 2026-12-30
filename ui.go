//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

// 界面状态：字体、文字测量与输出、版式计算

// ---------------------------------------------------------------- 应用状态

type App struct {
	hwnd      uintptr
	w, h      int32
	scale     float64
	interval  int
	countdown int
	busy      bool
	last      *Result
	hover     int // -1 无，0 立即检测，1 复制，2 打开目录，3 代理配置，4 减，5 加，6 间隔框，7 代理行
	editing   bool
	editBuf   string

	// 命中区域
	btnRect   [4]rectT
	minusRect rectT
	plusRect  rectT
	boxRect   rectT
	statusX   int32
	secX      int32

	// 自绘标题栏（无系统边框 → 不可能出现最大化按钮）
	capH     int32
	capMin   rectT
	capClose rectT
	capHover int // 0 无，1 最小化，2 关闭
	hIcon    uintptr

	// 关闭询问弹层
	askOpen  bool
	askPanel rectT
	askTray  rectT
	askQuit  rectT
	askX     rectT
	askHover int // 0 无，1 收进托盘，2 退出，3 关闭弹层

	// 代理配置面板（按钮区右侧一小块状态 + 弹层）
	proxy      *ProxyState
	proxyBusy  bool
	proxyAddr  string // 配置里的代理地址（缓存下来，绘制时不去抢 storeMu）
	proxyBadge rectT  // 按钮区右侧的代理状态区
	hideProxy  bool   // 主界面不显示代理状态（缓存的配置值，绘制/命中都不去抢 storeMu）
	proxyOpen  bool
	proxyMsg   string
	sysProxy   string

	// 面板里的五个输入项
	proxyType  string // auto / http / socks5
	proxyIP    string
	proxyPort  string
	proxyUser  string
	proxyPass  string
	proxyFocus int // -1 无焦点，0 IP，1 端口，2 用户名，3 密码

	proxyPanel     rectT
	proxyTypePills [3]rectT
	proxyFields    [4]rectT
	proxyFill      rectT
	proxySave      rectT
	proxyCancel    rectT
	proxyX         rectT
	proxyShowBox   rectT // 「在主界面显示」的方框
	proxyShowHit   rectT // 勾选行的点击热区
	proxyShow      bool  // 勾选状态（保存时写进配置）
	proxyHover     int   // 0 无，1 回填，2 保存，3 取消，4 关闭，5-7 类型，8-11 输入框，12 勾选

	fIP, fBadge, fLabel, fVal, fBig, fBtn, fTitle, fRow, fCap uintptr

	// 托盘
	nid       notifyIconData
	trayIcon  uintptr
	trayAdded bool
	quitting  bool
	// closeAction 关闭按钮记忆（"tray"/"quit"/""），只在 UI 线程读写
	closeAction string
	hidden      bool
	tipShown    bool
}

var app = &App{hover: -1, capHover: 0, countdown: defaultInterval, proxyFocus: -1}

// debugOn 打开后把布局/消息细节打到 stderr（用控制台版 dbg.exe 看）
var debugOn = os.Getenv("IPWATCH_DEBUG") != ""

func dbgLog(format string, args ...any) {
	if debugOn {
		fmt.Fprintf(os.Stderr, format+"\n", args...)
	}
}

// beat 由 UI 线程在 WM_TIMER 里更新，看门狗发现它不动了就 dump 所有 goroutine 栈
var beat int64
var stackDumped int32

func startWatchdog() {
	go func() {
		for {
			time.Sleep(2 * time.Second)
			b := atomic.LoadInt64(&beat)
			if b == 0 {
				continue
			}
			if time.Since(time.Unix(0, b)) > 5*time.Second && atomic.CompareAndSwapInt32(&stackDumped, 0, 1) {
				buf := make([]byte, 1<<21)
				n := runtime.Stack(buf, true)
				os.WriteFile(filepath.Join(os.TempDir(), fmt.Sprintf("ipwatch-stack-%d.txt", os.Getpid())), buf[:n], 0o644)
				tr("watchdog: stalled, dumped stack n=%d goroutines=%d", n, runtime.NumGoroutine())
			}
		}
	}()
}

func S(v int32) int32 {
	s := int32(float64(v)*app.scale + 0.5)
	if s < 1 {
		s = 1
	}
	return s
}

func max32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

func makeFont(size int32, weight int32, face string) uintptr {
	name, _ := syscall.UTF16PtrFromString(face)
	f, _, _ := pCreateFont.Call(
		uintptr(-S(size)), 0, 0, 0, uintptr(weight),
		0, 0, 0, // italic, underline, strikeout
		0, 0, 0, 0, 0, // charset..pitch
		uintptr(unsafe.Pointer(name)))
	return f
}

// uiFace 按当前语言挑界面字体：中文雅黑、日文游ゴシック、韩文 Malgun、英文 Segoe UI
func uiFace() string {
	switch curLang {
	case langZH:
		return "Microsoft YaHei UI"
	case langJA:
		return "Yu Gothic UI"
	case langKO:
		return "Malgun Gothic"
	}
	return "Segoe UI"
}

func (a *App) initFonts() {
	f := uiFace()
	a.fIP = makeFont(46, 700, "Consolas")
	a.fBadge = makeFont(17, 700, f)
	a.fLabel = makeFont(12, 400, f)
	a.fVal = makeFont(15, 400, f)
	a.fBig = makeFont(27, 700, "Consolas")
	a.fBtn = makeFont(14, 400, f)
	a.fTitle = makeFont(11, 700, "Consolas")
	a.fCap = makeFont(10, 400, f)
	a.fRow = makeFont(12, 400, f)
}

// resetFonts 换语言后重建字体（字宽会变，必须重算排版）
func (a *App) resetFonts() {
	for _, f := range []uintptr{a.fIP, a.fBadge, a.fLabel, a.fVal, a.fBig, a.fBtn, a.fTitle, a.fCap, a.fRow} {
		if f != 0 {
			pDeleteObject.Call(f)
		}
	}
	a.initFonts()
}

func utf16Ptr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func u16len(s string) int { return len(utf16.Encode([]rune(s))) }

func (a *App) text(hdc, font uintptr, color uint32, x, y int32, s string) {
	if s == "" {
		return
	}
	old, _, _ := pSelectObject.Call(hdc, font)
	pSetTextColor.Call(hdc, uintptr(color))
	pTextOut.Call(hdc, uintptr(x), uintptr(y), uintptr(unsafe.Pointer(utf16Ptr(s))), uintptr(u16len(s)))
	pSelectObject.Call(hdc, old)
}

func (a *App) textW(hdc, font uintptr, s string) int32 {
	old, _, _ := pSelectObject.Call(hdc, font)
	var sz sizeT
	pGetTextExtent.Call(hdc, uintptr(unsafe.Pointer(utf16Ptr(s))), uintptr(u16len(s)),
		uintptr(unsafe.Pointer(&sz)))
	pSelectObject.Call(hdc, old)
	return sz.cx
}

// textClip 在给定矩形内输出文字，超出部分被裁掉（窗口变窄时用）
func (a *App) textClip(hdc, font uintptr, color uint32, clip rectT, x, y int32, s string) {
	if s == "" {
		return
	}
	saved, _, _ := pSaveDC.Call(hdc)
	pIntersectClipRect.Call(hdc, uintptr(clip.left), uintptr(clip.top),
		uintptr(clip.right), uintptr(clip.bottom))
	a.text(hdc, font, color, x, y, s)
	pRestoreDC.Call(hdc, uintptr(int32(saved)))
}

func fillRectColor(hdc uintptr, r rectT, color uint32) {
	br, _, _ := pCreateSolidBrush.Call(uintptr(color))
	old, _, _ := pSelectObject.Call(hdc, br)
	pen, _, _ := pGetStockObject.Call(NULL_PEN)
	oldPen, _, _ := pSelectObject.Call(hdc, pen)
	pRectangle.Call(hdc, uintptr(r.left), uintptr(r.top), uintptr(r.right), uintptr(r.bottom))
	pSelectObject.Call(hdc, oldPen)
	pSelectObject.Call(hdc, old)
	pDeleteObject.Call(br)
}

func fillRound(hdc uintptr, r rectT, radius int32, color uint32) {
	br, _, _ := pCreateSolidBrush.Call(uintptr(color))
	old, _, _ := pSelectObject.Call(hdc, br)
	pen, _, _ := pGetStockObject.Call(NULL_PEN)
	oldPen, _, _ := pSelectObject.Call(hdc, pen)
	pRoundRect.Call(hdc, uintptr(r.left), uintptr(r.top), uintptr(r.right), uintptr(r.bottom),
		uintptr(radius), uintptr(radius))
	pSelectObject.Call(hdc, oldPen)
	pSelectObject.Call(hdc, old)
	pDeleteObject.Call(br)
}

func strokeRect(hdc uintptr, r rectT, color uint32, width int32) {
	pen, _, _ := pCreatePen.Call(0 /*PS_SOLID*/, uintptr(width), uintptr(color))
	old, _, _ := pSelectObject.Call(hdc, pen)
	br, _, _ := pGetStockObject.Call(5) // NULL_BRUSH / hollow
	oldBr, _, _ := pSelectObject.Call(hdc, br)
	pRectangle.Call(hdc, uintptr(r.left), uintptr(r.top), uintptr(r.right), uintptr(r.bottom))
	pSelectObject.Call(hdc, oldBr)
	pSelectObject.Call(hdc, old)
	pDeleteObject.Call(pen)
}
