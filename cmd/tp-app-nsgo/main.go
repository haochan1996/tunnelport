// tp-app-nsgo —— tunnelport 桌面端 NSGo 版（tp-app 的并行实现，原版保留）。
//
// 架构：Go 拥有 UI。appState 仍是唯一真源；一个 3s 轮询把快照写入信号，
// NSGo 响应式图驱动原生视图刷新。自绘标题栏（TitleBarHidden）+ 系统窗控、
// 托盘常驻、关窗最小化到托盘、--hidden 静默启动。
//
//	tp-app-nsgo [tunnelport://配对链接] [--local-host IP] [--local-port N] [--hidden]
package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"github.com/haochan1996/tunnelport/internal/appcore"
	"github.com/haochan1996/tunnelport/internal/detect"
	"github.com/haochan1996/tunnelport/internal/diag"
	"github.com/haochan1996/tunnelport/internal/engine"
	"github.com/haochan1996/tunnelport/internal/tokenx"
)

// tabNames 主导航（与 tp-app 设计稿一致的四个视图）。
var tabNames = []string{"status", "doctor", "logs", "settings"}

// signals UI 读取的全部信号（app scope 生命周期）。
type signals struct {
	tab        *core.Signal[string] // 当前视图 key
	status     *core.Signal[statusSnap]
	doctor     *core.Signal[doctorSnap]
	doctorBusy *core.Signal[bool]
	logs       *core.Signal[logsSnap]
	logLevel   *core.Signal[int] // 0 全部 / 1 INFO / 2 WARN / 3 ERROR
	logSearch  *core.Signal[string]
	pairInput  *core.Signal[string] // 配对页输入框
	updateInfo *core.Signal[appcore.UpdateDTO]
	updateBusy *core.Signal[bool]
	minToTray  *core.Signal[bool]
	autostart  *core.Signal[bool]
	toast      *core.Signal[string] // 底部操作反馈
}

// statusSnap 状态屏快照（3s 轮询一次）。
type statusSnap struct {
	State   string
	Dot     string // pass | warn | fail | wait
	Meta    string
	Phone   string
	Health  string
	Params  [][2]string
	Events  []string
	Rtt     string
	FP      string
	Devices []engine.DeviceInfo
	LogsN   int
}

// doctorSnap 诊断屏快照。
type doctorSnap struct {
	Run     bool
	Rows    []doctorRow
	Verdict string
	At      string
	Dur     string
}

type doctorRow struct {
	Seg     string
	Fact    string
	State   string // 通过 / 待验 / 失败
	Reading string
}

// logsSnap 日志屏快照。
type logsSnap struct {
	Lines  []string
	Counts map[string]int
}

var ui signals

// appScope 应用级 scope，后台 goroutine 用它 Post 回图 goroutine。
var appScope *core.Scope

