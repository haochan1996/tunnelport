// Package diag 实现 tp doctor 的五段诊断输出（FR-7）。
// 严格三段式：状态符号 + 一句事实 + 一个动作；前段失败后续跳过（FR-7.1/7.2）。
package diag

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/haochan1996/tunnelport/internal/detect"
)

// Mark 状态符号。
const (
	MarkPass = "✔"
	MarkFail = "✘"
	MarkSkip = "–"
)

// Result 是一段检查的结论。
type Result struct {
	Seg    string // A–E
	Name   string // 本地服务 / 中继可达 / ...
	Pass   bool
	Skip   bool
	Fact   string // 一句事实
	Action string // 一个动作
}

// Local 检查 A 段：Orca 端口是否监听。
func Local(port int) Result {
	r := Result{Seg: "A", Name: "本地服务"}
	if detect.Listening(port) {
		r.Pass = true
		r.Fact = fmt.Sprintf("Orca 在 127.0.0.1:%d", port)
	} else {
		r.Fact = fmt.Sprintf("127.0.0.1:%d 没有进程监听", port)
		r.Action = "Orca 好像没启动，先打开 Orca"
	}
	return r
}

// Relay 检查 B 段：中继可达性 —— TCP 与 TLS 双层探测（复杂环境鲁棒性：
// 两者分别能定位"防火墙没放行"与"代理/设备掐 TLS"这两类不同问题）。
func Relay(host string, controlPort int) Result {
	r := Result{Seg: "B", Name: "中继可达"}
	rtt, err := detect.TCPRtt(host, controlPort, 3*time.Second)
	if err != nil {
		kind, hint := detect.ClassifyNetErr(err)
		r.Fact = fmt.Sprintf("TCP 不通 %s:%d（%s）", host, controlPort, kind)
		if kind == "timeout" || kind == "refused" {
			r.Action = fmt.Sprintf("%s；本例重点检查安全组 / 防火墙放行 TCP %d", hint, controlPort)
		} else {
			r.Action = hint
		}
		return r
	}
	// TLS 握手带重试：云服务器瞬时不响应（重启/迁移/限流）会造成单次
	// 探测假阴性（TCP 9ms 通、TLS 却 timeout），而隧道本身是长连接 +
	// 自动重连，单次失败不代表链路坏（v1.0.42）。
	var fp string
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if attempt > 1 {
			time.Sleep(500 * time.Millisecond)
		}
		fp, lastErr = detect.TLSDial(host, controlPort)
		if lastErr == nil {
			break
		}
	}
	if lastErr != nil {
		kind, hint := detect.ClassifyNetErr(lastErr)
		r.Fact = fmt.Sprintf("TCP 通（%dms）但 TLS 握手失败（%s，重试 3 次）", rtt.Milliseconds(), kind)
		r.Action = hint + "；隧道仍会自动重连，若持续失败再排查"
		return r
	}
	_ = fp
	r.Pass = true
	r.Fact = fmt.Sprintf("%s:%d 可达（%dms，TLS ✓）", host, controlPort, rtt.Milliseconds())
	return r
}

// Print 按五段格式输出到 w。
func Print(w io.Writer, results []Result) {
	for _, r := range results {
		mark, pad := MarkSkip, ""
		switch {
		case r.Skip:
			mark = MarkSkip
		case r.Pass:
			mark = MarkPass
		default:
			mark = MarkFail
		}
		line := fmt.Sprintf("%s %-8s %s %s", r.Seg, r.Name, mark, r.Fact)
		fmt.Fprintln(w, line)
		if r.Action != "" {
			pad = strings.Repeat(" ", 15)
			fmt.Fprintf(w, "%s→ %s\n", pad, r.Action)
		}
	}
}

// Verdict 根据结果生成一句话结论（第一失败段驱动）。
func Verdict(results []Result) string {
	for _, r := range results {
		if !r.Pass && !r.Skip {
			return r.Action
		}
	}
	return "五段全部通过，链路正常。"
}
