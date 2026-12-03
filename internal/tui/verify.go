// 本文件实现 necat 的只读客户端 P12 校验页。
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func loadVerifyCmd(service Service) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return verifyLoadedMsg{err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		result, err := service.Verify(context.Background())
		return verifyLoadedMsg{result: result, err: err}
	}
}

func (m Model) handleVerify(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.screen = ScreenHome
		m.verify = nil
		m.verifyErr = nil
	case "f1":
		m.nav = true
		m.navIndex = 0
	case "r":
		m.verifyLoading = true
		m.verifyErr = nil
		return m, loadVerifyCmd(m.service)
	}
	return m, nil
}

func (m Model) verifyView() string {
	width := m.width - 4
	if width < 24 {
		width = 24
	}
	var b strings.Builder
	b.WriteString(m.header(tuiText("verify.title")))
	if m.verifyLoading {
		b.WriteString(tuiText("verify.loading"))
		return b.String()
	}
	if m.verifyErr != nil {
		b.WriteString(strings.Join(eventLines(tuiText("verify.read_failed")+cleanErr(m.verifyErr), width), "\n"))
		b.WriteString("\n")
		return b.String()
	}
	if m.verify == nil {
		b.WriteString(tuiText("verify.loading"))
		return b.String()
	}
	if len(m.verify.Reports) == 0 {
		b.WriteString(tuiText("verify.empty"))
		return b.String()
	}
	for _, report := range m.verify.Reports {
		status := tuiText("verify.ok")
		if len(report.Warnings) > 0 || (report.ChainChecked && !report.ChainOK) {
			status = tuiText("verify.warn")
		}
		fmt.Fprintf(&b, status, clean(report.CN), report.CertCount, report.PasswordLen)
		for _, warning := range report.Warnings {
			fmt.Fprintf(&b, tuiText("verify.warning"), clean(warning))
		}
		if report.ChainChecked {
			chain := tuiText("verify.chain_ok")
			if !report.ChainOK {
				chain = fmt.Sprintf(tuiText("verify.chain_failed"), clean(report.ChainMessage))
			}
			fmt.Fprintf(&b, tuiText("verify.chain"), chain)
		} else if report.ChainMessage != "" {
			fmt.Fprintf(&b, tuiText("verify.chain"), clean(report.ChainMessage))
		}
	}
	return b.String()
}
