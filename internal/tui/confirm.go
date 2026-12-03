// 本文件实现 TUI 通用的是/否确认框，默认选中“否”，供危险操作和升级确认复用。
package tui

import "strings"

type confirmChoice int

const (
	confirmNo confirmChoice = iota
	confirmYes
)

type confirmDecision int

const (
	confirmPending confirmDecision = iota
	confirmAccepted
	confirmCanceled
)

type yesNoDialog struct {
	Title    string
	Body     []string
	YesLabel string
	NoLabel  string
	Focus    confirmChoice
}

func newYesNoDialog(title string, body []string) yesNoDialog {
	return yesNoDialog{
		Title:    title,
		Body:     body,
		YesLabel: tuiText("actions.continue"),
		NoLabel:  tuiText("actions.cancel"),
		Focus:    confirmNo,
	}
}

// HandleKey 处理确认框按键；方向键/Tab 切换选项，Enter 执行当前选项，Y/N 为快捷方式。
func (d *yesNoDialog) HandleKey(key string) confirmDecision {
	switch key {
	case "left", "right", "up", "down", "tab", "shift+tab", "space":
		if d.Focus == confirmNo {
			d.Focus = confirmYes
		} else {
			d.Focus = confirmNo
		}
		return confirmPending
	case "y", "Y":
		return confirmAccepted
	case "n", "N", "esc":
		return confirmCanceled
	case "enter":
		if d.Focus == confirmYes {
			return confirmAccepted
		}
		return confirmCanceled
	default:
		return confirmPending
	}
}

// Render 渲染无边框确认区；标题、正文和按钮都按显示宽度裁剪。
func (d yesNoDialog) Render(width int) []string {
	width = maxInt(width, 1)
	titleLine := "── " + clean(d.Title) + " "
	if rest := width - ansiWidth(titleLine); rest > 0 {
		titleLine += strings.Repeat("─", rest)
	} else {
		titleLine = cut(titleLine, width)
	}
	lines := []string{style(titleLine, ansiBold+ansiYellow)}
	for _, body := range d.Body {
		lines = append(lines, pad(cut(body, width), width))
	}
	yes := d.YesLabel
	no := d.NoLabel
	if d.Focus == confirmYes {
		yes = reverseStyle(yes)
	} else {
		no = reverseStyle(no)
	}
	buttons := "  " + yes + "        " + no
	lines = append(lines, pad(cutStyled(buttons, width), width))
	return lines
}
