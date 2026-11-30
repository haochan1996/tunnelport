package engine

import (
	"errors"
	"testing"
)

// ProcAlive（跨包复用的存活判断）：本包不直接用，放到 config 包。

// 鉴权响应解析：被拒必须归一为 ErrAuthRejected（重连循环据此给多实例提示）。
func TestCheckAuthResp(t *testing.T) {
	cfg := Config{}
	if err := checkAuthResp([]byte("ERR"), cfg); !errors.Is(err, ErrAuthRejected) {
		t.Fatalf("裸 ERR（token 不匹配）应归一为 ErrAuthRejected: %v", err)
	}
	if err := checkAuthResp([]byte(`{"err":"设备已移除…"}`), cfg); !errors.Is(err, ErrAuthRejected) {
		t.Fatalf("JSON 拒绝应归一为 ErrAuthRejected: %v", err)
	}
	if err := checkAuthResp([]byte(`{"orca":6768,"tp-health":6769,"slot":0}`), cfg); err != nil {
		t.Fatalf("正常分配响应不应报错: %v", err)
	}
}

// 连续多次鉴权被拒 → 可操作的多实例提示；网络类错误不给该提示。
func TestAuthRejectHint(t *testing.T) {
	authErr := errors.New("x: " + ErrAuthRejected.Error())
	if !errors.Is(authErr, ErrAuthRejected) {
		t.Skip("包装测试前提不成立")
	}
	if h := authRejectHint(ErrAuthRejected, 1); h != "" {
		t.Fatalf("前几次被拒不应给提示: %q", h)
	}
	h := authRejectHint(ErrAuthRejected, 3)
	if h == "" || !containsStr(h, "多个中继实例") {
		t.Fatalf("第 3 次起被拒应提示多实例: %q", h)
	}
	if h := authRejectHint(errors.New("连接中继失败: timeout"), 10); h != "" {
		t.Fatalf("网络错误不应给多实例提示: %q", h)
	}
}

func containsStr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
