//go:build !windows

package main

// enableDPIAwareness 非 Windows 平台由系统处理缩放。
func enableDPIAwareness() {}
