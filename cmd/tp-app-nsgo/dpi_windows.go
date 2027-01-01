//go:build windows

package main

import "syscall"

// enableDPIAwareness 声明 Per-Monitor V2 DPI 感知。
// 必须 nsgo.Run 之前调用：普通 go build 不带 NSGo 构建工具链的清单，
// 进程是 DPI-unaware，Windows 会对窗口做位图拉伸/坐标虚拟化，
// 内容右缘溢出被裁、窗控不可见、点击命中偏移都源于此。
func enableDPIAwareness() {
	user32 := syscall.NewLazyDLL("user32.dll")
	proc := user32.NewProc("SetProcessDpiAwarenessContext")
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = ((HANDLE)-4)
	ctx := ^uintptr(3)
	proc.Call(ctx)
}
