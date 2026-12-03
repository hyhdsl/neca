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
	filePickFolder
)

type filePickFocus int

const (
	filePickBrowser filePickFocus = iota
	filePickSelected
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
	Size    int64
	Mode    os.FileMode
}

type fileDirLoadedMsg struct {
	Dir     string
	Entries []filePickerEntry
	Err     error
}

type filePickerModel struct {
	request         filePickRequest
	cwd             string
	entries         []filePickerEntry
	cursor          int
	offset          int
	selected        []string
	selectedEntries map[string]filePickerEntry
	selectedCursor  int
	selectedOffset  int
	focus           filePickFocus
	err             string
	loading         bool
	showHidden      bool
	pathEditing     bool
	pathDraft       string
	pathCursor      int
	detailOpen      bool
	detail          filePickerEntry
	detailFocus     confirmChoice
}

func newFilePicker(req filePickRequest) (*filePickerModel, tea.Cmd) {
	if req.Prompt == "" {
		if req.Mode == filePickFolder {
			req.Prompt = tuiText("filepicker.select_a_folder")
		} else {
			req.Prompt = tuiText("filepicker.select_a_file")
		}
	}
	if req.Mode == filePickMulti && req.MaxFiles <= 0 {
		req.MaxFiles = 16
	}
	if req.Mode == filePickSingle || req.Mode == filePickFolder {
		req.MaxFiles = 1
	}
	if req.Mode == filePickFolder {
		req.AllowedExts = nil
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
	p := &filePickerModel{
		request:         req,
		cwd:             start,
		loading:         true,
		selectedEntries: make(map[string]filePickerEntry),
	}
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
		if info, err := os.Lstat(parent); err == nil {
			entry.ModTime = info.ModTime()
			entry.Size = info.Size()
			entry.Mode = info.Mode()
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
		if info, err := os.Lstat(path); err == nil {
			entry.ModTime = info.ModTime()
			entry.Size = info.Size()
			entry.Mode = info.Mode()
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

func (p *filePickerModel) toggleSelected(entry filePickerEntry) {
	if p.selectedEntries == nil {
		p.selectedEntries = make(map[string]filePickerEntry)
	}
	path := entry.Path
	if idx := p.selectedIndex(path); idx >= 0 {
		p.selected = append(p.selected[:idx], p.selected[idx+1:]...)
		delete(p.selectedEntries, path)
		return
	}
	if p.request.Mode == filePickSingle {
		p.selected = []string{path}
		p.selectedEntries = map[string]filePickerEntry{path: entry}
		p.err = ""
		return
	}
	if len(p.selected) >= p.request.MaxFiles {
		p.err = fmt.Sprintf(tuiText("filepicker.select_at_most_files"), p.request.MaxFiles)
		return
	}
	p.selected = append(p.selected, path)
	p.selectedEntries[path] = entry
	p.err = ""
}

func (p *filePickerModel) selectCurrent() {
	entry := p.current()
	if entry == nil || entry.Parent {
		return
	}
	if p.request.Mode == filePickFolder {
		if !entry.Dir {
			p.err = tuiText("filepicker.select_a_folder_2")
			return
		}
		p.toggleSelected(*entry)
		return
	}
	if entry.Dir {
		return
	}
	if entry.Symlink {
		p.err = tuiText("filepicker.symbolic_links_cannot_be_selected")
		return
	}
	p.toggleSelected(*entry)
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
		p.err = tuiText("filepicker.directory_is_not_readable")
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

func (p *filePickerModel) startPathEdit() {
	p.pathEditing = true
	p.pathDraft = p.cwd
	p.pathCursor = len([]rune(p.pathDraft))
	p.err = ""
}

func (p *filePickerModel) insertPathText(text string) {
	runes := []rune(p.pathDraft)
	cursor := p.pathCursor
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(runes) {
		cursor = len(runes)
	}
	insert := []rune(text)
	out := make([]rune, 0, len(runes)+len(insert))
	out = append(out, runes[:cursor]...)
	out = append(out, insert...)
	out = append(out, runes[cursor:]...)
	p.pathDraft = string(out)
	p.pathCursor = cursor + len(insert)
}

func (p *filePickerModel) applyPathDraft() (tea.Cmd, bool) {
	raw := p.pathDraft
	if strings.TrimSpace(raw) == "" {
		p.err = tuiText("filepicker.path_is_empty")
		return nil, false
	}
	if !filepath.IsAbs(raw) {
		raw = filepath.Join(p.cwd, raw)
	}
	cmd := p.changeDir(raw)
	if cmd == nil {
		return nil, false
	}
	return cmd, true
}

func (p *filePickerModel) handlePathKey(key string) (tea.Cmd, *filePickResult) {
	runes := []rune(p.pathDraft)
	switch key {
	case "enter":
		if cmd, ok := p.applyPathDraft(); ok {
			p.pathEditing = false
			p.pathDraft = ""
			p.pathCursor = 0
			p.err = ""
			return cmd, nil
		}
	case "esc":
		p.pathEditing = false
		p.pathDraft = ""
		p.pathCursor = 0
		p.err = ""
	case "left":
		if p.pathCursor > 0 {
			p.pathCursor--
		}
	case "right":
		if p.pathCursor < len(runes) {
			p.pathCursor++
		}
	case "home":
		p.pathCursor = 0
	case "end":
		p.pathCursor = len(runes)
	case "backspace":
		if p.pathCursor > 0 {
			runes = append(runes[:p.pathCursor-1], runes[p.pathCursor:]...)
			p.pathDraft = string(runes)
			p.pathCursor--
		}
	case "delete":
		if p.pathCursor < len(runes) {
			runes = append(runes[:p.pathCursor], runes[p.pathCursor+1:]...)
			p.pathDraft = string(runes)
		}
	case "ctrl+u":
		p.pathDraft = ""
		p.pathCursor = 0
	case "space":
		p.insertPathText(" ")
	default:
		if len([]rune(key)) == 1 {
			p.insertPathText(key)
		}
	}
	return nil, nil
}

func (p *filePickerModel) selectedEntry(path string) filePickerEntry {
	if entry, ok := p.selectedEntries[path]; ok {
		return entry
	}
	if info, err := os.Lstat(path); err == nil {
		return filePickerEntry{
			Name:    filepath.Base(path),
			Path:    path,
			Dir:     info.IsDir(),
			Symlink: info.Mode()&os.ModeSymlink != 0,
			Size:    info.Size(),
			Mode:    info.Mode(),
			ModTime: info.ModTime(),
		}
	}
	return filePickerEntry{Name: filepath.Base(path), Path: path}
}

func (p *filePickerModel) openDetail() {
	entry := p.current()
	if entry == nil {
		return
	}
	p.detail = *entry
	p.detailFocus = confirmNo
	p.detailOpen = true
	p.err = ""
}

// selectDetailEntry 在详情页确认“是”时把当前条目加入已选列表；无法选择时保留详情页。
func (p *filePickerModel) selectDetailEntry() bool {
	entry := p.detail
	if entry.Parent {
		p.err = tuiText("filepicker.the_parent_directory_cannot_be_selected")
		return false
	}
	if p.request.Mode == filePickFolder {
		if !entry.Dir {
			p.err = tuiText("filepicker.select_a_folder_2")
			return false
		}
	} else {
		if entry.Dir {
			p.err = tuiText("filepicker.select_a_file_2")
			return false
		}
		if entry.Symlink {
			p.err = tuiText("filepicker.symbolic_links_cannot_be_selected")
			return false
		}
	}
	if p.selectedIndex(entry.Path) >= 0 {
		p.err = ""
		return true
	}
	if p.request.Mode != filePickSingle && len(p.selected) >= p.request.MaxFiles {
		if p.request.Mode == filePickFolder {
			p.err = tuiText("filepicker.only_one_folder_can_be_selected")
		} else {
			p.err = fmt.Sprintf(tuiText("filepicker.select_at_most_files"), p.request.MaxFiles)
		}
		return false
	}
	p.toggleSelected(entry)
	if p.err != "" {
		return false
	}
	return true
}

func (p *filePickerModel) cycleFocus(back bool) {
	if len(p.selected) == 0 && p.focus == filePickSelected {
		p.focus = filePickBrowser
	}
	switch p.focus {
	case filePickBrowser:
		if back {
			p.focus = filePickCancel
		} else if len(p.selected) > 0 {
			p.focus = filePickSelected
			p.clampSelectedCursor()
		} else {
			p.focus = filePickConfirm
		}
	case filePickSelected:
		if back {
			p.focus = filePickBrowser
		} else {
			p.focus = filePickConfirm
		}
	case filePickConfirm:
		if back {
			if len(p.selected) > 0 {
				p.focus = filePickSelected
				p.clampSelectedCursor()
			} else {
				p.focus = filePickBrowser
			}
		} else {
			p.focus = filePickCancel
		}
	case filePickCancel:
		if back {
			p.focus = filePickConfirm
		} else {
			p.focus = filePickBrowser
		}
	}
}

func (p *filePickerModel) clampSelectedCursor() {
	if p.selectedCursor < 0 {
		p.selectedCursor = 0
	}
	if p.selectedCursor >= len(p.selected) {
		p.selectedCursor = len(p.selected) - 1
	}
	if p.selectedCursor < 0 {
		p.selectedCursor = 0
	}
	if p.selectedOffset < 0 {
		p.selectedOffset = 0
	}
	if p.selectedOffset >= len(p.selected) {
		p.selectedOffset = len(p.selected) - 1
	}
	if p.selectedOffset < 0 {
		p.selectedOffset = 0
	}
}

func (p *filePickerModel) removeSelectedAt(index int) {
	if index < 0 || index >= len(p.selected) {
		return
	}
	path := p.selected[index]
	p.selected = append(p.selected[:index], p.selected[index+1:]...)
	delete(p.selectedEntries, path)
	p.clampSelectedCursor()
	if p.selectedOffset > len(p.selected)-1 {
		p.selectedOffset = len(p.selected) - 1
	}
	if p.selectedOffset < 0 {
		p.selectedOffset = 0
	}
	if len(p.selected) == 0 {
		p.focus = filePickBrowser
	}
}

func (p *filePickerModel) confirmResult() *filePickResult {
	if len(p.selected) == 0 {
		if p.request.Mode == filePickFolder {
			p.err = tuiText("filepicker.no_folder_selected")
		} else {
			p.err = tuiText("filepicker.no_file_selected")
		}
		return nil
	}
	paths := append([]string(nil), p.selected...)
	if p.request.Mode == filePickSingle && len(paths) > 1 {
		paths = paths[:1]
	}
	return &filePickResult{Paths: paths}
}

func (p *filePickerModel) handleKey(key string) (tea.Cmd, *filePickResult) {
	if p.detailOpen {
		if key == "q" {
			p.detailOpen = false
			p.err = ""
			return nil, nil
		}
		dialog := yesNoDialog{YesLabel: tuiText("filepicker.yes"), NoLabel: tuiText("confirm.no"), Focus: p.detailFocus}
		decision := dialog.HandleKey(key)
		p.detailFocus = dialog.Focus
		switch decision {
		case confirmCanceled:
			p.detailOpen = false
			p.err = ""
		case confirmAccepted:
			if p.selectDetailEntry() {
				p.detailOpen = false
				p.err = ""
			}
		}
		return nil, nil
	}
	if p.pathEditing {
		return p.handlePathKey(key)
	}
	switch key {
	case "esc":
		return nil, &filePickResult{Canceled: true}
	case "tab":
		p.cycleFocus(false)
		return nil, nil
	case "shift+tab":
		p.cycleFocus(true)
		return nil, nil
	case "i":
		if p.focus == filePickBrowser {
			p.openDetail()
		} else if p.focus == filePickSelected && len(p.selected) > 0 {
			p.clampSelectedCursor()
			p.detail = p.selectedEntry(p.selected[p.selectedCursor])
			p.detailOpen = true
		}
		return nil, nil
	case "/":
		if p.focus == filePickBrowser {
			p.startPathEdit()
		}
		return nil, nil
	case "c":
		return nil, p.confirmResult()
	}
	if p.focus == filePickSelected {
		switch key {
		case "up", "k":
			if p.selectedCursor > 0 {
				p.selectedCursor--
			}
		case "down", "j":
			if p.selectedCursor < len(p.selected)-1 {
				p.selectedCursor++
			}
		case "home", "g":
			p.selectedCursor = 0
		case "end", "G":
			p.selectedCursor = len(p.selected) - 1
		case "space", "delete", "backspace", "x":
			p.removeSelectedAt(p.selectedCursor)
		}
		return nil, nil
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
	return p.renderView(width, height)
}
