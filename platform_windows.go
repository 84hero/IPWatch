//go:build windows

package main

import (
	"os"
	"syscall"
	"unsafe"
)

// Windows 专属的平台胶水：把 exe 接回调用它的控制台

const (
	stdOutputHandle = 0xFFFFFFF5 // -11 的低 32 位
	invalidHandle   = ^uintptr(0)
	fileTypeChar    = 2 // 控制台
)

// attachConsole 让带 -H=windowsgui 的 exe 也能往调用方的控制台打印。
//
// 三种情况：
//  1. 输出已被重定向到管道/文件（`| more`、`> out.txt`、CI 里抓输出）→ 原样保留，绝不改 os.Stdout，
//     否则写进 CONOUT$ 的东西在管道里一个字节都看不到；
//  2. 从 cmd / PowerShell 里直接运行 → 接到父进程的控制台；
//  3. 双击启动、没有控制台 → 自己开一个（只在需要看输出的子命令里调用）。
func attachConsole() {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	getStd := k32.NewProc("GetStdHandle")
	fileType := k32.NewProc("GetFileType")

	if h, _, _ := getStd.Call(stdOutputHandle); h != 0 && h != invalidHandle {
		if t, _, _ := fileType.Call(h); t == 1 || t == 3 { // FILE_TYPE_DISK / FILE_TYPE_PIPE
			return
		}
	}

	attach := k32.NewProc("AttachConsole")
	alloc := k32.NewProc("AllocConsole")
	if r, _, _ := attach.Call(invalidHandle); r == 0 {
		_, _, _ = alloc.Call()
	}
	cp := k32.NewProc("SetConsoleOutputCP")
	_, _, _ = cp.Call(65001)

	create := k32.NewProc("CreateFileW")
	name, _ := syscall.UTF16PtrFromString("CONOUT$")
	h, _, _ := create.Call(uintptr(unsafe.Pointer(name)),
		0xC0000000, 3, 0, 3, 0, 0) // GENERIC_READ|WRITE, share RW, OPEN_EXISTING
	if h != 0 && h != invalidHandle {
		f := os.NewFile(h, "CONOUT$")
		os.Stdout = f
		os.Stderr = f
	}
}

// systemLang 读 Windows 的界面语言（LANGID 主语言）
func systemLang() langCode {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	proc := k32.NewProc("GetUserDefaultUILanguage")
	r, _, _ := proc.Call()
	switch uint16(r) & 0x3ff { // 只看主语言
	case 0x04:
		return langZH
	case 0x09:
		return langEN
	case 0x11:
		return langJA
	case 0x12:
		return langKO
	}
	return langEN
}

// systemDark 读注册表 AppsUseLightTheme：1=浅色，0=深色
func systemDark() bool {
	const (
		hkeyCurrentUser = 0x80000001
		keyRead         = 0x20019
		regSZ           = 1
	)
	adv := syscall.NewLazyDLL("advapi32.dll")
	openKey := adv.NewProc("RegOpenKeyExW")
	queryVal := adv.NewProc("RegQueryValueExW")
	closeKey := adv.NewProc("RegCloseKey")

	sub, _ := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`)
	name, _ := syscall.UTF16PtrFromString("AppsUseLightTheme")

	var hkey uintptr
	if r, _, _ := openKey.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(sub)), 0, keyRead,
		uintptr(unsafe.Pointer(&hkey))); r != 0 {
		return true // 读不到就当深色（默认界面本来就是深色）
	}
	defer closeKey.Call(hkey)

	var val, size, typ uint32 = 1, 4, 0
	if r, _, _ := queryVal.Call(hkey, uintptr(unsafe.Pointer(name)), 0,
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&val)),
		uintptr(unsafe.Pointer(&size))); r != 0 || typ != regSZ {
		return true
	}
	return val == 0
}
