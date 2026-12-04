// 本文件实现 necat 的加密备份恢复：选择并校验归档，输入全新目标目录后确认恢复。
package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/hyhdsl/neca/internal/core"
)

type backupRestoreForm struct {
	archive   backupLineInput
	target    backupLineInput
	focus     int
	verify    *core.BackupVerifyResult
	verifying bool
	verifyErr error
	err       error
}

func newBackupRestoreForm() *backupRestoreForm {
	return &backupRestoreForm{}
}

func (f *backupRestoreForm) active() *backupLineInput {
	if f.focus == 0 {
		return &f.archive
	}
	return &f.target
}

func (f *backupRestoreForm) validate() error {
	if strings.TrimSpace(f.archive.value) == "" {
		return fmt.Errorf("%s", tuiText("backup.restore_archive_required"))
	}
	if f.verifying {
		return fmt.Errorf("%s", tuiText("backup.restore_verify_wait"))
	}
	if f.verifyErr != nil {
		return fmt.Errorf("%s", tuiText("backup.restore_verify_failed"))
	}
	if f.verify == nil {
		return fmt.Errorf("%s", tuiText("backup.restore_verify_required"))
	}
	if strings.TrimSpace(f.target.value) == "" {
		return fmt.Errorf("%s", tuiText("backup.restore_target_required"))
	}
	return nil
}

// defaultRestoreTarget 在用户选择的父目录下生成一个尚不存在的最终目标目录名。
func defaultRestoreTarget(dir string) string {
	return filepath.Join(dir, "neca-restore-"+time.Now().Format("20060102-150405"))
}

// openBackupRestoreTargetPicker 选择父目录；目标目录由程序生成，仍可在表单中编辑。
func (m Model) openBackupRestoreTargetPicker() (tea.Model, tea.Cmd) {
	picker, cmd := newFilePicker(filePickRequest{
		Prompt:   tuiText("backup.select_target_parent"),
		Mode:     filePickFolder,
		StartDir: "/root",
	})
	m.filePicker = picker
	m.filePickReturn = ScreenBackupRestore
	m.backupPickTarget = true
	m.screen = ScreenFilePicker
	return m, cmd
}

func loadBackupRestoreVerifyCmd(service Service, path string) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return backupRestoreVerifyLoadedMsg{path: path, err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		result, err := service.VerifyBackup(context.Background(), path)
		return backupRestoreVerifyLoadedMsg{path: path, result: result, err: err}
	}
}

func backupRestoreCmd(service Service, archive, out string) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return backupRestoreDoneMsg{err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		result, err := service.RestoreBackup(context.Background(), archive, out)
		return backupRestoreDoneMsg{result: result, err: err}
	}
}

func (m Model) openBackupRestorePicker() (tea.Model, tea.Cmd) {
	picker, cmd := newFilePicker(filePickRequest{
		Prompt:      tuiText("backup.select_archive"),
		Mode:        filePickSingle,
		StartDir:    "/root",
		AllowedExts: []string{".gpg"},
		MaxFiles:    1,
	})
	m.filePicker = picker
	m.filePickReturn = ScreenBackupRestore
	m.backupPickTarget = false
	m.screen = ScreenFilePicker
	return m, cmd
}

func (m Model) handleBackupRestore(key string) (tea.Model, tea.Cmd) {
	if m.backupRestore == nil {
		m.backupRestore = newBackupRestoreForm()
	}
	f := m.backupRestore
	switch key {
	case "esc":
		m.screen = ScreenHome
		return m, nil
	case "f1":
		m.nav = true
		m.navIndex = 0
		return m, nil
	case "ctrl+o":
		return m.openBackupRestorePicker()
	case "ctrl+t":
		return m.openBackupRestoreTargetPicker()
	case "ctrl+r":
		if strings.TrimSpace(f.archive.value) != "" {
			f.verify = nil
			f.verifyErr = nil
			f.verifying = true
			f.err = nil
			return m, loadBackupRestoreVerifyCmd(m.service, strings.TrimSpace(f.archive.value))
		}
		return m, nil
	case "tab", "down":
		f.focus = (f.focus + 1) % 2
		return m, nil
	case "shift+tab", "up":
		f.focus = (f.focus + 1) % 2
		return m, nil
	case "enter":
		if f.focus == 0 {
			if strings.TrimSpace(f.archive.value) == "" {
				return m.openBackupRestorePicker()
			}
			f.verify = nil
			f.verifyErr = nil
			f.verifying = true
			f.err = nil
			return m, loadBackupRestoreVerifyCmd(m.service, strings.TrimSpace(f.archive.value))
		}
		if err := f.validate(); err != nil {
			f.err = err
			return m, nil
		}
		f.err = nil
		m.pendingBackupArchive = strings.TrimSpace(f.archive.value)
		m.pendingBackupTarget = strings.TrimSpace(f.target.value)
		m.beginAction(actionBackupRestore)
		return m, nil
	}
	if f.active().handleEditKey(key) {
		f.err = nil
		if f.focus == 0 {
			f.verify = nil
			f.verifyErr = nil
			f.verifying = false
		}
	}
	return m, nil
}

func (m Model) backupRestoreView() string {
	var b strings.Builder
	b.WriteString(m.header(tuiText("backup.restore_title")))
	wrapWidth := m.width - 4
	if wrapWidth < 20 {
		wrapWidth = 20
	}
	f := m.backupRestore
	if f == nil {
		writeBackupWrapped(&b, tuiText("backup.restore_hint"), wrapWidth)
		return b.String()
	}
	width := m.width - 12
	if width < 20 {
		width = 20
	}
	writeBackupWrapped(&b, tuiText("backup.restore_hint"), wrapWidth)
	writeBackupWrapped(&b, tuiText("backup.restore_archive_label"), wrapWidth)
	marker := "  "
	if f.focus == 0 {
		marker = "> "
	}
	b.WriteString(marker + "[" + backupInputView(f.archive.value, f.archive.cursor, width, f.focus == 0) + "]\n")
	switch {
	case f.verifying:
		writeBackupWrapped(&b, "  "+tuiText("backup.restore_verifying"), wrapWidth)
	case f.verifyErr != nil:
		writeBackupWrapped(&b, "  [ERROR] "+cleanErr(f.verifyErr), wrapWidth)
	case f.verify != nil:
		writeBackupWrapped(&b, fmt.Sprintf("  "+tuiText("backup.restore_verified"), f.verify.Files, formatFileSize(f.verify.Bytes)), wrapWidth)
	default:
		writeBackupWrapped(&b, "  "+tuiText("backup.restore_need_verify"), wrapWidth)
	}
	b.WriteString("\n")
	writeBackupWrapped(&b, tuiText("backup.restore_target_label"), wrapWidth)
	marker = "  "
	if f.focus == 1 {
		marker = "> "
	}
	b.WriteString(marker + "[" + backupInputView(f.target.value, f.target.cursor, width, f.focus == 1) + "]\n")
	writeBackupWrapped(&b, "  "+tuiText("backup.restore_target_hint"), wrapWidth)
	if f.err != nil {
		b.WriteString("\n")
		writeBackupWrapped(&b, "[ERROR] "+cleanErr(f.err), wrapWidth)
	}
	return b.String()
}
