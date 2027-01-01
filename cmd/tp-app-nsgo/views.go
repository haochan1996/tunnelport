// tp-app-nsgo 原生视图 —— 视觉 token 与 tp-app/web/app.css :root 逐项对应
// （DESIGN.md 为源），全部 NSGo 原生组件，无 WebView。
package main

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"time"

	nsui "github.com/nsgo-dev/nsgo/ui"
)

// ---------- 设计 token（= app.css :root，verbatim） ----------

var (
	cPaper   = core.RGB(0xf5f6f4) // --paper
	cPaper2  = core.RGB(0xeceee9) // --paper-2
	cInkBg   = core.RGB(0x101614) // --ink-bg
	cInkBg2  = core.RGB(0x1b2320) // --ink-bg-2
	cInk     = core.RGB(0x141a17) // --ink
	cInk2    = core.RGB(0x3e4a44) // --ink-2
	cOnInk   = core.RGB(0xe8ebe6) // --on-ink
	cOnInk2  = core.RGB(0xcbd5cf) // --on-ink-2
	cLine    = core.RGB(0xd7dbd5) // --line
	cLineInk = core.RGB(0x2a3430) // --line-ink
	cAmber   = core.RGB(0xe0a62b) // --amber
	cAmberD2 = core.RGB(0xc8952a) // amber hover（加深一档，nsui.ButtonPrimary hover）
	cAmberL  = core.RGB(0xffd76e) // --amber-l
	cOnAmber = core.RGB(0x0b0800) // --on-amber
	cPass    = core.RGB(0x1e6b50) // --pass
	cFail    = core.RGB(0xb3402a) // --fail
	cWarn    = core.RGB(0x8a6a12) // --warn
	cPassD   = core.RGB(0x8fe3be) // --pass-d
	cFailD   = core.RGB(0xffc2b0) // --fail-d
	cWarnD   = core.RGB(0xf2cc74) // --warn-d
)

// ---------- 通用小件 ----------

// compactTextBtn 紧凑文字按钮（24pt 高）：设备行/行内操作用，替代 28pt 标准按钮。
func compactTextBtn(text string, on func()) core.Node {
	return core.View{
		Style:   core.Style{Padding: core.Edges{Left: 10, Right: 10, Top: 4, Bottom: 4}, CornerRadius: 5},
		OnPress: func(core.PressEvent) { on() },
		Children: []core.Node{
			core.Text{Content: text, Style: core.Style{Color: cInk2, FontSize: 12}},
		},
	}
}

// dotCol 状态点的语义色（亮底用深色）。
func dotCol(kind string) core.Color {
	switch kind {
	case "pass":
		return cPass
	case "fail":
		return cFail
	case "wait":
		return cWarn
	default:
		return cWarn
	}
}

// dotColOnInk 墨底横幅里的状态点（用亮变体）。
func dotColOnInk(kind string) core.Color {
	switch kind {
	case "pass":
		return cPassD
	case "fail":
		return cFailD
	case "wait":
		return cWarnD
	default:
		return cWarnD
	}
}

// segMark 诊断段的标记字符。
func segMark(state string) string {
	switch state {
	case "通过":
		return "✔"
	case "失败":
		return "✕"
	default:
		return "–"
	}
}

func segColOnInk(state string) core.Color {
	switch state {
	case "通过":
		return cPassD
	case "失败":
		return cFailD
	default:
		return cWarnD
	}
}

// label 小节标题（浅底、灰字小字距）。
func label(t string) core.Node {
	return core.Text{Content: t, Style: core.Style{
		Color: cInk2, FontSize: 12, FontWeight: core.FontWeightSemibold,
	}}
}

// kvRow 键值行。
func kvRow(k, v string) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, Gap: 8, Padding: core.Edges{Top: 4, Bottom: 4}},
		Children: []core.Node{
			core.Text{Content: k, Style: core.Style{Color: cInk2, FontSize: 13, MinWidth: core.Pt(76)}},
			core.Text{Content: v, Style: core.Style{Color: cInk, FontSize: 13}},
		}}
}

// toast 辅助：显示反馈后自动清掉。
func showToast(msg string) {
	ui.toast.Set(msg)
	appScope.AfterFunc(2500*time.Millisecond, func() {
		if ui.toast.Get() == msg {
			ui.toast.Set("")
		}
	})
}

// ---------- 主视图 ----------

