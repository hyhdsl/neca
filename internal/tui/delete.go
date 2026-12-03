// 本文件实现 necat 的删除/彻底删除强确认：必须输入完整 CN 才会调用 core。
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func (m *Model) beginDelete(cn string, purge bool) {
	m.deleteTarget = cn
	m.deletePurge = purge
	m.deleteInput = ""
	m.deleteErr = nil
	m.screen = ScreenDeleteConfirm
}

func (m Model) handleDeleteConfirm(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.screen = ScreenDetail
		m.deleteErr = nil
	case "backspace":
		runes := []rune(m.deleteInput)
		if len(runes) > 0 {
			m.deleteInput = string(runes[:len(runes)-1])
		}
		m.deleteErr = nil
	case "enter":
		if m.deleteTarget == "" {
			return m, nil
		}
		if m.deleteInput != m.deleteTarget {
			m.deleteErr = fmt.Errorf("%s", tuiText("delete.mismatch"))
			return m, nil
		}
		m.deleteErr = nil
		m.busy = true
		return m, deleteCmd(m.service, m.deleteTarget, m.deletePurge)
	default:
		if key == "space" {
			key = " "
		}
		if len([]rune(key)) == 1 {
			m.deleteInput += key
			m.deleteErr = nil
		}
	}
	return m, nil
}

func deleteCmd(service Service, cn string, purge bool) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return deleteDoneMsg{cn: cn, purge: purge, err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		result, err := service.Delete(context.Background(), cn, purge)
		return deleteDoneMsg{cn: cn, purge: purge, result: result, err: err}
	}
}

func (m Model) deleteView() string {
	var b strings.Builder
	title := tuiText("delete.title")
	if m.deletePurge {
		title = tuiText("delete.purge_title")
	}
	b.WriteString(m.header(title))
	b.WriteString(tuiText("delete.target") + clean(m.deleteTarget) + "\n\n")
	if m.deletePurge {
		b.WriteString(tuiText("delete.purge_warning") + "\n\n")
	} else {
		b.WriteString(tuiText("delete.warning") + "\n\n")
	}
	b.WriteString(tuiText("delete.type_cn") + "\n")
	input := clean(m.deleteInput)
	b.WriteString("[ " + input + "▌ ]\n\n")
	if m.deleteErr != nil {
		b.WriteString("[ERROR] " + clean(m.deleteErr.Error()) + "\n")
	}
	b.WriteString(tuiText("delete.footer_hint"))
	return b.String()
}
