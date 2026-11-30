// 多实例防护测试（2026-11-30 事故回归）：guardSingleInstance 必须对同 token
// 的存活旧实例拒绝启动，绝不静默双活。
package main

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/haochan1996/tunnelport/internal/config"
)

// spawnAlive 起一个存活几秒的子进程，返回其 pid（跨平台）。
func spawnAlive(t *testing.T) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=TestHelperProcess", "-test.count=1")
	cmd.Env = append(os.Environ(), "TP_TEST_HELPER_SLEEP=1")
	if err := cmd.Start(); err != nil {
		t.Fatalf("起子进程失败: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	return cmd.Process.Pid
}

// guardSingleInstance 的行为矩阵：
// 无状态 / connect 状态 / 旧实例已死 → 放行；同 token 存活 → 拒绝；不同 token → 警告放行。
func TestGuardSingleInstance(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TP_CONFIG_DIR", dir)
	fp := "abcd-1234-ef01"

	// 无状态文件：放行
	if err := guardSingleInstance(fp); err != nil {
		t.Fatalf("无状态文件应放行: %v", err)
	}

	// connect 状态：放行（connect 不与 serve 冲突）
	if err := config.SaveState(&config.State{Role: "connect", PID: 1}); err != nil {
		t.Fatal(err)
	}
	if err := guardSingleInstance(fp); err != nil {
		t.Fatalf("connect 状态应放行: %v", err)
	}

	// 同 token 但旧实例已死：放行（残留状态，正常接管）
	if err := config.SaveState(&config.State{Role: "serve", TokenFP: fp, PID: 999999999}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond) // 等 ProcAlive 稳定
	if err := guardSingleInstance(fp); err != nil {
		t.Fatalf("死实例残留状态应放行: %v", err)
	}

	// 同 token 存活实例：必须拒绝，并给出接管指引
	pid := spawnAlive(t)
	if err := config.SaveState(&config.State{Role: "serve", TokenFP: fp, PID: pid}); err != nil {
		t.Fatal(err)
	}
	err := guardSingleInstance(fp)
	if err == nil {
		t.Fatal("同 token 存活实例必须拒绝启动（绝不静默双活）")
	}
	for _, want := range []string{"pid", "systemctl"} {
		if !contains(err.Error(), want) {
			t.Fatalf("错误信息缺少指引 %q: %v", want, err)
		}
	}

	// 不同 token 存活实例：警告放行
	if err := guardSingleInstance("ffff-2222-3333"); err != nil {
		t.Fatalf("不同 token 应警告放行: %v", err)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

// TestHelperProcess 仅供 spawnAlive 拉起存活子进程，不做任何测试。
func TestHelperProcess(t *testing.T) {
	if os.Getenv("TP_TEST_HELPER_SLEEP") == "" {
		t.Skip("helper only")
	}
	time.Sleep(30 * time.Second)
}