// MainView 窗口根：标题栏 + 当前视图 + 状态栏。
func MainView(cx *core.Scope) core.Node {
	return core.View{Style: core.Style{
		FlexGrow: 1, Background: cPaper, Direction: core.Column,
	}, Children: []core.Node{
		titleBar(),
		core.Scroll{Style: core.Style{FlexGrow: 1, Background: cPaper},
			// Dynamic：func 内读到的信号变化即整段重建
			//（静态 Children 不跟随信号，doctor 行判定等动态内容依赖这一点）
			Children: []core.Node{
				core.Dynamic(func(*core.Scope) core.Node {
					if ui.tab.Get() != "status" {
						return nil
					}
					ui.status.Get()
					return statusView()
				}),
				core.Dynamic(func(*core.Scope) core.Node {
					if ui.tab.Get() != "doctor" {
						return nil
					}
					ui.doctor.Get()
					ui.doctorBusy.Get()
					return doctorView()
				}),
				core.Dynamic(func(*core.Scope) core.Node {
					if ui.tab.Get() != "logs" {
						return nil
					}
					ui.logs.Get()
					return logsView()
				}),
				core.Dynamic(func(*core.Scope) core.Node {
					if ui.tab.Get() != "settings" {
						return nil
					}
					return settingsView()
				}),
			}},
		statusBar(),
	}}
}

// titleBar 自绘标题栏（44pt，墨底）：品牌 + 主导航；右侧留给系统窗控。
func titleBar() core.Node {
	return core.View{Style: core.Style{
		Height: core.Pt(44), Background: cInkBg,
		Direction: core.Row, AlignItems: core.AlignCenter,
		Padding: core.Edges{Left: 16, Right: 150}, Gap: 16,
	},
		Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		Children: []core.Node{
			// 品牌 sticker
			core.View{Style: core.Style{
				Background: cAmber, CornerRadius: 4, Padding: core.Edges{Left: 8, Right: 8, Top: 3, Bottom: 3},
			}, Children: []core.Node{
				core.Text{Content: "tp", Style: core.Style{Color: cOnAmber, FontSize: 13, FontWeight: core.FontWeightBold}},
			}},
			core.Text{Content: "tunnelport", Style: core.Style{Color: cOnInk2, FontSize: 13}},
			// 主导航
			core.View{Style: core.Style{Direction: core.Row, Gap: 4, Margin: core.Edges{Left: 12}},
				Children: tabNodes()},
		}}
}

// tabNodes 四个导航标签（信号驱动选中态）。
func tabNodes() []core.Node {
	names := map[string]string{"status": "状态", "doctor": "诊断", "logs": "日志", "settings": "设置"}
	var out []core.Node
	for _, key := range tabNames {
		k := key
		out = append(out, core.View{
			Style: core.Style{
				Padding: core.Edges{Left: 12, Right: 12, Top: 6, Bottom: 6}, CornerRadius: 6,
			},
			StyleFunc: func() core.Style {
				st := core.Style{Padding: core.Edges{Left: 12, Right: 12, Top: 6, Bottom: 6}, CornerRadius: 6}
				if ui.tab.Get() == k {
					st.Background = cInkBg2
				}
				return st
			},
			OnPress: func(core.PressEvent) { ui.tab.Set(k) },
			Children: []core.Node{
				core.Text{
					ContentFunc: func() string { return names[k] },
					StyleFunc: func() core.Style {
						c := cOnInk2
						if ui.tab.Get() == k {
							c = cAmberL
						}
						return core.Style{Color: c, FontSize: 13}
					},
				},
			},
		})
	}
	return out
}

// statusBar 底部状态条（墨底）：连接状态 · 入口 · 版本。
func statusBar() core.Node {
	return core.View{StyleFunc: func() core.Style {
		return core.Style{
			Height: core.Pt(28), Background: cInkBg, Direction: core.Row,
			AlignItems: core.AlignCenter, Padding: core.Edges{Left: 16, Right: 16}, Gap: 16,
		}
	}, Children: []core.Node{
		core.Text{ContentFunc: func() string {
			s := ui.status.Get()
			r := ""
			if s.Rtt != "" {
				r = " · RTT " + s.Rtt
			}
			return s.State + r
		}, Style: core.Style{Color: cOnInk, FontSize: 12}},
		core.Text{ContentFunc: func() string { return "入口 " + ui.status.Get().Phone },
			Style: core.Style{Color: cOnInk2, FontSize: 12}},
		core.View{Style: core.Style{FlexGrow: 1}},
		core.Text{ContentFunc: func() string {
			return "版本 " + version
		}, Style: core.Style{Color: cOnInk2, FontSize: 12}},
	}}
}