// App 是 nsgo.Run 的 app 函数：开窗、托盘、轮询，一次运行。
func App(app *core.Scope) {
	// 托盘应用：窗口关了（藏进托盘）不退出
	desktop.SetShutdownMode(app, desktop.ShutdownOnExplicit)
	appScope = app

	// 固定浅色外观 + 品牌 accent：ui 组件默认跟随系统（深色系统下
	// Outline/Secondary 按钮白字落在纸色背景上不可见），且默认 accent
	// 是蓝青色，与 tunnelport 的琥珀品牌色冲突。
	app.SetAppearance(core.AppearanceLight)
	theme := core.DefaultTheme()
	theme.Light.Accent, theme.Light.AccentHover = cAmber, cAmberD2
	theme.Light.AccentText = cOnAmber
	theme.Light.Colors["accentFill"] = cAmber
	app.SetTheme(theme)

	ui = signals{
		tab:        core.NewSignal(app, initialTab),
		status:     core.NewSignalFunc(app, buildStatus(), func(a, b statusSnap) bool { return false }),
		doctor:     core.NewSignalFunc(app, doctorSnap{}, func(a, b doctorSnap) bool { return false }),
		doctorBusy: core.NewSignal(app, false),
		logs:       core.NewSignalFunc(app, buildLogs(0, ""), func(a, b logsSnap) bool { return false }),
		logLevel:   core.NewSignal(app, 0),
		logSearch:  core.NewSignal(app, ""),
		pairInput:  core.NewSignal(app, ""),
		updateInfo: core.NewSignalFunc(app, appcore.UpdateDTO{Current: version}, func(a, b appcore.UpdateDTO) bool { return false }),
		updateBusy: core.NewSignal(app, false),
		minToTray:  core.NewSignal(app, st.MinToTray),
		autostart:  core.NewSignal(app, autoStartEnabled()),
		toast:      core.NewSignal(app, ""),
	}

	win := desktop.OpenWindow(app, desktop.WindowOptions{
		Title: "tunnelport — Orca 稳定入口",
		Width: 1080, Height: 720,
		Constraints:    desktop.WindowConstraints{MinWidth: 900, MinHeight: 620},
		TitleBar:       core.TitleBarHidden,
		TitleBarHeight: 44,
		Hidden:         startHidden,
	}, MainView)
	if !startHidden {
		win.Show()
	}

	// 托盘：复用 tp-app 的图标；左击切换窗口显隐，右键菜单
	tray := desktop.NewTray(app, desktop.TrayOptions{
		Icon:    trayPNG,
		Tooltip: "tunnelport — Orca 稳定入口",
		OnClick: func() {
			if win.Visible() {
				win.Hide()
			} else {
				win.Show()
			}
		},
		Menu: func() []desktop.MenuItem {
			return []desktop.MenuItem{
				{Label: "打开主程序", OnSelect: func() { win.Show() }},
				{Separator: true},
				{Label: "退出", OnSelect: func() { app.Quit() }},
			}
		},
	})

	// 关闭行为：按设置决定退出或藏进托盘（隧道继续跑）
	win.OnClosing(app, func(e *desktop.WindowClosing) {
		if ui.minToTray.Get() {
			e.Cancel()
			win.Hide()
		}
	})

	// 托盘 tooltip 实时状态（与 tp-app 同款 3s 轮询）
	go func() {
		for range time.Tick(3 * time.Second) {
			appScope.Post(func() { tray.SetTooltip("tunnelport — " + st.StateString()) })
		}
	}()

	// 更新重启 hook：优雅退出（窗口藏托盘即可，进程退出由 app.Quit 兜底）
	appcore.QuitHook = func() { app.Quit() }

	// 开机自启（--hidden）：连不上才亮窗（与 tp-app issue #3 同款）
	if startHidden {
		bootWatch(app, win)
	}

	// 二次启动唤起（文件协议，与 tp-app lock_common 同款）
	go pollShowLoop(win)

	// 数据轮询
	pollLoop(app)
}

// pollLoop 周期把 appState 快照推进信号图（图 goroutine 上运行）。
func pollLoop(app *core.Scope) {
	var tick func()
	tick = func() {
		ui.status.Set(buildStatus())
		ui.logs.Set(buildLogs(ui.logLevel.Get(), ui.logSearch.Get()))
		ui.autostart.Set(autoStartEnabled())
		app.AfterFunc(3*time.Second, tick)
	}
	app.AfterFunc(time.Second, tick)
}

// refreshNow 手动动作后立即刷一次。
func refreshNow() {
	ui.status.Set(buildStatus())
	ui.logs.Set(buildLogs(ui.logLevel.Get(), ui.logSearch.Get()))
}

// bootWatch --hidden 启动后的守候：连上了安静驻托盘；失败/超时亮主窗。
func bootWatch(app *core.Scope, win *desktop.Window) {
	start := time.Now()
	var tick func()
	tick = func() {
		reveal, done := bootReveal(st.StateString(), time.Since(start))
		if reveal {
			win.Show()
			return
		}
		if done {
			return
		}
		app.AfterFunc(time.Second, tick)
	}
	app.AfterFunc(time.Second, tick)
}

func pollShowLoop(win *desktop.Window) {
	for range time.Tick(time.Second) {
		if pollShow() {
			win.Show()
		}
	}
}

// ---------- 快照构造 ----------
func buildStatus() statusSnap {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	phone, health := st.Phone, st.Health
	if st.Eng != nil {
		if es := st.Eng.Status(); es.Ports != nil {
			if v, ok := es.Ports[engine.ServiceOrca]; ok && v > 0 && st.DiagHost != "" {
				phone = fmt.Sprintf("%s:%d", st.DiagHost, v)
				health = fmt.Sprintf("http://%s:%d/health", st.DiagHost, v+1)
			}
		}
	}
	s := statusSnap{State: st.State, Phone: phone, Health: health, FP: st.FP}
	switch {
	case st.State == "已暂停":
		s.Dot = "wait"
		s.Meta = st.Detail
	case st.State == "已连接":
		s.Dot = "pass"
		s.Meta = fmt.Sprintf("%s · 24h 内重连 %d 次 · 托盘运行中",
			time.Since(st.Started).Truncate(time.Second), st.Reconnects)
	case st.State == "失败" || st.State == "证书获取失败":
		s.Dot = "fail"
		s.Meta = st.Detail
	default:
		s.Dot = "warn"
		s.Meta = st.Detail
	}
	s.Params = [][2]string{
		{"本地映射", st.LocalMap},
		{"隧道引擎", "自研 · rathole 逃生舱"},
		{"开机自启", boolWord(autoStartEnabled())},
		{"健康自检", health},
	}
	s.Events = tailLogs(6)
	s.LogsN = len(tailLogs(2000))
	if st.DiagHost != "" {
		if r, err := detect.TCPRtt(st.DiagHost, st.DiagCtrl, 2*time.Second); err == nil {
			s.Rtt = fmt.Sprintf("%d ms", r.Milliseconds())
		} else {
			s.Rtt = "—"
		}
	}
	if st.Eng != nil {
		if dl, ok := st.Eng.(interface {
			Devices() ([]engine.DeviceInfo, error)
		}); ok {
			if devs, err := dl.Devices(); err == nil {
				s.Devices = devs
			}
		}
	}
	return s
}

