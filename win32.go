//go:build windows

package main

import (
	"syscall"
)

// Win32 声明：DLL 函数、结构体、常量

// ---------------------------------------------------------------- Win32

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	pRegisterClassEx         = user32.NewProc("RegisterClassExW")
	pCreateWindowEx          = user32.NewProc("CreateWindowExW")
	pDefWindowProc           = user32.NewProc("DefWindowProcW")
	pShowWindow              = user32.NewProc("ShowWindow")
	pUpdateWindow            = user32.NewProc("UpdateWindow")
	pGetMessage              = user32.NewProc("GetMessageW")
	pTranslateMessage        = user32.NewProc("TranslateMessage")
	pDispatchMessage         = user32.NewProc("DispatchMessageW")
	pPostQuitMessage         = user32.NewProc("PostQuitMessage")
	pSetTimer                = user32.NewProc("SetTimer")
	pInvalidateRect          = user32.NewProc("InvalidateRect")
	pBeginPaint              = user32.NewProc("BeginPaint")
	pEndPaint                = user32.NewProc("EndPaint")
	pGetClientRect           = user32.NewProc("GetClientRect")
	pLoadCursor              = user32.NewProc("LoadCursorW")
	pGetSystemMetrics        = user32.NewProc("GetSystemMetrics")
	pOpenClipboard           = user32.NewProc("OpenClipboard")
	pGetClipboardData        = user32.NewProc("GetClipboardData")
	pIsClipboardFmtAvailable = user32.NewProc("IsClipboardFormatAvailable")
	pEmptyClipboard          = user32.NewProc("EmptyClipboard")
	pSetClipboardData        = user32.NewProc("SetClipboardData")
	pCloseClipboard          = user32.NewProc("CloseClipboard")
	pGetDpiForWindow         = user32.NewProc("GetDpiForWindow")
	pAdjustWindowRect        = user32.NewProc("AdjustWindowRect")
	pSetWindowPos            = user32.NewProc("SetWindowPos")
	pSendMessage             = user32.NewProc("SendMessageW")
	pLoadImage               = user32.NewProc("LoadImageW")
	pGetDC                   = user32.NewProc("GetDC")
	pReleaseDC               = user32.NewProc("ReleaseDC")
	pSaveDC                  = gdi32.NewProc("SaveDC")
	pRestoreDC               = gdi32.NewProc("RestoreDC")
	pIntersectClipRect       = gdi32.NewProc("IntersectClipRect")

	pPostMessage        = user32.NewProc("PostMessageW")
	pCreateCompatibleD  = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleB  = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pDeleteObject       = gdi32.NewProc("DeleteObject")
	pDeleteDC           = gdi32.NewProc("DeleteDC")
	pBitBlt             = gdi32.NewProc("BitBlt")
	pCreateSolidBrush   = gdi32.NewProc("CreateSolidBrush")
	pCreatePen          = gdi32.NewProc("CreatePen")
	pRoundRect          = gdi32.NewProc("RoundRect")
	pRectangle          = gdi32.NewProc("Rectangle")
	pTextOut            = gdi32.NewProc("TextOutW")
	pSetTextColor       = gdi32.NewProc("SetTextColor")
	pSetBkMode          = gdi32.NewProc("SetBkMode")
	pCreateFont         = gdi32.NewProc("CreateFontW")
	pGetStockObject     = gdi32.NewProc("GetStockObject")
	pGetTextExtent      = gdi32.NewProc("GetTextExtentPoint32W")
	pGetModuleHandle    = kernel32.NewProc("GetModuleHandleW")
	pGlobalAlloc        = kernel32.NewProc("GlobalAlloc")
	pGlobalLock         = kernel32.NewProc("GlobalLock")
	pGlobalUnlock       = kernel32.NewProc("GlobalUnlock")
	pDwmSetAttr         = dwmapi.NewProc("DwmSetWindowAttribute")
	pShellExecute       = shell32.NewProc("ShellExecuteW")
	pShellNotifyIcon    = shell32.NewProc("Shell_NotifyIconW")
	pCreatePopupMenu    = user32.NewProc("CreatePopupMenu")
	pAppendMenu         = user32.NewProc("AppendMenuW")
	pTrackPopupMenu     = user32.NewProc("TrackPopupMenu")
	pDestroyMenu        = user32.NewProc("DestroyMenu")
	pGetCursorPos       = user32.NewProc("GetCursorPos")
	pSetForegroundWin   = user32.NewProc("SetForegroundWindow")
	pIsIconic           = user32.NewProc("IsIconic")
	pGetSystemMenu      = user32.NewProc("GetSystemMenu")
	pDeleteMenu         = user32.NewProc("DeleteMenu")
	pDrawMenuBar        = user32.NewProc("DrawMenuBar")
	pScreenToClient     = user32.NewProc("ScreenToClient")
	pSetViewportOrgEx   = gdi32.NewProc("SetViewportOrgEx")
	pDrawIconEx         = user32.NewProc("DrawIconEx")
	pCreateRoundRectRgn = gdi32.NewProc("CreateRoundRectRgn")
	pSetWindowRgn       = user32.NewProc("SetWindowRgn")
)

