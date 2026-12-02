// 本文件实现 necat 的通用文件选择模型；选择模式由发起窗口通过请求决定。
package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

type filePickMode int

const (
	filePickSingle filePickMode = iota
	filePickMulti
)

type filePickFocus int

const (
	filePickBrowser filePickFocus = iota
	filePickConfirm
	filePickCancel
)

// filePickRequest 是发起窗口传给文件选择器的只读请求。
type filePickRequest struct {
	Prompt      string
	Mode        filePickMode
	StartDir    string
	AllowedExts []string
	MaxFiles    int
}

type filePickResult struct {
	Paths    []string
	Canceled bool
}

type filePickerEntry struct {
	Name    string
	Path    string
	Dir     bool
	Symlink bool
	Parent  bool
	ModTime time.Time
}

type fileDirLoadedMsg struct {
	Dir     string
	Entries []filePickerEntry
	Err     error
}

type filePickerModel struct {
	request    filePickRequest
	cwd        string
	entries    []filePickerEntry
	cursor     int
	offset     int
	selected   []string
	focus      filePickFocus
	err        string
	loading    bool
	showHidden bool
}

func newFilePicker(req filePickRequest) (*filePickerModel, tea.Cmd) {
	if req.Prompt == "" {
		req.Prompt = "请选择文件"
	}
	if req.Mode == filePickMulti && req.MaxFiles <= 0 {
		req.MaxFiles = 16
	}
	if req.Mode == filePickSingle {
		req.MaxFiles = 1
	}
	start := req.StartDir
	if start == "" {
		start = "/"
	}
	start = filepath.Clean(start)
	if !filepath.IsAbs(start) {
		start = "/"
	}
	if info, err := os.Stat(start); err != nil || !info.IsDir() {
		start = "/"
	}
	p := &filePickerModel{request: req, cwd: start, loading: true}
	return p, p.loadCmd()
}

func (p *filePickerModel) loadCmd() tea.Cmd {
	dir := p.cwd
	hidden := p.showHidden
	return func() tea.Msg {
		entries, err := readFileEntries(dir, hidden, p.request.AllowedExts)
		return fileDirLoadedMsg{Dir: dir, Entries: entries, Err: err}
	}
}

func readFileEntries(dir string, showHidden bool, exts []string) ([]filePickerEntry, error) {
	items, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]filePickerEntry, 0, len(items)+1)
	if parent := filepath.Dir(dir); parent != dir {
		entry := filePickerEntry{Name: "..", Path: parent, Dir: true, Parent: true}
		if info, err := os.Stat(parent); err == nil {
			entry.ModTime = info.ModTime()
		}
		out = append(out, entry)
	}
	for _, item := range items {
		name := item.Name()
		if !showHidden && strings.HasPrefix(name, ".") {
			continue
		}
		symlink := item.Type()&os.ModeSymlink != 0
		isDir := item.IsDir()
		path := filepath.Join(dir, name)
		if !isDir && !fileMatchesExt(name, exts) {
			continue
		}
		entry := filePickerEntry{Name: name, Path: path, Dir: isDir, Symlink: symlink}
		if info, err := item.Info(); err == nil {
			entry.ModTime = info.ModTime()
		}
		out = append(out, entry)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Parent != out[j].Parent {
			return out[i].Parent
		}
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func formatFileModTime(value time.Time) string {
	if value.IsZero() {
		return "—"
	}
	return value.Format("2006-01-02 15:04")
}

func fileMatchesExt(name string, exts []string) bool {
	if len(exts) == 0 {
		return true
	}
	lower := strings.ToLower(name)
	for _, ext := range exts {
		if strings.HasSuffix(lower, strings.ToLower(ext)) {
			return true
		}
	}
	return false
}

func (p *filePickerModel) handleLoaded(msg fileDirLoadedMsg) {
	if msg.Dir != p.cwd {
		return
	}
	p.loading = false
	p.err = ""
	if msg.Err != nil {
		p.err = msg.Err.Error()
		p.entries = nil
		return
	}
	p.entries = msg.Entries
	p.cursor = 0
	p.offset = 0
}

func (p *filePickerModel) current() *filePickerEntry {
	if p.cursor < 0 || p.cursor >= len(p.entries) {
		return nil
	}
	return &p.entries[p.cursor]
}

func (p *filePickerModel) selectedIndex(path string) int {
	for i, value := range p.selected {
		if value == path {
			return i
		}
	}
	return -1
}

func (p *filePickerModel) toggleSelected(path string) {
	if idx := p.selectedIndex(path); idx >= 0 {
		p.selected = append(p.selected[:idx], p.selected[idx+1:]...)
		return
	}
	if p.request.Mode == filePickSingle {
		p.selected = []string{path}
		p.err = ""
		return
	}
	if len(p.selected) >= p.request.MaxFiles {
		p.err = fmt.Sprintf("最多选择 %d 个文件", p.request.MaxFiles)
		return
	}
	p.selected = append(p.selected, path)
	p.err = ""
}

func (p *filePickerModel) selectCurrent() {
	entry := p.current()
	if entry == nil || entry.Dir {
		return
	}
	if entry.Symlink {
		p.err = "不选择符号链接"
		return
	}
	p.toggleSelected(entry.Path)
}

func (p *filePickerModel) changeDir(dir string) tea.Cmd {
	if dir == "" {
		return nil
	}
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) {
		return nil
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		p.err = "目录不可读"
		return nil
	}
	p.cwd = dir
	p.loading = true
	p.err = ""
	return p.loadCmd()
}