// ---------- 状态视图 ----------

func statusView() core.Node {
	// 未配对空态：配对引导（对应 tp-app 的 pairing.html）
	st.Mu.Lock()
	pairURL := st.PairURL
	st.Mu.Unlock()
	if pairURL == "" && st.StateString() == "未连接" {
		return pairingView()
	}
	return core.View{Style: core.Style{
		Width: core.Pct(100), FlexGrow: 1, Padding: core.All(24), Gap: 20, Direction: core.Column,
	}, Children: []core.Node{
		statusHero(),
		entryCard(),
		ledgerCard(),
		paramsAndEvents(),
	}}
}

// pairingView 首启配对引导：粘贴 tunnelport:// 配对链接或从剪贴板读取。
func pairingView() core.Node {
	return core.View{Style: core.Style{
		Width: core.Pct(100), FlexGrow: 1, Padding: core.All(24), Gap: 20, Direction: core.Column,
	}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Column, Gap: 6}, Children: []core.Node{
			core.Text{Content: "连接你的服务器", Style: core.Style{Color: cInk, FontSize: 30, FontWeight: core.FontWeightBold}},
			core.Text{Content: "在 VPS 上执行一键安装脚本后，把输出的配对链接粘贴到这里。",
				Style: core.Style{Color: cInk2, FontSize: 13}},
		}},
		core.View{Style: core.Style{Background: cInkBg, CornerRadius: 10, Padding: core.All(16),
			Direction: core.Column, Gap: 10}, Children: []core.Node{
			core.Text{Content: "配对链接 · tunnelport://…", Style: core.Style{Color: cOnInk2, FontSize: 12}},
			core.Input{
				Value:       func() string { return ui.pairInput.Get() },
				OnChange:    func(v string) { ui.pairInput.Set(v) },
				Placeholder: "tunnelport://203.0.113.10:30000/#…",
				Style: core.Style{Width: core.Pct(100), FontSize: 13, Color: cOnInk,
					Padding:    core.Edges{Left: 10, Right: 10, Top: 8, Bottom: 8},
					Background: cInkBg2, CornerRadius: 6},
			},
			core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
				nsui.Button{Text: "从剪贴板读取", Variant: nsui.ButtonOutline, Tint: func() core.Color { return cOnInk }, OnPress: func() {
					u, err := clipboardText()
					if err != nil || !strings.HasPrefix(u, "tunnelport://") {
						showToast("剪贴板里没有配对链接")
						return
					}
					ui.pairInput.Set(u)
				}},
				nsui.Button{Text: "连接", Variant: nsui.ButtonPrimary, OnPress: func() {
					u := ui.pairInput.Get()
					if !strings.HasPrefix(u, "tunnelport://") {
						showToast("配对链接不合法，应以 tunnelport:// 开头")
						return
					}
					if err := begin(u); err != nil {
						showToast("配对失败：" + err.Error())
					} else {
						showToast("正在连接…")
					}
				}},
			}},
		}},
		core.View{Style: core.Style{Direction: core.Column, Gap: 8}, Children: []core.Node{
			label("没有服务器？"),
			kvRow("一键安装", "curl -fsSL https://haochan1996.github.io/tunnelport/install.sh | sh"),
			kvRow("完整指南", "docs/GUIDE.md · 图文步骤与排障"),
		}},
	}}
}

func statusHero() core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignStart},
		Children: []core.Node{
			core.View{Style: core.Style{FlexGrow: 1, Direction: core.Column, Gap: 6},
				Children: []core.Node{
					core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10},
						Children: []core.Node{
							core.View{StyleFunc: func() core.Style {
								return core.Style{Width: core.Pt(12), Height: core.Pt(12), CornerRadius: 6,
									Background: dotCol(ui.status.Get().Dot)}
							}},
							core.Text{ContentFunc: func() string { return ui.status.Get().State },
								Style: core.Style{Color: cInk, FontSize: 30, FontWeight: core.FontWeightBold}},
						}},
					core.Text{ContentFunc: func() string { return ui.status.Get().Meta },
						Style: core.Style{Color: cInk2, FontSize: 13}},
				}},
			core.View{Style: core.Style{Direction: core.Row, Gap: 8},
				Children: []core.Node{
					nsui.Button{Text: "继续隧道", Variant: nsui.ButtonOutline, OnPress: func() {
						if err := doResume(); err != nil {
							showToast(err.Error())
						} else {
							showToast("正在恢复隧道…")
							refreshNow()
						}
					}},
					nsui.Button{Text: "暂停隧道", Variant: nsui.ButtonPrimary, OnPress: func() {
						if err := doPause(); err != nil {
							showToast(err.Error())
						} else {
							showToast("隧道已暂停")
							refreshNow()
						}
					}},
				}},
		}}
}

