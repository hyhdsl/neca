// 本文件提供 TUI 的 ANSI 颜色/反显和 ANSI 感知宽度工具。
package tui

import (
	"os"
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
)

const (
	ansiReset   = "[0m"
	ansiReverse = "[7m"
	ansiBold    = "[1m"
	ansiRed     = "[31m"
	ansiGreen   = "[32m"
	ansiYellow  = "[33m"
)

// style 用 SGR 包住完整词条；调用方先完成截断和补齐，避免宽度计算包含控制序列。
// NO_COLOR 或 TERM=dumb 时返回原文，调用方仍需保留 [WARN]/[Y]/[N] 等文本标记。
func style(s, code string) string {
	if !stylesEnabled() || code == "" {
		return s
	}
	return code + s + ansiReset
}

func warnStyle(s string) string   { return style(s, ansiBold+ansiYellow) }
func dangerStyle(s string) string { return style(s, ansiBold+ansiRed) }
func successStyle(s string) string {
	return style(s, ansiBold+ansiGreen)
}
func promptYesStyle(s string) string { return style(s, ansiBold+ansiGreen) }
func promptNoStyle(s string) string  { return style(s, ansiBold+ansiRed) }

// reverseStyle 用终端反显包住完整词条；调用方必须先完成截断和补齐。
// NO_COLOR 或 TERM=dumb 时只保留调用方的 > 前缀，不输出不可识别的 SGR。
func reverseStyle(s string) string {
	if !stylesEnabled() {
		return s
	}
	return ansiReverse + s + ansiReset
}

func stylesEnabled() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	return os.Getenv("TERM") != "dumb"
}

// selectableRow 将一条词条补齐到内容区宽度，选中时整行反显。
func selectableRow(text string, width int, selected bool) string {
	line := pad(cut(text, width), width)
	if selected {
		return reverseStyle(line)
	}
	return line
}

// ansiWidth 返回去掉 CSI 控制序列后的显示宽度。
func ansiWidth(s string) int {
	return runewidth.StringWidth(stripANSI(s))
}

// stripANSI 只处理 CSI 序列；业务文本进入渲染前已由 clean 清洗控制字符。
func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) {
				c := s[j]
				j++
				if c >= 0x40 && c <= 0x7e {
					break
				}
			}
			i = j
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// windowDisplay 从纯文本中截取显示列 [start,start+width)，按需补齐。
func windowDisplay(s string, start, width int) string {
	if width <= 0 {
		return ""
	}
	if start < 0 {
		start = 0
	}
	end := start + width
	var b strings.Builder
	x := 0
	for _, r := range s {
		w := runewidth.RuneWidth(r)
		if x+w <= start {
			x += w
			continue
		}
		if x < start {
			x += w
			continue
		}
		if x+w > end {
			break
		}
		b.WriteRune(r)
		x += w
	}
	return pad(b.String(), width)
}

// cutStyled 在保留 CSI 序列的前提下按显示宽度截断，并补回 reset。
func cutStyled(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if ansiWidth(s) <= n {
		return s
	}
	if n == 1 {
		return "…"
	}
	var b strings.Builder
	width := 0
	sawANSI := false
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) {
				c := s[j]
				j++
				if c >= 0x40 && c <= 0x7e {
					break
				}
			}
			b.WriteString(s[i:j])
			sawANSI = true
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		w := runewidth.RuneWidth(r)
		if width+w > n-1 {
			break
		}
		b.WriteRune(r)
		width += w
		i += size
	}
	b.WriteString("…")
	if sawANSI {
		b.WriteString(ansiReset)
	}
	return b.String()
}
