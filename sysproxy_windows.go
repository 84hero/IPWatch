//go:build windows

package main

import (
	"strings"
	"syscall"
	"unsafe"
)

// Windows 系统代理（IE/系统设置里的那个）：读注册表，作为代理检测的默认候选
//
//	HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings
//	  ProxyEnable = 1
//	  ProxyServer = "127.0.0.1:7890" 或 "http=127.0.0.1:7890;https=127.0.0.1:7890"

func systemProxySpec() string {
	const (
		hkeyCurrentUser = 0x80000001
		keyRead         = 0x20019
		regSZ           = 1
		regDword        = 4
	)
	adv := syscall.NewLazyDLL("advapi32.dll")
	openKey := adv.NewProc("RegOpenKeyExW")
	queryVal := adv.NewProc("RegQueryValueExW")
	closeKey := adv.NewProc("RegCloseKey")

	sub, _ := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\CurrentVersion\Internet Settings`)
	var hkey uintptr
	if r, _, _ := openKey.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(sub)), 0, keyRead,
		uintptr(unsafe.Pointer(&hkey))); r != 0 {
		return ""
	}
	defer closeKey.Call(hkey)

	// 先看开关
	nameEn, _ := syscall.UTF16PtrFromString("ProxyEnable")
	var val, size, typ uint32 = 0, 4, 0
	if r, _, _ := queryVal.Call(hkey, uintptr(unsafe.Pointer(nameEn)), 0,
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&val)),
		uintptr(unsafe.Pointer(&size))); r != 0 || typ != regDword || val == 0 {
		return ""
	}

	nameSrv, _ := syscall.UTF16PtrFromString("ProxyServer")
	buf := make([]uint16, 512)
	size = uint32(len(buf) * 2)
	typ = 0
	if r, _, _ := queryVal.Call(hkey, uintptr(unsafe.Pointer(nameSrv)), 0,
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size))); r != 0 || typ != regSZ {
		return ""
	}
	raw := syscall.UTF16ToString(buf)
	return pickProxyFromList(raw)
}

// pickProxyFromList 从 "http=1.2.3.4:8080;https=..." / "1.2.3.4:8080" 里挑一个 http 代理
func pickProxyFromList(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "=") {
		if _, _, _, _, _, err := parseProxySpec(raw); err != nil {
			return ""
		}
		return raw
	}
	var first string
	for _, part := range strings.Split(raw, ";") {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		scheme, addr := strings.ToLower(strings.TrimSpace(kv[0])), strings.TrimSpace(kv[1])
		if _, _, _, _, _, err := parseProxySpec(addr); err != nil {
			continue
		}
		if first == "" {
			first = addr
		}
		if scheme == "http" || scheme == "https" {
			return addr
		}
	}
	return first
}
