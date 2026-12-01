// 本文件实现 necat 的只读 Bubble Tea 模型：概览、证书列表、详情、F1 窗口导航和帮助。
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/hyhdsl/neca/internal/core"
	"github.com/mattn/go-runewidth"
)

type Screen int

const (
	ScreenHome Screen = iota
	ScreenList
	ScreenDetail
	ScreenResult
	ScreenIssue
	ScreenIssueReview
)

type listLoadedMsg struct {
	result *core.ListResult
	err    error
}

type navRow struct {
	label  string
	depth  int
	parent bool
	target Screen
}

// Model 是 necat 的根模型。
type Model struct {
	service Service

	width  int
	height int

	screen  Screen
	loading bool
	err     error
	result  *core.ListResult

	selected   int
	listOffset int

	help bool
	nav  bool

	navIndex    int
	navCertOpen bool

	pending      pendingAction
	ynInput      string
	ynErr        bool
	busy         bool
	lastAction   pendingAction
	actionResult *core.CertificateResult
	actionErr    error

	issue *issueForm
}

// NewModel 构造初始模型。
func NewModel(service Service) Model {
	return Model{
		service:     service,
		width:       100,
		height:      30,
		screen:      ScreenHome,
		loading:     true,
		navCertOpen: true,
	}
}

func (m Model) Init() tea.Cmd {
	return loadCmd(m.service)
}

func loadCmd(service Service) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return listLoadedMsg{err: fmt.Errorf("TUI 服务未初始化")}
		}
		result, err := service.List(context.Background())
		return listLoadedMsg{result: result, err: err}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case listLoadedMsg:
		m.loading = false
		m.err = msg.err
		m.result = msg.result
		m.clampSelected()
		return m, nil
	case actionDoneMsg:
		m.busy = false
		m.lastAction = msg.action
		m.actionResult = msg.result
		m.actionErr = msg.err
		m.screen = ScreenResult
		if msg.err == nil {
			return m, loadCmd(m.service)
		}
		return m, nil
	case tea.KeyPressMsg:
		return m.handleKey(msg.String())
	}
	return m, nil
}

func (m Model) handleKey(key string) (tea.Model, tea.Cmd) {
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.pending != actionNone {
		return m.handleYN(key)
	}
	if m.screen == ScreenResult {
		return m.handleResult(key)
	}
	if m.screen == ScreenIssue {
		return m.handleIssue(key)
	}
	if m.screen == ScreenIssueReview {
		return m.handleIssueReview(key)
	}
	if m.help {
		if key == "?" || key == "esc" {
			m.help = false
		}
		return m, nil
	}
	if m.nav {
		return m.handleNav(key)
	}
	switch key {
	case "f1":
		m.nav = true
		m.navIndex = 0
		return m, nil
	case "?":
		m.help = true
		return m, nil
	case "q":
		if m.screen == ScreenHome || m.screen == ScreenList || m.screen == ScreenDetail {
			return m, tea.Quit
		}
	}
	switch m.screen {
	case ScreenHome:
		return m.handleHome(key)
	case ScreenList:
		return m.handleList(key)
	case ScreenDetail:
		return m.handleDetail(key)
	}
	return m, nil
}

func (m Model) handleHome(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "enter":
		m.screen = ScreenList
	case "i":
		m.issue = newIssueForm()
		m.screen = ScreenIssue
	case "r":
		m.loading = true
		m.err = nil
		return m, loadCmd(m.service)
	}
	return m, nil
}

func (m Model) handleList(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.screen = ScreenHome
	case "j", "down":
		m.selected++
		m.clampSelected()
	case "k", "up":
		m.selected--
		m.clampSelected()
	case "g":
		m.selected = 0
	case "G":
		if m.result != nil && len(m.result.Certs) > 0 {
			m.selected = len(m.result.Certs) - 1
		}
	case "pgup":
		m.selected -= m.visibleRows()
		m.clampSelected()
	case "pgdown":
		m.selected += m.visibleRows()
		m.clampSelected()
	case "enter":
		if m.hasSelection() {
			m.screen = ScreenDetail
		}
	case "r":
		m.loading = true
		m.err = nil
		return m, loadCmd(m.service)
	}
	return m, nil
}

func (m Model) handleDetail(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.screen = ScreenList
	case "r":
		if m.hasSelection() {
			m.pending = actionRevoke
			m.ynInput = ""
			m.ynErr = false
		}
	case "t":
		if m.hasSelection() {
			m.pending = actionTrash
			m.ynInput = ""
			m.ynErr = false
		}
	}
	return m, nil
}

func (m *Model) navRows() []navRow {
	rows := []navRow{
		{label: "概览", depth: 0, target: ScreenHome},
		{label: "证书", depth: 0, parent: true},
	}
	if m.navCertOpen {
		rows = append(rows, navRow{label: "证书列表", depth: 1, target: ScreenList})
		rows = append(rows, navRow{label: "签发证书", depth: 1, target: ScreenIssue})
	}
	return rows
}

