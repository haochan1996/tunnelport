// tp-app-nsgo 后端薄层 —— 全部委托 internal/appcore（与 tp-app 共享）。
// 本文件只保留两版 UI 各自的嵌入资源与少量别名。
package main

import (
	_ "embed"
	"time"

	"github.com/haochan1996/tunnelport/internal/appcore"
)

//go:embed tray-icon.png
var trayPNG []byte

// st 共享状态（appcore 的包级实例）。
var st = appcore.St

// version 版本号（CI -ldflags 注入；写入 appcore.Version 供更新检查）。
var version = "dev"

// 别名：views.go/main.go 沿用短名。
func begin(u string) error                              { return appcore.Begin(u) }
func tailLogs(n int) []string                           { return appcore.TailLogs(n) }
func filterLogs(l int, q string) []string               { return appcore.FilterLogs(l, q) }
func logLevelOf(l string) int                           { return appcore.LogLevelOf(l) }
func doPause() error                                    { return appcore.Pause() }
func doResume() error                                   { return appcore.Resume() }
func doResetPairing()                                   { appcore.ResetPairing() }
func doClearLogs() error                                { return appcore.ClearLogs() }
func copyText(t string) error                           { return appcore.CopyText(t) }
func clipboardText() (string, error)                    { return appcore.ClipboardText() }
func autoStartEnabled() bool                            { return appcore.AutoStartEnabled() }
func autoStartEnable()                                  { appcore.AutoStartEnable() }
func autoStartDisable()                                 { appcore.AutoStartDisable() }
func createShortcut() (string, error)                   { return appcore.CreateShortcut() }
func boolWord(b bool) string                            { return appcore.BoolWord(b) }
func bootReveal(s string, w time.Duration) (bool, bool) { return appcore.BootReveal(s, w) }

const (
	hiddenFlag      = appcore.HiddenFlag
	bootRevealDelay = appcore.BootRevealDelay
)
