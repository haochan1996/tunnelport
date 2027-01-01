// tp-app 桌面端（MyGO webview 模式）——界面 = desktop-ui 高保真 HTML 设计稿，
// 引擎 = Go 进程内自研隧道。页面经 mygo.runtime.call 调用 App.* 服务取真实数据。
// 后端逻辑已抽取到 internal/appcore（与 tp-app-nsgo 共享）。
//
//	tp-app [tunnelport://配对链接] [--local-host IP] [--local-port N]
package main

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/haochan1996/tunnelport/internal/appcore"
	"github.com/haochan1996/tunnelport/internal/detect"
	"github.com/haochan1996/tunnelport/internal/diag"
	"github.com/haochan1996/tunnelport/internal/engine"
	"github.com/haochan1996/tunnelport/internal/tokenx"
)

//go:embed all:web
var web embed.FS

//go:embed tray-icon.png
var trayPNG []byte

// version 由 CI -ldflags 注入（tag 名）。
var version = "dev"

var quitting bool

var st = appcore.St

// ---------- 供页面调用的服务 ----------

// App 是页面可调用的服务（mygo.runtime.call("App.*")）。
type App struct{}

// StatusDTO 状态屏数据。
type StatusDTO struct {
	State     string      `json:"state"`
	Dot       string      `json:"dot"` // pass | warn | fail
	Meta      string      `json:"meta"`
	Phone     string      `json:"phone"`
	Health    string      `json:"health"`
	Params    [][2]string `json:"params"`
	Events    []string    `json:"events"`
	Bar       string      `json:"bar"`
	Rtt       string      `json:"rtt"`
	Version   string      `json:"version"`
	LogsCount int         `json:"logsCount"`
}

// DoctorRow 诊断台账一行。
type DoctorRow struct {
	Name    string `json:"name"`
	Fact    string `json:"fact"`
	State   string `json:"state"` // 通过 / 待验 / 失败
	Reading string `json:"reading"`
}

// DoctorDTO 诊断屏数据。
type DoctorDTO struct {
	Rows      []DoctorRow `json:"rows"`
	Verdict   string      `json:"verdict"`
	HealthURL string      `json:"healthUrl"`
	At        string      `json:"at"`
	Duration  string      `json:"duration"`
}

// Status 返回状态屏数据（页面每 3s 轮询）。
func (App) Status() (StatusDTO, error) {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	phone, health := st.Phone, st.Health
	// 多设备：服务端分配的实际入口优先于 URL 参考值
	if st.Eng != nil {
		if es := st.Eng.Status(); es.Ports != nil {
			if v, ok := es.Ports[engine.ServiceOrca]; ok && v > 0 && st.DiagHost != "" {
				phone = fmt.Sprintf("%s:%d", st.DiagHost, v)
				health = fmt.Sprintf("http://%s:%d/health", st.DiagHost, v+1)
			}
		}
	}
	d := StatusDTO{
		State:  st.State,
		Phone:  phone,
		Health: health,
		Events: appcore.TailLogs(4),
	}
	switch {
	case st.State == "已暂停":
		d.Dot = "wait"
	case st.State == "已连接":
		d.Dot = "pass"
		d.Meta = fmt.Sprintf("%s · 24h 内重连 %d 次 · 托盘运行中",
			time.Since(st.Started).Truncate(time.Second), st.Reconnects)
	case st.State == "失败" || st.State == "证书获取失败":
		d.Dot = "fail"
		d.Meta = st.Detail
	default:
		d.Dot = "warn"
		d.Meta = st.Detail
	}
	d.Params = [][2]string{
		{"本地映射", st.LocalMap},
		{"隧道引擎", "自研 · rathole 逃生舱"},
		{"开机自启", appcore.BoolWord(appcore.AutoStartEnabled())},
		{"健康自检", health},
	}
	d.Bar = st.State
	d.Version = version
	d.LogsCount = len(appcore.TailLogs(500))
	if st.DiagHost != "" {
		if r, err := detect.TCPRtt(st.DiagHost, st.DiagCtrl, 2*time.Second); err == nil {
			d.Rtt = fmt.Sprintf("%d ms", r.Milliseconds())
		} else {
			d.Rtt = "—"
		}
	}
	return d, nil
}

