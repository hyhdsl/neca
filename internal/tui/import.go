// 本文件实现 necat 的单证书导入表单、只读校验和确认导入。
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/hyhdsl/neca/internal/core"
)

type importForm struct {
	cn           backupLineInput
	p12          backupLineInput
	passwordFile backupLineInput
	cert         backupLineInput
	key          backupLineInput
	keyPassword  backupLineInput
	platforms    backupLineInput
	p12Profile   backupLineInput
	useP12       bool
	allowExpired bool
	zip          bool
	installers   bool
	focus        int
	err          string
}

func newImportForm() *importForm {
	return &importForm{useP12: true}
}

func (f *importForm) active() *backupLineInput {
	switch f.focus {
	case 0:
		return &f.cn
	case 2:
		return &f.p12
	case 3:
		return &f.passwordFile
	case 4:
		return &f.cert
	case 5:
		return &f.key
	case 6:
		return &f.keyPassword
	case 9:
		return &f.platforms
	case 11:
		return &f.p12Profile
	default:
		return nil
	}
}

func (f *importForm) request() (core.ImportRequest, error) {
	req := core.ImportRequest{CN: strings.TrimSpace(f.cn.value), AllowExpired: f.allowExpired}
	if raw := strings.TrimSpace(f.platforms.value); raw != "" {
		parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' || r == ' ' })
		platforms, err := core.NormalizePlatforms(parts)
		if err != nil {
			return req, err
		}
		req.Platforms = platforms
	}
	installers, err := core.ParseInstallers("none")
	if f.installers {
		installers, err = core.ParseInstallers("all")
	}
	if err != nil {
		return req, err
	}
	req.Installers = installers
	if raw := strings.TrimSpace(f.p12Profile.value); raw != "" {
		profile, err := core.ParseP12Profile(raw)
		if err != nil {
			return req, err
		}
		req.P12Profile = profile
	}
	if f.useP12 {
		req.P12Path = strings.TrimSpace(f.p12.value)
		req.PasswordFile = strings.TrimSpace(f.passwordFile.value)
	} else {
		req.CertPath = strings.TrimSpace(f.cert.value)
		req.KeyPath = strings.TrimSpace(f.key.value)
		req.KeyPasswordFile = strings.TrimSpace(f.keyPassword.value)
	}
	return req, nil
}

type importValidatedMsg struct {
	validation *core.ImportValidation
	err        error
}

type importDoneMsg struct {
	result *core.ImportResult
	err    error
}

func validateImportCmd(service Service, req core.ImportRequest) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return importValidatedMsg{err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		validation, err := service.ValidateImport(context.Background(), req)
		return importValidatedMsg{validation: validation, err: err}
	}
}

func importCertificateCmd(service Service, req core.ImportRequest, zip bool) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return importDoneMsg{err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		result, err := service.ImportCertificate(context.Background(), req, zip)
		return importDoneMsg{result: result, err: err}
	}
}

