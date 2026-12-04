// 本文件实现 necat 的证书签发表单、复核页和异步提交。
package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/hyhdsl/neca/internal/core"
	"github.com/mattn/go-runewidth"
)

// IssueInput 是 TUI 签发表单的输入；空 Days/Platforms 由 core 使用配置默认值。
type IssueInput struct {
	CN         string
	Days       int
	Platforms  []string
	Installers string
	P12Profile string
	GPGSigner  string
	GPGHome    string
	Zip        bool
}

const (
	issueFieldCN = iota
	issueFieldDays
	issueFieldPlatforms
	issueFieldInstallers
	issueFieldP12
	issueFieldGPG
	issueFieldGPGHome
	issueFieldZip
	issueFieldReview
	issueFieldCount
)

type issuePlatformOption struct {
	value string
	label string
}

var issuePlatformOptions = []issuePlatformOption{
	{value: core.PlatformWindows, label: "Windows"},
	{value: core.PlatformLinux, label: "Linux"},
	{value: core.PlatformMacOS, label: "macOS"},
	{value: core.PlatformAndroid, label: "Android"},
	{value: core.PlatformIOS, label: "iOS"},
}

var issueP12Options = []issuePlatformOption{
	{value: "", label: "issue.p12_default"},
	{value: string(core.P12Compat), label: "issue.p12_compat"},
	{value: string(core.P12Modern), label: "issue.p12_modern"},
}

var issueInstallerLabels = []string{"issue.installer_off", "issue.installer_on"}

type issueForm struct {
	cn               string
	days             string
	platforms        []string
	installers       bool
	p12              string
	gpgSigner        string
	gpgHome          string
	zip              bool
	focus            int
	cursor           [9]int
	platformCursor   int
	installersCursor int
	p12Cursor        int
	editing          bool
	editBackup       string
	platformBackup   []string
	installersBackup bool
	p12Backup        string
	err              string
	reissue          bool
	packageMode      bool
	addMode          bool
}

func newIssueForm() *issueForm {
	return &issueForm{}
}

// active 返回当前可文本编辑的字段；平台、安装脚本、P12 和复核行没有文本输入框。
func (f *issueForm) active() *string {
	switch f.focus {
	case issueFieldCN:
		return &f.cn
	case issueFieldDays:
		return &f.days
	case issueFieldGPG:
		return &f.gpgSigner
	case issueFieldGPGHome:
		return &f.gpgHome
	default:
		return nil
	}
}

func (f *issueForm) clampCursor() {
	if f.focus < 0 || f.focus >= len(f.cursor) || f.active() == nil {
		return
	}
	cursor := &f.cursor[f.focus]
	length := len([]rune(*f.active()))
	if *cursor < 0 {
		*cursor = 0
	}
	if *cursor > length {
		*cursor = length
	}
}

func (f *issueForm) insertText(value string) {
	field := f.active()
	if field == nil || f.focus < 0 || f.focus >= len(f.cursor) {
		return
	}
	text := []rune(*field)
	cursor := f.cursor[f.focus]
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(text) {
		cursor = len(text)
	}
	inserted := []rune(value)
	out := make([]rune, 0, len(text)+len(inserted))
	out = append(out, text[:cursor]...)
	out = append(out, inserted...)
	out = append(out, text[cursor:]...)
	*field = string(out)
	f.cursor[f.focus] = cursor + len(inserted)
}

func (f *issueForm) backspace() {
	field := f.active()
	if field == nil || f.focus < 0 || f.focus >= len(f.cursor) {
		return
	}
	text := []rune(*field)
	cursor := f.cursor[f.focus]
	if cursor < 0 || cursor > len(text) || cursor == 0 {
		return
	}
	out := append(text[:cursor-1], text[cursor:]...)
	*field = string(out)
	f.cursor[f.focus] = cursor - 1
}

func (f *issueForm) deleteForward() {
	field := f.active()
	if field == nil || f.focus < 0 || f.focus >= len(f.cursor) {
		return
	}
	text := []rune(*field)
	cursor := f.cursor[f.focus]
	if cursor < 0 || cursor >= len(text) {
		return
	}
	out := append(text[:cursor], text[cursor+1:]...)
	*field = string(out)
}

