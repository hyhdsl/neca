// 本文件实现 necat 的加密备份创建表单：指纹 + 输出路径，确认后调用 core。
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

type backupCreateForm struct {
	recipient backupLineInput
	out       backupLineInput
	focus     int
	err       error
}

func newBackupCreateForm() *backupCreateForm {
	return &backupCreateForm{}
}

func (f *backupCreateForm) active() *backupLineInput {
	if f.focus == 0 {
		return &f.recipient
	}
	return &f.out
}

func (f *backupCreateForm) validate() error {
	if strings.TrimSpace(f.recipient.value) == "" {
		return fmt.Errorf("%s", tuiText("backup.create_recipient_required"))
	}
	if _, err := core.NormalizeGPGRecipients([]string{f.recipient.value}); err != nil {
		return err
	}
	if strings.TrimSpace(f.out.value) == "" {
		return fmt.Errorf("%s", tuiText("backup.create_out_required"))
	}
	return nil
}

// defaultBackupOutput 在用户选择的目录下生成带时间戳的加密备份文件名。
func defaultBackupOutput(dir string) string {
	return filepath.Join(dir, "neca-backup-"+time.Now().Format("20060102-150405")+".tar.gz.gpg")
}

// openBackupCreatePicker 选择输出目录；生成的文件名仍可在表单中编辑。
func (m Model) openBackupCreatePicker() (tea.Model, tea.Cmd) {
	picker, cmd := newFilePicker(filePickRequest{
		Prompt:   tuiText("backup.select_output_dir"),
		Mode:     filePickFolder,
		StartDir: "/root",
	})
	m.filePicker = picker
	m.filePickReturn = ScreenBackupCreate
	m.backupPickTarget = false
	m.screen = ScreenFilePicker
	return m, cmd
}

func backupCreateCmd(service Service, recipient, out string) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return backupCreateDoneMsg{err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		result, err := service.CreateBackup(context.Background(), recipient, out)
		return backupCreateDoneMsg{result: result, err: err}
	}
}

func (m Model) handleBackupCreate(key string) (tea.Model, tea.Cmd) {
	if m.backupCreate == nil {
		m.backupCreate = newBackupCreateForm()
	}
	f := m.backupCreate
	switch key {
	case "esc":
		m.screen = ScreenHome
		return m, nil
	case "f1":
		m.nav = true
		m.navIndex = 0
		return m, nil
	case "tab", "down":
		f.focus = (f.focus + 1) % 2
		return m, nil
	case "shift+tab", "up":
		f.focus = (f.focus + 1) % 2
		return m, nil
	case "ctrl+o":
		return m.openBackupCreatePicker()
	case "enter":
		if f.focus == 0 {
			f.focus = 1
			return m, nil
		}
		if err := f.validate(); err != nil {
			f.err = err
			return m, nil
		}
		f.err = nil
		m.pendingBackupRecipient = strings.TrimSpace(f.recipient.value)
		m.pendingBackupOut = strings.TrimSpace(f.out.value)
		m.beginAction(actionBackupCreate)
		return m, nil
	}
	if f.active().handleEditKey(key) {
		f.err = nil
	}
	return m, nil
}

func (m Model) backupCreateView() string {
	var b strings.Builder
	b.WriteString(m.header(tuiText("backup.create_title")))
	f := m.backupCreate
	if f == nil {
		b.WriteString(tuiText("backup.create_hint"))
		return b.String()
	}
	width := m.width - 12
	if width < 20 {
		width = 20
	}
	b.WriteString(tuiText("backup.create_hint"))
	b.WriteString("\n")
	b.WriteString(tuiText("backup.create_recipient_label") + "\n")
	marker := "  "
	if f.focus == 0 {
		marker = "> "
	}
	b.WriteString(marker + "[" + backupInputView(f.recipient.value, f.recipient.cursor, width, f.focus == 0) + "]\n\n")
	b.WriteString(tuiText("backup.create_out_label") + "\n")
	marker = "  "
	if f.focus == 1 {
		marker = "> "
	}
	b.WriteString(marker + "[" + backupInputView(f.out.value, f.out.cursor, width, f.focus == 1) + "]\n")
	b.WriteString("  " + tuiText("backup.create_out_picker_hint") + "\n")
	if f.err != nil {
		b.WriteString("\n[ERROR] " + cleanErr(f.err))
	}
	return b.String()
}