func (p *filePickerModel) parentDir() tea.Cmd {
	parent := filepath.Dir(p.cwd)
	if parent == p.cwd {
		return nil
	}
	return p.changeDir(parent)
}

func (p *filePickerModel) cycleFocus(back bool) {
	if back {
		if p.focus == filePickBrowser {
			p.focus = filePickCancel
		} else if p.focus == filePickCancel {
			p.focus = filePickConfirm
		} else {
			p.focus = filePickBrowser
		}
		return
	}
	if p.focus == filePickBrowser {
		p.focus = filePickConfirm
	} else if p.focus == filePickConfirm {
		p.focus = filePickCancel
	} else {
		p.focus = filePickBrowser
	}
}

func (p *filePickerModel) confirmResult() *filePickResult {
	if len(p.selected) == 0 {
		p.err = "尚未选择文件"
		return nil
	}
	paths := append([]string(nil), p.selected...)
	if p.request.Mode == filePickSingle && len(paths) > 1 {
		paths = paths[:1]
	}
	return &filePickResult{Paths: paths}
}

func (p *filePickerModel) handleKey(key string) (tea.Cmd, *filePickResult) {
	switch key {
	case "esc":
		return nil, &filePickResult{Canceled: true}
	case "tab":
		p.cycleFocus(false)
		return nil, nil
	case "shift+tab":
		p.cycleFocus(true)
		return nil, nil
	case "c":
		return nil, p.confirmResult()
	}
	if p.focus == filePickConfirm {
		switch key {
		case "enter", "space":
			return nil, p.confirmResult()
		case "up", "down", "left", "right":
			p.focus = filePickCancel
		}
		return nil, nil
	}
	if p.focus == filePickCancel {
		switch key {
		case "enter", "space", "esc":
			return nil, &filePickResult{Canceled: true}
		case "up", "down", "left", "right":
			p.focus = filePickConfirm
		}
		return nil, nil
	}
	switch key {
	case "up", "k":
		if p.cursor > 0 {
			p.cursor--
		}
	case "down", "j":
		if p.cursor < len(p.entries)-1 {
			p.cursor++
		}
	case "home", "g":
		p.cursor = 0
	case "end", "G":
		if len(p.entries) > 0 {
			p.cursor = len(p.entries) - 1
		}
	case "pgup":
		p.cursor -= 8
		if p.cursor < 0 {
			p.cursor = 0
		}
	case "pgdown":
		p.cursor += 8
		if p.cursor >= len(p.entries) {
			p.cursor = len(p.entries) - 1
		}
		if p.cursor < 0 {
			p.cursor = 0
		}
	case "enter":
		entry := p.current()
		if entry == nil {
			break
		}
		if entry.Dir {
			return p.changeDir(entry.Path), nil
		}
		p.selectCurrent()
	case "space":
		p.selectCurrent()
	case "backspace":
		return p.parentDir(), nil
	case ".":
		p.showHidden = !p.showHidden
		p.loading = true
		return p.loadCmd(), nil
	}
	return nil, nil
}

