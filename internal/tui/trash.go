// 本文件实现 necat 的只读回收站列表页；恢复/清理属于后续阶段。
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func loadTrashCmd(service Service) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return trashLoadedMsg{err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		entries, err := service.TrashList(context.Background())
		return trashLoadedMsg{entries: entries, err: err}
	}
}

func (m Model) handleTrash(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.screen = ScreenHome
		m.trashEntries = nil
		m.trashErr = nil
	case "f1":
		m.nav = true
		m.navIndex = 0
	case "r":
		m.trashLoading = true
		m.trashErr = nil
		return m, loadTrashCmd(m.service)
	case "j", "down":
		m.trashSelected++
		m.clampTrashSelected()
	case "k", "up":
		m.trashSelected--
		m.clampTrashSelected()
	case "g":
		m.trashSelected = 0
	case "G":
		if len(m.trashEntries) > 0 {
			m.trashSelected = len(m.trashEntries) - 1
		}
	case "pgup":
		m.trashSelected -= m.visibleRows()
		m.clampTrashSelected()
	case "pgdown":
		m.trashSelected += m.visibleRows()
		m.clampTrashSelected()
	case "enter":
		if m.trashSelected >= 0 && m.trashSelected < len(m.trashEntries) {
			entry := m.trashEntries[m.trashSelected]
			m.pendingTrashID = entry.ID
			m.pendingTrashCN = entry.CN
			m.beginAction(actionRestoreTrash)
		}
	case "x":
		if m.trashSelected >= 0 && m.trashSelected < len(m.trashEntries) {
			entry := m.trashEntries[m.trashSelected]
			m.pendingTrashID = entry.ID
			m.pendingTrashCN = entry.CN
			m.beginAction(actionPurgeTrash)
		}
	case "X":
		m.beginAction(actionPurgeExpired)
	}
	return m, nil
}

func (m *Model) clampTrashSelected() {
	if len(m.trashEntries) == 0 {
		m.trashSelected = 0
		return
	}
	if m.trashSelected < 0 {
		m.trashSelected = 0
	}
	if m.trashSelected >= len(m.trashEntries) {
		m.trashSelected = len(m.trashEntries) - 1
	}
}

func (m Model) trashView() string {
	var b strings.Builder
	b.WriteString(m.header(tuiText("trash.title")))
	if m.trashLoading {
		b.WriteString(tuiText("trash.loading"))
		return b.String()
	}
	if m.trashErr != nil {
		b.WriteString(strings.Join(eventLines(tuiText("trash.read_failed")+cleanErr(m.trashErr), m.width-4), "\n"))
		b.WriteString("\n")
		return b.String()
	}
	b.WriteString(tuiText("trash.note"))
	if len(m.trashEntries) == 0 {
		b.WriteString(tuiText("trash.empty"))
		return b.String()
	}
	cnWidth, idWidth, createdWidth, filesWidth := 24, 26, 20, 6
	fmt.Fprintf(&b, "%s %s %s %s\n",
		pad(cut(tuiText("trash.table_cn"), cnWidth), cnWidth),
		pad(cut(tuiText("trash.table_id"), idWidth), idWidth),
		pad(cut(tuiText("trash.table_created"), createdWidth), createdWidth),
		pad(cut(tuiText("trash.table_files"), filesWidth), filesWidth))
	for i, entry := range m.trashEntries {
		row := fmt.Sprintf("%s %s %s %s",
			pad(cut(clean(entry.CN), cnWidth), cnWidth),
			pad(cut(clean(entry.ID), idWidth), idWidth),
			pad(cut(entry.CreatedAt.Format("2006-01-02 15:04:05"), createdWidth), createdWidth),
			pad(fmt.Sprintf("%d", len(entry.Files)), filesWidth))
		b.WriteString(selectableRow(row, m.width-4, i == m.trashSelected) + "\n")
	}
	return b.String()
}
