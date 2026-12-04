// 本文件实现 necat 的 PKI 维护页：索引状态、回收站/下载概况与索引同步入口。
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

type maintenanceLoadedMsg struct {
	status *P0Status
	err    error
}

func loadMaintenanceCmd(service Service) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return maintenanceLoadedMsg{err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		status, err := service.Status(context.Background())
		return maintenanceLoadedMsg{status: status, err: err}
	}
}

func (m Model) handleMaintenance(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.screen = ScreenHome
	case "f1":
		m.nav = true
		m.navIndex = 0
	case "r":
		m.maintenanceLoading = true
		m.maintenanceErr = nil
		return m, loadMaintenanceCmd(m.service)
	case "s":
		m.beginAction(actionIndexSync)
	case "d":
		m.screen = ScreenDoctor
		m.doctorLoading = true
		m.doctorErr = nil
		return m, loadDoctorCmd(m.service)
	case "e":
		m.screen = ScreenExport
		m.exportForm = newExportForm()
		m.exportBusy = false
		m.exportNotice = ""
		m.exportErr = nil
	case "i":
		m.screen = ScreenImport
		m.importForm = newImportForm()
		m.importBusy = false
		m.importNotice = ""
		m.importErr = nil
	case "b":
		m.screen = ScreenImportBatch
		m.importBatchForm = newImportBatchForm()
		m.importBusy = false
		m.importNotice = ""
		m.importErr = nil
	}
	return m, nil
}

func (m Model) maintenanceView() string {
	var b strings.Builder
	b.WriteString(m.header(tuiText("maintenance.title")))
	if m.maintenanceLoading {
		b.WriteString(tuiText("maintenance.loading"))
		return b.String()
	}
	if m.maintenanceErr != nil {
		b.WriteString(clean(m.maintenanceErr.Error()))
		b.WriteString("\n")
		return b.String()
	}
	if m.maintenanceStatus == nil {
		b.WriteString(tuiText("maintenance.empty"))
		b.WriteString("\n")
		return b.String()
	}
	fmt.Fprintf(&b, tuiText("maintenance.index_rows"), m.maintenanceStatus.IndexRows)
	fmt.Fprintf(&b, tuiText("maintenance.trash_entries"), m.maintenanceStatus.TrashEntries)
	fmt.Fprintf(&b, tuiText("maintenance.downloads"), m.maintenanceStatus.DownloadCount)
	b.WriteString("\n")
	b.WriteString(tuiText("maintenance.note"))
	return b.String()
}
