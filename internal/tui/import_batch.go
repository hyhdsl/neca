// 本文件实现 necat 的目录批量导入：先 dry-run 预览，再确认执行。
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/hyhdsl/neca/internal/core"
)

type importBatchForm struct {
	dir          backupLineInput
	passwordDir  backupLineInput
	allowExpired bool
	focus        int
	err          string
}

func newImportBatchForm() *importBatchForm {
	return &importBatchForm{}
}

func (f *importBatchForm) active() *backupLineInput {
	switch f.focus {
	case 0:
		return &f.dir
	case 1:
		return &f.passwordDir
	default:
		return nil
	}
}

func (f *importBatchForm) options(dryRun bool) core.BatchOptions {
	return core.BatchOptions{
		Dir:         strings.TrimSpace(f.dir.value),
		PasswordDir: strings.TrimSpace(f.passwordDir.value),
		Defaults:    core.BatchDefaults{AllowExpired: f.allowExpired},
		DryRun:      dryRun,
	}
}

type importBatchDoneMsg struct {
	result *core.BatchImportResult
	dryRun bool
	err    error
}

func importBatchCmd(service Service, opts core.BatchOptions) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return importBatchDoneMsg{dryRun: opts.DryRun, err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		result, err := service.ImportBatch(context.Background(), opts)
		return importBatchDoneMsg{result: result, dryRun: opts.DryRun, err: err}
	}
}

func (m Model) handleImportBatch(key string) (tea.Model, tea.Cmd) {
	if m.importBusy {
		return m, nil
	}
	if m.importBatchForm == nil {
		m.importBatchForm = newImportBatchForm()
	}
	f := m.importBatchForm
	switch key {
	case "esc":
		m.screen = ScreenMaintenance
	case "f1":
		m.nav = true
		m.navIndex = 0
	case "tab", "down":
		f.focus = (f.focus + 1) % 3
	case "shift+tab", "up":
		f.focus = (f.focus + 2) % 3
	case "left", "right", "space":
		if f.focus == 2 {
			f.allowExpired = !f.allowExpired
		} else if f.active() != nil {
			f.active().handleEditKey(key)
		}
	case "enter":
		if strings.TrimSpace(f.dir.value) == "" {
			f.err = tuiText("import.batch_dir_required")
			return m, nil
		}
		m.importBusy = true
		m.importErr = nil
		m.importNotice = ""
		return m, importBatchCmd(m.service, f.options(true))
	case "ctrl+u":
		if f.active() != nil {
			f.active().value = ""
			f.active().cursor = 0
		}
	default:
		if f.active() != nil {
			f.active().handleEditKey(key)
		}
	}
	return m, nil
}

func (m Model) handleImportBatchReview(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.screen = ScreenImportBatch
	case "f1":
		m.nav = true
		m.navIndex = 0
	case "enter":
		if m.importBatchForm == nil {
			m.screen = ScreenImportBatch
			return m, nil
		}
		m.importBusy = true
		m.importErr = nil
		return m, importBatchCmd(m.service, m.importBatchForm.options(false))
	}
	return m, nil
}

func (m Model) importBatchView() string {
	var b strings.Builder
	b.WriteString(m.header(tuiText("import.batch_title")))
	if m.importBatchForm == nil {
		m.importBatchForm = newImportBatchForm()
	}
	f := m.importBatchForm
	line := func(index int, label string, input *backupLineInput) {
		marker := " "
		if f.focus == index {
			marker = ">"
		}
		value := ""
		if input != nil {
			value = backupInputView(input.value, input.cursor, m.width-34, f.focus == index)
		}
		fmt.Fprintf(&b, "%s %-18s %s\n", marker, label, value)
	}
	line(0, tuiText("import.batch_dir"), &f.dir)
	line(1, tuiText("import.batch_password_dir"), &f.passwordDir)
	marker := " "
	if f.focus == 2 {
		marker = ">"
	}
	allow := tuiText("common.no")
	if f.allowExpired {
		allow = tuiText("common.yes")
	}
	fmt.Fprintf(&b, "%s %-18s %s\n\n", marker, tuiText("import.allow_expired"), allow)
	b.WriteString(tuiText("import.batch_note"))
	if f.err != "" {
		b.WriteString("[ERROR] " + clean(f.err) + "\n")
	}
	if m.importBusy {
		b.WriteString(tuiText("import.busy"))
	} else if m.importErr != nil {
		b.WriteString("[ERROR] " + clean(m.importErr.Error()) + "\n")
	} else if m.importNotice != "" {
		b.WriteString(m.importNotice)
	}
	return b.String()
}

func (m Model) importBatchReviewView() string {
	var b strings.Builder
	b.WriteString(m.header(tuiText("import.batch_review_title")))
	r := m.importBatchResult
	if r == nil {
		b.WriteString(tuiText("import.validation_missing"))
		return b.String()
	}
	for _, entry := range r.Entries {
		prefix := "[INFO]"
		switch entry.Status {
		case "imported":
			prefix = "[INFO]"
		case "validated":
			prefix = "[INFO]"
		default:
			prefix = "[ERROR]"
		}
		fmt.Fprintf(&b, "%s %s: %s %s\n", prefix, clean(entry.CN), clean(entry.Status), clean(entry.Error))
	}
	fmt.Fprintf(&b, "\n%s%d/%d\n", tuiText("import.batch_summary"), r.Succeeded, r.Succeeded+r.Failed)
	b.WriteString(tuiText("import.batch_review_note"))
	return b.String()
}