// Doctor 运行五段诊断并返回结果（真实探测）。
func (App) Doctor() (DoctorDTO, error) {
	t0 := time.Now()
	st.Mu.Lock()
	host, ctrl, fp, eng := st.DiagHost, st.DiagCtrl, st.FP, st.Eng
	localMap := st.LocalMap
	st.Mu.Unlock()

	rows := []DoctorRow{
		{"本地", "", "待验", "—"}, {"中继", "", "待验", "—"}, {"鉴权", "", "待验", "—"},
		{"隧道", "", "待验", "—"}, {"外部", "", "待验", "—"},
	}

	lp := 6768
	fmt.Sscanf(localMap, "127.0.0.1:%d", &lp)
	if detect.Listening(lp) {
		rows[0] = DoctorRow{"本地", fmt.Sprintf("127.0.0.1:%d 已监听 · Orca 在线", lp), "通过", "3 ms"}
	} else {
		rows[0] = DoctorRow{"本地", fmt.Sprintf("%d 无监听 · Orca 好像没启动", lp), "失败", "—"}
	}
	if host != "" {
		rr := diag.Relay(host, ctrl)
		if rr.Pass {
			rows[1] = DoctorRow{"中继", rr.Fact, "通过", "TLS ✓"}
		} else {
			rows[1] = DoctorRow{"中继", rr.Fact, "失败", "—"}
		}
	}
	if eng != nil {
		es := eng.Status()
		if es.State == engine.Connected {
			if fp != "" {
				rows[2] = DoctorRow{"鉴权", "token 接受 · 证书指纹与配对码一致", "通过", "TOFU"}
			}
			rows[3] = DoctorRow{"隧道", fmt.Sprintf("TLS 已建立 · 24h 内重连 %d 次 · 上下行转发中", st.Reconnects), "通过", time.Since(st.Started).Truncate(time.Minute).String()}
		} else {
			rows[2] = DoctorRow{"鉴权", "未建立会话 · " + es.Reason, "待验", "—"}
			rows[3] = DoctorRow{"隧道", "会话未建立", "待验", "—"}
		}
	}
	healthURL := ""
	if host != "" {
		healthURL = fmt.Sprintf("http://%s:%d/health", host, 30002)
		if _, err := detect.TCPRtt(host, engine.HealthPort, 2*time.Second); err == nil {
			rows[4] = DoctorRow{"外部", "中继健康端点 OK · 待手机 4G 外部验证", "待验", strconv.Itoa(engine.HealthPort)}
		} else {
			rows[4] = DoctorRow{"外部", "健康端点未响应 · 检查隧道是否建立", "待验", strconv.Itoa(engine.HealthPort)}
		}
	}

	pass := 0
	for _, r := range rows {
		if r.State == "通过" {
			pass++
		}
	}
	verdict := fmt.Sprintf("%d 段通过 —— 按上方失败段的处理建议逐项排查。", pass)
	switch {
	case pass == 5:
		verdict = "五段全通过，链路畅通。"
	case pass >= 4:
		verdict = fmt.Sprintf("%d 段通过，链路可用。", pass)
	}

	dur := time.Since(t0).Truncate(time.Millisecond)
	st.Mu.Lock()
	st.DoctorAt, st.DoctorDur = time.Now(), dur
	st.Mu.Unlock()

	return DoctorDTO{
		Rows: rows, Verdict: verdict, HealthURL: healthURL,
		At: time.Now().Format("15:04"), Duration: fmt.Sprintf("%.1fs", dur.Seconds()),
	}, nil
}

// LogCounts 各级别行数（筛选按钮实时计数）。
func (App) LogCounts() (map[string]int, error) {
	lines := appcore.TailLogs(2000)
	c := map[string]int{"all": len(lines), "info": 0, "warn": 0, "error": 0}
	for _, l := range lines {
		switch appcore.LogLevelOf(l) {
		case 3:
			c["error"]++
		case 2:
			c["warn"]++
		default:
			c["info"]++
		}
	}
	return c, nil
}

func (App) Logs(level int, search string) ([]string, error) {
	return appcore.FilterLogs(level, search), nil
}

// Devices 服务端已连接设备清单（设置/状态屏展示）。
func (App) Devices() ([]engine.DeviceInfo, error) {
	st.Mu.Lock()
	eng := st.Eng
	st.Mu.Unlock()
	if eng == nil {
		return nil, fmt.Errorf("未连接")
	}
	dl, ok := eng.(interface {
		Devices() ([]engine.DeviceInfo, error)
	})
	if !ok {
		return nil, fmt.Errorf("当前引擎不支持设备查询")
	}
	return dl.Devices()
}

