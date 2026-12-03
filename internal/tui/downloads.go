// 本文件实现 necat 的下载包列表与过期/全部清理入口。
package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func loadDownloadsCmd(service Service) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return downloadsLoadedMsg{err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		entries, err := service.Downloads(context.Background())
		return downloadsLoadedMsg{entries: entries, err: err}
	}
}

func (m Model) handleDownloads(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.screen = ScreenHome
	case "f1":
		m.nav = true
		m.navIndex = 0
	case "r":
		m.downloadsLoading = true
		m.downloadsErr = nil
		m.downloadsNotice = ""
		return m, loadDownloadsCmd(m.service)
	case "j", "down":
		if m.downloadsSelected+1 < len(m.downloads) {
			m.downloadsSelected++
		}
	case "k", "up":
		if m.downloadsSelected > 0 {
			m.downloadsSelected--
		}
	case "g":
		m.downloadsSelected = 0
	case "G":
		if len(m.downloads) > 0 {
			m.downloadsSelected = len(m.downloads) - 1
		}
	case "pgup":
		m.downloadsSelected -= m.visibleRows()
		if m.downloadsSelected < 0 {
			m.downloadsSelected = 0
		}
	case "pgdown":
		m.downloadsSelected += m.visibleRows()
		if m.downloadsSelected >= len(m.downloads) {
			m.downloadsSelected = len(m.downloads) - 1
		}
		if m.downloadsSelected < 0 {
			m.downloadsSelected = 0
		}
	case "x":
		m.beginAction(actionCleanExpired)
	case "X":
		m.beginAction(actionCleanAll)
	}
	return m, nil
}

func (m Model) downloadsView() string {
	var b strings.Builder
	b.WriteString(m.header(tuiText("downloads.title")))
	if m.downloadsLoading {
		b.WriteString(tuiText("downloads.loading"))
		return b.String()
	}
	if m.downloadsErr != nil {
		b.WriteString(clean(m.downloadsErr.Error()))
		b.WriteString("\n")
		return b.String()
	}
	if m.downloadsNotice != "" {
		b.WriteString(m.downloadsNotice)
		b.WriteString("\n")
	}
	if len(m.downloads) == 0 {
		b.WriteString(tuiText("downloads.empty"))
		return b.String()
	}
	contentWidth := m.width - 4
	if contentWidth < 40 {
		contentWidth = 40
	}
	cnWidth, fileWidth, sizeWidth, expiresWidth, signedWidth := 18, 28, 10, 16, 6
	b.WriteString(fmt.Sprintf("%s %s %s %s %s\n",
		pad(cut(tuiText("downloads.cn"), cnWidth), cnWidth),
		pad(cut(tuiText("downloads.file"), fileWidth), fileWidth),
		pad(cut(tuiText("downloads.size"), sizeWidth), sizeWidth),
		pad(cut(tuiText("downloads.expires"), expiresWidth), expiresWidth),
		pad(cut(tuiText("downloads.signed"), signedWidth), signedWidth)))
	for i, entry := range m.downloads {
		signed := tuiText("common.no")
		if entry.SignaturePath != "" {
			signed = tuiText("common.yes")
		}
		row := fmt.Sprintf("%s %s %s %s %s",
			pad(cut(clean(entry.CN), cnWidth), cnWidth),
			pad(cut(filepath.Base(entry.Path), fileWidth), fileWidth),
			pad(formatFileSize(entry.Size), sizeWidth),
			pad(entry.ExpiresAt.Local().Format("2006-01-02 15:04"), expiresWidth),
			pad(signed, signedWidth))
		b.WriteString(selectableRow(row, contentWidth, i == m.downloadsSelected) + "\n")
	}
	return b.String()
}
