// 本文件实现 necat 的只读到期末概览：30/60/90 天窗口、过期计数和 reload 刷新。
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func loadExpiringCmd(service Service, days int) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return expiringLoadedMsg{days: days, err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		result, err := service.Expiring(context.Background(), days)
		return expiringLoadedMsg{days: days, result: result, err: err}
	}
}

func (m Model) reloadExpiring(days int) (tea.Model, tea.Cmd) {
	if days != 30 && days != 60 && days != 90 {
		days = 30
	}
	m.expiryDays = days
	m.expiringLoading = true
	m.expiringErr = nil
	return m, loadExpiringCmd(m.service, days)
}

func (m Model) handleExpiring(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.screen = ScreenHome
		m.expiring = nil
		m.expiringErr = nil
	case "f1":
		m.nav = true
		m.navIndex = 0
	case "1":
		return m.reloadExpiring(30)
	case "2":
		return m.reloadExpiring(60)
	case "3":
		return m.reloadExpiring(90)
	case "r":
		return m.reloadExpiring(m.expiryDays)
	}
	return m, nil
}

func (m Model) expiringView() string {
	width := m.width - 4
	if width < 24 {
		width = 24
	}
	var b strings.Builder
	b.WriteString(m.header(tuiText("expiring.title")))
	if m.expiringLoading {
		b.WriteString(tuiText("expiring.loading"))
		return b.String()
	}
	if m.expiringErr != nil {
		b.WriteString(strings.Join(eventLines(tuiText("expiring.read_failed")+cleanErr(m.expiringErr), width), "\n"))
		b.WriteString("\n")
		return b.String()
	}
	if m.expiring == nil {
		b.WriteString(tuiText("expiring.loading"))
		return b.String()
	}
	summary := m.expiring.Summary
	fmt.Fprintf(&b, tuiText("expiring.summary"), summary.Expired, summary.Within30, summary.Within60, summary.Within90)
	b.WriteString("\n")
	b.WriteString(m.expiryTabs())
	b.WriteString("\n\n")
	cnWidth, expiresWidth, daysWidth := 28, 20, 10
	fmt.Fprintf(&b, "%s %s %s\n",
		pad(cut(tuiText("expiring.table_cn"), cnWidth), cnWidth),
		pad(cut(tuiText("expiring.table_expires"), expiresWidth), expiresWidth),
		pad(cut(tuiText("expiring.table_days"), daysWidth), daysWidth))
	if len(m.expiring.Certs) == 0 {
		fmt.Fprintf(&b, tuiText("expiring.empty"), m.expiring.Days)
		return b.String()
	}
	for _, cert := range m.expiring.Certs {
		fmt.Fprintf(&b, "%s %s %s\n",
			pad(cut(clean(cert.CN), cnWidth), cnWidth),
			pad(cut(clean(cert.Expires), expiresWidth), expiresWidth),
			pad(fmt.Sprintf("%d", cert.DaysLeft), daysWidth))
	}
	return b.String()
}

func (m Model) expiryTabs() string {
	tabs := []struct {
		days int
		key  string
	}{
		{30, "expiring.tab_30"},
		{60, "expiring.tab_60"},
		{90, "expiring.tab_90"},
	}
	parts := make([]string, 0, len(tabs))
	for _, tab := range tabs {
		label := " " + tuiText(tab.key) + " "
		if m.expiring != nil && m.expiring.Days == tab.days {
			label = reverseStyle(label)
		}
		parts = append(parts, label)
	}
	return strings.Join(parts, "  ")
}