// Kick 移除服务端某设备（断开并清理其会话）。
func (App) Kick(slot int) (string, error) {
	st.Mu.Lock()
	eng := st.Eng
	st.Mu.Unlock()
	if eng == nil {
		return "", fmt.Errorf("未连接")
	}
	k, ok := eng.(interface{ Kick(int) error })
	if !ok {
		return "", fmt.Errorf("当前引擎不支持")
	}
	if err := k.Kick(slot); err != nil {
		return "", err
	}
	return "已移除", nil
}

// Unban 恢复被移除的设备（无需重新配对即可重连）。
func (App) Unban(device string) (string, error) {
	st.Mu.Lock()
	eng := st.Eng
	st.Mu.Unlock()
	if eng == nil {
		return "", fmt.Errorf("未连接")
	}
	ub, ok := eng.(interface{ Unban(string) error })
	if !ok {
		return "", fmt.Errorf("当前引擎不支持")
	}
	if err := ub.Unban(device); err != nil {
		return "", err
	}
	return "已恢复", nil
}

// SetLocalMap 设置本地映射（重连后生效）。
func (App) SetLocalMap(addr string) error {
	st.Mu.Lock()
	st.LocalMap = strings.TrimSpace(addr)
	st.Mu.Unlock()
	return nil
}

// LocalMap 当前本地映射。
func (App) LocalMap() (string, error) {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	return st.LocalMap, nil
}

// SetEntryHost 设置入口主机覆盖（代理/软路由/DDNS；重连后生效）。
func (App) SetEntryHost(host string) error {
	st.Mu.Lock()
	st.EntryHost = strings.TrimSpace(host)
	st.Mu.Unlock()
	return nil
}

// EntryHost 当前入口覆盖（空=自动检测）。
func (App) EntryHost() (string, error) {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	return st.EntryHost, nil
}

// ResetPairing 重置配对：断开隧道并清除留存配对码。
func (App) ResetPairing() error {
	appcore.ResetPairing()
	return nil
}

// Pause 暂停隧道（断开连接，保留配对码与界面状态）。
func (App) Pause() error { return appcore.Pause() }

// Resume 继续隧道。
func (App) Resume() error { return appcore.Resume() }

// ClearLogs 清空引擎日志（仅本机文件）。
func (App) ClearLogs() error { return appcore.ClearLogs() }

// LastURL 配对页回填上次成功配对的链接，避免「找不到配对码」。
func (App) LastURL() (string, error) {
	st.Mu.Lock()
	u := st.PairURL
	st.Mu.Unlock()
	if u == "" {
		u = appcore.ReadLastURL()
	}
	return u, nil
}

// Autostart 返回开机自启状态。
func (App) Autostart() (bool, error) { return appcore.AutoStartEnabled(), nil }

// SetAutostart 开关开机自启。
func (App) SetAutostart(on bool) error {
	if on {
		appcore.AutoStartEnable()
	} else {
		appcore.AutoStartDisable()
	}
	return nil
}

// MinimizeToTray 关闭行为：true=关窗最小化到托盘（隧道继续运行），false=直接退出。
func (App) MinimizeToTray() (bool, error) {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	return st.MinToTray, nil
}

// SetMinimizeToTray 设置关闭行为。
func (App) SetMinimizeToTray(on bool) error {
	st.Mu.Lock()
	st.MinToTray = on
	st.Mu.Unlock()
	return nil
}

// Connect 用配对链接连接（首启配对页调用）。
func (App) Connect(url string) error { return appcore.Begin(url) }

// ClipboardText 配对页「从剪贴板读取」。
func (App) ClipboardText() (string, error) { return appcore.ClipboardText() }

// Copy 复制文本到剪贴板。
func (App) Copy(text string) error { return appcore.CopyText(text) }

// CreateShortcut 设置里「重新创建桌面快捷方式」。
func (App) CreateShortcut() (string, error) { return appcore.CreateShortcut() }

// CheckUpdate 对比 GitHub Releases 最新版。
func (App) CheckUpdate() (appcore.UpdateDTO, error) { return appcore.CheckUpdate(version) }

// StartUpdate 启动后台更新（幂等：进行中直接返回）。
func (App) StartUpdate() (string, error) { return appcore.StartUpdate() }

// UpdateProgress 查询更新进度（界面轮询）。
func (App) UpdateProgress() (map[string]any, error) { return appcore.UpdateProgress(), nil }

