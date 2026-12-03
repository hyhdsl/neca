// 本文件实现 necat 的备份创建/恢复结果页；只展示摘要，不输出归档内敏感内容。
package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func (m Model) handleBackupResult(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "f1":
		m.nav = true
		m.navIndex = 0
		return m, nil
	case "enter", "esc":
		returnTo := m.backupResultReturn
		switch returnTo {
		case ScreenBackupCreate:
			m.screen = ScreenBackupCreate
		case ScreenBackupRestore:
			m.screen = ScreenBackupRestore
		default:
			m.screen = ScreenHome
		}
		m.backupResultErr = nil
	}
	return m, nil
}

func (m Model) backupResultView() string {
	var b strings.Builder
	title := tuiText("actions.backup_create")
	if m.backupResultAction == actionBackupRestore {
		title = tuiText("actions.backup_restore")
	}
	b.WriteString(m.header(title))
	if m.backupResultErr != nil {
		b.WriteString("[ERROR] " + cleanErr(m.backupResultErr))
		return b.String()
	}
	b.WriteString(tuiText("backup.result_ok") + "\n\n")
	if m.backupResultAction == actionBackupCreate {
		r := m.backupCreateResult
		if r == nil {
			b.WriteString(tuiText("backup.result_missing") + "\n")
			return b.String()
		}
		b.WriteString(tuiText("backup.result_path") + clean(r.Path) + "\n")
		b.WriteString(fmt.Sprintf(tuiText("backup.result_files"), r.Files, formatFileSize(r.Bytes)) + "\n")
		if len(r.Includes) > 0 {
			b.WriteString(tuiText("backup.result_includes") + clean(strings.Join(r.Includes, ", ")) + "\n")
		}
		if len(r.Skipped) > 0 {
			b.WriteString(tuiText("backup.result_skipped") + clean(strings.Join(r.Skipped, ", ")) + "\n")
		}
		if r.ChecksumPath != "" {
			b.WriteString(tuiText("backup.result_checksum") + clean(r.ChecksumPath) + "\n")
		} else {
			b.WriteString(tuiText("backup.result_no_checksum") + "\n")
		}
		for _, warning := range r.Warnings {
			b.WriteString("[WARN] " + clean(warning) + "\n")
		}
		return b.String()
	}
	r := m.backupRestoreResult
	if r == nil {
		b.WriteString(tuiText("backup.result_missing") + "\n")
		return b.String()
	}
	b.WriteString(tuiText("backup.result_target") + clean(r.OutPath) + "\n")
	b.WriteString(fmt.Sprintf(tuiText("backup.result_files"), r.Files, formatFileSize(r.Bytes)) + "\n")
	if r.ManifestCreatedAt != "" {
		b.WriteString(tuiText("backup.created") + clean(r.ManifestCreatedAt) + "\n")
	}
	if len(r.Includes) > 0 {
		b.WriteString(tuiText("backup.result_includes") + clean(strings.Join(r.Includes, ", ")) + "\n")
	}
	if r.ChecksumPath != "" {
		b.WriteString(tuiText("backup.result_checksum") + clean(r.ChecksumPath) + "\n")
	}
	return b.String()
}
