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
}

type issueForm struct {
	cn         string
	days       string
	platforms  string
	installers string
	p12        string
	focus      int
	cursor     [5]int
	err        string
}

func newIssueForm() *issueForm {
	return &issueForm{}
}

func (f *issueForm) active() *string {
	switch f.focus {
	case 0:
		return &f.cn
	case 1:
		return &f.days
	case 2:
		return &f.platforms
	case 3:
		return &f.installers
	default:
		return &f.p12
	}
}

func (f *issueForm) clampCursor() {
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
	text := []rune(*f.active())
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
	*f.active() = string(out)
	f.cursor[f.focus] = cursor + len(inserted)
}

func (f *issueForm) backspace() {
	text := []rune(*f.active())
	cursor := f.cursor[f.focus]
	if cursor < 0 || cursor > len(text) || cursor == 0 {
		return
	}
	out := append(text[:cursor-1], text[cursor:]...)
	*f.active() = string(out)
	f.cursor[f.focus] = cursor - 1
}

func (f *issueForm) deleteForward() {
	text := []rune(*f.active())
	cursor := f.cursor[f.focus]
	if cursor < 0 || cursor >= len(text) {
		return
	}
	out := append(text[:cursor], text[cursor+1:]...)
	*f.active() = string(out)
}

func (f *issueForm) input() IssueInput {
	days := 0
	if value := strings.TrimSpace(f.days); value != "" {
		if n, err := strconv.Atoi(value); err == nil {
			days = n
		}
	}
	return IssueInput{
		CN:         strings.TrimSpace(f.cn),
		Days:       days,
		Platforms:  splitPlatforms(f.platforms),
		Installers: strings.TrimSpace(f.installers),
		P12Profile: strings.TrimSpace(f.p12),
	}
}

func (f *issueForm) validate() (IssueInput, error) {
	in := f.input()
	if in.CN == "" {
		return in, fmt.Errorf("CN 不能为空")
	}
	if strings.TrimSpace(f.days) != "" && in.Days <= 0 {
		return in, fmt.Errorf("有效期必须是正整数")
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
	return in, nil
}

func splitPlatforms(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if value := strings.TrimSpace(part); value != "" {
			out = append(out, value)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (m Model) handleIssue(key string) (tea.Model, tea.Cmd) {
	if m.issue == nil {
		m.issue = newIssueForm()
	}
	switch key {
	case "esc":
		m.screen = ScreenHome
		m.issue = nil
	case "tab":
		m.issue.focus = (m.issue.focus + 1) % 5
		m.issue.clampCursor()
	case "shift+tab":
		m.issue.focus = (m.issue.focus + 4) % 5
		m.issue.clampCursor()
	case "f1":
		m.pending = actionDiscardIssue
	case "enter":
		in, err := m.issue.validate()
		if err != nil {
			m.issue.err = err.Error()
			return m, nil
		}
		m.issue.err = ""
		_ = in
		m.screen = ScreenIssueReview
	case "left":
		if m.issue.cursor[m.issue.focus] > 0 {
			m.issue.cursor[m.issue.focus]--
		}
		m.issue.err = ""
	case "right":
		if m.issue.cursor[m.issue.focus] < len([]rune(*m.issue.active())) {
			m.issue.cursor[m.issue.focus]++
		}
		m.issue.err = ""
	case "home":
		m.issue.cursor[m.issue.focus] = 0
		m.issue.err = ""
	case "end":
		m.issue.cursor[m.issue.focus] = len([]rune(*m.issue.active()))
		m.issue.err = ""
	case "backspace":
		m.issue.backspace()
		m.issue.err = ""
	case "delete":
		m.issue.deleteForward()
		m.issue.err = ""
	case "space":
		m.issue.insertText(" ")
		m.issue.err = ""
	default:
		if utf8.RuneCountInString(key) == 1 {
			m.issue.insertText(key)
			m.issue.err = ""
		}
	}
	return m, nil
}

func (m Model) handleIssueReview(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.screen = ScreenIssue
	case "f1":
		m.pending = actionDiscardIssue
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
		m.busy = true
		return m, m.issueCmd(in)
	}
	return m, nil
}

func (m Model) issueCmd(in IssueInput) tea.Cmd {
	service := m.service
	return func() tea.Msg {
		if service == nil {
			return actionDoneMsg{action: actionIssue, err: fmt.Errorf("TUI 服务未初始化")}
		}
		result, err := service.Issue(context.Background(), in)
		return actionDoneMsg{action: actionIssue, result: result, err: err}
	}
}

func (m Model) issueView() string {
	var b strings.Builder
	b.WriteString(m.header("签发证书"))
	if m.issue == nil {
		m.issue = newIssueForm()
	}
	fields := []struct {
		label string
		value string
	}{
		{"CN", m.issue.cn},
		{"有效期（天，可选）", m.issue.days},
		{"平台（逗号分隔，可选）", m.issue.platforms},
		{"安装脚本（可选）", m.issue.installers},
		{"P12（compat/modern，可选）", m.issue.p12},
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
	for i, field := range fields {
		marker := " "
		focused := i == m.issue.focus
		if focused {
			marker = ">"
		}
		labelCell := fmt.Sprintf("%s %s", marker, pad(cut(field.label, labelWidth), labelWidth))
		if focused {
			labelCell = reverseStyle(labelCell)
		}
		box := "[" + m.issue.valueView(field.value, i, inputWidth) + "]"
		b.WriteString(labelCell + " " + box + "\n")
	}
	if m.issue.err != "" {
		b.WriteString("\n[ERR] " + clean(m.issue.err) + "\n")
	}
	b.WriteString("\n空字段使用现有配置默认值。\n")
	return b.String()
}

// valueView 渲染单行输入框内部；只在聚焦字段中显示插入光标。
func (f *issueForm) valueView(value string, index, width int) string {
	if width < 1 {
		return ""
	}
	value = clean(value)
	if index != f.focus {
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
	b.WriteString("签发复核\n\n")
	in := m.issue.input()
	fmt.Fprintf(&b, "CN:        %s\n", clean(in.CN))
	if in.Days > 0 {
		fmt.Fprintf(&b, "有效期:    %d 天\n", in.Days)
	} else {
		b.WriteString("有效期:    配置默认\n")
	}
	if len(in.Platforms) > 0 {
		fmt.Fprintf(&b, "平台:      %s\n", clean(strings.Join(in.Platforms, ", ")))
	} else {
		b.WriteString("平台:      配置默认\n")
	}
	if in.Installers != "" {
		fmt.Fprintf(&b, "安装脚本:  %s\n", clean(in.Installers))
	} else {
		b.WriteString("安装脚本:  配置默认\n")
	}
	if in.P12Profile != "" {
		fmt.Fprintf(&b, "P12:       %s\n", clean(in.P12Profile))
	} else {
		b.WriteString("P12:       配置默认\n")
	}
	return b.String()
}
