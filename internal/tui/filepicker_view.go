// 本文件实现文件选择器的布局：路径输入、全宽浏览区、底部已选文件面板与元数据详情。
package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// renderView 渲染文件选择器；width/height 是外层内容区尺寸。
func (p *filePickerModel) renderView(width, height int) string {
	if width < 24 || height < 8 {
		return tuiText("filepicker.file_picker_window_too_small")
	}
	if p.detailOpen {
		return p.detailView(width, height)
	}
	lines := make([]string, 0, height)
	prompt := p.promptLines(width)
	lines = append(lines, prompt...)
	lines = append(lines, p.pathLine(width))

	maxRows := 2
	if height >= 26 {
		maxRows = 3
	}
	if height >= 34 {
		maxRows = 4
	}
	shownRows := len(p.selected)
	if shownRows < 1 {
		shownRows = 1
	}
	if shownRows > maxRows {
		shownRows = maxRows
	}
	panelHeight := 2 + shownRows
	mainHeight := height - len(prompt) - 1 - panelHeight
	if mainHeight < 4 {
		panelHeight = height - len(prompt) - 5
		if panelHeight < 3 {
			panelHeight = 3
		}
		mainHeight = height - len(prompt) - 1 - panelHeight
	}
	if mainHeight < 3 {
		mainHeight = 3
	}
	lines = append(lines, strings.Split(p.browserView(width, mainHeight), "\n")...)
	lines = append(lines, strings.Split(p.selectedPanel(width, panelHeight), "\n")...)
	for len(lines) < height {
		lines = append(lines, "")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return strings.Join(lines, "\n")
}

func (p *filePickerModel) promptLines(width int) []string {
	lines := []string{cut(tuiText("filepicker.prompt")+clean(p.request.Prompt), width)}
	if p.err != "" {
		lines = append(lines, eventLines("[ERROR] "+clean(p.err), width)...)
	}
	return lines
}

func (p *filePickerModel) pathLine(width int) string {
	label := tuiText("filepicker.current_path")
	avail := width - ansiWidth(label) - 2
	if avail < 4 {
		avail = 4
	}
	if p.pathEditing {
		runes := []rune(p.pathDraft)
		cursor := p.pathCursor
		if cursor < 0 {
			cursor = 0
		}
		if cursor > len(runes) {
			cursor = len(runes)
		}
		prefix := string(runes[:cursor])
		text := prefix + "▏" + string(runes[cursor:])
		start := 0
		cursorCol := ansiWidth(prefix)
		if cursorCol >= avail-1 {
			start = cursorCol - avail + 2
		}
		return label + "[" + windowDisplay(text, start, avail) + "]"
	}
	pathWidth := avail - 4
	if pathWidth < 4 {
		pathWidth = 4
	}
	path := cut(clean(p.cwd), pathWidth)
	return label + "[" + pad(path, pathWidth) + "] [/]"
}

func (p *filePickerModel) browserView(width, height int) string {
	title := tuiText("filepicker.file_browser")
	if p.request.Mode == filePickFolder {
		title = tuiText("filepicker.folder_browser")
	}
	lines := []string{title}
	sizeWidth := 7
	modeWidth := 10
	modWidth := 16
	if width < 70 {
		sizeWidth = 5
		modeWidth = 9
		modWidth = 11
	}
	nameWidth := width - 2 - 1 - sizeWidth - 1 - modeWidth - 1 - modWidth
	if nameWidth < 8 {
		nameWidth = 8
	}
	header := "  " + pad(tuiText("filepicker.name"), nameWidth) + " " + pad(tuiText("filepicker.size"), sizeWidth) + " " + pad(tuiText("filepicker.permissions"), modeWidth) + " " + pad(tuiText("filepicker.modified"), modWidth)
	lines = append(lines, selectableRow(header, width, false))
	rows := height - 2
	if rows < 1 {
		rows = 1
	}
	if p.cursor < p.offset {
		p.offset = p.cursor
	}
	if p.cursor >= p.offset+rows {
		p.offset = p.cursor - rows + 1
	}
	if p.offset < 0 {
		p.offset = 0
	}
	if p.offset > len(p.entries)-rows {
		p.offset = len(p.entries) - rows
	}
	if p.offset < 0 {
		p.offset = 0
	}
	if p.loading {
		lines = append(lines, tuiText("filepicker.reading_directory"))
	} else if len(p.entries) == 0 {
		lines = append(lines, tuiText("filepicker.directory_is_empty"))
	} else {
		end := p.offset + rows
		if end > len(p.entries) {
			end = len(p.entries)
		}
		for i := p.offset; i < end; i++ {
			e := p.entries[i]
			icon := "📄"
			if e.Dir {
				icon = "📁"
			}
			text := icon + e.Name
			if e.Parent {
				text = "📁../"
			}
			if e.Symlink {
				text += " @"
			}
			prefix := "  "
			if p.focus == filePickBrowser && i == p.cursor {
				prefix = "> "
			}
			size := formatEntrySize(e)
			mode := formatFileMode(e.Mode)
			line := prefix + pad(cut(clean(text), nameWidth), nameWidth) + " " +
				pad(cut(size, sizeWidth), sizeWidth) + " " +
				pad(cut(mode, modeWidth), modeWidth) + " " +
				pad(cut(formatFileModTime(e.ModTime), modWidth), modWidth)
			lines = append(lines, selectableRow(line, width, p.focus == filePickBrowser && i == p.cursor))
		}
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return strings.Join(lines, "\n")
}

func (p *filePickerModel) selectedPanel(width, height int) string {
	buttonWidth := 10
	leftWidth := width - buttonWidth - 1
	if leftWidth < 24 {
		buttonWidth = 8
		leftWidth = width - buttonWidth - 1
	}
	if leftWidth < 12 {
		buttonWidth = width / 3
		leftWidth = width - buttonWidth - 1
	}
	if leftWidth < 1 {
		leftWidth = 1
	}
	lines := make([]string, height)
	lines[0] = fmt.Sprintf(tuiText("filepicker.selected"), p.selectionNoun(), len(p.selected), p.request.MaxFiles)
	if height > 1 {
		lines[1] = selectedColumnHeader(leftWidth)
	}
	rows := height - 2
	if rows < 1 {
		rows = 1
	}
	if len(p.selected) == 0 {
		if height > 2 {
			lines[2] = tuiText("filepicker.not_selected") + p.selectionNoun() + "）"
		}
	} else {
		p.clampSelectedCursor()
		if p.focus == filePickSelected {
			if p.selectedCursor < p.selectedOffset {
				p.selectedOffset = p.selectedCursor
			}
			if p.selectedCursor >= p.selectedOffset+rows {
				p.selectedOffset = p.selectedCursor - rows + 1
			}
		}
		if p.selectedOffset > len(p.selected)-rows {
			p.selectedOffset = len(p.selected) - rows
		}
		if p.selectedOffset < 0 {
			p.selectedOffset = 0
		}
		display := rows
		if display > len(p.selected)-p.selectedOffset {
			display = len(p.selected) - p.selectedOffset
		}
		for i := 0; i < display && i+2 < height; i++ {
			e := p.selectedEntry(p.selected[p.selectedOffset+i])
			line := selectedRowText(e, leftWidth)
			focused := p.focus == filePickSelected && p.selectedOffset+i == p.selectedCursor
			if focused {
				line = "> " + line
			}
			lines[i+2] = selectableRow(line, leftWidth, focused)
		}
	}
	for i := 0; i < height; i++ {
		left := pad(cut(lines[i], leftWidth), leftWidth)
		button := ""
		if i < 2 {
			label := tuiText("common.ok")
			if i == 0 && p.focus == filePickConfirm {
				label = tuiText("filepicker.message_2")
			}
			if i == 1 {
				label = tuiText("common.cancel")
				if p.focus == filePickCancel {
					label = tuiText("filepicker.message")
				}
			}
			button = selectableRow(label, buttonWidth, (i == 0 && p.focus == filePickConfirm) || (i == 1 && p.focus == filePickCancel))
		}
		lines[i] = left + " " + button
	}
	return strings.Join(lines, "\n")
}

func selectedColumnHeader(width int) string {
	nameWidth, sizeWidth, modeWidth, pathWidth := selectedColumnWidths(width)
	return pad(tuiText("filepicker.file_name"), nameWidth) + " " + pad(tuiText("filepicker.size"), sizeWidth) + " " + pad(tuiText("filepicker.permissions"), modeWidth) + " " + pad(tuiText("filepicker.path"), pathWidth)
}

func selectedRowText(e filePickerEntry, width int) string {
	nameWidth, sizeWidth, modeWidth, pathWidth := selectedColumnWidths(width)
	size := formatEntrySize(e)
	return pad(cut(filepath.Base(e.Path), nameWidth), nameWidth) + " " +
		pad(cut(size, sizeWidth), sizeWidth) + " " +
		pad(cut(formatFileMode(e.Mode), modeWidth), modeWidth) + " " +
		pad(cut(clean(e.Path), pathWidth), pathWidth)
}

func selectedColumnWidths(width int) (name, size, mode, path int) {
	name = width / 3
	if name < 12 {
		name = 12
	}
	size, mode = 7, 10
	path = width - name - size - mode - 3
	if path < 8 {
		path = 8
	}
	name = width - size - mode - path - 3
	if name < 8 {
		name = 8
	}
	return
}

func (p *filePickerModel) detailView(width, height int) string {
	e := p.detail
	body := []string{}
	add := func(label, value string) {
		body = append(body, pad(label, 10)+cut(clean(value), width-10))
	}
	add(tuiText("filepicker.name_2"), e.Name)
	add(tuiText("filepicker.size_2"), formatEntrySize(e))
	add(tuiText("filepicker.permissions_2"), formatFileMode(e.Mode))
	add(tuiText("filepicker.modified_2"), formatFileModTime(e.ModTime))
	add(tuiText("filepicker.path_2"), e.Path)
	if e.Symlink {
		target, err := os.Readlink(e.Path)
		if err != nil {
			target = "—"
		}
		add(tuiText("filepicker.link_target"), target)
	}
	body = append(body, "", tuiText("filepicker.select_this")+p.selectionNoun()+"？")
	if p.err != "" {
		body = append(body, "")
		body = append(body, eventLines("[ERROR] "+p.err, width)...)
	}
	dialog := yesNoDialog{
		Title:    tuiText("filepicker.file_details"),
		Body:     body,
		YesLabel: tuiText("filepicker.yes"),
		NoLabel:  tuiText("confirm.no"),
		Focus:    p.detailFocus,
	}
	lines := dialog.Render(width)
	for len(lines) < height {
		lines = append(lines, "")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return strings.Join(lines, "\n")
}

func (p *filePickerModel) selectionNoun() string {
	if p.request.Mode == filePickFolder {
		return tuiText("filepicker.folder")
	}
	return tuiText("filepicker.file")
}

func formatEntrySize(e filePickerEntry) string {
	if e.Dir || e.Parent {
		return "—"
	}
	return formatFileSize(e.Size)
}

func formatFileSize(n int64) string {
	if n < 0 {
		return "—"
	}
	value := float64(n)
	unit := 0
	units := []string{"B", "KB", "MB", "GB", "TB", "PB"}
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d B", n)
	}
	if value >= 10 {
		return fmt.Sprintf("%.0f %s", value, units[unit])
	}
	return fmt.Sprintf("%.1f %s", value, units[unit])
}

func formatFileMode(mode os.FileMode) string {
	text := mode.Perm().String()
	if strings.HasPrefix(text, "-") {
		text = text[1:]
	}
	if text == "" {
		return "—"
	}
	return text
}
