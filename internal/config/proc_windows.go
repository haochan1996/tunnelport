//go:build windows

package config

import "syscall"

// ProcAlive 判断 pid 对应进程是否存活（OpenProcess + 句柄有效性）。
// serve 多实例防护用：状态文件里的旧实例还活着就不允许第二个同 token 实例。
func ProcAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil || h == 0 {
		return false
	}
	_ = syscall.CloseHandle(h)
	return true
}