func (m Model) handleImport(key string) (tea.Model, tea.Cmd) {
	if m.importBusy {
		return m, nil
	}
	if m.importForm == nil {
		m.importForm = newImportForm()
	}
	f := m.importForm
	switch key {
	case "esc":
		m.screen = ScreenMaintenance
	case "f1":
		m.nav = true
		m.navIndex = 0
	case "tab", "down":
		f.focus = (f.focus + 1) % 12
	case "shift+tab", "up":
		f.focus = (f.focus + 11) % 12
	case "left", "right", "space":
		if f.focus == 1 {
			f.useP12 = !f.useP12
		} else if f.focus == 7 {
			f.allowExpired = !f.allowExpired
		} else if f.focus == 8 {
			f.zip = !f.zip
		} else if f.focus == 10 {
			f.installers = !f.installers
		} else if f.active() != nil {
			f.active().handleEditKey(key)
		}
	case "enter":
		req, reqErr := f.request()
		if reqErr != nil {
			f.err = reqErr.Error()
			return m, nil
		}
		if req.CN == "" {
			f.err = tuiText("import.cn_required")
			return m, nil
		}
		m.importBusy = true
		m.importErr = nil
		m.importNotice = ""
		return m, validateImportCmd(m.service, req)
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

func (m Model) handleImportReview(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.screen = ScreenImport
	case "f1":
		m.nav = true
		m.navIndex = 0
	case "enter":
		if m.importForm == nil || m.importValidation == nil {
			m.screen = ScreenImport
			return m, nil
		}
		if m.importValidation.Expired && !m.importForm.allowExpired {
			m.importErr = fmt.Errorf("%s", tuiText("import.expired_requires_allow"))
			m.screen = ScreenImport
			return m, nil
		}
		req, err := m.importForm.request()
		if err != nil {
			m.importErr = err
			m.screen = ScreenImport
			return m, nil
		}
		m.importBusy = true
		m.importErr = nil
		return m, importCertificateCmd(m.service, req, m.importForm.zip)
	}
	return m, nil
}

func (m Model) importView() string {
	var b strings.Builder
	b.WriteString(m.header(tuiText("import.title")))
	if m.importForm == nil {
		m.importForm = newImportForm()
	}
	f := m.importForm
	line := func(index int, label string, input *backupLineInput, helper string) {
		marker := " "
		if f.focus == index {
			marker = ">"
		}
		value := ""
		if input != nil {
			value = backupInputView(input.value, input.cursor, m.width-34, f.focus == index)
		}
		fmt.Fprintf(&b, "%s %-18s %s %s\n", marker, label, value, helper)
	}
	line(0, tuiText("import.cn"), &f.cn, "")
	mode := tuiText("import.mode_p12")
	if !f.useP12 {
		mode = tuiText("import.mode_pem")
	}
	marker := " "
	if f.focus == 1 {
		marker = ">"
	}
	fmt.Fprintf(&b, "%s %-18s %s\n", marker, tuiText("import.mode"), mode)
	if f.useP12 {
		line(2, tuiText("import.p12"), &f.p12, "")
		line(3, tuiText("import.password_file"), &f.passwordFile, "")
	} else {
		line(4, tuiText("import.cert"), &f.cert, "")
		line(5, tuiText("import.key"), &f.key, "")
		line(6, tuiText("import.key_password_file"), &f.keyPassword, "")
	}
	marker = " "
	if f.focus == 7 {
		marker = ">"
	}
	allow := tuiText("common.no")
	if f.allowExpired {
		allow = tuiText("common.yes")
	}
	fmt.Fprintf(&b, "%s %-18s %s\n", marker, tuiText("import.allow_expired"), allow)
	zipMarker := " "
	if f.focus == 8 {
		zipMarker = ">"
	}
	zipValue := tuiText("common.no")
	if f.zip {
		zipValue = tuiText("common.yes")
	}
	fmt.Fprintf(&b, "%s %-18s %s\n", zipMarker, tuiText("issue.zip"), zipValue)
	line(9, tuiText("import.platforms"), &f.platforms, "")
	installerMarker := " "
	if f.focus == 10 {
		installerMarker = ">"
	}
	installerValue := tuiText("common.no")
	if f.installers {
		installerValue = tuiText("common.yes")
	}
	fmt.Fprintf(&b, "%s %-18s %s\n", installerMarker, tuiText("import.installers"), installerValue)
	line(11, tuiText("import.p12_profile"), &f.p12Profile, "")
	b.WriteString("\n" + tuiText("import.note"))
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

func (m Model) importReviewView() string {
	var b strings.Builder
	b.WriteString(m.header(tuiText("import.review_title")))
	v := m.importValidation
	if v == nil {
		b.WriteString(tuiText("import.validation_missing"))
		return b.String()
	}
	fmt.Fprintf(&b, "%s%s\n", tuiText("import.review_cn"), clean(v.CN))
	fmt.Fprintf(&b, "%s%s\n", tuiText("import.review_serial"), clean(v.Serial))
	fmt.Fprintf(&b, "%s%s\n", tuiText("import.review_source"), clean(string(v.Source)))
	fmt.Fprintf(&b, "%s%s\n", tuiText("import.review_not_before"), v.NotBefore)
	fmt.Fprintf(&b, "%s%s\n", tuiText("import.review_expires"), v.Expires)
	if v.Expired {
		b.WriteString("[WARN] " + tuiText("import.expired_warning") + "\n")
	}
	b.WriteString("\n" + tuiText("import.review_note"))
	return b.String()
}
