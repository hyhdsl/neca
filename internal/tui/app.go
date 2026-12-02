// 本文件实现 necat 的只读 Bubble Tea 模型：概览、证书列表、详情、F1 窗口导航和帮助。
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/hyhdsl/neca/internal/core"
	"github.com/hyhdsl/neca/internal/version"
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
	ScreenUpdate
	ScreenFilePicker
	ScreenAbout
)

type listLoadedMsg struct {
	result *core.ListResult
	err    error
}

type navRow struct {
	label  string
	depth  int
	parent bool
	id     string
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
	hOffset    int

	help bool
	nav  bool

	navIndex        int
	navCertOpen     bool
	navSettingsOpen bool

	pending      pendingAction
	ynInput      string
	ynErr        bool
	busy         bool
	lastAction   pendingAction
	actionResult *core.CertificateResult
	actionErr    error

	issue *issueForm

	update         *updateModel
	filePicker     *filePickerModel
	filePickReturn Screen
	about          *aboutModel
}

// NewModel 构造初始模型。
func NewModel(service Service) Model {
	return Model{
		service:         service,
		width:           100,
		height:          30,
		screen:          ScreenHome,
		loading:         true,
		navCertOpen:     true,
		navSettingsOpen: true,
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
		m.clampHorizontal()
		return m, nil
	case fileDirLoadedMsg:
		if m.filePicker != nil {
			m.filePicker.handleLoaded(msg)
		}
		return m, nil
	case updateLoadedMsg:
		if m.update != nil {
			m.update.handleLoaded(msg)
		}
		return m, nil
	case updateInstalledMsg:
		if m.update != nil {
			m.update.handleInstalled(msg)
		}
		return m, nil
	case updateDownloadedMsg:
		if m.update != nil {
			return m, m.update.handleDownloaded(msg)
		}
		return m, nil
	case aboutLoadedMsg:
		if m.about != nil {
			m.about.handleLoaded(msg)
		}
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
		if m.screen == ScreenUpdate && m.update != nil && (m.update.installing || m.update.downloading || m.update.verifying) {
			return m, nil
		}
		return m, tea.Quit
	}
	if m.pending != actionNone {
		return m.handleYN(key)
	}
	if m.screen == ScreenResult {
		return m.handleResult(key)
	}
	if m.nav {
		return m.handleNav(key)
	}
	if m.screen == ScreenFilePicker {
		return m.handleFilePicker(key)
	}
	if m.screen == ScreenUpdate {
		return m.handleUpdate(key)
	}
	if m.screen == ScreenAbout {
		return m.handleAbout(key)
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
	switch key {
	case "f1":
		m.nav = true
		m.navIndex = 0
		return m, nil
	case "?":
		m.help = true
		return m, nil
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
		m.clampHorizontal()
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
	case "left", "h":
		m.hOffset--
		m.clampHorizontal()
	case "right", "l":
		m.hOffset++
		m.clampHorizontal()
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

func (m Model) handleUpdate(key string) (tea.Model, tea.Cmd) {
	if m.update == nil {
		m.update = newUpdateModel()
	}
	if m.update.installing || m.update.downloading || m.update.verifying {
		return m, nil
	}
	if m.update.confirm != updateConfirmNone {
		return m.handleUpdateConfirm(key)
	}
	switch key {
	case "f1":
		m.nav = true
		m.navIndex = 0
		return m, nil
	case "esc":
		if m.update.pkg != nil || m.update.pkgPath != "" || m.update.err != "" {
			m.update.pkg = nil
			m.update.pkgPath = ""
			m.update.err = ""
			m.update.installed = false
			m.update.confirm = updateConfirmNone
			m.update.relation = updateRelationUnknown
			m.update.addLog("已清除升级包。")
			return m, nil
		}
		m.screen = ScreenHome
		m.update = nil
	case "up", "k":
		if m.update.cursor > 0 {
			m.update.cursor--
		}
	case "down", "j":
		if m.update.cursor < 1 {
			m.update.cursor++
		}
	case "enter":
		if m.update.installed {
			return m, nil
		}
		if m.update.pkg != nil {
			m.update.confirm = updateConfirmVersion
			m.update.addLog("请确认安装包版本与当前版本；按 Y 继续，N/Esc 取消。")
			return m, nil
		}
		if m.update.cursor == 0 {
			return m.openUpdatePicker()
		}
		m.update.startDownload()
		return m, m.update.downloadCmd()
	case "r":
		return m.openUpdatePicker()
	case "pgup":
		m.update.logOffset -= 5
		if m.update.logOffset < 0 {
			m.update.logOffset = 0
		}
	case "pgdown":
		m.update.logOffset += 5
	}
	return m, nil
}

func (m Model) handleUpdateConfirm(key string) (tea.Model, tea.Cmd) {
	if m.update == nil {
		return m, nil
	}
	switch key {
	case "y", "Y":
		if m.update.confirm == updateConfirmVersion && m.update.needsSecondConfirm() {
			m.update.confirm = updateConfirmRollback
			m.update.addLog("[WARN] 已确认版本信息；回滚或未知版本关系需要第二次确认。")
			return m, nil
		}
		return m.startUpdateInstall()
	case "n", "N", "esc":
		m.update.confirm = updateConfirmNone
		m.update.addLog("已取消安装；升级包保留。")
	}
	return m, nil
}

func (m Model) startUpdateInstall() (tea.Model, tea.Cmd) {
	if m.update == nil || m.update.pkg == nil {
		return m, nil
	}
	m.update.confirm = updateConfirmNone
	m.update.installing = true
	m.update.err = ""
	m.update.addLog("版本确认完成，开始安装；安装阶段不要中断进程。")
	return m, m.update.installCmd()
}

func (m Model) openUpdatePicker() (tea.Model, tea.Cmd) {
	picker, cmd := newFilePicker(filePickRequest{
		Prompt:      "选择 neca 更新包（.tar.gz）",
		Mode:        filePickSingle,
		StartDir:    "/root",
		AllowedExts: []string{".tar.gz", ".tgz"},
		MaxFiles:    1,
	})
	m.filePicker = picker
	m.filePickReturn = ScreenUpdate
	m.screen = ScreenFilePicker
	return m, cmd
}

func (m Model) handleFilePicker(key string) (tea.Model, tea.Cmd) {
	if m.filePicker == nil {
		m.screen = ScreenUpdate
		return m, nil
	}
	cmd, result := m.filePicker.handleKey(key)
	if result == nil {
		return m, cmd
	}
	returnScreen := m.filePickReturn
	m.filePicker = nil
	m.screen = returnScreen
	if result.Canceled {
		return m, nil
	}
	if len(result.Paths) > 0 && m.update != nil {
		m.update.pkg = nil
		m.update.pkgPath = result.Paths[0]
		m.update.verifying = true
		m.update.installed = false
		m.update.confirm = updateConfirmNone
		m.update.relation = updateRelationUnknown
		m.update.addLog("已选择：" + result.Paths[0])
		m.update.addLog("正在校验签名与文件哈希…")
		return m, m.update.loadCmd(result.Paths[0])
	}
	return m, nil
}

func (m Model) updateView() string {
	if m.update == nil {
		return "升级窗口未初始化\n"
	}
	return m.update.view(m.width-4, m.height-4)
}

func (m Model) filePickerView() string {
	if m.filePicker == nil {
		return "文件选择窗口未初始化\n"
	}
	return m.filePicker.View(m.width-4, m.height-4)
}

func (m Model) aboutView() string {
	if m.about == nil {
		return "关于窗口未初始化\n"
	}
	return m.about.view(m.width-4, m.height-4)
}

func (m *Model) navRows() []navRow {
	rows := []navRow{
		{label: "概览", depth: 0, target: ScreenHome},
		{label: "证书", depth: 0, parent: true, id: "cert"},
	}
	if m.navCertOpen {
		rows = append(rows, navRow{label: "证书列表", depth: 1, target: ScreenList})
		rows = append(rows, navRow{label: "签发证书", depth: 1, target: ScreenIssue})
	}
	rows = append(rows, navRow{label: "设置", depth: 0, parent: true, id: "settings"})
	if m.navSettingsOpen {
		rows = append(rows, navRow{label: "更新软件", depth: 1, target: ScreenUpdate})
		rows = append(rows, navRow{label: "关于", depth: 1, target: ScreenAbout})
	}
	return rows
}

func (m Model) navGroupOpen(row navRow) bool {
	switch row.id {
	case "cert":
		return m.navCertOpen
	case "settings":
		return m.navSettingsOpen
	}
	return false
}

func (m *Model) setNavGroup(id string, open bool) {
	switch id {
	case "cert":
		m.navCertOpen = open
	case "settings":
		m.navSettingsOpen = open
	}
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
			m.setNavGroup(rows[m.navIndex].id, true)
		}
	case "left", "h":
		if rows[m.navIndex].parent {
			m.setNavGroup(rows[m.navIndex].id, false)
		} else {
			m.navIndex--
		}
	case "enter":
		row := rows[m.navIndex]
		if row.parent {
			m.setNavGroup(row.id, !m.navGroupOpen(row))
		} else {
			m.screen = row.target
			m.nav = false
			switch row.target {
			case ScreenIssue:
				m.issue = newIssueForm()
			case ScreenUpdate:
				m.update = newUpdateModel()
			case ScreenAbout:
				m.about = newAboutModel()
				return m, m.about.loadCmd()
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
	n := m.height - 10
	if n < 3 {
		return 3
	}
	return n
}

func (m Model) View() tea.View {
	if m.width < 72 || m.height < 18 {
		view := tea.NewView(fmt.Sprintf("终端尺寸不足\n\n当前：%d×%d    至少：72×18\n", m.width, m.height))
		view.AltScreen = true
		return view
	}
	view := tea.NewView(m.chromeView(m.screenView(), m.showStatusBand()))
	view.AltScreen = true
	return view
}

func (m Model) screenView() string {
	if m.busy {
		return m.busyView()
	}
	if m.pending != actionNone {
		return m.confirmView()
	}
	if m.screen == ScreenResult {
		return m.resultView()
	}
	if m.nav {
		return m.navView()
	}
	if m.help {
		return m.helpView()
	}
	switch m.screen {
	case ScreenList:
		return m.listView()
	case ScreenDetail:
		return m.detailView()
	case ScreenIssue:
		return m.issueView()
	case ScreenIssueReview:
		return m.issueReviewView()
	case ScreenUpdate:
		return m.updateView()
	case ScreenFilePicker:
		return m.filePickerView()
	case ScreenAbout:
		return m.aboutView()
	default:
		return m.homeView()
	}
}

// chromeView 用实线外框、状态栏和底部键位栏包住当前窗口。
func (m Model) chromeView(content string, statusBand bool) string {
	innerWidth := m.width - 4
	contentHeight := m.height - 4
	if statusBand {
		contentHeight -= 2
	}
	if innerWidth < 1 || contentHeight < 1 {
		return content
	}
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
	if len(lines) > contentHeight {
		lines = lines[:contentHeight]
	}
	for len(lines) < contentHeight {
		lines = append(lines, "")
	}
	border := strings.Repeat("─", m.width-2)
	out := make([]string, 0, m.height)
	out = append(out, "┌"+border+"┐")
	if statusBand {
		out = append(out, "│ "+pad(cut(m.statusLine(), innerWidth), innerWidth)+" │")
		out = append(out, "├"+border+"┤")
	}
	for _, line := range lines {
		out = append(out, "│ "+pad(cut(line, innerWidth), innerWidth)+" │")
	}
	out = append(out, "├"+border+"┤")
	out = append(out, "│ "+pad(cut(m.footerHint(), innerWidth), innerWidth)+" │")
	out = append(out, "└"+border+"┘")
	return strings.Join(out, "\n")
}

func (m Model) showStatusBand() bool {
	return m.screen == ScreenHome && !m.busy && m.pending == actionNone && !m.nav && !m.help
}

func (m Model) statusLine() string {
	return fmt.Sprintf("NECA %s  |  NECAT 运行中  |  root  |  CA: %s", version.Get().Version, m.caState())
}

func (m Model) footerHint() string {
	switch {
	case m.busy:
		return "[Ctrl+C] 退出"
	case m.pending != actionNone:
		return "Y/N 选择  [Enter] 提交  [Esc] 取消  [Ctrl+C] 退出"
	case m.screen == ScreenResult:
		return "[Enter]/[Esc] 返回列表  [Ctrl+C] 退出"
	case m.nav:
		return "↑/↓ 选择  [Enter] 进入  [Esc] 关闭  [Ctrl+C] 退出"
	case m.help:
		return "[?]/[Esc] 关闭  [Ctrl+C] 退出"
	case m.screen == ScreenUpdate && m.update != nil && m.update.downloading:
		return "下载中，请稍候（Ctrl+C 暂不可用）"
	case m.screen == ScreenUpdate && m.update != nil && m.update.verifying:
		return "校验中，请稍候（Ctrl+C 暂不可用）"
	case m.screen == ScreenUpdate && m.update != nil && m.update.installing:
		return "安装中，请稍候（Ctrl+C 暂不可用）"
	case m.screen == ScreenUpdate && m.update != nil && m.update.installed:
		return "[Esc] 返回  [Ctrl+C] 退出"
	case m.screen == ScreenUpdate && m.update != nil && m.update.confirm != updateConfirmNone:
		return "[Ctrl+C] 退出"
	case m.screen == ScreenUpdate && m.update != nil && m.update.pkg != nil:
		return "[Enter] 版本确认  [r] 重选  [Esc] 返回  [F1] 导航  [Ctrl+C] 退出"
	case m.screen == ScreenUpdate:
		return "[Enter] 选择  [↑/↓] 方式  [Esc] 返回  [F1] 导航  [Ctrl+C] 退出"
	case m.screen == ScreenAbout:
		return "[Esc] 返回  [F1] 导航  [Ctrl+C] 退出"
	case m.screen == ScreenFilePicker:
		return "↑↓ 移动  [Enter] 打开  [Space] 选择  [Tab] 按钮  [Esc] 取消  [Ctrl+C] 退出"
	}
	switch m.screen {
	case ScreenList:
		if m.listTable().maxOffset > 0 {
			return "[Enter] 详情 [↑↓] 选择 [PgUp/Dn] 翻页 [←→] 横移 [Esc] 返回 [^C] 退出"
		}
		return "[Enter] 详情 [j/k] 移动 [PgUp/PgDn] 翻页 [Esc] 返回 [Ctrl+C] 退出"
	case ScreenDetail:
		return "[r] 吊销  [t] 回收站  [Esc] 返回  [Ctrl+C] 退出"
	case ScreenIssue:
		return "Tab 切换  Enter 复核  F1 导航  Esc 取消  Ctrl+C 退出"
	case ScreenIssueReview:
		return "Enter 确认签发  Esc 返回修改  Ctrl+C 退出"
	default:
		return "[Enter] 列表  [i] 签发  [F1] 导航  [?] 帮助  [Ctrl+C] 退出"
	}
}

type listTableLayout struct {
	cn, status, expires, serial int
	available, total, offset    int
	maxOffset                   int
}

// listTable 依据证书内容计算自然列宽；不足时保留自然宽度并允许横向移动。
func (m Model) listTable() listTableLayout {
	const (
		fixed     = 5
		minCN     = 16
		minStatus = 6
		minExpiry = 14
		minSerial = 8
	)
	table := listTableLayout{cn: minCN, status: minStatus, expires: minExpiry, serial: minSerial}
	if m.result != nil {
		for _, c := range m.result.Certs {
			if n := runewidth.StringWidth(clean(c.CN)); n > table.cn {
				table.cn = n
			}
			if n := runewidth.StringWidth(clean(c.Status)); n > table.status {
				table.status = n
			}
			if n := runewidth.StringWidth(clean(c.Expires)); n > table.expires {
				table.expires = n
			}
			if n := runewidth.StringWidth(clean(c.Serial)); n > table.serial {
				table.serial = n
			}
		}
	}
	if table.cn > 64 {
		table.cn = 64
	}
	if table.status < minStatus {
		table.status = minStatus
	}
	if table.status > 12 {
		table.status = 12
	}
	if table.expires < minExpiry {
		table.expires = minExpiry
	}
	if table.expires > 24 {
		table.expires = 24
	}
	if table.serial < minSerial {
		table.serial = minSerial
	}
	if table.serial > 40 {
		table.serial = 40
	}
	table.available = m.width - 4
	if table.available < 1 {
		table.available = 1
	}
	natural := table.cn + table.status + table.expires + table.serial + fixed
	if natural < table.available {
		extra := table.available - natural
		cnExtra := extra * 50 / 100
		expiresExtra := extra * 20 / 100
		table.cn += cnExtra
		table.expires += expiresExtra
		table.serial += extra - cnExtra - expiresExtra
		natural = table.available
	}
	table.total = natural
	table.maxOffset = table.total - table.available
	if table.maxOffset < 0 {
		table.maxOffset = 0
	}
	table.offset = m.hOffset
	if table.offset < 0 {
		table.offset = 0
	}
	if table.offset > table.maxOffset {
		table.offset = table.maxOffset
	}
	return table
}

// listColumns 保留给测试和调用方使用，返回当前自然列宽。
func (m Model) listColumns() (cn, status, expires, serial int) {
	table := m.listTable()
	return table.cn, table.status, table.expires, table.serial
}

func (m *Model) clampHorizontal() {
	table := m.listTable()
	if m.hOffset < 0 {
		m.hOffset = 0
	}
	if m.hOffset > table.maxOffset {
		m.hOffset = table.maxOffset
	}
}

func (m Model) header(title string) string {
	return title + "\n\n"
}

func (m Model) caState() string {
	if m.err != nil {
		return "不可用"
	}
	return "正常"
}

func (m Model) homeView() string {
	var b strings.Builder
	b.WriteString("证书状态摘要\n\n")
	if m.loading {
		b.WriteString("正在读取证书…\n")
		return b.String()
	}
	if m.err != nil {
		b.WriteString("[ERR] 读取证书失败: " + cleanErr(m.err) + "\n")
		return b.String()
	}
	total, valid, revoked, unindexed := m.counts()
	fmt.Fprintf(&b, "证书总数  %d    有效  %d    已吊销  %d    未索引  %d\n", total, valid, revoked, unindexed)
	crl := 0
	if m.result != nil {
		crl = m.result.CRLRevoked
	}
	fmt.Fprintf(&b, "CRL 条目  %d\n", crl)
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
		return b.String()
	}
	if m.result == nil || len(m.result.Certs) == 0 {
		b.WriteString("尚无证书。\n")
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
	table := m.listTable()
	header := fmt.Sprintf("  %s %s %s %s", pad("CN", table.cn), pad("状态", table.status), pad("到期", table.expires), pad("序列号", table.serial))
	b.WriteString(windowDisplay(header, table.offset, table.available))
	b.WriteByte('\n')
	for i := m.listOffset; i < end; i++ {
		c := m.result.Certs[i]
		marker := " "
		if i == m.selected {
			marker = ">"
		}
		row := fmt.Sprintf("%s %s %s %s %s", marker, pad(cut(clean(c.CN), table.cn), table.cn), pad(cut(clean(c.Status), table.status), table.status), pad(cut(clean(c.Expires), table.expires), table.expires), pad(cut(clean(c.Serial), table.serial), table.serial))
		b.WriteString(selectableRow(windowDisplay(row, table.offset, table.available), table.available, i == m.selected))
		b.WriteByte('\n')
	}
	fmt.Fprintf(&b, "\n第 %d–%d 条 / 共 %d 条\n", m.listOffset+1, end, len(m.result.Certs))
	return b.String()
}

func (m Model) detailView() string {
	var b strings.Builder
	b.WriteString(m.header("证书详情"))
	if !m.hasSelection() {
		b.WriteString("未选择证书。\n")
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
			if m.navGroupOpen(row) {
				label += " [-]"
			} else {
				label += " [+]"
			}
		}
		row := fmt.Sprintf("%s %s%s", marker, indent, label)
		b.WriteString(selectableRow(row, m.width-4, i == m.navIndex))
		b.WriteByte('\n')
	}
	return b.String()
}

func (m Model) helpView() string {
	return "帮助\n\n" +
		"F1 快速导航（仅窗口）\n" +
		"? 帮助\n" +
		"Esc 返回/关闭\n" +
		"Ctrl+C 退出\n" +
		"R 刷新\n" +
		"j/k 移动；PgUp/PgDn 翻页；Enter 进入\n"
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
	if current := ansiWidth(s); current < width {
		return s + strings.Repeat(" ", width-current)
	}
	return s
}

func cut(s string, n int) string {
	return cutStyled(s, n)
}

// NewModelForUpdate 构造直接进入升级页的模型。
func NewModelForUpdate(service Service) Model {
	m := NewModel(service)
	m.screen = ScreenUpdate
	m.update = newUpdateModel()
	return m
}

// Run 启动 Bubble Tea 主循环。
func Run(service Service) error {
	_, err := tea.NewProgram(NewModel(service)).Run()
	return err
}

// RunForUpdate 启动直接进入升级页的 TUI。
func RunForUpdate(service Service) error {
	_, err := tea.NewProgram(NewModelForUpdate(service)).Run()
	return err
}