// beginEdit 进入当前字段的编辑态；文本字段记录原值供 Esc 放弃。
func (f *issueForm) beginEdit() {
	f.err = ""
	f.editing = true
	switch f.focus {
	case issueFieldPlatforms:
		f.platformBackup = append([]string(nil), f.platforms...)
		f.platformCursor = 0
	case issueFieldInstallers:
		f.installersBackup = f.installers
		f.installersCursor = 0
		if f.installers {
			f.installersCursor = 1
		}
	case issueFieldP12:
		f.p12Backup = f.p12
		f.p12Cursor = f.p12Index()
	default:
		if field := f.active(); field != nil {
			f.editBackup = *field
			f.cursor[f.focus] = len([]rune(*field))
		}
	}
}

// finishEdit 结束当前字段编辑；save=false 时回滚该字段到进入编辑前的值。
func (f *issueForm) finishEdit(save bool) {
	if !save {
		switch f.focus {
		case issueFieldPlatforms:
			f.platforms = append([]string(nil), f.platformBackup...)
		case issueFieldInstallers:
			f.installers = f.installersBackup
		case issueFieldP12:
			f.p12 = f.p12Backup
		default:
			if field := f.active(); field != nil {
				*field = f.editBackup
			}
		}
	}
	f.editing = false
	f.editBackup = ""
	f.platformBackup = nil
	f.installersBackup = false
	f.p12Backup = ""
	f.err = ""
}

func (f *issueForm) p12Index() int {
	for i, option := range issueP12Options {
		if option.value == f.p12 {
			return i
		}
	}
	return 0
}

func (f *issueForm) p12Label() string {
	for _, option := range issueP12Options {
		if option.value == f.p12 {
			return option.label
		}
	}
	return issueP12Options[0].label
}

func (f *issueForm) moveChoice(delta int) {
	switch f.focus {
	case issueFieldInstallers:
		f.installersCursor += delta
		if f.installersCursor < 0 {
			f.installersCursor = 0
		}
		if f.installersCursor >= len(issueInstallerLabels) {
			f.installersCursor = len(issueInstallerLabels) - 1
		}
	case issueFieldP12:
		f.p12Cursor += delta
		if f.p12Cursor < 0 {
			f.p12Cursor = 0
		}
		if f.p12Cursor >= len(issueP12Options) {
			f.p12Cursor = len(issueP12Options) - 1
		}
	}
}

func (f *issueForm) selectChoice() {
	switch f.focus {
	case issueFieldInstallers:
		f.installers = f.installersCursor == 1
	case issueFieldP12:
		if f.p12Cursor >= 0 && f.p12Cursor < len(issueP12Options) {
			f.p12 = issueP12Options[f.p12Cursor].value
		}
	}
}

func (f *issueForm) platformChecked(value string) bool {
	for _, item := range f.platforms {
		if item == value {
			return true
		}
	}
	return false
}

// togglePlatform 按选项定义顺序维护平台列表，避免出现重复项。
func (f *issueForm) togglePlatform(value string) {
	selected := make(map[string]bool, len(f.platforms))
	for _, item := range f.platforms {
		selected[item] = true
	}
	if selected[value] {
		delete(selected, value)
	} else {
		selected[value] = true
	}
	f.platforms = f.platforms[:0]
	for _, option := range issuePlatformOptions {
		if selected[option.value] {
			f.platforms = append(f.platforms, option.value)
		}
	}
}

func (f *issueForm) movePlatform(delta int) {
	if len(issuePlatformOptions) == 0 {
		return
	}
	f.platformCursor += delta
	if f.platformCursor < 0 {
		f.platformCursor = 0
	}
	if f.platformCursor >= len(issuePlatformOptions) {
		f.platformCursor = len(issuePlatformOptions) - 1
	}
}

func (f *issueForm) platformSummary() string {
	if len(f.platforms) == 0 {
		return tuiText("issue.configured_default_2")
	}
	labels := make([]string, 0, len(f.platforms))
	for _, option := range issuePlatformOptions {
		if f.platformChecked(option.value) {
			labels = append(labels, option.label)
		}
	}
	return strings.Join(labels, ", ")
}