// View 渲染选择器；width/height 是外层内容区尺寸。
func (p *filePickerModel) View(width, height int) string {
	if width < 24 || height < 8 {
		return "文件选择窗口尺寸不足\n"
	}
	prompt := "提示: " + cut(clean(p.request.Prompt), width-5)
	pathWidth := width - 11
	if pathWidth < 1 {
		pathWidth = 1
	}
	path := "当前路径 [" + pad(cut(clean(p.cwd), pathWidth), pathWidth) + "]"
	if p.err != "" {
		prompt = "提示: " + cut(clean(p.request.Prompt)+"  [ERR] "+clean(p.err), width-5)
	}
	left := width / 4
	if left < 18 {
		left = 18
	}
	if left > 32 {
		left = 32
	}
	if left > width-16 {
		left = width / 3
	}
	right := width - left - 3
	if right < 8 {
		right = 8
	}
	mainHeight := height - 2
	if mainHeight < 4 {
		mainHeight = 4
	}
	listRows := mainHeight - 4
	if listRows < 1 {
		listRows = 1
	}
	if p.cursor < p.offset {
		p.offset = p.cursor
	}
	if p.cursor >= p.offset+listRows {
		p.offset = p.cursor - listRows + 1
	}
	if p.offset < 0 {
		p.offset = 0
	}
	if p.offset > len(p.entries)-listRows {
		p.offset = len(p.entries) - listRows
	}
	if p.offset < 0 {
		p.offset = 0
	}
	var b strings.Builder
	b.WriteString(prompt + "\n")
	b.WriteString(path + "\n")
	leftLines := make([]string, 0, mainHeight)
	rightLines := make([]string, 0, mainHeight)
	leftLines = append(leftLines, "已选择的文件名")
	for i := 0; i < listRows; i++ {
		if i >= len(p.selected) {
			break
		}
		name := filepath.Base(p.selected[i])
		prefix := ""
		if p.request.Mode == filePickMulti {
			prefix = "[x] "
		}
		leftLines = append(leftLines, cut(prefix+clean(name), left))
	}
	for len(leftLines) < mainHeight-2 {
		leftLines = append(leftLines, "")
	}
	confirm := "  [确定]"
	cancel := "  [取消]"
	if p.focus == filePickConfirm {
		confirm = "> [确定]"
	}
	if p.focus == filePickCancel {
		cancel = "> [取消]"
	}
	leftLines = append(leftLines, selectableRow(confirm, left, p.focus == filePickConfirm))
	leftLines = append(leftLines, selectableRow(cancel, left, p.focus == filePickCancel))

	rightLines = append(rightLines, "文件浏览区")
	modWidth := 16
	if right < 34 {
		modWidth = 11
	}
	nameWidth := right - modWidth - 1
	if nameWidth < 8 {
		nameWidth = 8
		modWidth = right - nameWidth - 1
	}
	if modWidth < 1 {
		modWidth = 1
	}
	rightLines = append(rightLines, pad("  名称", nameWidth)+" "+pad("修改时间", modWidth))
	if p.loading {
		rightLines = append(rightLines, "正在读取目录…")
	} else if len(p.entries) == 0 {
		rightLines = append(rightLines, "目录为空")
	} else {
		end := p.offset + listRows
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
			if !e.Dir && p.selectedIndex(e.Path) >= 0 {
				if p.request.Mode == filePickMulti {
					text = "[x] " + text
				}
			}
			prefix := "  "
			if p.focus == filePickBrowser && i == p.cursor {
				prefix = "> "
			}
			labelWidth := nameWidth - len(prefix)
			if labelWidth < 1 {
				labelWidth = 1
			}
			line := prefix + pad(cut(clean(text), labelWidth), labelWidth) + " " + pad(cut(formatFileModTime(e.ModTime), modWidth), modWidth)
			rightLines = append(rightLines, selectableRow(line, right, p.focus == filePickBrowser && i == p.cursor))
		}
	}
	for len(rightLines) < mainHeight {
		rightLines = append(rightLines, "")
	}
	for i := 0; i < mainHeight; i++ {
		l, r := "", ""
		if i < len(leftLines) {
			l = leftLines[i]
		}
		if i < len(rightLines) {
			r = rightLines[i]
		}
		b.WriteString(pad(cut(l, left), left) + " │ " + pad(cut(r, right), right))
		if i < mainHeight-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}
