package appcore

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ---------- 开机自启（三平台，与 v1.5 同款语义） ----------

// AutoStartEnabled 当前是否已启用开机自启。
func AutoStartEnabled() bool {
	switch runtime.GOOS {
	case "windows":
		_, err := os.Stat(startupFile())
		return err == nil
	case "darwin":
		_, err := os.Stat(plistPath())
		return err == nil
	default:
		_, err := os.Stat(systemdUnitPath())
		return err == nil
	}
}

// AutoStartEnable 启用开机自启（登录静默驻托盘，带 --hidden）。
func AutoStartEnable() {
	exe, _ := os.Executable()
	url := ""
	St.Mu.Lock()
	url = St.PairURL
	St.Mu.Unlock()
	switch runtime.GOOS {
	case "windows":
		// .lnk 快捷方式：登录启动完全静默（.bat 会闪 cmd 黑窗，v1.5）
		q := strings.ReplaceAll(exe, "'", "''")
		uq := strings.ReplaceAll(url, "'", "''")
		ua := strings.TrimSpace(uq + " " + HiddenFlag)
		ps := "$ws = New-Object -ComObject WScript.Shell" + "\r\n" +
			"$lnk = $ws.CreateShortcut('" + strings.ReplaceAll(startupFile(), "'", "''") + "')" + "\r\n" +
			"$lnk.TargetPath = '" + q + "'" + "\r\n" +
			"$lnk.Arguments = '" + ua + "'" + "\r\n" +
			"$lnk.Save()"
		_ = RunPS(ps)
		_ = os.Remove(strings.TrimSuffix(startupFile(), ".lnk") + ".bat") // 清理旧版痕迹
	case "darwin":
		plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>com.tunnelport.app</string>
<key>ProgramArguments</key><array><string>%s</string><string>%s</string><string>%s</string></array>
<key>RunAtLoad</key><true/><key>KeepAlive</key><true/>
</dict></plist>`, exe, url, HiddenFlag)
		_ = os.WriteFile(plistPath(), []byte(plist), 0o644)
		_ = HiddenCmd("launchctl", "load", plistPath()).Run()
	default:
		unit := fmt.Sprintf("[Unit]\nDescription=tunnelport\n[Service]\nExecStart=%s %s %s\nRestart=always\n[Install]\nWantedBy=default.target\n", exe, url, HiddenFlag)
		_ = os.WriteFile(systemdUnitPath(), []byte(unit), 0o644)
		_ = HiddenCmd("systemctl", "--user", "daemon-reload").Run()
		_ = HiddenCmd("systemctl", "--user", "enable", "--now", "tunnelport").Run()
	}
}

// AutoStartDisable 关闭开机自启。
func AutoStartDisable() {
	switch runtime.GOOS {
	case "windows":
		_ = os.Remove(startupFile())
		_ = os.Remove(strings.TrimSuffix(startupFile(), ".lnk") + ".bat")
	case "darwin":
		_ = HiddenCmd("launchctl", "unload", plistPath()).Run()
		_ = os.Remove(plistPath())
	default:
		_ = HiddenCmd("systemctl", "--user", "disable", "--now", "tunnelport").Run()
		_ = os.Remove(systemdUnitPath())
	}
}

func startupFile() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "AppData", "Roaming", "Microsoft", "Windows", "Start Menu", "Programs", "Startup", "tunnelport.lnk")
}

func plistPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", "com.tunnelport.app.plist")
}

func systemdUnitPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "systemd", "user", "tunnelport.service")
}

// ---------- 桌面快捷方式 ----------

// CreateShortcut 创建/重建桌面快捷方式（幂等，覆盖）。返回快捷方式路径。
// v1.3：设置里「重新创建」入口，供用户误删后自助恢复。
func CreateShortcut() (string, error) {
	if runtime.GOOS != "windows" {
		return "", fmt.Errorf("仅 Windows 支持桌面快捷方式")
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	q := strings.ReplaceAll(exe, "'", "''")
	ps := `
$desktop = [Environment]::GetFolderPath('Desktop')
$ws = New-Object -ComObject WScript.Shell
$lnk = $ws.CreateShortcut("$desktop\tunnelport.lnk")
$lnk.TargetPath = '` + q + `'
$lnk.WorkingDirectory = Split-Path '` + q + `'
$lnk.IconLocation = '` + q + `,0'
$lnk.Save()
Write-Output "$desktop\tunnelport.lnk"
`
	psFile, err := WritePS(ps)
	if err != nil {
		return "", err
	}
	out, err := HiddenCmd("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", psFile).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("创建失败: %s", strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// ---------- 剪贴板 ----------

// CopyText 复制文本到剪贴板。
func CopyText(text string) error {
	cmd := clipboardWriter()
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	_, _ = in.Write([]byte(text))
	_ = in.Close()
	return cmd.Wait()
}

// ClipboardText 读取剪贴板文本。
func ClipboardText() (string, error) {
	out, err := clipboardReader().Output()
	if err != nil {
		return "", fmt.Errorf("读不到剪贴板")
	}
	return strings.TrimSpace(string(out)), nil
}
