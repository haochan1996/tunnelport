//go:build !windows

package config

import (
	"errors"
	"syscall"
)

// ProcAlive 判断 pid 对应进程是否存活（kill 0：无权限也算活着）。
// serve 多实例防护用：状态文件里的旧实例还活着就不允许第二个同 token 实例。
func ProcAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
