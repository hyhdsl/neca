// 本文件实现 necat 的证书清单 CSV 导出页。
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/hyhdsl/neca/internal/core"
)

type exportForm struct {
	kind       core.ExportKind
	out        backupLineInput
	recipients backupLineInput
	home       backupLineInput
	focus      int
	err        string
}

func newExportForm() *exportForm {
	return &exportForm{kind: core.ExportIssued}
}

func (f *exportForm) active() *backupLineInput {
	switch f.focus {
	case 1:
		return &f.out
	case 2:
		return &f.recipients
	case 3:
		return &f.home
	default:
		return nil
	}
}

func (f *exportForm) focusLabel() string {
	switch f.focus {
	case 0:
		return "kind"
	case 1:
		return "out"
	case 2:
		return "recipients"
	case 3:
		return "home"
	default:
		return ""
	}
}

type exportDoneMsg struct {
	result *core.ExportResult
	err    error
}

func exportCmd(service Service, kind core.ExportKind, out string, recipients []string, home string) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return exportDoneMsg{err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		result, err := service.ExportCerts(context.Background(), kind, out, recipients, home)
		return exportDoneMsg{result: result, err: err}
	}
}

func recipientsFromInput(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' })
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if value := strings.TrimSpace(part); value != "" {
			out = append(out, value)
		}
	}
	return out
}

func (m Model) handleExport(key string) (tea.Model, tea.Cmd) {
	if m.exportBusy {
		return m, nil
	}
	if m.exportForm == nil {
		m.exportForm = newExportForm()
	}
	f := m.exportForm
	switch key {
	case "esc":
		m.screen = ScreenMaintenance
	case "f1":
		m.nav = true
		m.navIndex = 0
	case "tab", "down":
		f.focus = (f.focus + 1) % 4
	case "shift+tab", "up":
		f.focus = (f.focus + 3) % 4
	case "left", "right", "space":
		if f.focus == 0 {
			if f.kind == core.ExportIssued {
				f.kind = core.ExportRevoked
			} else {
				f.kind = core.ExportIssued
			}
		} else if f.active() != nil {
			f.active().handleEditKey(key)
		}
	case "enter":
		recipients := recipientsFromInput(f.recipients.value)
		if len(recipients) > 0 && strings.TrimSpace(f.out.value) != "" && !strings.HasSuffix(strings.ToLower(strings.TrimSpace(f.out.value)), ".gpg") {
			f.err = tuiText("export.encrypted_path_requires_gpg")
			return m, nil
		}
		m.exportBusy = true
		m.exportNotice = ""
		m.exportErr = nil
		return m, exportCmd(m.service, f.kind, strings.TrimSpace(f.out.value), recipients, strings.TrimSpace(f.home.value))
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

func (m Model) exportView() string {
	var b strings.Builder
	b.WriteString(m.header(tuiText("export.title")))
	if m.exportForm == nil {
		m.exportForm = newExportForm()
	}
	f := m.exportForm
	kind := tuiText("export.kind_issued")
	if f.kind == core.ExportRevoked {
		kind = tuiText("export.kind_revoked")
	}
	width := m.width - 4
	if width < 30 {
		width = 30
	}
	line := func(index int, label, value string) {
		marker := " "
		if f.focus == index {
			marker = ">"
		}
		fmt.Fprintf(&b, "%s %-18s %s\n", marker, label, value)
	}
	line(0, tuiText("export.kind"), kind)
	line(1, tuiText("export.out"), backupInputView(f.out.value, f.out.cursor, width-24, f.focus == 1))
	line(2, tuiText("export.recipients"), backupInputView(f.recipients.value, f.recipients.cursor, width-24, f.focus == 2))
	line(3, tuiText("export.gpg_home"), backupInputView(f.home.value, f.home.cursor, width-24, f.focus == 3))
	b.WriteString("\n")
	b.WriteString(tuiText("export.note"))
	if f.err != "" {
		b.WriteString("[ERROR] " + clean(f.err) + "\n")
	}
	if m.exportBusy {
		b.WriteString(tuiText("export.busy"))
	} else if m.exportErr != nil {
		b.WriteString("[ERROR] " + clean(m.exportErr.Error()) + "\n")
	} else if m.exportNotice != "" {
		b.WriteString(m.exportNotice)
	}
	return b.String()
}