func (m Model) handleNav(key string) (tea.Model, tea.Cmd) {
	rows := m.navRows()
	if len(rows) == 0 {
		m.nav = false
		return m, nil
	}
	if m.navIndex >= len(rows) {
		m.navIndex = len(rows) - 1
	}
	switch key {
	case "f1", "esc":
		m.nav = false
	case "j", "down":
		m.navIndex++
	case "k", "up":
		m.navIndex--
	case "pgdown":
		m.navIndex += m.visibleRows()
	case "pgup":
		m.navIndex -= m.visibleRows()
	case "right", "l":
		if rows[m.navIndex].parent {
			m.navCertOpen = true
		}
	case "left", "h":
		if rows[m.navIndex].parent {
			m.navCertOpen = false
		} else {
			m.navIndex--
		}
	case "enter":
		row := rows[m.navIndex]
		if row.parent {
			m.navCertOpen = !m.navCertOpen
		} else {
			m.screen = row.target
			m.nav = false
			if row.target == ScreenIssue {
				m.issue = newIssueForm()
			}
		}
	}
	if m.nav {
		rows = m.navRows()
		if m.navIndex < 0 {
			m.navIndex = 0
		}
		if m.navIndex >= len(rows) {
			m.navIndex = len(rows) - 1
		}
	}
	return m, nil
}

func (m *Model) clampSelected() {
	n := 0
	if m.result != nil {
		n = len(m.result.Certs)
	}
	if n == 0 {
		m.selected = 0
		m.listOffset = 0
		return
	}
	if m.selected < 0 {
		m.selected = 0
	}
	if m.selected >= n {
		m.selected = n - 1
	}
}

func (m Model) hasSelection() bool {
	return m.result != nil && len(m.result.Certs) > 0 && m.selected >= 0 && m.selected < len(m.result.Certs)
}

func (m Model) visibleRows() int {
	n := m.height - 8
	if n < 3 {
		return 3
	}
	return n
}

func (m Model) View() tea.View {
	if m.width < 72 || m.height < 18 {
		return tea.NewView(fmt.Sprintf("终端尺寸不足\n\n当前：%d×%d    至少：72×18\n", m.width, m.height))
	}
	if m.busy {
		return tea.NewView(m.busyView())
	}
	if m.pending != actionNone {
		return tea.NewView(m.confirmView())
	}
	if m.screen == ScreenResult {
		return tea.NewView(m.resultView())
	}
	if m.nav {
		return tea.NewView(m.navView())
	}
	if m.help {
		return tea.NewView(m.helpView())
	}
	switch m.screen {
	case ScreenList:
		return tea.NewView(m.listView())
	case ScreenDetail:
		return tea.NewView(m.detailView())
	case ScreenIssue:
		return tea.NewView(m.issueView())
	case ScreenIssueReview:
		return tea.NewView(m.issueReviewView())
	default:
		return tea.NewView(m.homeView())
	}
}

func (m Model) header(title string) string {
	return fmt.Sprintf("necat 2.2.0 | root | CA: %s | [F1] 导航 [R] 刷新 [?] 帮助 [q] 退出\n%s\n\n", m.caState(), title)
}

func (m Model) caState() string {
	if m.err != nil {
		return "不可用"
	}
	return "正常"
}

func (m Model) footer(extra string) string {
	return "\n" + extra + "\n[R] 刷新  [F1] 导航  [?] 帮助  [q] 退出\n"
}

func (m Model) homeView() string {
	var b strings.Builder
	b.WriteString(m.header("概览"))
	if m.loading {
		b.WriteString("正在读取证书…\n")
		return b.String()
	}
	if m.err != nil {
		b.WriteString("[ERR] 读取证书失败: " + cleanErr(m.err) + "\n")
		b.WriteString(m.footer("[Enter] 进入列表"))
		return b.String()
	}
	total, valid, revoked, unindexed := m.counts()
	fmt.Fprintf(&b, "证书总数  %d    有效  %d    已吊销  %d    未索引  %d\n", total, valid, revoked, unindexed)
	crl := 0
	if m.result != nil {
		crl = m.result.CRLRevoked
	}
	fmt.Fprintf(&b, "CRL 条目  %d\n\n", crl)
	b.WriteString("[Enter] 查看证书列表    [i] 签发证书\n")
	b.WriteString(m.footer(""))
	return b.String()
}

func (m Model) counts() (total, valid, revoked, unindexed int) {
	if m.result == nil {
		return
	}
	total = len(m.result.Certs)
	for _, c := range m.result.Certs {
		switch c.Status {
		case "有效":
			valid++
		case "已吊销":
			revoked++
		default:
			unindexed++
		}
	}
	return
}

