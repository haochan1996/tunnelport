//go:build !windows

package appcore

import (
	"fmt"
	"os/exec"
	"runtime"
)

// hiddenCmd 非 Windows 平台无控制台概念，原样执行。
func HiddenCmd(name string, args ...string) *exec.Cmd {
	return exec.Command(name, args...)
}

// writePS 非 Windows 平台无 PowerShell。
func WritePS(script string) (string, error) {
	return "", fmt.Errorf("仅 Windows 支持")
}

// runPS 非 Windows 平台无 PowerShell。
func RunPS(script string) error {
	return fmt.Errorf("仅 Windows 支持")
}

// startPS 非 Windows 平台无 PowerShell。
func StartPS(script string) error {
	return fmt.Errorf("仅 Windows 支持")
}

func clipboardWriter() *exec.Cmd {
	switch runtime.GOOS {
	case "darwin":
		return HiddenCmd("pbpaste")
	default:
		return HiddenCmd("sh", "-c", "xclip -selection clipboard 2>/dev/null || wl-copy")
	}
}

func clipboardReader() *exec.Cmd {
	switch runtime.GOOS {
	case "darwin":
		return HiddenCmd("pbpaste")
	default:
		return HiddenCmd("sh", "-c", "xclip -selection clipboard -o 2>/dev/null || wl-paste 2>/dev/null")
	}
}
