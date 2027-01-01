// Package appcore tunnelport 桌面端共享后端：状态、引擎生命周期、配对留存、
// 日志、剪贴板、开机自启、更新检查。tp-app（MyGO WebView）与 tp-app-nsgo
// （NSGo 原生）共用本包，UI 只消费这里的数据与动作。
package appcore

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/haochan1996/tunnelport/internal/certs"
	"github.com/haochan1996/tunnelport/internal/engine"
	"github.com/haochan1996/tunnelport/internal/tokenx"
)

// HiddenFlag 开机自启专用参数：带它启动 = 只驻托盘，不弹主窗口（issue #3）。
const HiddenFlag = "--hidden"

// BootRevealDelay 开机自启后等待连接的时限：超时仍未连上就把主窗口亮出来。
// 60s：登录后 Wi-Fi 关联、DHCP、代理就绪可能要十几秒，留足余量再判定"连不上"。
const BootRevealDelay = 60 * time.Second

// State 应用状态（Go 侧唯一真源）。UI 每帧从快照读取；引擎监控循环写入。
type State struct {
	Mu sync.Mutex

	PairURL   string
	Phone     string
	Health    string
	FP        string
	LocalMap  string
	EntryHost string
	DiagHost  string
	DiagCtrl  int

	MinToTray bool

	Eng        engine.Engine
	State      string // 已连接 / 连接中 / 重连中 / 失败 / 已暂停 / 未连接
	Detail     string
	Started    time.Time
	Reconnects int

	DoctorAt  time.Time
	DoctorDur time.Duration
}

// St 包级状态实例（两版桌面端共用一份进程内状态）。
var St = &State{State: "未连接", LocalMap: "127.0.0.1:6768", MinToTray: true}

// StateString 并发安全读取当前状态串。
func (s *State) StateString() string {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return s.State
}

// BootReveal 开机自启（隐藏启动）后的主窗口决策：
// 已连接 → 不显示，安静驻托盘；失败/无配对 → 立即显示；
// 仍在连接但已超时 → 显示（用户要看见"连不上"这件事）。
// 返回 (是否显示, 是否结束观察)。
func BootReveal(state string, waited time.Duration) (reveal bool, done bool) {
	switch state {
	case "已连接":
		return false, true
	case "失败", "未连接":
		return true, true
	}
	if waited >= BootRevealDelay {
		return true, true
	}
	return false, false
}

// ---------- 引擎 ----------

// Begin 解析配对链接并启动引擎（连接）。UI 的「连接/恢复」都走这里。
func Begin(url string) error {
	p, err := tokenx.Parse(strings.TrimSpace(url))
	if err != nil {
		St.Mu.Lock()
		St.State, St.Detail = "失败", err.Error()
		St.Mu.Unlock()
		return err
	}
	St.Mu.Lock()
	St.PairURL = url
	SaveLastURL(url)
	dispHost := p.Host
	if St.EntryHost != "" {
		dispHost = St.EntryHost
	}
	St.Phone = fmt.Sprintf("%s:%d", dispHost, p.Public)
	St.Health = fmt.Sprintf("http://%s:%d/health", p.Host, p.Public+1)
	St.FP = p.FP
	St.DiagHost, St.DiagCtrl = p.Host, p.Control
	St.State, St.Detail = "连接中", ""
	St.Mu.Unlock()
	go startEngine(p)
	return nil
}

func startEngine(p tokenx.Pair) {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".tunnelport")
	if p.FP != "" {
		if _, err := certs.TOFUProbe(p.Host, p.Control, p.FP, dir); err != nil {
			St.Mu.Lock()
			St.State, St.Detail = "失败", "证书获取失败："+err.Error()
			St.Mu.Unlock()
			return
		}
	}
	eng := engine.NewNative()
	_ = eng.Start(context.Background(), engine.Config{
		Role: "connect", Remote: p.Host, RemotePort: p.Control,
		Token: p.Token, CertRoot: filepath.Join(dir, "root.pem"),
		Services: []engine.Service{
			{Name: engine.ServiceOrca, LocalAddr: St.LocalMap},
			{Name: engine.ServiceHealth, LocalAddr: net.JoinHostPort("127.0.0.1", strconv.Itoa(engine.HealthPort))},
		},
	})
	St.Mu.Lock()
	St.Eng = eng
	St.Started = time.Now()
	St.Mu.Unlock()

	last := St.State
	for range time.Tick(2 * time.Second) {
		St.Mu.Lock()
		if St.Eng != eng { // 已暂停/已被新引擎替换：退出监控（v1.0.13）
			St.Mu.Unlock()
			return
		}
		St.Mu.Unlock()
		es := eng.Status()
		St.Mu.Lock()
		switch es.State {
		case engine.Connected:
			if last == "重连中" { // 只有真·重连才计数（恢复/首次连接不算）
				St.Reconnects++
			}
			St.State, St.Detail = "已连接", ""
		case engine.Reconnecting:
			St.State, St.Detail = "重连中", es.Reason
		case engine.Failed:
			St.State, St.Detail = "失败", es.Reason
		default:
			St.State = "连接中"
		}
		last = St.State
		St.Mu.Unlock()
	}
}