// entryCard 墨底横幅：入口地址 + 复制。
func entryCard() core.Node {
	return core.View{Style: core.Style{
		Background: cInkBg, CornerRadius: 10, Padding: core.All(16),
		Direction: core.Column, Gap: 8,
	}, Children: []core.Node{
		core.Text{Content: "入口地址 · 填入 Orca「自定义地址」", Style: core.Style{Color: cOnInk2, FontSize: 12}},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12},
			Children: []core.Node{
				core.Text{ContentFunc: func() string { return ui.status.Get().Phone },
					Style: core.Style{Color: cAmberL, FontSize: 20, FontWeight: core.FontWeightSemibold}},
				core.View{Style: core.Style{FlexGrow: 1}},
				nsui.Button{Text: "复制", Variant: nsui.ButtonOutline, OnPress: func() {
					if err := copyText(ui.status.Get().Phone); err == nil {
						showToast("入口地址已复制")
					}
				}},
			}},
		core.Text{ContentFunc: func() string {
			return "在要共享的那台电脑上：Orca 设置 → 远程 Orca 服务器 → 共享此电脑 → 地址选「自定义地址」，粘贴上面入口。健康自检：" + ui.status.Get().Health
		}, Style: core.Style{Color: cOnInk2, FontSize: 12}},
	}}
}

// ledgerCard 链路台账（最近事件 + 设备）。
func ledgerCard() core.Node {
	children := []core.Node{
		label("最近事件"),
		core.View{Style: core.Style{
			Background: cInkBg, CornerRadius: 8, Padding: core.All(12), Gap: 4,
			Direction: core.Column,
		}, Children: eventLines()},
		label("服务端设备"),
	}
	children = append(children, deviceRows()...)
	return core.View{Style: core.Style{Direction: core.Column, Gap: 8}, Children: children}
}

// trimStamp 显示层把日志行的 RFC3339 时间戳裁短为 HH:MM:SS（engine.log 原样保留）。
func trimStamp(l string) string {
	// RFC3339："2027-01-01T21:02:07+08:00 rest"（偏移 19-24）或 "…Z rest"（Z 在 19）
	if len(l) > 19 && l[4] == '-' && l[10] == 'T' {
		switch {
		case l[19] == 'Z':
			return l[11:19] + l[20:]
		case len(l) > 25 && (l[19] == '+' || l[19] == '-'):
			return l[11:19] + l[25:]
		}
		return l[11:19]
	}
	return l
}

func eventLines() []core.Node {
	ev := ui.status.Get().Events
	if len(ev) == 0 {
		return []core.Node{core.Text{Content: "暂无事件", Style: core.Style{Color: cOnInk2, FontSize: 12, FontFamily: "monospace"}}}
	}
	var out []core.Node
	for _, l := range ev {
		line := l
		c := cOnInk2
		switch logLevelOf(line) {
		case 3:
			c = cFailD
		case 2:
			c = cWarnD
		default:
			c = cOnInk
		}
		out = append(out, core.Text{Content: trimStamp(line), MaxLines: 1,
			Style: core.Style{Color: c, FontSize: 12, FontFamily: "monospace"}})
	}
	return out
}

func deviceRows() []core.Node {
	rows := deviceRowsInner()
	if len(rows) == 0 {
		return rows
	}
	return []core.Node{core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: rows}}
}