const (
	WM_PAINT         = 0x000F
	WM_DESTROY       = 0x0002
	WM_SIZE          = 0x0005
	WM_SETICON       = 0x0080
	WM_CLOSE         = 0x0010
	WM_ERASEBKGND    = 0x0014
	WM_TIMER         = 0x0113
	WM_MOUSEMOVE     = 0x0200
	WM_LBUTTONUP     = 0x0202
	WM_LBUTTONDBLCLK = 0x0203
	WM_RBUTTONUP     = 0x0205
	WM_MOUSEWHEEL    = 0x020A
	WM_SYSCOMMAND    = 0x0112
	WM_CHAR          = 0x0102
	WM_KEYDOWN       = 0x0100
	WM_GETMINMAXINFO = 0x0024
	WM_APP_DONE      = 0x8001
	WM_TRAY          = 0x8002
	WM_NCHITTEST     = 0x0084
	WM_COMMAND       = 0x0111
	timerQuit        = 99
	SC_MAXIMIZE      = 0xF030

	HTCLIENT  = 1
	HTCAPTION = 2

	SW_HIDE         = 0
	SW_MINIMIZE     = 6
	SW_SHOW         = 5
	SW_RESTORE      = 9
	SW_SHOWNORMAL   = 1
	TPM_RIGHTBUTTON = 0x0002
	TPM_RETURNCMD   = 0x0100

	WS_POPUP          = 0x80000000
	WS_SYSMENU        = 0x00080000
	WS_EX_APPWINDOW   = 0x00040000
	DWMWA_CORNER_PREF = 33
	DWMWCP_ROUND      = 2

	NIM_ADD     = 0
	NIM_MODIFY  = 1
	NIM_DELETE  = 2
	NIF_MESSAGE = 0x01
	NIF_ICON    = 0x02
	NIF_TIP     = 0x04
	NIF_INFO    = 0x10

	VK_BACK   = 0x08
	VK_RETURN = 0x0D
	VK_ESCAPE = 0x1B

	SRCCOPY        = 0x00CC0020
	NULL_PEN       = 8
	CF_UNICODETEXT = 13
	GMEM_MOVEABLE  = 0x0002
)

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type rectT struct{ left, top, right, bottom int32 }

type paintStruct struct {
	hdc      uintptr
	fErase   int32
	rcPaint  rectT
	fRestore int32
	fIncUpd  int32
	reserved [32]byte
}

type msgT struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
}

type sizeT struct{ cx, cy int32 }

type pointT struct{ x, y int32 }

// notifyIconData 对应 Win32 NOTIFYICONDATAW（x64）
type notifyIconData struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         [16]byte
	hBalloonIcon     uintptr
}

type minmaxInfo struct {
	ptReserved     pointT
	ptMaxSize      pointT
	ptMaxPosition  pointT
	ptMinTrackSize pointT
	ptMaxTrackSize pointT
}

func rgb(r, g, b uint32) uint32 { return r | g<<8 | b<<16 }

// 颜色由 theme.go 的色板决定，切换主题时统一改写这些变量再重绘
var (
	colBG          uint32
	colCard        uint32
	colLine        uint32
	colFG          uint32
	colMuted       uint32
	colDim         uint32
	colAccent      uint32
	colAccentFG    uint32
	colAccentHover uint32
	colHover       uint32
	colGreen       uint32
	colRed         uint32
	colGreenB      uint32
	colRedB        uint32
	colTitleBG     uint32
	colCloseHover  uint32
	colShadow      uint32
	colDialog      uint32
)

// applyPalette 把色板写进上面那组变量（Windows 自绘着色器读它们）
func applyPalette(p palette) {
	colBG, colCard, colLine = rgb(p.BG>>16&0xff, p.BG>>8&0xff, p.BG&0xff), rgb(p.Card>>16&0xff, p.Card>>8&0xff, p.Card&0xff), rgb(p.Line>>16&0xff, p.Line>>8&0xff, p.Line&0xff)
	colFG = rgb(p.FG>>16&0xff, p.FG>>8&0xff, p.FG&0xff)
	colMuted = rgb(p.Muted>>16&0xff, p.Muted>>8&0xff, p.Muted&0xff)
	colDim = rgb(p.Dim>>16&0xff, p.Dim>>8&0xff, p.Dim&0xff)
	colAccent = rgb(p.Accent>>16&0xff, p.Accent>>8&0xff, p.Accent&0xff)
	colAccentFG = rgb(p.AccentFG>>16&0xff, p.AccentFG>>8&0xff, p.AccentFG&0xff)
	colAccentHover = rgb(p.AccentHover>>16&0xff, p.AccentHover>>8&0xff, p.AccentHover&0xff)
	colHover = rgb(p.Hover>>16&0xff, p.Hover>>8&0xff, p.Hover&0xff)
	colGreen = rgb(p.Green>>16&0xff, p.Green>>8&0xff, p.Green&0xff)
	colRed = rgb(p.Red>>16&0xff, p.Red>>8&0xff, p.Red&0xff)
	colGreenB = rgb(p.GreenB>>16&0xff, p.GreenB>>8&0xff, p.GreenB&0xff)
	colRedB = rgb(p.RedB>>16&0xff, p.RedB>>8&0xff, p.RedB&0xff)
	colTitleBG = rgb(p.TitleBG>>16&0xff, p.TitleBG>>8&0xff, p.TitleBG&0xff)
	colCloseHover = rgb(p.CloseHover>>16&0xff, p.CloseHover>>8&0xff, p.CloseHover&0xff)
	colShadow = rgb(p.Shadow>>16&0xff, p.Shadow>>8&0xff, p.Shadow&0xff)
	colDialog = rgb(p.Dialog>>16&0xff, p.Dialog>>8&0xff, p.Dialog&0xff)
}