func (f *issueForm) input() IssueInput {
	days := 0
	if value := strings.TrimSpace(f.days); value != "" {
		if n, err := strconv.Atoi(value); err == nil {
			days = n
		}
	}
	installers := "none"
	if f.installers {
		installers = "all"
	}
	return IssueInput{
		CN:         strings.TrimSpace(f.cn),
		Days:       days,
		Platforms:  append([]string(nil), f.platforms...),
		Installers: installers,
		P12Profile: strings.TrimSpace(f.p12),
		GPGSigner:  strings.TrimSpace(f.gpgSigner),
		GPGHome:    strings.TrimSpace(f.gpgHome),
		Zip:        f.zip,
	}
}

func (f *issueForm) validate() (IssueInput, error) {
	in := f.input()
	if in.CN == "" {
		return in, fmt.Errorf("%s", tuiText("issue.cn_cannot_be_empty"))
	}
	if strings.TrimSpace(f.days) != "" && in.Days <= 0 {
		return in, fmt.Errorf("%s", tuiText("issue.validity_must_be_a_positive_integer"))
	}
	if len(in.Platforms) > 0 {
		if _, err := core.NormalizePlatforms(in.Platforms); err != nil {
			return in, err
		}
	}
	if in.Installers != "" {
		if _, err := core.ParseInstallers(in.Installers); err != nil {
			return in, err
		}
	}
	if in.P12Profile != "" {
		if _, err := core.ParseP12Profile(in.P12Profile); err != nil {
			return in, err
		}
	}
	if in.GPGSigner != "" {
		if _, err := core.NormalizeGPGSigner(in.GPGSigner); err != nil {
			return in, err
		}
	}
	return in, nil
}

func (m Model) handleIssue(key string) (tea.Model, tea.Cmd) {
	if m.issue == nil {
		m.issue = newIssueForm()
	}
	if m.issue.focus < 0 || m.issue.focus >= issueFieldCount {
		m.issue.focus = issueFieldCN
	}
	if m.issue.editing {
		return m.handleIssueEditing(key)
	}
	switch key {
	case "esc":
		m.screen = ScreenHome
		m.issue = nil
	case "f1":
		m.beginAction(actionDiscardIssue)
	case "tab":
		m.moveIssueFocus(1)
	case "shift+tab":
		m.moveIssueFocus(-1)
	case "up", "k":
		m.moveIssueFocus(-1)
	case "down", "j":
		m.moveIssueFocus(1)
	case "enter":
		if (m.issue.reissue || m.issue.packageMode || m.issue.addMode) && m.issue.focus == issueFieldCN {
			return m, nil
		}
		if m.issue.focus == issueFieldReview {
			in, err := m.issue.validate()
			if err != nil {
				m.issue.err = err.Error()
				return m, nil
			}
			m.issue.err = ""
			_ = in
			m.screen = ScreenIssueReview
			return m, nil
		}
		m.issue.beginEdit()
	}
	return m, nil
}

func (m Model) moveIssueFocus(delta int) {
	next := m.issue.focus + delta
	for next < 0 {
		next += issueFieldCount
	}
	next %= issueFieldCount
	if (m.issue.packageMode || m.issue.addMode) && next == issueFieldDays {
		next += delta
		for next < 0 {
			next += issueFieldCount
		}
		next %= issueFieldCount
	}
	for !m.issue.packageMode && (next == issueFieldGPG || next == issueFieldGPGHome) {
		next += delta
		for next < 0 {
			next += issueFieldCount
		}
		next %= issueFieldCount
	}
	if (m.issue.packageMode || m.issue.addMode) && next == issueFieldZip {
		next += delta
		for next < 0 {
			next += issueFieldCount
		}
		next %= issueFieldCount
	}
	m.issue.focus = next
	m.issue.clampCursor()
}

