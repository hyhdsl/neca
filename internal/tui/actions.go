// 本文件实现 necat 的危险操作确认、异步执行和结果页。
package tui

import (
	"context"
	"fmt"
	"strings"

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

// beginAction 打开危险操作确认框，默认停在“否”。
func (m *Model) beginAction(action pendingAction) {
	m.pending = action
	m.confirmFocus = confirmNo
}

// actionConfirmDialog 构建当前危险操作的确认框；正文按操作类型生成。
func (m Model) actionConfirmDialog() yesNoDialog {
	body := []string{}
	if m.hasSelection() {
		c := m.result.Certs[m.selected]
		body = append(body, tuiText("actions.target_cn")+clean(c.CN), tuiText("actions.serial")+clean(c.Serial), "")
	}
	switch m.pending {
	case actionDiscardIssue:
		body = append(body, tuiText("actions.the_issue_form_has_unsaved_content_discard_it_before_o"), "")
	case actionRevoke:
		body = append(body, tuiText("actions.this_revokes_the_certificate_and_updates_the_crl_conne"), tuiText("actions.this_operation_cannot_be_undone_in_this_tui"), "")
	case actionTrash:
		body = append(body, tuiText("actions.this_moves_the_certificate_and_related_files_to_the_tr"), tuiText("actions.not_physically_deleted_this_initial_tui_does_not_provi"), "")
	}
	return yesNoDialog{
		Title:    actionLabel(m.pending),
		Body:     body,
		YesLabel: tuiText("actions.continue"),
		NoLabel:  tuiText("actions.cancel"),
		Focus:    m.confirmFocus,
	}
}

// resetActionConfirm 关闭确认框，不执行操作。
func (m *Model) resetActionConfirm() {
	m.pending = actionNone
	m.confirmFocus = confirmNo
}

func (m Model) handleYN(key string) (tea.Model, tea.Cmd) {
	dialog := m.actionConfirmDialog()
	decision := dialog.HandleKey(key)
	m.confirmFocus = dialog.Focus
	if decision == confirmCanceled {
		m.resetActionConfirm()
		return m, nil
	}
	if decision != confirmAccepted {
		return m, nil
	}
	action := m.pending
	if action == actionDiscardIssue {
		m.resetActionConfirm()
		m.issue = nil
		m.screen = ScreenHome
		m.nav = true
		m.navIndex = 0
		return m, nil
	}
	cn := m.selectedCN()
	if action == actionNone || cn == "" {
		m.resetActionConfirm()
		return m, nil
	}
	m.resetActionConfirm()
	m.busy = true
	return m, m.actionCmd(action, cn)
}

func (m Model) actionCmd(action pendingAction, cn string) tea.Cmd {
	service := m.service
	return func() tea.Msg {
		if service == nil {
			return actionDoneMsg{action: action, err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		switch action {
		case actionRevoke:
			result, err := service.Revoke(context.Background(), cn)
			return actionDoneMsg{action: action, result: result, err: err}
		case actionTrash:
			result, err := service.Trash(context.Background(), cn)
			return actionDoneMsg{action: action, result: result, err: err}
		default:
			return actionDoneMsg{action: action, err: fmt.Errorf("%s", tuiText("actions.unknown_operation"))}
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
		return tuiText("actions.revoke_certificate")
	case actionTrash:
		return tuiText("actions.move_to_trash")
	case actionIssue:
		return tuiText("actions.issue_certificate")
	case actionDiscardIssue:
		return tuiText("actions.discard_unsaved_content")
	default:
		return tuiText("actions.operation")
	}
}

func (m Model) confirmView() string {
	width := m.width - 4
	if width < 24 {
		width = 24
	}
	return strings.Join(m.actionConfirmDialog().Render(width), "\n")
}

func (m Model) busyView() string {
	return actionLabel(m.lastAction) + tuiText("actions.working_please_wait")
}

func (m Model) resultView() string {
	var b strings.Builder
	width := m.width - 4
	if width < 24 {
		width = 24
	}
	b.WriteString(actionLabel(m.lastAction) + "\n\n")
	if m.actionErr != nil {
		b.WriteString(strings.Join(eventLines("[ERROR] "+cleanErr(m.actionErr), width), "\n"))
		b.WriteString("\n")
		return b.String()
	}
	b.WriteString(strings.Join(eventLines(tuiText("actions.operation_complete"), width), "\n"))
	b.WriteString("\n")
	if m.actionResult != nil {
		if m.actionResult.CN != "" {
			fmt.Fprintf(&b, "CN:      %s\n", clean(m.actionResult.CN))
		}
		if m.actionResult.Serial != "" {
			fmt.Fprintf(&b, tuiText("actions.serial_2"), clean(m.actionResult.Serial))
		}
		for _, warning := range m.actionResult.Warnings {
			b.WriteString(strings.Join(eventLines("[WARN] "+clean(warning), width), "\n"))
			b.WriteString("\n")
		}
	}
	return b.String()
}
