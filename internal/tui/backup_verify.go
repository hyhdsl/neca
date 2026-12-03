// 本文件实现 necat 的只读加密备份校验：选择 .gpg 归档并调用 core.VerifyBackup。
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func loadBackupVerifyCmd(service Service, path string) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return backupVerifyLoadedMsg{err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		result, err := service.VerifyBackup(context.Background(), path)
		return backupVerifyLoadedMsg{result: result, err: err}
	}
}

func (m Model) openBackupPicker() (tea.Model, tea.Cmd) {
	picker, cmd := newFilePicker(filePickRequest{
		Prompt:      tuiText("backup.select_archive"),
		Mode:        filePickSingle,
		StartDir:    "/root",
		AllowedExts: []string{".gpg"},
		MaxFiles:    1,
	})
	m.filePicker = picker
	m.filePickReturn = ScreenBackupVerify
	m.screen = ScreenFilePicker
	return m, cmd
}

func (m Model) handleBackupVerify(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.screen = ScreenHome
	case "f1":
		m.nav = true
		m.navIndex = 0
	case "o":
		return m.openBackupPicker()
	case "r":
		if m.backupPath != "" {
			m.backupLoading = true
			m.backupErr = nil
			m.backupResult = nil
			return m, loadBackupVerifyCmd(m.service, m.backupPath)
		}
	}
	return m, nil
}

func (m Model) backupVerifyView() string {
	var b strings.Builder
	b.WriteString(m.header(tuiText("backup.title")))
	if m.backupLoading {
		b.WriteString(tuiText("backup.verifying"))
		return b.String()
	}
	if m.backupPath == "" {
		b.WriteString(tuiText("backup.empty"))
		return b.String()
	}
	b.WriteString(tuiText("backup.path") + clean(m.backupPath) + "\n\n")
	if m.backupErr != nil {
		b.WriteString("[ERROR] " + clean(m.backupErr.Error()) + "\n")
		return b.String()
	}
	if m.backupResult == nil {
		b.WriteString(tuiText("backup.no_result"))
		return b.String()
	}
	r := m.backupResult
	b.WriteString(tuiText("backup.ok") + "\n")
	b.WriteString(fmt.Sprintf(tuiText("backup.files"), r.Files, formatFileSize(r.Bytes)) + "\n")
	if r.ManifestCreatedAt != "" {
		b.WriteString(tuiText("backup.created") + clean(r.ManifestCreatedAt) + "\n")
	}
	if len(r.Includes) > 0 {
		b.WriteString(tuiText("backup.includes") + clean(strings.Join(r.Includes, ", ")) + "\n")
	}
	if r.ChecksumPath == "" {
		b.WriteString(tuiText("backup.no_checksum") + "\n")
	} else if r.ChecksumVerified {
		b.WriteString(tuiText("backup.checksum_ok") + clean(r.ChecksumPath) + "\n")
	} else {
		b.WriteString(tuiText("backup.checksum_failed") + "\n")
	}
	return b.String()
}
