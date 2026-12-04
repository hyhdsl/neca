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
	dir       backupLineInput
	name      backupLineInput
	focus     int
	err       error
}

func newBackupCreateForm() *backupCreateForm {
	return &backupCreateForm{}
}

func (f *backupCreateForm) active() *backupLineInput {
	switch f.focus {
	case 0:
		return &f.recipient
	case 1:
		return &f.dir
	default:
		return &f.name
	}
}

func (f *backupCreateForm) validate() error {
	if strings.TrimSpace(f.recipient.value) == "" {
		return fmt.Errorf("%s", tuiText("backup.create_recipient_required"))
	}
	if _, err := core.NormalizeGPGRecipients([]string{f.recipient.value}); err != nil {
		return err
	}
	dir := strings.TrimSpace(f.dir.value)
	if dir == "" {
		return fmt.Errorf("%s", tuiText("backup.create_dir_required"))
	}
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("%s", tuiText("backup.create_dir_required"))
	}
	name := strings.TrimSpace(f.name.value)
	if name == "" {
		return fmt.Errorf("%s", tuiText("backup.create_name_required"))
	}
	if name != filepath.Base(name) || name == "." || name == ".." {
		return fmt.Errorf("%s", tuiText("backup.create_name_invalid"))
	}
	return nil
}

// outputPath 组合目录和文件名；core 仍负责路径、覆盖和 GPG 校验。
func (f *backupCreateForm) outputPath() string {
	return filepath.Join(strings.TrimSpace(f.dir.value), strings.TrimSpace(f.name.value))
}

// defaultBackupFilename 生成带时间戳的默认加密备份文件名。
func defaultBackupFilename() string {
	return "neca-backup-" + time.Now().Format("20060102-150405") + ".tar.gz.gpg"
}

// defaultBackupOutput 用于测试和内部组合；TUI 表单把目录和文件名分开保存。
func defaultBackupOutput(dir string) string {
	return filepath.Join(dir, defaultBackupFilename())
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
		f.focus = (f.focus + 1) % 3
		return m, nil
	case "shift+tab", "up":
		f.focus = (f.focus + 2) % 3
		return m, nil
	case "ctrl+o":
		return m.openBackupCreatePicker()
	case "enter":
		if f.focus < 2 {
			f.focus++
			return m, nil
		}
		if err := f.validate(); err != nil {
			f.err = err
			return m, nil
		}
		f.err = nil
		m.pendingBackupRecipient = strings.TrimSpace(f.recipient.value)
		m.pendingBackupOut = f.outputPath()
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
	wrapWidth := m.width - 4
	if wrapWidth < 20 {
		wrapWidth = 20
	}
	f := m.backupCreate
	if f == nil {
		writeBackupWrapped(&b, tuiText("backup.create_hint"), wrapWidth)
		return b.String()
	}
	width := m.width - 12
	if width < 20 {
		width = 20
	}
	writeBackupWrapped(&b, tuiText("backup.create_hint"), wrapWidth)
	writeBackupWrapped(&b, tuiText("backup.create_recipient_label"), wrapWidth)
	marker := "  "
	if f.focus == 0 {
		marker = "> "
	}
	b.WriteString(marker + "[" + backupInputView(f.recipient.value, f.recipient.cursor, width, f.focus == 0) + "]\n\n")
	writeBackupWrapped(&b, tuiText("backup.create_dir_label"), wrapWidth)
	marker = "  "
	if f.focus == 1 {
		marker = "> "
	}
	b.WriteString(marker + "[" + backupInputView(f.dir.value, f.dir.cursor, width, f.focus == 1) + "]\n")
	writeBackupWrapped(&b, "  "+tuiText("backup.create_out_picker_hint"), wrapWidth)
	writeBackupWrapped(&b, tuiText("backup.create_name_label"), wrapWidth)
	marker = "  "
	if f.focus == 2 {
		marker = "> "
	}
	b.WriteString(marker + "[" + backupInputView(f.name.value, f.name.cursor, width, f.focus == 2) + "]\n")
	if f.err != nil {
		b.WriteString("\n")
		writeBackupWrapped(&b, "[ERROR] "+cleanErr(f.err), wrapWidth)
	}
	return b.String()
}