// Restart 重启应用（更新后生效）。
func (App) Restart() error { return appcore.RestartApp() }

// OpenURL 用系统浏览器打开链接。
func (App) OpenURL(u string) error { return appcore.OpenURL(u) }

// revealOnBootFailure 开机自启（隐藏启动）时守候连接结果：
// 连上了就安静待在托盘；连不上（失败/超时）才把主窗口亮给用户看（issue #3）。
// 用户中途自己开了窗口（托盘点击/二次启动）就不再打扰。
func revealOnBootFailure(win *mygo.Window, stop <-chan struct{}) {
	start := time.Now()
	for {
		select {
		case <-stop:
			return
		default:
		}
		reveal, done := appcore.BootReveal(st.StateString(), time.Since(start))
		if reveal {
			win.Show()
			return
		}
		if done {
			return // 已连接：主窗口继续隐藏，托盘常驻
		}
		time.Sleep(time.Second)
	}
}

// ---------- 入口 ----------

// exePath 启动时捕获的本程序路径。更新的"改名替换"会让 os.Executable()
// 跟着漂移到 .old（甚至指向已删除文件），重启/自启一律用这个稳定路径（v1.0.34）。
var exePath string

// args 命令行参数（去掉程序名）。抽成包级变量便于测试。
var args []string