func (m Model) handleIssueEditing(key string) (tea.Model, tea.Cmd) {
	f := m.issue
	switch key {
	case "esc":
		f.finishEdit(false)
	case "f1":
		m.beginAction(actionDiscardIssue)
	case "enter":
		f.finishEdit(true)
	case "space":
		switch f.focus {
		case issueFieldPlatforms:
			if f.platformCursor >= 0 && f.platformCursor < len(issuePlatformOptions) {
				f.togglePlatform(issuePlatformOptions[f.platformCursor].value)
			}
		case issueFieldInstallers, issueFieldP12:
			f.selectChoice()
		case issueFieldZip:
			f.zip = !f.zip
		default:
			f.insertText(" ")
		}
		f.err = ""
	case "up":
		if f.focus == issueFieldPlatforms {
			f.movePlatform(-1)
		} else {
			f.moveChoice(-1)
		}
	case "down":
		if f.focus == issueFieldPlatforms {
			f.movePlatform(1)
		} else {
			f.moveChoice(1)
		}
	case "k":
		if f.focus == issueFieldPlatforms {
			f.movePlatform(-1)
		} else if f.focus == issueFieldInstallers || f.focus == issueFieldP12 {
			f.moveChoice(-1)
		} else {
			f.insertText("k")
			f.err = ""
		}
	case "j":
		if f.focus == issueFieldPlatforms {
			f.movePlatform(1)
		} else if f.focus == issueFieldInstallers || f.focus == issueFieldP12 {
			f.moveChoice(1)
		} else {
			f.insertText("j")
			f.err = ""
		}
	case "left":
		if f.active() != nil && f.cursor[f.focus] > 0 {
			f.cursor[f.focus]--
		}
		f.err = ""
	case "right":
		if f.active() != nil && f.cursor[f.focus] < len([]rune(*f.active())) {
			f.cursor[f.focus]++
		}
		f.err = ""
	case "home":
		if f.active() != nil {
			f.cursor[f.focus] = 0
		}
		f.err = ""
	case "end":
		if f.active() != nil {
			f.cursor[f.focus] = len([]rune(*f.active()))
		}
		f.err = ""
	case "backspace":
		f.backspace()
		f.err = ""
	case "delete":
		f.deleteForward()
		f.err = ""
	default:
		if f.active() != nil && utf8.RuneCountInString(key) == 1 {
			f.insertText(key)
			f.err = ""
		}
	}
	return m, nil
}

func (m Model) handleIssueReview(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.screen = ScreenIssue
	case "f1":
		m.beginAction(actionDiscardIssue)
	case "enter":
		if m.issue == nil {
			m.screen = ScreenHome
			return m, nil
		}
		in, err := m.issue.validate()
		if err != nil {
			m.issue.err = err.Error()
			m.screen = ScreenIssue
			return m, nil
		}
		m.lastAction = actionIssue
		if m.issue.reissue {
			m.lastAction = actionReissue
		}
		if m.issue.packageMode {
			m.lastAction = actionPackage
		}
		if m.issue.addMode {
			m.lastAction = actionPlatformAdd
		}
		m.busy = true
		return m, m.issueCmd(in)
	}
	return m, nil
}

