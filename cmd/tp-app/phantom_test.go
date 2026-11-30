package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestPhantomEmptyLine 清空后的空文件曾产生一条"幽灵空行"（全部1/INFO1 的根因）
func TestPhantomEmptyLine(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	os.MkdirAll(filepath.Join(home, ".tunnelport"), 0o700)
	// 模拟 ClearLogs 后的空文件
	os.WriteFile(filepath.Join(home, ".tunnelport", "engine.log"), nil, 0o600)
	a := App{}
	all, _ := a.Logs(0, "")
	if len(all) != 0 {
		t.Fatalf("空文件应返回 0 行，实得 %d（幽灵空行）", len(all))
	}
	info, _ := a.Logs(1, "")
	if len(info) != 0 {
		t.Fatalf("INFO 筛选应返回 0 行，实得 %d", len(info))
	}
}
