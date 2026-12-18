package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// 轻量调试日志：设 IPWATCH_TRACE=1 就会把每一步写进临时目录，
// 界面线程心跳停 5 秒还会 dump 所有 goroutine 栈（见 ui.go 的 startWatchdog）。
// 不加这个环境变量时零开销。

var traceOn = os.Getenv("IPWATCH_TRACE") != ""

func tr(format string, args ...any) {
	if !traceOn {
		return
	}
	f, err := os.OpenFile(filepath.Join(os.TempDir(), fmt.Sprintf("ipwatch-trace-%d.log", os.Getpid())),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("15:04:05.000"), fmt.Sprintf(format, args...))
	f.Close()
}