func deviceRowsInner() []core.Node {
	devs := ui.status.Get().Devices
	if len(devs) == 0 {
		return []core.Node{core.Text{Content: "未连接（连接后显示服务端设备清单）",
			Style: core.Style{Color: cInk2, FontSize: 13}}}
	}
	var out []core.Node
	for _, d := range devs {
		d := d
		name := d.Name
		if d.Self {
			name += "（本机）"
		}
		label := "移除"
		if d.Banned {
			label = "恢复"
		}
		// 状态徽标
		badgeBg, badgeFg, badgeText := cPaper2, cInk2, "离线"
		if d.Banned {
			badgeBg, badgeFg, badgeText = core.RGB(0xf7e3dc), cFail, "已移除"
		} else {
			badgeBg, badgeFg, badgeText = core.RGB(0xdff0e7), cPass, "在线"
		}
		out = append(out, core.View{Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12,
			Padding: core.Edges{Top: 2, Bottom: 2},
		}, Children: []core.Node{
			core.Text{Content: name, Style: core.Style{Color: cInk, FontSize: 14}},
			core.View{Style: core.Style{FlexGrow: 1}},
			core.View{Style: core.Style{
				Background: badgeBg, CornerRadius: 9,
				Padding: core.Edges{Left: 10, Right: 10, Top: 3, Bottom: 3},
			}, Children: []core.Node{
				core.Text{Content: badgeText, Style: core.Style{Color: badgeFg, FontSize: 11, FontWeight: core.FontWeightSemibold}},
			}},
			compactTextBtn(label, func() {
				var err error
				if d.Banned {
					err = deviceUnban(d.Device)
				} else {
					err = deviceKick(d.Slot)
				}
				if err != nil {
					showToast(err.Error())
				} else if d.Banned {
					showToast("已恢复 " + d.Name)
				} else {
					showToast("已移除 " + d.Name)
				}
			}),
		}})
	}
	return out
}

// paramsAndEvents 接入参数（键值台账）。
func paramsAndEvents() core.Node {
	return core.View{Style: core.Style{Direction: core.Column, Gap: 8},
		Children: []core.Node{
			label("接入参数"),
			core.View{Style: core.Style{
				Background: cPaper2, CornerRadius: 8, Padding: core.All(12),
				Direction: core.Column,
			}, Children: paramRows()},
		}}
}

func paramRows() []core.Node {
	var out []core.Node
	for _, kv := range ui.status.Get().Params {
		k, v := kv[0], kv[1]
		out = append(out, kvRow(k, v))
	}
	return out
}

// ---------- 诊断视图 ----------

func doctorView() core.Node {
	return core.View{Style: core.Style{
		Width: core.Pct(100), FlexGrow: 1, Padding: core.All(24), Gap: 20, Direction: core.Column,
	}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter},
			Children: []core.Node{
				core.View{Style: core.Style{FlexGrow: 1, Direction: core.Column, Gap: 4},
					Children: []core.Node{
						core.Text{Content: "五段诊断", Style: core.Style{Color: cInk, FontSize: 26, FontWeight: core.FontWeightBold}},
						core.Text{ContentFunc: func() string {
							d := ui.doctor.Get()
							if !d.Run {
								return "本地 → 中继 → 鉴权 → 隧道 → 外部 · 每段独立判定"
							}
							return fmt.Sprintf("上次诊断 %s · 耗时 %s", d.At, d.Dur)
						}, Style: core.Style{Color: cInk2, FontSize: 13}},
					}},
				nsui.Button{TextFunc: func() string {
					if ui.doctorBusy.Get() {
						return "诊断中…"
					}
					return "重新诊断"
				}, Variant: nsui.ButtonPrimary, Busy: func() bool { return ui.doctorBusy.Get() },
					OnPress: runDoctor},
			}},
		doctorBand(),
		core.View{Style: core.Style{Direction: core.Column, Gap: 8}, Children: []core.Node{
			label("连不上时的常见处理"),
			core.View{Style: core.Style{Background: cPaper2, CornerRadius: 8, Padding: core.All(12),
				Direction: core.Column}, Children: []core.Node{
				kvRow("杀软拦截", "自研引擎无杀软特征；仅 --engine rathole 逃生舱会遇到"),
				kvRow("走代理的网络", "为服务器 IP 添加 DIRECT 直连规则，避免出口绕境"),
				kvRow("服务器 IP 变了", "家宽需 DDNS；使用 VPS 则不会变，重新配对即可"),
			}},
		}},
	}}
}

// doctorBand 墨底诊断读出（与设计稿 band on-dark 对应）。
func doctorBand() core.Node {
	children := []core.Node{
		core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{
			core.Text{Content: "tp doctor", Style: core.Style{Color: cAmberL, FontSize: 13, FontWeight: core.FontWeightSemibold}},
			core.View{Style: core.Style{FlexGrow: 1}},
			core.Text{Content: "本地 → 中继 → 鉴权 → 隧道 → 外部", Style: core.Style{Color: cOnInk2, FontSize: 12}},
		}},
	}
	children = append(children, doctorRows()...)
	children = append(children, core.Text{ContentFunc: func() string {
		d := ui.doctor.Get()
		if !d.Run {
			return "点「重新诊断」开始逐段判定。"
		}
		return d.Verdict
	}, Style: core.Style{Color: cOnInk, FontSize: 14, FontWeight: core.FontWeightSemibold}})
	return core.View{StyleFunc: func() core.Style {
		return core.Style{
			Background: cInkBg, CornerRadius: 10, Padding: core.All(16),
			Direction: core.Column, Gap: 8,
		}
	}, Children: children}
}