// ---------- 动作 ----------

// ResetPairing 重置配对：断开隧道并清除留存配对码。
func ResetPairing() {
	St.Mu.Lock()
	eng := St.Eng
	St.Eng = nil
	St.PairURL = ""
	St.State, St.Detail = "未连接", ""
	St.Mu.Unlock()
	if eng != nil {
		_ = eng.Stop()
	}
	_ = os.Remove(LastURLPath())
}

// Pause 暂停隧道（断开连接，保留配对码与界面状态）。
func Pause() error {
	St.Mu.Lock()
	eng := St.Eng
	St.Eng = nil // 监控循环据此退出（v1.0.13）
	St.Mu.Unlock()
	if eng == nil {
		return fmt.Errorf("隧道未在运行")
	}
	_ = eng.Stop()
	St.Mu.Lock()
	St.State, St.Detail = "已暂停", "已断开 · 点「继续隧道」恢复"
	St.Mu.Unlock()
	return nil
}

// Resume 继续隧道。
func Resume() error {
	St.Mu.Lock()
	u := St.PairURL
	St.Mu.Unlock()
	if u == "" {
		u = ReadLastURL()
	}
	if u == "" {
		return fmt.Errorf("没有配对码，请先配对")
	}
	return Begin(u)
}

// ClearLogs 清空引擎日志（仅本机文件）。
func ClearLogs() error {
	home, _ := os.UserHomeDir()
	return os.WriteFile(filepath.Join(home, ".tunnelport", "engine.log"),
		[]byte(time.Now().Format(time.RFC3339)+" 日志已清空\n"), 0o600)
}

// ---------- 配对留存 ----------

// LastURLPath 上次成功配对的链接（重启免重配 / 重配页回填，v1.5）。
func LastURLPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".tunnelport", "lasturl")
}

// SaveLastURL 保存配对链接。
func SaveLastURL(u string) {
	_ = os.MkdirAll(filepath.Dir(LastURLPath()), 0o755)
	_ = os.WriteFile(LastURLPath(), []byte(u), 0o600)
}

// ReadLastURL 读取上次配对链接；无则空串。
func ReadLastURL() string {
	b, err := os.ReadFile(LastURLPath())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// ---------- 日志 ----------

// LogLevelOf 引擎日志分级：1=INFO 2=WARN 3=ERROR（兼容中文语义）。
func LogLevelOf(l string) int {
	u := strings.ToUpper(l)
	switch {
	case strings.Contains(u, "ERROR") || strings.Contains(l, "失败") || strings.Contains(l, "错误") || strings.Contains(l, "拒绝"):
		return 3
	case strings.Contains(u, "WARN") || strings.Contains(l, "重连") || strings.Contains(l, "占用") || strings.Contains(l, "顺延") || strings.Contains(l, "重试"):
		return 2
	default:
		return 1
	}
}

// TailLogs 读引擎日志最后 n 行。
func TailLogs(n int) []string {
	home, _ := os.UserHomeDir()
	b, err := os.ReadFile(filepath.Join(home, ".tunnelport", "engine.log"))
	if err != nil {
		return nil
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return nil // 空文件返回空列表（Split("") 会产生幽灵空行，v1.0.39）
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

// FilterLogs 按级别（0=全部）与关键词过滤日志。
func FilterLogs(level int, search string) []string {
	lines := TailLogs(2000) // 视图窗 2000 行（v1.0.34：加长保存时长）
	var out []string
	for _, l := range lines {
		if level > 0 && LogLevelOf(l) != level {
			continue
		}
		if search != "" && !strings.Contains(l, search) {
			continue
		}
		out = append(out, l)
	}
	return out // 不再截断：固定时间窗，保证「全部」⊇ 任何筛选视图（v1.0.32）
}

// BoolWord 布尔 → 已启用/未启用。
func BoolWord(b bool) string {
	if b {
		return "已启用"
	}
	return "未启用"
}
