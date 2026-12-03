// 本文件实现 TUI 事件等级、固定类型列和按显示宽度自动换行的事件渲染。
package tui

import (
	"strings"

	"github.com/mattn/go-runewidth"
)

type eventLevel int

const (
	eventInfo eventLevel = iota
	eventWarn
	eventError
)

// eventColumnWidth 固定类型列宽度；[ERROR] 后加一个空格正好是 8 列。
const eventColumnWidth = 8

func (l eventLevel) tag() string {
	switch l {
	case eventWarn:
		return "[WARN]"
	case eventError:
		return "[ERROR]"
	default:
		return "[INFO]"
	}
}

func (l eventLevel) code() string {
	switch l {
	case eventWarn:
		return ansiBold + ansiYellow
	case eventError:
		return ansiBold + ansiRed
	default:
		return ansiBold + ansiGreen
	}
}

type tuiEvent struct {
	level eventLevel
	text  string
}

// canonicalEventLine 把历史前缀归一为 [INFO]/[WARN]/[ERROR]；无前缀默认 INFO。
func canonicalEventLine(line string) string {
	line = strings.TrimSpace(clean(line))
	switch {
	case strings.HasPrefix(line, "[INFO]"):
		return "[INFO] " + strings.TrimSpace(strings.TrimPrefix(line, "[INFO]"))
	case strings.HasPrefix(line, "[WARN]"):
		return "[WARN] " + strings.TrimSpace(strings.TrimPrefix(line, "[WARN]"))
	case strings.HasPrefix(line, "[ERROR]"):
		return "[ERROR] " + strings.TrimSpace(strings.TrimPrefix(line, "[ERROR]"))
	case strings.HasPrefix(line, "[ERR]"):
		return "[ERROR] " + strings.TrimSpace(strings.TrimPrefix(line, "[ERR]"))
	case strings.HasPrefix(line, "[OK]"):
		return "[INFO] " + strings.TrimSpace(strings.TrimPrefix(line, "[OK]"))
	case strings.HasPrefix(line, "[!]"):
		return "[WARN] " + strings.TrimSpace(strings.TrimPrefix(line, "[!]"))
	default:
		return "[INFO] " + line
	}
}

func parseEventLine(line string) tuiEvent {
	line = canonicalEventLine(line)
	switch {
	case strings.HasPrefix(line, "[WARN]"):
		return tuiEvent{level: eventWarn, text: strings.TrimSpace(strings.TrimPrefix(line, "[WARN]"))}
	case strings.HasPrefix(line, "[ERROR]"):
		return tuiEvent{level: eventError, text: strings.TrimSpace(strings.TrimPrefix(line, "[ERROR]"))}
	default:
		return tuiEvent{level: eventInfo, text: strings.TrimSpace(strings.TrimPrefix(line, "[INFO]"))}
	}
}

// render 生成事件行；续行从类型列之后开始，不把正文顶到 "] " 左侧。
func (e tuiEvent) render(width int) []string {
	width = maxInt(width, 1)
	tag := e.level.tag()
	if width <= eventColumnWidth {
		lines := []string{style(tag, e.level.code())}
		for _, part := range wrapTextWidth(e.text, width) {
			lines = append(lines, part)
		}
		return lines
	}
	textWidth := width - eventColumnWidth
	chunks := wrapTextWidth(e.text, textWidth)
	if len(chunks) == 0 {
		chunks = []string{""}
	}
	out := make([]string, 0, len(chunks))
	out = append(out, style(tag, e.level.code())+strings.Repeat(" ", eventColumnWidth-ansiWidth(tag))+chunks[0])
	for _, chunk := range chunks[1:] {
		out = append(out, strings.Repeat(" ", eventColumnWidth)+chunk)
	}
	return out
}

// eventLines 渲染一条事件；调用方负责最终的行宽和高度裁剪。
func eventLines(line string, width int) []string {
	return parseEventLine(line).render(width)
}

// wrapTextWidth 按终端显示宽度换行，保留显式换行和空行。
func wrapTextWidth(text string, width int) []string {
	width = maxInt(width, 1)
	text = clean(text)
	if text == "" {
		return []string{""}
	}
	var out []string
	for _, paragraph := range strings.Split(text, "\n") {
		if paragraph == "" {
			out = append(out, "")
			continue
		}
		var current strings.Builder
		used := 0
		for _, r := range []rune(paragraph) {
			w := runewidth.RuneWidth(r)
			if w < 0 {
				w = 0
			}
			if used > 0 && used+w > width {
				out = append(out, current.String())
				current.Reset()
				used = 0
			}
			if w > width {
				if current.Len() > 0 {
					out = append(out, current.String())
					current.Reset()
					used = 0
				}
				out = append(out, string(r))
				continue
			}
			current.WriteRune(r)
			used += w
		}
		out = append(out, current.String())
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