func (m Model) issueCmd(in IssueInput) tea.Cmd {
	service := m.service
	reissue := m.issue != nil && m.issue.reissue
	packageMode := m.issue != nil && m.issue.packageMode
	addMode := m.issue != nil && m.issue.addMode
	return func() tea.Msg {
		action := actionIssue
		if reissue {
			action = actionReissue
		}
		if packageMode {
			action = actionPackage
		}
		if service == nil {
			return actionDoneMsg{action: action, err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		if packageMode {
			result, err := service.Package(context.Background(), in)
			return actionDoneMsg{action: action, result: result, err: err}
		}
		if addMode {
			action = actionPlatformAdd
			result, err := service.AddPlatforms(context.Background(), in)
			return actionDoneMsg{action: action, result: result, err: err}
		}
		if reissue {
			result, err := service.Reissue(context.Background(), in)
			return actionDoneMsg{action: action, result: result, err: err}
		}
		result, err := service.Issue(context.Background(), in)
		return actionDoneMsg{action: action, result: result, err: err}
	}
}

func (m Model) issueView() string {
	var b strings.Builder
	title := tuiText("actions.issue_certificate")
	if m.issue != nil && m.issue.reissue {
		title = tuiText("actions.reissue_certificate")
	}
	if m.issue != nil && m.issue.packageMode {
		title = tuiText("actions.package_certificate")
	}
	if m.issue != nil && m.issue.addMode {
		title = tuiText("actions.platform_add")
	}
	b.WriteString(m.header(title))
	if m.issue == nil {
		m.issue = newIssueForm()
	}
	contentWidth := m.width - 4
	if contentWidth < 24 {
		contentWidth = 24
	}
	const labelWidth = 24
	inputWidth := contentWidth - 2 - labelWidth - 1 - 2
	if inputWidth < 8 {
		inputWidth = 8
	}
	writeField := func(index int, label, value string) {
		marker := " "
		focused := index == m.issue.focus
		if focused {
			marker = ">"
		}
		labelCell := fmt.Sprintf("%s %s", marker, pad(cut(label, labelWidth), labelWidth))
		if focused {
			labelCell = reverseStyle(labelCell)
		}
		box := "[" + m.issue.valueView(value, index, inputWidth) + "]"
		b.WriteString(labelCell + " " + box + "\n")
	}
	writeField(issueFieldCN, "CN", m.issue.cn)
	if !m.issue.packageMode && !m.issue.addMode {
		writeField(issueFieldDays, tuiText("issue.validity"), m.issue.days)
	}
	platformFocused := m.issue.focus == issueFieldPlatforms
	platformMarker := " "
	if platformFocused {
		platformMarker = ">"
	}
	platformLabel := fmt.Sprintf("%s %s", platformMarker, pad(cut(tuiText("issue.platforms_2"), labelWidth), labelWidth))
	if platformFocused {
		platformLabel = reverseStyle(platformLabel)
	}
	if platformFocused && m.issue.editing {
		b.WriteString(platformLabel + "\n")
		for i, option := range issuePlatformOptions {
			check := "[ ]"
			if m.issue.platformChecked(option.value) {
				check = "[*]"
			}
			prefix := "    "
			if i == m.issue.platformCursor {
				prefix = "  > "
			}
			row := prefix + check + " " + option.label
			b.WriteString(selectableRow(row, contentWidth, i == m.issue.platformCursor) + "\n")
		}
		b.WriteString(tuiText("issue.using_the_configured_default_when_empty"))
	} else {
		box := "[" + pad(cut(m.issue.platformSummary(), inputWidth), inputWidth) + "]"
		b.WriteString(platformLabel + " " + box + "\n")
	}
	installerFocused := m.issue.focus == issueFieldInstallers
	installerMarker := " "
	if installerFocused {
		installerMarker = ">"
	}
	installerLabel := fmt.Sprintf("%s %s", installerMarker, pad(cut(tuiText("issue.install_scripts"), labelWidth), labelWidth))
	if installerFocused {
		installerLabel = reverseStyle(installerLabel)
	}
	if installerFocused && m.issue.editing {
		b.WriteString(installerLabel + "\n")
		for i, label := range issueInstallerLabels {
			check := "( )"
			if i == m.issue.installersCursor {
				check = "(*)"
			}
			prefix := "    "
			if i == m.issue.installersCursor {
				prefix = "  > "
			}
			b.WriteString(selectableRow(prefix+check+" "+tuiText(label), contentWidth, i == m.issue.installersCursor) + "\n")
		}
	} else {
		value := tuiText("common.no")
		if m.issue.installers {
			value = tuiText("common.yes")
		}
		box := "[" + pad(cut(value, inputWidth), inputWidth) + "]"
		b.WriteString(installerLabel + " " + box + "\n")
	}
	p12Focused := m.issue.focus == issueFieldP12
	p12Marker := " "
	if p12Focused {
		p12Marker = ">"
	}
	p12Label := fmt.Sprintf("%s %s", p12Marker, pad(cut(tuiText("issue.p12_profile"), labelWidth), labelWidth))
	if p12Focused {
		p12Label = reverseStyle(p12Label)
	}
	if p12Focused && m.issue.editing {
		b.WriteString(p12Label + "\n")
		for i, option := range issueP12Options {
			check := "( )"
			if i == m.issue.p12Cursor {
				check = "(*)"
			}
			prefix := "    "
			if i == m.issue.p12Cursor {
				prefix = "  > "
			}
			b.WriteString(selectableRow(prefix+check+" "+tuiText(option.label), contentWidth, i == m.issue.p12Cursor) + "\n")
		}
	} else {
		box := "[" + pad(cut(tuiText(m.issue.p12Label()), inputWidth), inputWidth) + "]"
		b.WriteString(p12Label + " " + box + "\n")
	}
	if m.issue.packageMode {
		writeField(issueFieldGPG, tuiText("issue.gpg_signer"), m.issue.gpgSigner)
		writeField(issueFieldGPGHome, tuiText("issue.gpg_home"), m.issue.gpgHome)
	}
	if !m.issue.packageMode && !m.issue.addMode {
		zipValue := tuiText("common.no")
		if m.issue.zip {
			zipValue = tuiText("common.yes")
		}
		writeField(issueFieldZip, tuiText("issue.zip"), zipValue)
	}
	reviewMarker := " "
	if m.issue.focus == issueFieldReview {
		reviewMarker = ">"
	}
	reviewLabel := fmt.Sprintf("%s %s", reviewMarker, pad(cut(tuiText("issue.review_submit"), labelWidth), labelWidth))
	if m.issue.focus == issueFieldReview {
		reviewLabel = reverseStyle(reviewLabel)
	}
	b.WriteString(reviewLabel + " [Enter]\n")
	if m.issue.err != "" {
		b.WriteString("\n")
		b.WriteString(strings.Join(eventLines("[ERROR] "+clean(m.issue.err), contentWidth), "\n"))
		b.WriteString("\n")
	}
	return b.String()
}

// valueView 渲染单行输入框内部；只在编辑态中显示插入光标。
func (f *issueForm) valueView(value string, index, width int) string {
	if width < 1 {
		return ""
	}
	value = clean(value)
	if index != f.focus || !f.editing {
		return pad(cut(value, width), width)
	}
	runes := []rune(value)
	cursor := f.cursor[index]
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(runes) {
		cursor = len(runes)
	}
	start := 0
	for start < cursor {
		prefix := string(runes[start:cursor])
		prefixWidth := runewidth.StringWidth(prefix)
		if start > 0 {
			prefixWidth++
		}
		if prefixWidth <= width-1 {
			break
		}
		start++
	}
	var out strings.Builder
	used := 0
	if start > 0 && width > 2 {
		out.WriteRune('…')
		used++
	}
	for i := start; i < cursor && used < width-1; i++ {
		w := runewidth.RuneWidth(runes[i])
		if used+w > width-1 {
			break
		}
		out.WriteRune(runes[i])
		used += w
	}
	if used < width {
		out.WriteRune('▌')
		used++
	}
	for i := cursor; i < len(runes) && used < width; i++ {
		w := runewidth.RuneWidth(runes[i])
		if used+w > width {
			break
		}
		out.WriteRune(runes[i])
		used += w
	}
	if used < width {
		out.WriteString(strings.Repeat(" ", width-used))
	}
	return out.String()
}

func (m Model) issueReviewView() string {
	var b strings.Builder
	if m.issue != nil && m.issue.packageMode {
		b.WriteString(tuiText("issue.package_review"))
	} else if m.issue != nil && m.issue.addMode {
		b.WriteString(tuiText("issue.platform_add_review"))
	} else if m.issue != nil && m.issue.reissue {
		b.WriteString(tuiText("issue.reissue_review"))
	} else {
		b.WriteString(tuiText("issue.issue_review"))
	}
	in := m.issue.input()
	fmt.Fprintf(&b, "CN:        %s\n", clean(in.CN))
	if !m.issue.packageMode && !m.issue.addMode {
		if in.Days > 0 {
			fmt.Fprintf(&b, tuiText("issue.validity_days"), in.Days)
		} else {
			b.WriteString(tuiText("issue.validity_configured_default"))
		}
	}
	if len(in.Platforms) > 0 {
		fmt.Fprintf(&b, tuiText("issue.platforms"), clean(strings.Join(in.Platforms, ", ")))
	} else {
		b.WriteString(tuiText("issue.platforms_configured_default"))
	}
	if in.Installers == "all" {
		b.WriteString(tuiText("issue.install_scripts_yes"))
	} else {
		b.WriteString(tuiText("issue.install_scripts_no"))
	}
	p12 := tuiText("issue.configured_default")
	for _, option := range issueP12Options {
		if option.value == in.P12Profile {
			p12 = tuiText(option.label)
			break
		}
	}
	fmt.Fprintf(&b, "P12:       %s\n", clean(p12))
	if in.Zip {
		b.WriteString(tuiText("issue.zip_review"))
	}
	if in.GPGSigner != "" {
		fmt.Fprintf(&b, "GPG:       %s\n", clean(in.GPGSigner))
		if in.GPGHome != "" {
			fmt.Fprintf(&b, "GPG home:  %s\n", clean(in.GPGHome))
		}
	}
	return b.String()
}
