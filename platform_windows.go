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
