// 本文件实现 necat 的只读 Web 运行状态页，不修改配置或 helper。
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func loadWebStatusCmd(service Service) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return webStatusLoadedMsg{err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		status, err := service.WebStatus(context.Background())
		return webStatusLoadedMsg{status: status, err: err}
	}
}

func (m Model) handleWeb(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.screen = ScreenHome
	case "f1":
		m.nav = true
		m.navIndex = 0
	case "r":
		m.webLoading = true
		m.webErr = nil
		return m, loadWebStatusCmd(m.service)
	}
	return m, nil
}

func (m Model) webView() string {
	var b strings.Builder
	b.WriteString(m.header(tuiText("web.title")))
	if m.webLoading {
		b.WriteString(tuiText("web.loading"))
		return b.String()
	}
	if m.webErr != nil {
		b.WriteString(clean(m.webErr.Error()))
		return b.String()
	}
	s := m.webStatus
	if s == nil {
		b.WriteString(tuiText("web.empty"))
		return b.String()
	}
	yes, no := tuiText("common.yes"), tuiText("common.no")
	enabled := no
	if s.Enabled {
		enabled = yes
	}
	b.WriteString(tuiText("web.enabled") + enabled + "\n")
	b.WriteString(tuiText("web.listen") + clean(s.Listen) + "\n")
	mode := tuiText("web.mode_readonly")
	if !s.ReadOnly {
		mode = tuiText("web.mode_readwrite")
	}
	b.WriteString(tuiText("web.mode") + mode + "\n")
	exported := no
	if s.ExportEnabled {
		exported = yes
	}
	highRisk := no
	if s.AllowHighRisk {
		highRisk = yes
	}
	b.WriteString(tuiText("web.session_epoch") + fmt.Sprintf("%d", s.SessionEpoch) + "\n")
	b.WriteString(tuiText("web.export") + exported + "\n")
	b.WriteString(tuiText("web.high_risk") + highRisk + "\n")
	b.WriteString(tuiText("web.idle_timeout") + clean(s.IdleTimeout) + "\n")
	b.WriteString(tuiText("web.absolute_limit") + clean(s.AbsoluteLimit) + "\n")
	if s.ValidationErr != "" {
		b.WriteString("[WARN] " + clean(s.ValidationErr) + "\n")
	}
	if s.PasskeyEnabled {
		b.WriteString(tuiText("web.passkey") + yes + " rpId=" + clean(s.PasskeyRPID) + "\n")
	} else {
		b.WriteString(tuiText("web.passkey") + no + "\n")
	}
	if len(s.AdminCNs) > 0 {
		b.WriteString(tuiText("web.admin_cns") + clean(strings.Join(s.AdminCNs, ", ")) + "\n")
	}
	if s.HelperAvailable {
		helperMode := tuiText("web.mode_readonly")
		if !s.HelperReadOnly {
			helperMode = tuiText("web.mode_readwrite")
		}
		b.WriteString(tuiText("web.helper") + tuiText("web.helper_available") + " " + clean(s.HelperVersion) + " (" + helperMode + ")\n")
	} else {
		b.WriteString(tuiText("web.helper") + tuiText("web.helper_unavailable") + "\n")
		if s.HelperErr != "" {
			b.WriteString("[WARN] " + clean(s.HelperErr) + "\n")
		}
	}
	b.WriteString(tuiText("web.socket") + clean(s.HelperSocket) + "\n")
	return b.String()
}
