package appcore

import (
	"testing"
	"time"
)

// TestBootReveal 固化 issue #3 的开机行为：
// 已连接 → 不亮窗；失败/未连接 → 立即亮窗；连接中超时才亮窗。
func TestBootReveal(t *testing.T) {
	cases := []struct {
		name       string
		state      string
		waited     time.Duration
		show, done bool
	}{
		{"已连接不亮", "已连接", time.Second, false, true},
		{"失败亮窗", "失败", time.Second, true, true},
		{"未连接亮窗", "未连接", 0, true, true},
		{"连接中等待", "连接中", BootRevealDelay - time.Second, false, false},
		{"超时亮窗", "重连中", BootRevealDelay, true, true},
	}
	for _, c := range cases {
		show, done := BootReveal(c.state, c.waited)
		if show != c.show || done != c.done {
			t.Errorf("BootReveal(%q, %v) = (%v,%v)，期望 (%v,%v)",
				c.state, c.waited, show, done, c.show, c.done)
		}
	}
}

func TestLogLevelOf(t *testing.T) {
	cases := map[string]int{
		"ERROR dial timeout":    3,
		"隧道连接失败":                3,
		"WARN keepalive missed": 2,
		"重连中 attempt 1":         2,
		"INFO connected":        1,
		"鉴权通过":                  1,
	}
	for line, want := range cases {
		if got := LogLevelOf(line); got != want {
			t.Errorf("LogLevelOf(%q) = %d，期望 %d", line, got, want)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	if CompareVersions("v1.0.2", "v1.0.1") <= 0 {
		t.Error("v1.0.2 应大于 v1.0.1")
	}
	if CompareVersions("v1.0.1", "v1.0.1") != 0 {
		t.Error("同版本应相等")
	}
	if CompareVersions("v1.0.1", "v1.1.0") >= 0 {
		t.Error("v1.0.1 应小于 v1.1.0")
	}
	if CompareVersions("dev", "v0.0.1") > 0 {
		t.Error("非版本号 dev 不应被当作新版本")
	}
}

func TestBoolWord(t *testing.T) {
	if BoolWord(true) != "已启用" || BoolWord(false) != "未启用" {
		t.Error("BoolWord 输出错误")
	}
}

func TestFilterLogs(t *testing.T) {
	// FilterLogs 依赖 TailLogs（读真实 HOME），这里只验证空输入路径
	logs := FilterLogs(2, "")
	// 无日志文件时返回 nil；有日志时只含 WARN 级
	for _, l := range logs {
		if LogLevelOf(l) != 2 {
			t.Errorf("FilterLogs(level=2) 混入非 WARN 行: %q", l)
		}
	}
}