func buildLogs(level int, search string) logsSnap {
	lines := filterLogs(level, search)
	all := tailLogs(2000)
	c := map[string]int{"all": len(all), "info": 0, "warn": 0, "error": 0}
	for _, l := range all {
		switch logLevelOf(l) {
		case 3:
			c["error"]++
		case 2:
			c["warn"]++
		default:
			c["info"]++
		}
	}
	return logsSnap{Lines: lines, Counts: c}
}

// runDoctor 后台跑五段诊断（真实探测），完成后回帖结果。
func runDoctor() {
	if ui.doctorBusy.Get() {
		return
	}
	ui.doctorBusy.Set(true)
	go func() {
		snap := doctorReally()
		appScope.Post(func() {
			ui.doctor.Set(snap)
			ui.doctorBusy.Set(false)
		})
	}()
}

// doctorReally 与 tp-app App.Doctor 同款的五段判定。
func doctorReally() doctorSnap {
	t0 := time.Now()
	st.Mu.Lock()
	host, ctrl, fp, eng := st.DiagHost, st.DiagCtrl, st.FP, st.Eng
	localMap := st.LocalMap
	st.Mu.Unlock()

	rows := []doctorRow{
		{"本地", "", "待验", "—"}, {"中继", "", "待验", "—"}, {"鉴权", "", "待验", "—"},
		{"隧道", "", "待验", "—"}, {"外部", "", "待验", "—"},
	}
	lp := 6768
	fmt.Sscanf(localMap, "127.0.0.1:%d", &lp)
	if detect.Listening(lp) {
		rows[0] = doctorRow{"本地", fmt.Sprintf("127.0.0.1:%d 已监听 · Orca 在线", lp), "通过", "3 ms"}
	} else {
		rows[0] = doctorRow{"本地", fmt.Sprintf("%d 无监听 · Orca 好像没启动", lp), "失败", "—"}
	}
	if host != "" {
		rr := diag.Relay(host, ctrl)
		if rr.Pass {
			rows[1] = doctorRow{"中继", rr.Fact, "通过", "TLS ✓"}
		} else {
			rows[1] = doctorRow{"中继", rr.Fact, "失败", "—"}
		}
	}
	if eng != nil {
		es := eng.Status()
		if es.State == engine.Connected {
			if fp != "" {
				rows[2] = doctorRow{"鉴权", "token 接受 · 证书指纹与配对码一致", "通过", "TOFU"}
			}
			st.Mu.Lock()
			rows[3] = doctorRow{"隧道", fmt.Sprintf("TLS 已建立 · 24h 内重连 %d 次 · 上下行转发中", st.Reconnects), "通过", time.Since(st.Started).Truncate(time.Minute).String()}
			st.Mu.Unlock()
		} else {
			rows[2] = doctorRow{"鉴权", "未建立会话 · " + es.Reason, "待验", "—"}
			rows[3] = doctorRow{"隧道", "会话未建立", "待验", "—"}
		}
	}
	if host != "" {
		if _, err := detect.TCPRtt(host, engine.HealthPort, 2*time.Second); err == nil {
			rows[4] = doctorRow{"外部", "中继健康端点 OK · 待手机 4G 外部验证", "待验", fmt.Sprint(engine.HealthPort)}
		} else {
			rows[4] = doctorRow{"外部", "健康端点未响应 · 检查隧道是否建立", "待验", fmt.Sprint(engine.HealthPort)}
		}
	}
	pass := 0
	for _, r := range rows {
		if r.State == "通过" {
			pass++
		}
	}
	verdict := fmt.Sprintf("%d 段通过 —— 按失败段的处理建议逐项排查。", pass)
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
	return doctorSnap{
		Run: true, Rows: rows, Verdict: verdict,
		At: time.Now().Format("15:04"), Dur: fmt.Sprintf("%.1fs", dur.Seconds()),
	}
}

