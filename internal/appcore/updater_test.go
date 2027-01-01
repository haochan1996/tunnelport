package appcore

import "testing"

// TestAssetBase 三个入口的资产名映射（与 release.yml 产物命名一致）。
// NSGo 版曾因前缀 "tp" 被误判成 CLI 资产（自更新会下错文件），此测试固化修复。
func TestAssetBase(t *testing.T) {
	cases := map[string]string{
		"tp.exe":              "tp",
		"tp-app.exe":          "tp",
		"tp-app-nsgo.exe":     "tunnelport-nsgo",
		"tunnelport.exe":      "tunnelport",
		"tunnelport-nsgo.exe": "tunnelport-nsgo",
	}
	for exe, want := range cases {
		if got := assetBase(exe); got != want {
			t.Errorf("assetBase(%q) = %q，期望 %q", exe, got, want)
		}
	}
}