func (m Model) listView() string {
	var b strings.Builder
	b.WriteString(m.header("证书列表"))
	if m.loading {
		b.WriteString("正在读取证书…\n")
		return b.String()
	}
	if m.err != nil {
		b.WriteString("[ERR] 读取证书失败: " + cleanErr(m.err) + "\n")
		b.WriteString(m.footer("[Esc] 返回概览"))
		return b.String()
	}
	if m.result == nil || len(m.result.Certs) == 0 {
		b.WriteString("尚无证书。\n")
		b.WriteString(m.footer("[Esc] 返回概览"))
		return b.String()
	}
	visible := m.visibleRows()
	if m.selected < m.listOffset {
		m.listOffset = m.selected
	}
	if m.selected >= m.listOffset+visible {
		m.listOffset = m.selected - visible + 1
	}
	if m.listOffset > len(m.result.Certs)-visible {
		m.listOffset = len(m.result.Certs) - visible
	}
	if m.listOffset < 0 {
		m.listOffset = 0
	}
	end := m.listOffset + visible
	if end > len(m.result.Certs) {
		end = len(m.result.Certs)
	}
	fmt.Fprintf(&b, "  %s %s %s %s\n", pad("CN", 30), pad("状态", 8), pad("到期", 20), pad("序列号", 16))
	for i := m.listOffset; i < end; i++ {
		c := m.result.Certs[i]
		marker := " "
		if i == m.selected {
			marker = ">"
		}
		fmt.Fprintf(&b, "%s %s %s %s %s\n", marker, pad(cut(clean(c.CN), 30), 30), pad(c.Status, 8), pad(cut(clean(c.Expires), 20), 20), pad(cut(c.Serial, 16), 16))
	}
	fmt.Fprintf(&b, "\n第 %d–%d 条 / 共 %d 条\n", m.listOffset+1, end, len(m.result.Certs))
	b.WriteString(m.footer("[Enter] 详情  [j/k] 移动  [PgUp/PgDn] 翻页  [Esc] 返回"))
	return b.String()
}

func (m Model) detailView() string {
	var b strings.Builder
	b.WriteString(m.header("证书详情"))
	if !m.hasSelection() {
		b.WriteString("未选择证书。\n")
		b.WriteString(m.footer("[Esc] 返回列表"))
		return b.String()
	}
	c := m.result.Certs[m.selected]
	fmt.Fprintf(&b, "CN:      %s\n", clean(c.CN))
	fmt.Fprintf(&b, "状态:    %s\n", c.Status)
	fmt.Fprintf(&b, "序列号:  %s\n", c.Serial)
	fmt.Fprintf(&b, "平台:    %s\n", clean(c.Platforms))
	fmt.Fprintf(&b, "到期:    %s\n", clean(c.Expires))
	if c.Note != "" {
		fmt.Fprintf(&b, "备注:    %s\n", clean(c.Note))
	}
	b.WriteString("\n[r] 吊销   [t] 移入回收站\n")
	b.WriteString(m.footer("[Esc] 返回列表"))
	return b.String()
}

func (m Model) navView() string {
	var b strings.Builder
	b.WriteString("快速导航 (F1)\n\n")
	rows := m.navRows()
	for i, row := range rows {
		marker := " "
		if i == m.navIndex {
			marker = ">"
		}
		indent := strings.Repeat("  ", row.depth)
		label := row.label
		if row.parent {
			if m.navCertOpen {
				label += " [-]"
			} else {
				label += " [+]"
			}
		}
		fmt.Fprintf(&b, "%s %s%s\n", marker, indent, label)
	}
	b.WriteString("\n↑/↓ 选择  →/← 展开/收起  Enter 进入  Esc 关闭\n")
	return b.String()
}

func (m Model) helpView() string {
	return "帮助\n\n" +
		"F1 快速导航（仅窗口）\n" +
		"? 帮助\n" +
		"Esc 返回/关闭\n" +
		"q/Ctrl-C 退出\n" +
		"R 刷新\n" +
		"j/k 移动；PgUp/PgDn 翻页；Enter 进入\n\n" +
		"按 ? 或 Esc 关闭\n"
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) ||
			(r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
			return -1
		}
		return r
	}, s)
}

func cleanErr(err error) string {
	if err == nil {
		return ""
	}
	return clean(err.Error())
}

func pad(s string, width int) string {
	if current := runewidth.StringWidth(s); current < width {
		return s + strings.Repeat(" ", width-current)
	}
	return s
}

func cut(s string, n int) string {
	if runewidth.StringWidth(s) <= n {
		return s
	}
	if n <= 1 {
		return "…"
	}
	var b strings.Builder
	width := 0
	for _, r := range s {
		w := runewidth.RuneWidth(r)
		if width+w > n-1 {
			break
		}
		b.WriteRune(r)
		width += w
	}
	return b.String() + "…"
}

// Run 启动 Bubble Tea 主循环。
func Run(service Service) error {
	_, err := tea.NewProgram(NewModel(service)).Run()
	return err
}
