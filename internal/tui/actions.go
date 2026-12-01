// 本文件实现 necat 的危险操作确认、异步执行和结果页。
package tui

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/hyhdsl/neca/internal/core"
)

type pendingAction int

const (
	actionNone pendingAction = iota
	actionRevoke
	actionTrash
	actionIssue
	actionDiscardIssue
)

type actionDoneMsg struct {
	action pendingAction
	result *core.CertificateResult
	err    error
}

func (m Model) selectedCN() string {
	if !m.hasSelection() {
		return ""
	}
	return m.result.Certs[m.selected].CN
}

func (m Model) handleYN(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.pending = actionNone
		m.ynInput = ""
		m.ynErr = false
	case "backspace":
		m.ynInput = ""
		m.ynErr = false
	case "enter":
		value := strings.ToLower(strings.TrimSpace(m.ynInput))
		if value == "" || value == "n" {
			m.pending = actionNone
			m.ynInput = ""
			m.ynErr = false
			return m, nil
		}
		if value != "y" {
			m.ynErr = true
			return m, nil
		}
		action := m.pending
		if action == actionDiscardIssue {
			m.pending = actionNone
			m.ynInput = ""
			m.ynErr = false
			m.issue = nil
			m.screen = ScreenHome
			m.nav = true
			m.navIndex = 0
			return m, nil
		}
		cn := m.selectedCN()
		if action == actionNone || cn == "" {
			m.pending = actionNone
			return m, nil
		}
		m.pending = actionNone
		m.ynInput = ""
		m.ynErr = false
		m.busy = true
		return m, m.actionCmd(action, cn)
	default:
		if utf8.RuneCountInString(key) == 1 {
			m.ynInput = key
			m.ynErr = false
		}
	}
	return m, nil
}

func (m Model) actionCmd(action pendingAction, cn string) tea.Cmd {
	service := m.service
	return func() tea.Msg {
		if service == nil {
			return actionDoneMsg{action: action, err: fmt.Errorf("TUI 服务未初始化")}
		}
		switch action {
		case actionRevoke:
			result, err := service.Revoke(context.Background(), cn)
			return actionDoneMsg{action: action, result: result, err: err}
		case actionTrash:
			result, err := service.Trash(context.Background(), cn)
			return actionDoneMsg{action: action, result: result, err: err}
		default:
			return actionDoneMsg{action: action, err: fmt.Errorf("未知操作")}
		}
	}
}

func (m Model) handleResult(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "enter", "esc":
		m.screen = ScreenList
		m.actionResult = nil
		m.actionErr = nil
	}
	return m, nil
}

func actionLabel(action pendingAction) string {
	switch action {
	case actionRevoke:
		return "吊销证书"
	case actionTrash:
		return "移入回收站"
	case actionIssue:
		return "签发证书"
	case actionDiscardIssue:
		return "放弃未提交内容"
	default:
		return "操作"
	}
}

func (m Model) confirmView() string {
	var b strings.Builder
	b.WriteString(actionLabel(m.pending) + "\n\n")
	if m.hasSelection() {
		c := m.result.Certs[m.selected]
		fmt.Fprintf(&b, "目标 CN:  %s\n", clean(c.CN))
		fmt.Fprintf(&b, "序列号:   %s\n\n", clean(c.Serial))
	}
	if m.pending == actionDiscardIssue {
		b.WriteString("当前签发表单有未提交内容。确认放弃后才会打开快速导航。\n\n")
	} else if m.pending == actionRevoke {
		b.WriteString("此操作将吊销证书并更新 CRL。已连接客户端可能在下次重载后断开。\n")
		b.WriteString("该操作不可通过本 TUI 撤销。\n\n")
	} else {
		b.WriteString("此操作将把证书及关联文件移入回收站，并更新 CRL。\n")
		b.WriteString("不会物理删除；首期 TUI 不提供恢复/彻底删除。\n\n")
	}
	fmt.Fprintf(&b, "确认执行？输入 Y 或 N：%s\n", m.ynInput)
	if m.ynErr {
		b.WriteString("请输入 Y 或 N；未执行任何操作。\n")
	}
	b.WriteString("\n[Enter] 提交    [Esc] 取消\n")
	return b.String()
}

func (m Model) busyView() string {
	return actionLabel(m.lastAction) + "\n\n正在执行，请稍候…\n"
}

func (m Model) resultView() string {
	var b strings.Builder
	b.WriteString(actionLabel(m.lastAction) + "\n\n")
	if m.actionErr != nil {
		b.WriteString("[ERR] " + cleanErr(m.actionErr) + "\n")
		b.WriteString("\n[Enter]/[Esc] 返回列表\n")
		return b.String()
	}
	b.WriteString("[OK] 操作完成\n")
	if m.actionResult != nil {
		if m.actionResult.CN != "" {
			fmt.Fprintf(&b, "CN:      %s\n", clean(m.actionResult.CN))
		}
		if m.actionResult.Serial != "" {
			fmt.Fprintf(&b, "序列号:  %s\n", clean(m.actionResult.Serial))
		}
		for _, warning := range m.actionResult.Warnings {
			fmt.Fprintf(&b, "[!] %s\n", clean(warning))
		}
	}
	b.WriteString("\n[Enter]/[Esc] 返回列表\n")
	return b.String()
}
