// 本文件实现 necat 的只读环境诊断页。
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

type doctorLoadedMsg struct {
	report *DoctorReport
	err    error
}

func loadDoctorCmd(service Service) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return doctorLoadedMsg{err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		report, err := service.Doctor(context.Background())
		return doctorLoadedMsg{report: report, err: err}
	}
}

func (m Model) handleDoctor(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.screen = ScreenMaintenance
	case "f1":
		m.nav = true
		m.navIndex = 0
	case "r":
		m.doctorLoading = true
		m.doctorErr = nil
		return m, loadDoctorCmd(m.service)
	}
	return m, nil
}

func (m Model) doctorView() string {
	var b strings.Builder
	b.WriteString(m.header(tuiText("doctor.title")))
	if m.doctorLoading {
		b.WriteString(tuiText("doctor.loading"))
		return b.String()
	}
	if m.doctorErr != nil {
		b.WriteString(clean(m.doctorErr.Error()))
		b.WriteString("\n")
		return b.String()
	}
	if m.doctorReport == nil {
		b.WriteString(tuiText("doctor.empty"))
		b.WriteString("\n")
		return b.String()
	}
	for _, check := range m.doctorReport.Checks {
		prefix := "[INFO]"
		switch check.Status {
		case "WARN":
			prefix = "[WARN]"
		case "FAIL":
			prefix = "[ERROR]"
		}
		fmt.Fprintf(&b, "%s %-10s %s\n", prefix, clean(check.Name), clean(check.Detail))
	}
	if m.doctorReport.OK {
		b.WriteString(tuiText("doctor.ok"))
	} else {
		b.WriteString(tuiText("doctor.failed"))
	}
	return b.String()
}