func doctorRows() []core.Node {
	d := ui.doctor.Get()
	if !d.Run {
		return []core.Node{core.Text{Content: "尚未诊断 · 五段将独立给出判定与读数",
			Style: core.Style{Color: cOnInk2, FontSize: 13}}}
	}
	var out []core.Node
	for _, r := range d.Rows {
		row := r
		out = append(out, core.View{Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10,
			Padding: core.Edges{Top: 5, Bottom: 5},
		}, Children: []core.Node{
			core.Text{Content: segMark(row.State), Style: core.Style{Color: segColOnInk(row.State), FontSize: 13}},
			core.Text{Content: row.Seg, Style: core.Style{Color: cOnInk, FontSize: 13, FontWeight: core.FontWeightSemibold, MinWidth: core.Pt(44)}},
			core.Text{Content: row.Fact, Style: core.Style{Color: cOnInk2, FontSize: 12, FlexGrow: 1}, MaxLines: 1},
			core.Text{Content: row.Reading, Style: core.Style{Color: cOnInk2, FontSize: 12, FontFamily: "monospace"}},
		}})
	}
	return out
}

// ---------- 日志视图 ----------

func logsView() core.Node {
	return core.View{Style: core.Style{
		Width: core.Pct(100), FlexGrow: 1, Padding: core.Edges{Top: 24, Left: 24, Right: 24, Bottom: 16},
		Gap: 14, Direction: core.Column,
	}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter},
			Children: []core.Node{
				core.View{Style: core.Style{FlexGrow: 1, Direction: core.Column, Gap: 4},
					Children: []core.Node{
						core.Text{Content: "引擎日志", Style: core.Style{Color: cInk, FontSize: 26, FontWeight: core.FontWeightBold}},
						core.Text{ContentFunc: func() string {
							return fmt.Sprintf("%d 行 · 仅存于本机，不上传", ui.logs.Get().Counts["all"])
						}, Style: core.Style{Color: cInk2, FontSize: 13}},
					}},
				nsui.Button{Text: "清空", Variant: nsui.ButtonDanger, OnPress: func() {
					if err := doClearLogs(); err == nil {
						showToast("日志已清空")
						refreshNow()
					}
				}},
			}},
		logBar(),
		logTerm(),
	}}
}

// logBar 级别筛选 + 搜索框。
func logBar() core.Node {
	levels := []struct {
		lv   int
		name string
	}{{0, "全部"}, {1, "INFO"}, {2, "WARN"}, {3, "ERROR"}}
	var seg []core.Node
	for _, l := range levels {
		lv, name := l.lv, l.name
		seg = append(seg, core.View{
			StyleFunc: func() core.Style {
				st := core.Style{Padding: core.Edges{Left: 10, Right: 10, Top: 4, Bottom: 4}, CornerRadius: 6}
				if ui.logLevel.Get() == lv {
					st.Background = cInk
				}
				return st
			},
			OnPress: func(core.PressEvent) {
				ui.logLevel.Set(lv)
				ui.logs.Set(buildLogs(lv, ui.logSearch.Get()))
			},
			Children: []core.Node{core.Text{
				ContentFunc: func() string {
					key := "all"
					switch lv {
					case 1:
						key = "info"
					case 2:
						key = "warn"
					case 3:
						key = "error"
					}
					return fmt.Sprintf("%s %d", name, ui.logs.Get().Counts[key])
				},
				StyleFunc: func() core.Style {
					c := cInk2
					if ui.logLevel.Get() == lv {
						c = cPaper
					}
					return core.Style{Color: c, FontSize: 12}
				},
			}},
		})
	}
	return core.View{Style: core.Style{Direction: core.Row, Gap: 10, AlignItems: core.AlignCenter},
		Children: append([]core.Node{core.View{Style: core.Style{
			Direction: core.Row, Gap: 2, Background: cPaper2, CornerRadius: 8, Padding: core.All(2),
		}, Children: seg}}, []core.Node{
			core.Input{
				Placeholder: "搜索日志…",
				Value:       func() string { return ui.logSearch.Get() },
				OnChange: func(v string) {
					ui.logSearch.Set(v)
					ui.logs.Set(buildLogs(ui.logLevel.Get(), v))
				},
				Style: core.Style{
					Width: core.Pt(220), FontSize: 13, Color: cInk,
					Padding:    core.Edges{Left: 10, Right: 10, Top: 6, Bottom: 6},
					Background: cPaper2, CornerRadius: 6,
				},
			},
		}...)}
}

