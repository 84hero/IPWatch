//go:build windows

package main

import (
	"sync"
	"time"
)

// Windows 侧的主题落地：色板 → GDI 颜色变量；auto 时定期回读注册表

// applyThemeColors 把当前色板写进自绘用的颜色变量（换主题后必须调一次再重绘）
func applyThemeColors() {
	applyPalette(curPalette())
}

var themeWatchOnce sync.Once

// startThemeWatcher 跟随系统外观：每 3 秒回读一次，变了就重绘（只在 auto 下起作用）
func startThemeWatcher(onChange func()) {
	themeWatchOnce.Do(func() {
		go func() {
			last := systemDark()
			for {
				time.Sleep(3 * time.Second)
				d := systemDark()
				if d == last {
					continue
				}
				last = d
				if themeSetting != themeAuto {
					continue
				}
				darkNow = d
				applyThemeColors()
				onChange()
			}
		}()
	})
}