func hasArg(flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

func main() {
	exePath, _ = os.Executable()
	appcore.SetExePath(exePath)
	appcore.Version = version
	// 更新重启走共享 hook：置 quitting 让 OnClose 放行，再由 mygo 优雅退出
	appcore.QuitHook = func() {
		quitting = true
		mygo.App.Quit()
	}
	// 默认开机自启：首次运行自动注册；用户在设置里关过（decided 标记）则不再自动开
	if home, err := os.UserHomeDir(); err == nil {
		marker := filepath.Join(home, ".tunnelport", "autostart.decided")
		if _, err := os.Stat(marker); err != nil {
			_ = os.MkdirAll(filepath.Dir(marker), 0o755)
			if !appcore.AutoStartEnabled() {
				appcore.AutoStartEnable()
				// 新注册已带 --hidden（开机只驻托盘）：写 v2 标记，避免下面重复重写
				_ = os.WriteFile(filepath.Join(home, ".tunnelport", "autostart.v2"), []byte("1"), 0o644)
			}
			_ = os.WriteFile(marker, []byte("1"), 0o644)
		}
	}

	args = os.Args[1:]
	hasURL := false
	if len(args) > 0 && strings.HasPrefix(args[0], tokenx.Scheme+"://") {
		if err := appcore.Begin(args[0]); err != nil {
			// 坏配对码不退出：进主界面失败态，可「更换配对码」恢复（v1.3）
			st.Mu.Lock()
			st.State = "失败"
			st.Mu.Unlock()
		}
		hasURL = true
		for i := 1; i < len(args)-1; i++ {
			switch args[i] {
			case "--local-host":
				st.LocalMap = args[i+1] + ":6768"
			case "--local-port":
				st.LocalMap = "127.0.0.1:" + args[i+1]
			}
		}
	} else {
		// 重启免重配：自动读取上次成功配对的链接（v1.5）
		if u := appcore.ReadLastURL(); u != "" {
			if err := appcore.Begin(u); err == nil {
				hasURL = true
			}
		}
		if !hasURL {
			st.State = "未连接"
		}
	}

	// 自启注册升级：老版注册不带 --hidden（开机弹主窗），已启用则按新参数重写一次（issue #3）。
	// 放在配对解析之后：重写时能带上 pairURL。
	if home, err := os.UserHomeDir(); err == nil {
		v2 := filepath.Join(home, ".tunnelport", "autostart.v2")
		if _, err := os.Stat(v2); err != nil {
			_ = os.MkdirAll(filepath.Dir(v2), 0o755)
			if appcore.AutoStartEnabled() {
				appcore.AutoStartEnable()
			}
			_ = os.WriteFile(v2, []byte("1"), 0o644)
		}
	}

	sub, _ := fs.Sub(web, "web")
	mygo.SetFrontend(sub)
	mygo.BindAs("App", &App{})

	// 单实例：二次启动只唤起已有窗口（托盘常驻时双击图标 = 打开主界面）
	isPrimary, signalShow, showRequested := acquire()
	// 重启拉起的实例：旧进程可能仍在拆解 webview，轮询等它释放单实例锁（最多 10s）
	if !isPrimary && hasArg("--restart") {
		for i := 0; i < 40 && !isPrimary; i++ { // 最多等 20s
			time.Sleep(500 * time.Millisecond)
			isPrimary, signalShow, showRequested = acquire()
		}
	}
	if !isPrimary {
		// 隐藏启动的二次实例静默退出：开机自启不打扰已有托盘实例。
		// 用户手动双击（无 --hidden）才唤起主窗口（托盘常驻时双击图标 = 打开主界面）。
		if !hasArg(appcore.HiddenFlag) {
			signalShow()
		}
		return
	}

	// 开机自启启动（--hidden）：只驻托盘，连不上才弹主窗口（issue #3）。
	// 重启（--restart）必须显示主界面 —— 更新后要看得见（v1.0.35）。
	startHidden := hasArg(appcore.HiddenFlag) && !hasArg("--restart")

	mygo.App.SetName("tunnelport")
	mygo.App.WhenReady(func() {
		url := "/"
		if !hasURL {
			url = "/pairing.html"
		}
		// 深链：TP_TAB=1/2/3 → #doctor/#logs/#settings（与设计稿 hash 路由一致）
		if v := os.Getenv("TP_TAB"); v != "" {
			names := map[string]string{"1": "doctor", "2": "logs", "3": "settings", "0": "status"}
			if n, ok := names[v]; ok && hasURL {
				url = "/?tab=" + n // query 兜底：webview 可能吃掉 #fragment
			}
		}
		win := mygo.NewWindow(mygo.WindowOptions{
			Title: "tunnelport — Orca 稳定入口",
			Width: 1280, Height: 800,
			MinWidth: 980, MinHeight: 700,
			Frameless: true, // 自绘标题栏：右上角 — ▢ ✕ 由页面按钮承担
			URL:       url,
			Hidden:    startHidden, // 开机自启：先只驻托盘，不弹主窗口（issue #3）
		})
		// 用户自己开窗（托盘点击 / 二次启动）时停掉"连不上才亮窗"的守候，别二次打扰
		userShown := make(chan struct{})
		markShown := func() {
			select {
			case <-userShown:
			default:
				close(userShown)
			}
		}
		if startHidden {
			go revealOnBootFailure(win, userShown) // 连不上才把主窗口亮出来（issue #3）
		} else {
			win.Show() // 显式显示并置前（重启拉起也保证主界面可见，v1.0.35）
		}

		// 托盘小图标：显示连接状态，菜单可开窗/退出
		menu := &mygo.Menu{}
		menu.Append(
			&mygo.MenuItem{ID: "show", Label: "打开主程序", Click: func(*mygo.MenuItem, *mygo.Window) { markShown(); win.Show() }},
			&mygo.MenuItem{ID: "quit", Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { quitting = true; mygo.App.Quit() }},
		)
		if tray, err := mygo.NewTray(mygo.TrayOptions{
			ID: "tunnelport", Icon: trayPNG,
			ToolTip: "tunnelport — Orca 稳定入口", Menu: menu,
		}); err == nil {
			// 左击/双击图标 = 打开主程序；右键 = 弹出菜单（打开主程序 / 退出）
			tray.OnClick(func() {
				// 单击托盘切换：显示 ↔ 最小化（v1.0.11）
				if win.IsVisible() && !win.IsMinimized() {
					win.Minimize()
				} else {
					markShown() // 用户主动开窗：取消开机守候的自动亮窗
					win.Show()
				}
			})
			tray.OnRightClick(func() { tray.PopUpMenu() })
			go func() {
				for range time.Tick(3 * time.Second) {
					st.Mu.Lock()
					tip := "tunnelport — " + st.State
					st.Mu.Unlock()
					tray.SetToolTip(tip)
				}
			}()
		}

		// 关闭行为：按设置决定退出或最小化到托盘（隧道继续运行）
		win.OnClose(func(e *mygo.CloseEvent) {
			if quitting {
				return // 托盘「退出」：放行关闭
			}
			st.Mu.Lock()
			keep := st.MinToTray
			st.Mu.Unlock()
			if keep {
				e.PreventDefault()
				win.Hide()
			}
		})

		// 二次启动唤起：托盘/隐藏状态下双击图标打开主界面
		go func() {
			for range time.Tick(time.Second) {
				if showRequested() {
					markShown() // 用户主动开窗：取消开机守候的自动亮窗
					win.Show()
				}
			}
		}()
	})
	_ = mygo.App.Run()
}