// logTerm 终端风格的日志区。
func logTerm() core.Node {
	return core.View{Style: core.Style{
		FlexGrow: 1, Background: cInkBg, CornerRadius: 8, Padding: core.All(12),
		Direction: core.Column, Gap: 2,
	}, Children: []core.Node{core.Scroll{Style: core.Style{FlexGrow: 1, Width: core.Pct(100)},
		Children: logLines()}}}
}

func logLines() []core.Node {
	lines := ui.logs.Get().Lines
	if len(lines) == 0 {
		return []core.Node{core.Text{Content: "（无匹配日志）", Style: core.Style{Color: cOnInk2, FontSize: 12, FontFamily: "monospace"}}}
	}
	var out []core.Node
	for _, l := range lines {
		line := l
		c := cOnInk2
		switch logLevelOf(line) {
		case 3:
			c = cFailD
		case 2:
			c = cWarnD
		default:
			c = cOnInk
		}
		out = append(out, core.Text{Content: trimStamp(line), MaxLines: 1,
			Style: core.Style{Color: c, FontSize: 12, FontFamily: "monospace", LineHeight: core.Points(17)}})
	}
	return out
}

// ---------- 设置视图 ----------

func settingsView() core.Node {
	return core.View{Style: core.Style{
		Width: core.Pct(100), FlexGrow: 1, Padding: core.All(24), Gap: 20, Direction: core.Column,
	}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: []core.Node{
			core.Text{Content: "设置", Style: core.Style{Color: cInk, FontSize: 26, FontWeight: core.FontWeightBold}},
			core.Text{Content: "改动立即生效 · 无账号、无控制面、无埋点", Style: core.Style{Color: cInk2, FontSize: 13}},
		}},
		generalGroup(),
		tunnelGroup(),
		pairingGroup(),
		aboutGroup(),
	}}
}

// setRow 设置行：键 + 说明 + 控件。
func setRow(key, desc string, ctl core.Node) core.Node {
	return core.View{Style: core.Style{
		Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12,
		Padding: core.Edges{Top: 10, Bottom: 10},
	}, Children: []core.Node{
		core.View{Style: core.Style{FlexGrow: 1, Direction: core.Column, Gap: 2},
			Children: []core.Node{
				core.Text{Content: key, Style: core.Style{Color: cInk, FontSize: 14}},
				core.Text{Content: desc, Style: core.Style{Color: cInk2, FontSize: 12}},
			}},
		ctl,
	}}
}

func generalGroup() core.Node {
	return core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: []core.Node{
		label("通用"),
		core.View{Style: core.Style{Background: cPaper2, CornerRadius: 8, Padding: core.Edges{Left: 12, Right: 12, Top: 4, Bottom: 4},
			Direction: core.Column}, Children: []core.Node{
			setRow("开机自启", "登录时自动运行并驻托盘", nsui.Switch{
				Checked: func() bool { return ui.autostart.Get() },
				OnChange: func(on bool) {
					if on {
						autoStartEnable()
					} else {
						autoStartDisable()
					}
				},
				Label: "开机自启",
			}),
			setRow("关闭窗口时最小化到托盘", "隧道继续运行，托盘图标显示连接状态", nsui.Switch{
				Checked:  func() bool { return ui.minToTray.Get() },
				OnChange: func(on bool) { st.Mu.Lock(); st.MinToTray = on; st.Mu.Unlock(); ui.minToTray.Set(on) },
				Label:    "最小化到托盘",
			}),
			setRow("桌面快捷方式", "误删后可在此一键重新创建", nsui.Button{Text: "重新创建", Variant: nsui.ButtonSecondary, OnPress: func() {
				p, err := createShortcut()
				if err != nil {
					showToast(err.Error())
				} else {
					showToast("快捷方式已创建：" + p)
				}
			}}),
		}},
	}}
}

