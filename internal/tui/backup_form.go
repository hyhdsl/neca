// 本文件实现备份创建/恢复共用的单行输入框与光标渲染。
package tui

import (
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
)

type backupLineInput struct {
	value  string
	cursor int
}

func (l *backupLineInput) runes() []rune {
	return []rune(l.value)
}

func (l *backupLineInput) clamp() {
	runes := []rune(l.value)
	if l.cursor < 0 {
		l.cursor = 0
	}
	if l.cursor > len(runes) {
		l.cursor = len(runes)
	}
}

func (l *backupLineInput) insertText(text string) {
	l.clamp()
	runes := []rune(l.value)
	inserted := []rune(text)
	out := make([]rune, 0, len(runes)+len(inserted))
	out = append(out, runes[:l.cursor]...)
	out = append(out, inserted...)
	out = append(out, runes[l.cursor:]...)
	l.value = string(out)
	l.cursor += len(inserted)
}

func (l *backupLineInput) backspace() {
	l.clamp()
	if l.cursor == 0 {
		return
	}
	runes := []rune(l.value)
	l.value = string(append(runes[:l.cursor-1], runes[l.cursor:]...))
	l.cursor--
}

func (l *backupLineInput) deleteForward() {
	l.clamp()
	runes := []rune(l.value)
	if l.cursor >= len(runes) {
		return
	}
	l.value = string(append(runes[:l.cursor], runes[l.cursor+1:]...))
}

// handleEditKey 处理单行编辑键；未识别的功能键返回 false。
func (l *backupLineInput) handleEditKey(key string) bool {
	switch key {
	case "left":
		if l.cursor > 0 {
			l.cursor--
		}
	case "right":
		if l.cursor < len([]rune(l.value)) {
			l.cursor++
		}
	case "home":
		l.cursor = 0
	case "end":
		l.cursor = len([]rune(l.value))
	case "backspace":
		l.backspace()
	case "delete":
		l.deleteForward()
	case "ctrl+u":
		l.value = ""
		l.cursor = 0
	case "space":
		l.insertText(" ")
	default:
		if utf8.RuneCountInString(key) != 1 {
			return false
		}
		l.insertText(key)
	}
	return true
}

// backupInputView 渲染单行输入框；聚焦时显示光标并按可用宽度横向滚动。
func backupInputView(value string, cursor, width int, focused bool) string {
	if width < 1 {
		return ""
	}
	value = clean(value)
	if !focused {
		return pad(cut(value, width), width)
	}
	runes := []rune(value)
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

// writeBackupWrapped 按内容宽度写入自动换行文本，避免备份页长提示溢出。
func writeBackupWrapped(b *strings.Builder, text string, width int) {
	if width < 8 {
		width = 8
	}
	for _, line := range wrapTextWidth(text, width) {
		b.WriteString(line)
		b.WriteString("\n")
	}
}
