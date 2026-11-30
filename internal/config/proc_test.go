package config

import (
	"os"
	"testing"
)

// ProcAlive：自己活着；不存在的 pid 判死（serve 多实例防护的基础）。
func TestProcAlive(t *testing.T) {
	if !ProcAlive(os.Getpid()) {
		t.Fatal("当前进程应判定存活")
	}
	if ProcAlive(-1) || ProcAlive(0) {
		t.Fatal("非法 pid 应判定死亡")
	}
	if ProcAlive(999999999) {
		t.Fatal("不存在的 pid 应判定死亡")
	}
}