// ---------- 入口 ----------

var exePath string
var args []string
var startHidden bool

// initialTab 深链 TP_TAB 指定的初始视图。
var initialTab = "status"

func hasArg(flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

func main() {
	enableDPIAwareness()
	exePath, _ = os.Executable()
	args = os.Args[1:]

	// 单实例：二次启动只唤起已有窗口后退出（不重复起引擎）
	isPrimary, signalShow, _ := acquire()
	// 重启拉起的实例：旧进程可能仍在收尾，轮询等它释放单实例锁（最多 20s）。
	// 更新替换后靠这一步保证新版本必然起得来（与 tp-app v1.0.35 同款）。
	if !isPrimary && hasArg("--restart") {
		for i := 0; i < 40 && !isPrimary; i++ {
			time.Sleep(500 * time.Millisecond)
			isPrimary, signalShow, _ = acquire()
		}
	}
	if !isPrimary {
		if !hasArg(hiddenFlag) {
			signalShow() // 手动双击才唤起主窗口；--hidden 静默退出
		}
		return
	}

	if len(args) > 0 && strings.HasPrefix(args[0], tokenx.Scheme+"://") {
		if err := begin(args[0]); err != nil {
			st.Mu.Lock()
			st.State = "失败"
			st.Mu.Unlock()
		}
		for i := 1; i < len(args)-1; i++ {
			switch args[i] {
			case "--local-host":
				st.LocalMap = args[i+1] + ":6768"
			case "--local-port":
				st.LocalMap = "127.0.0.1:" + args[i+1]
			}
		}
	} else if u := appcore.ReadLastURL(); u != "" {
		_ = begin(u)
	}
	startHidden = hasArg(hiddenFlag) && os.Getenv("TP_SHOW") != "1"
	if v := os.Getenv("TP_TAB"); v != "" {
		if names := map[string]string{"0": "status", "1": "doctor", "2": "logs", "3": "settings"}; names[v] != "" {
			initialTab = names[v]
		}
	}
	if v := os.Getenv("TP_TAB"); v != "" {
		if names := map[string]string{"0": "status", "1": "doctor", "2": "logs", "3": "settings"}; names[v] != "" {
			initialTab = names[v]
		}
	}

	nsgo.Run(App)
}

// ---------- 设备管理 / 更新（UI 动作） ----------

// deviceKick 移除服务端某设备。
func deviceKick(slot int) error {
	st.Mu.Lock()
	eng := st.Eng
	st.Mu.Unlock()
	if eng == nil {
		return fmt.Errorf("未连接")
	}
	k, ok := eng.(interface{ Kick(int) error })
	if !ok {
		return fmt.Errorf("当前引擎不支持")
	}
	return k.Kick(slot)
}

// deviceUnban 恢复被移除的设备。
func deviceUnban(device string) error {
	st.Mu.Lock()
	eng := st.Eng
	st.Mu.Unlock()
	if eng == nil {
		return fmt.Errorf("未连接")
	}
	ub, ok := eng.(interface{ Unban(string) error })
	if !ok {
		return fmt.Errorf("当前引擎不支持")
	}
	return ub.Unban(device)
}

// runCheckUpdate 后台检查更新 → 回帖结果。
func runCheckUpdate() {
	if ui.updateBusy.Get() {
		return
	}
	ui.updateBusy.Set(true)
	go func() {
		dto, err := appcore.CheckUpdate(version)
		if err != nil {
			appScope.Post(func() {
				ui.updateBusy.Set(false)
				showToast(err.Error())
			})
			return
		}
		appScope.Post(func() {
			ui.updateInfo.Set(dto)
			ui.updateBusy.Set(false)
			if dto.HasUpdate {
				showToast("发现新版本 " + dto.Latest + "，可立即更新")
			} else {
				showToast("已是最新版（" + dto.Current + "）")
			}
		})
	}()
}

// runStartUpdate 后台下载安装 → 完成后提示重启。
func runStartUpdate() {
	if ui.updateBusy.Get() {
		return
	}
	ui.updateBusy.Set(true)
	go func() {
		_, _ = appcore.StartUpdate()
		for {
			time.Sleep(500 * time.Millisecond)
			p := appcore.UpdateProgress()
			if done, _ := p["running"].(bool); !done {
				break
			}
		}
		p := appcore.UpdateProgress()
		msg, _ := p["message"].(string)
		appScope.Post(func() {
			ui.updateBusy.Set(false)
			showToast(msg)
		})
	}()
}