func tunnelGroup() core.Node {
	return core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: []core.Node{
		label("隧道"),
		core.View{Style: core.Style{Background: cPaper2, CornerRadius: 8, Padding: core.Edges{Left: 12, Right: 12, Top: 4, Bottom: 4},
			Direction: core.Column}, Children: []core.Node{
			setRow("隧道引擎", "连接中不可更改；rathole 为逃生舱", core.Text{Content: "自研", Style: core.Style{Color: cInk2, FontSize: 13}}),
			setRow("本地映射", "Orca 桌面端监听地址，重连后生效", core.Input{
				Value:    func() string { return st.LocalMap },
				OnChange: func(v string) { st.Mu.Lock(); st.LocalMap = strings.TrimSpace(v); st.Mu.Unlock() },
				Style: core.Style{Width: core.Pt(180), FontSize: 13, Color: cInk,
					Padding: core.Edges{Left: 8, Right: 8, Top: 5, Bottom: 5}, Background: cPaper, CornerRadius: 6},
			}),
			setRow("入口覆盖", "留空自动检测；代理 / 软路由 / DDNS 可显式指定", core.Input{
				Value:       func() string { return st.EntryHost },
				OnChange:    func(v string) { st.Mu.Lock(); st.EntryHost = strings.TrimSpace(v); st.Mu.Unlock() },
				Placeholder: "自动检测",
				Style: core.Style{Width: core.Pt(180), FontSize: 13, Color: cInk,
					Padding: core.Edges{Left: 8, Right: 8, Top: 5, Bottom: 5}, Background: cPaper, CornerRadius: 6},
			}),
		}},
	}}
}

func pairingGroup() core.Node {
	return core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: []core.Node{
		label("配对与安全"),
		core.View{Style: core.Style{Background: cPaper2, CornerRadius: 8, Padding: core.Edges{Left: 12, Right: 12, Top: 4, Bottom: 4},
			Direction: core.Column}, Children: []core.Node{
			setRow("继续 / 更换配对", "粘贴新的配对链接（tunnelport://…）恢复连接", nsui.Button{Text: "从剪贴板配对", Variant: nsui.ButtonSecondary, OnPress: func() {
				u, err := clipboardText()
				if err != nil || !strings.HasPrefix(u, "tunnelport://") {
					showToast("剪贴板里没有配对链接")
					return
				}
				if err := begin(u); err != nil {
					showToast("配对失败：" + err.Error())
				} else {
					showToast("正在用新配对码连接…")
					refreshNow()
				}
			}}),
			setRow("重置配对", "断开隧道并清除留存配对码；所有手机需重新扫码", nsui.Button{Text: "重置配对码", Variant: nsui.ButtonDanger, OnPress: func() {
				doResetPairing()
				showToast("配对已重置")
				refreshNow()
			}}),
			setRow("当前指纹", "仅用于人眼比对，不参与鉴权", core.Text{ContentFunc: func() string {
				fp := ui.status.Get().FP
				if fp == "" {
					return "—"
				}
				return fp
			}, Style: core.Style{Color: cInk2, FontSize: 12, FontFamily: "monospace"}}),
		}},
	}}
}

func aboutGroup() core.Node {
	return core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: []core.Node{
		label("关于"),
		core.View{Style: core.Style{Background: cPaper2, CornerRadius: 8, Padding: core.Edges{Left: 12, Right: 12, Top: 4, Bottom: 4},
			Direction: core.Column}, Children: []core.Node{
			setRow("版本与许可", "隧道引擎自研 · rathole 逃生舱 · 源码 MIT 开源",
				core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: []core.Node{
					core.Text{ContentFunc: func() string {
						u := ui.updateInfo.Get()
						if u.HasUpdate {
							return u.Latest + " 可更新"
						}
						return version
					}, Style: core.Style{Color: cInk2, FontSize: 12, FontFamily: "monospace"}},
					nsui.Button{TextFunc: func() string {
						if ui.updateBusy.Get() {
							return "检查中…"
						}
						return "检查更新"
					}, Variant: nsui.ButtonSecondary, Busy: func() bool { return ui.updateBusy.Get() },
						OnPress: runCheckUpdate},
					core.Show{
						When: func() bool { return ui.updateInfo.Get().HasUpdate },
						Then: func(*core.Scope) core.Node {
							return nsui.Button{Text: "立即更新", Variant: nsui.ButtonPrimary, OnPress: runStartUpdate}
						},
					},
				}}),
		}},
	}}
}
