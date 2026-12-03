// 本文件实现 necat 的只读有效配置快照浏览。
package tui

import (
	"context"
	"fmt"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func loadConfigCmd(service Service) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return configLoadedMsg{err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		snapshot, err := service.Config(context.Background())
		return configLoadedMsg{snapshot: snapshot, err: err}
	}
}

func flattenConfig(snapshot map[string]any) []string {
	keys := make([]string, 0, len(snapshot))
	for key := range snapshot {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	rows := make([]string, 0, len(keys))
	for _, key := range keys {
		rows = append(rows, key+": "+fmt.Sprint(snapshot[key]))
	}
	return rows
}

func (m Model) handleConfig(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.screen = ScreenHome
	case "f1":
		m.nav = true
		m.navIndex = 0
	case "r":
		m.configLoading = true
		m.configErr = nil
		return m, loadConfigCmd(m.service)
	case "j", "down":
		if m.configSelected+1 < len(m.configRows) {
			m.configSelected++
		}
	case "k", "up":
		if m.configSelected > 0 {
			m.configSelected--
		}
	case "g":
		m.configSelected = 0
	case "G":
		if len(m.configRows) > 0 {
			m.configSelected = len(m.configRows) - 1
		}
	case "pgup":
		m.configSelected -= m.visibleRows()
		if m.configSelected < 0 {
			m.configSelected = 0
		}
	case "pgdown":
		m.configSelected += m.visibleRows()
		if m.configSelected >= len(m.configRows) {
			m.configSelected = len(m.configRows) - 1
		}
		if m.configSelected < 0 {
			m.configSelected = 0
		}
	}
	return m, nil
}

func (m Model) configView() string {
	var b strings.Builder
	b.WriteString(m.header(tuiText("config.title")))
	if m.configLoading {
		b.WriteString(tuiText("config.loading"))
		return b.String()
	}
	if m.configErr != nil {
		b.WriteString(clean(m.configErr.Error()))
		return b.String()
	}
	if len(m.configRows) == 0 {
		b.WriteString(tuiText("config.empty"))
		return b.String()
	}
	contentWidth := m.width - 4
	if contentWidth < 20 {
		contentWidth = 20
	}
	start := 0
	visible := m.visibleRows()
	if m.configSelected >= visible {
		start = m.configSelected - visible + 1
	}
	end := start + visible
	if end > len(m.configRows) {
		end = len(m.configRows)
	}
	for i := start; i < end; i++ {
		b.WriteString(selectableRow(cut(clean(m.configRows[i]), contentWidth), contentWidth, i == m.configSelected) + "\n")
	}
	return b.String()
}
