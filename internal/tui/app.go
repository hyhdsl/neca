// 本文件实现 necat 的只读 Bubble Tea 模型：概览、证书列表、详情、F1 窗口导航和帮助。
package tui

import (
	"context"
	"fmt"
	"os"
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
	ScreenExpiring
	ScreenVerify
	ScreenTrash
	ScreenDownloads
	ScreenDeleteConfirm
	ScreenBackupVerify
	ScreenConfig
	ScreenWeb
	ScreenResult
	ScreenIssue
	ScreenIssueReview
	ScreenUpdate
	ScreenFilePicker
	ScreenAbout
	ScreenLanguage
	ScreenBackupCreate
	ScreenBackupRestore
	ScreenBackupResult
	ScreenMaintenance
	ScreenDoctor
	ScreenExport
	ScreenImport
	ScreenImportReview
	ScreenImportBatch
	ScreenImportBatchReview
)

type listLoadedMsg struct {
	result *core.ListResult
	err    error
}

type expiringLoadedMsg struct {
	days   int
	result *ExpiryView
	err    error
}

type verifyLoadedMsg struct {
	result *core.VerifyResult
	err    error
}

type trashLoadedMsg struct {
	entries []core.TrashEntry
	err     error
}

type downloadsLoadedMsg struct {
	entries []core.DownloadEntry
	err     error
}

type downloadsCleanedMsg struct {
	all     bool
	removed int
	err     error
}

type backupVerifyLoadedMsg struct {
	result *core.BackupVerifyResult
	err    error
}

type backupRestoreVerifyLoadedMsg struct {
	path   string
	result *core.BackupVerifyResult
	err    error
}

type backupCreateDoneMsg struct {
	result *BackupCreateResult
	err    error
}

type backupRestoreDoneMsg struct {
	result *core.BackupRestoreResult
	err    error
}

type configLoadedMsg struct {
	snapshot map[string]any
	err      error
}

type webStatusLoadedMsg struct {
	status *WebStatusView
	err    error
}

type deleteDoneMsg struct {
	cn     string
	purge  bool
	result *core.CertificateResult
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

	expiring        *ExpiryView
	expiringLoading bool
	expiringErr     error
	expiryDays      int

	verify        *core.VerifyResult
	verifyLoading bool
	verifyErr     error

	trashEntries  []core.TrashEntry
	trashLoading  bool
	trashErr      error
	trashSelected int
	trashOffset   int

	downloads         []core.DownloadEntry
	downloadsLoading  bool
	downloadsErr      error
	downloadsSelected int
	downloadsNotice   string

	deleteTarget string
	deletePurge  bool
	deleteInput  string
	deleteErr    error

	backupPath    string
	backupResult  *core.BackupVerifyResult
	backupLoading bool
	backupErr     error

	backupCreate        *backupCreateForm
	backupRestore       *backupRestoreForm
	backupCreateResult  *BackupCreateResult
	backupRestoreResult *core.BackupRestoreResult
	backupResultErr     error
	backupResultAction  pendingAction
	backupResultReturn  Screen

	pendingBackupRecipient string
	pendingBackupOut       string
	pendingBackupArchive   string
	pendingBackupTarget    string

	configRows     []string
	configSelected int
	configOffset   int
	configLoading  bool
	configErr      error
	configNotice   string

	webStatus      *WebStatusView
	webLoading     bool
	webErr         error
	webIdleEditing bool
	webIdle        *backupLineInput

	maintenanceStatus  *P0Status
	maintenanceLoading bool
	maintenanceErr     error

	doctorLoading bool
	doctorReport  *DoctorReport
	doctorErr     error

	exportForm   *exportForm
	exportBusy   bool
	exportNotice string
	exportErr    error

	importForm       *importForm
	importValidation *core.ImportValidation
	importBusy       bool
	importNotice     string
	importErr        error

	importBatchForm   *importBatchForm
	importBatchResult *core.BatchImportResult

	selected   int
	listOffset int
	hOffset    int

	help bool
	nav  bool

	navIndex        int
	navCertOpen     bool
	navSettingsOpen bool

	pending            pendingAction
	confirmFocus       confirmChoice
	pendingTrashID     string
	pendingTrashCN     string
	pendingConfigForce bool
	pendingWebIdle     string
	busy               bool
	lastAction         pendingAction
	actionResult       *core.CertificateResult
	actionDetail       string
	actionWarnings     []string
	actionErr          error

	issue *issueForm

	update            *updateModel
	quitAfterDownload bool
	filePicker        *filePickerModel
	filePickReturn    Screen
	backupPickTarget  bool
	about             *aboutModel
	languageIndex     int
	languageStatus    string
}

// NewModel 构造初始模型。
func NewModel(service Service) Model {
	return Model{
		service:         service,
		width:           100,
		height:          30,
		screen:          ScreenHome,
		loading:         true,
		expiryDays:      30,
		navCertOpen:     true,
		navSettingsOpen: true,
		languageIndex:   tuiCurrentLanguageIndex(),
	}
}

func (m Model) Init() tea.Cmd {
	return loadCmd(m.service)
}

func loadCmd(service Service) tea.Cmd {
	return func() tea.Msg {
		if service == nil {
			return listLoadedMsg{err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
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
	case updateProgressMsg:
		if m.update != nil && !msg.done && m.update.downloading && !m.update.downloadCanceled {
			m.update.downloadProgress = msg.received
			m.update.downloadTotal = msg.total
			if m.update.downloadCh != nil {
				return m, waitDownloadProgress(m.update.downloadCh)
			}
		}
		return m, nil
	case updateDownloadedMsg:
		if m.update != nil {
			cmd := m.update.handleDownloaded(msg)
			if m.quitAfterDownload {
				if m.update.pkgPath != "" {
					_ = os.Remove(m.update.pkgPath)
				}
				m.quitAfterDownload = false
				return m, tea.Quit
			}
			return m, cmd
		}
		return m, nil
	case aboutLoadedMsg:
		if m.about != nil {
			m.about.handleLoaded(msg)
		}
		return m, nil
	case expiringLoadedMsg:
		m.expiringLoading = false
		m.expiring = msg.result
		m.expiringErr = msg.err
		return m, nil
	case verifyLoadedMsg:
		m.verifyLoading = false
		m.verify = msg.result
		m.verifyErr = msg.err
		return m, nil
	case trashLoadedMsg:
		m.trashLoading = false
		m.trashEntries = msg.entries
		m.trashErr = msg.err
		m.clampTrashSelected()
		return m, nil
	case downloadsLoadedMsg:
		m.downloadsLoading = false
		m.downloads = msg.entries
		m.downloadsErr = msg.err
		if len(m.downloads) == 0 {
			m.downloadsSelected = 0
		} else if m.downloadsSelected >= len(m.downloads) {
			m.downloadsSelected = len(m.downloads) - 1
		}
		return m, nil
	case downloadsCleanedMsg:
		m.busy = false
		if msg.err != nil {
			m.downloadsNotice = clean(msg.err.Error())
		} else {
			m.downloadsNotice = fmt.Sprintf(tuiText("downloads.removed"), msg.removed)
		}
		m.screen = ScreenDownloads
		m.downloadsLoading = true
		return m, loadDownloadsCmd(m.service)
	case backupVerifyLoadedMsg:
		m.backupLoading = false
		m.backupResult = msg.result
		m.backupErr = msg.err
		return m, nil
	case backupRestoreVerifyLoadedMsg:
		if m.backupRestore != nil && strings.TrimSpace(m.backupRestore.archive.value) == msg.path {
			m.backupRestore.verifying = false
			m.backupRestore.verify = msg.result
			m.backupRestore.verifyErr = msg.err
		}
		return m, nil
	case backupCreateDoneMsg:
		m.busy = false
		m.backupCreateResult = msg.result
		m.backupResultErr = msg.err
		m.backupResultAction = actionBackupCreate
		m.backupResultReturn = ScreenBackupCreate
		m.screen = ScreenBackupResult
		return m, nil
	case backupRestoreDoneMsg:
		m.busy = false
		m.backupRestoreResult = msg.result
		m.backupResultErr = msg.err
		m.backupResultAction = actionBackupRestore
		m.backupResultReturn = ScreenBackupRestore
		if msg.err == nil && m.backupRestore != nil {
			m.backupRestore.target.value = ""
			m.backupRestore.target.cursor = 0
		}
		m.screen = ScreenBackupResult
		return m, nil
	case configLoadedMsg:
		m.configLoading = false
		m.configErr = msg.err
		m.configRows = flattenConfig(msg.snapshot)
		if len(m.configRows) == 0 {
			m.configSelected = 0
		} else if m.configSelected >= len(m.configRows) {
			m.configSelected = len(m.configRows) - 1
		}
		return m, nil
	case configReadDoneMsg:
		m.configLoading = false
		m.configErr = nil
		if msg.err != nil {
			m.configNotice = cleanErr(msg.err)
		} else {
			m.configNotice = maintenanceMessage(msg.result)
			for _, warning := range maintenanceWarnings(msg.result) {
				m.configNotice += "\n[WARN] " + clean(warning)
			}
		}
		return m, nil
	case webStatusLoadedMsg:
		m.webLoading = false
		m.webStatus = msg.status
		m.webErr = msg.err
		return m, nil
	case maintenanceLoadedMsg:
		m.maintenanceLoading = false
		m.maintenanceStatus = msg.status
		m.maintenanceErr = msg.err
		return m, nil
	case doctorLoadedMsg:
		m.doctorLoading = false
		m.doctorReport = msg.report
		m.doctorErr = msg.err
		return m, nil
	case exportDoneMsg:
		m.exportBusy = false
		if msg.err != nil {
			m.exportErr = msg.err
			return m, nil
		}
		m.exportErr = nil
		if msg.result != nil {
			m.exportNotice = fmt.Sprintf(tuiText("export.done"), msg.result.Count, msg.result.Path)
		}
		return m, nil
	case importValidatedMsg:
		m.importBusy = false
		m.importErr = msg.err
		m.importValidation = msg.validation
		if msg.err == nil {
			m.screen = ScreenImportReview
		}
		return m, nil
	case importDoneMsg:
		m.importBusy = false
		if msg.err != nil {
			m.importErr = msg.err
			m.screen = ScreenImport
			return m, nil
		}
		m.importErr = nil
		m.importValidation = nil
		if msg.result != nil {
			m.importNotice = fmt.Sprintf(tuiText("import.done"), msg.result.CN, msg.result.Serial)
		}
		m.screen = ScreenImport
		return m, nil
	case importBatchDoneMsg:
		m.importBusy = false
		if msg.err != nil {
			m.importErr = msg.err
			m.screen = ScreenImportBatch
			return m, nil
		}
		m.importErr = nil
		m.importBatchResult = msg.result
		if msg.dryRun {
			m.screen = ScreenImportBatchReview
			return m, nil
		}
		if msg.result != nil {
			m.importNotice = fmt.Sprintf(tuiText("import.batch_done"), msg.result.Succeeded, msg.result.Failed)
		}
		m.screen = ScreenImportBatch
		return m, nil
	case deleteDoneMsg:
		m.busy = false
		if msg.err != nil {
			m.deleteErr = msg.err
			return m, nil
		}
		if msg.purge {
			m.lastAction = actionPurge
		} else {
			m.lastAction = actionDelete
		}
		m.actionResult = msg.result
		m.actionErr = nil
		m.screen = ScreenResult
		return m, loadCmd(m.service)
	case actionDoneMsg:
		m.busy = false
		m.lastAction = msg.action
		m.actionResult = msg.result
		m.actionDetail = msg.detail
		m.actionWarnings = msg.warnings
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
		if m.busy && (m.lastAction == actionBackupCreate || m.lastAction == actionBackupRestore) {
			return m, nil
		}
		if m.screen == ScreenUpdate && m.update != nil && m.update.downloading {
			m.update.cancelDownload()
			m.quitAfterDownload = true
			return m, nil
		}
		if m.screen == ScreenUpdate && m.update != nil && (m.update.installing || m.update.verifying) {
			return m, nil
		}
		if m.screen == ScreenUpdate && m.update != nil && m.update.pkgFromGitHub && m.update.pkgPath != "" {
			_ = os.Remove(m.update.pkgPath)
			m.update.pkgPath = ""
			m.update.pkgFromGitHub = false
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
	if m.help {
		if key == "?" || key == "esc" {
			m.help = false
		}
		return m, nil
	}
	issueEditing := m.screen == ScreenIssue && m.issue != nil && m.issue.editing
	if key == "?" && m.screen != ScreenDeleteConfirm && !issueEditing {
		m.help = true
		return m, nil
	}
	if m.screen == ScreenUpdate {
		return m.handleUpdate(key)
	}
	if m.screen == ScreenAbout {
		return m.handleAbout(key)
	}
	if m.screen == ScreenLanguage {
		return m.handleLanguage(key)
	}
	if m.screen == ScreenExpiring {
		return m.handleExpiring(key)
	}
	if m.screen == ScreenVerify {
		return m.handleVerify(key)
	}
	if m.screen == ScreenTrash {
		return m.handleTrash(key)
	}
	if m.screen == ScreenDownloads {
		return m.handleDownloads(key)
	}
	if m.screen == ScreenDeleteConfirm {
		return m.handleDeleteConfirm(key)
	}
	if m.screen == ScreenBackupVerify {
		return m.handleBackupVerify(key)
	}
	if m.screen == ScreenBackupCreate {
		return m.handleBackupCreate(key)
	}
	if m.screen == ScreenBackupRestore {
		return m.handleBackupRestore(key)
	}
	if m.screen == ScreenBackupResult {
		return m.handleBackupResult(key)
	}
	if m.screen == ScreenConfig {
		return m.handleConfig(key)
	}
	if m.screen == ScreenWeb {
		return m.handleWeb(key)
	}
	if m.screen == ScreenMaintenance {
		return m.handleMaintenance(key)
	}
	if m.screen == ScreenDoctor {
		return m.handleDoctor(key)
	}
	if m.screen == ScreenExport {
		return m.handleExport(key)
	}
	if m.screen == ScreenImport {
		return m.handleImport(key)
	}
	if m.screen == ScreenImportReview {
		return m.handleImportReview(key)
	}
	if m.screen == ScreenImportBatch {
		return m.handleImportBatch(key)
	}
	if m.screen == ScreenImportBatchReview {
		return m.handleImportBatchReview(key)
	}
	if m.screen == ScreenIssue {
		return m.handleIssue(key)
	}
	if m.screen == ScreenIssueReview {
		return m.handleIssueReview(key)
	}
	switch key {
	case "f1":
		m.nav = true
		m.navIndex = 0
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
		m.loading = true
		m.err = nil
		return m, loadCmd(m.service)
	case "v":
		if m.hasSelection() {
			m.beginAction(actionRevoke)
		}
	case "u":
		if m.hasSelection() {
			m.beginAction(actionUnrevoke)
		}
	case "t":
		if m.hasSelection() {
			m.beginAction(actionTrash)
		}
	case "e":
		if m.hasSelection() {
			m.issue = newIssueForm()
			m.issue.reissue = true
			m.issue.cn = m.result.Certs[m.selected].CN
			m.screen = ScreenIssue
		}
	case "p":
		if m.hasSelection() {
			c := m.result.Certs[m.selected]
			m.issue = newIssueForm()
			m.issue.packageMode = true
			m.issue.cn = c.CN
			m.issue.platforms = platformsFromSummary(c.Platforms)
			m.screen = ScreenIssue
		}
	case "a":
		if m.hasSelection() {
			c := m.result.Certs[m.selected]
			m.issue = newIssueForm()
			m.issue.addMode = true
			m.issue.cn = c.CN
			m.issue.platforms = platformsFromSummary(c.Platforms)
			m.screen = ScreenIssue
		}
	case "d":
		if m.hasSelection() {
			m.beginDelete(m.result.Certs[m.selected].CN, false)
		}
	case "D":
		if m.hasSelection() {
			m.beginDelete(m.result.Certs[m.selected].CN, true)
		}
	}
	return m, nil
}

func (m Model) handleUpdate(key string) (tea.Model, tea.Cmd) {
	if m.update == nil {
		m.update = newUpdateModel()
	}
	if m.update.downloading {
		switch key {
		case "esc", "x":
			m.update.cancelDownload()
		}
		return m, nil
	}
	if m.update.installing || m.update.verifying {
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
			if m.update.pkgFromGitHub && m.update.pkgPath != "" {
				_ = os.Remove(m.update.pkgPath)
			}
			m.update.pkg = nil
			m.update.pkgPath = ""
			m.update.pkgFromGitHub = false
			m.update.err = ""
			m.update.installed = false
			m.update.confirm = updateConfirmNone
			m.update.relation = updateRelationUnknown
			m.update.addLog(tuiText("app.package_cleared"))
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
			m.update.confirmFocus = confirmNo
			m.update.addLog(tuiText("app.confirm_the_package_version_against_the_current_versio"))
			return m, nil
		}
		if m.update.cursor == 0 {
			return m.openUpdatePicker()
		}
		m.update.startDownload()
		return m, m.update.downloadCmd()
	case "o":
		return m.openUpdatePicker()
	case "x":
		m.update.clearCache()
		return m, nil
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
	dialog := yesNoDialog{Focus: m.update.confirmFocus}
	decision := dialog.HandleKey(key)
	m.update.confirmFocus = dialog.Focus
	if decision == confirmCanceled {
		m.update.confirm = updateConfirmNone
		m.update.confirmFocus = confirmNo
		m.update.addLog(tuiText("app.installation_cancelled_package_retained"))
		return m, nil
	}
	if decision != confirmAccepted {
		return m, nil
	}
	if m.update.confirm == updateConfirmVersion && m.update.needsSecondConfirm() {
		m.update.confirm = updateConfirmRollback
		m.update.confirmFocus = confirmNo
		m.update.addLog(tuiText("app.version_information_confirmed_rollback_or_unknown_rela"))
		return m, nil
	}
	return m.startUpdateInstall()
}

func (m Model) startUpdateInstall() (tea.Model, tea.Cmd) {
	if m.update == nil || m.update.pkg == nil {
		return m, nil
	}
	m.update.confirm = updateConfirmNone
	m.update.confirmFocus = confirmNo
	m.update.installing = true
	m.update.err = ""
	m.update.addLog(tuiText("app.version_confirmed_starting_installation_do_not_interru"))
	return m, m.update.installCmd()
}

func (m Model) openUpdatePicker() (tea.Model, tea.Cmd) {
	picker, cmd := newFilePicker(filePickRequest{
		Prompt:      tuiText("app.select_a_neca_update_package"),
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
		m.backupPickTarget = false
		return m, nil
	}
	if len(result.Paths) == 0 {
		return m, nil
	}
	switch returnScreen {
	case ScreenUpdate:
		if m.update != nil {
			m.update.pkg = nil
			m.update.pkgPath = result.Paths[0]
			m.update.verifying = true
			m.update.installed = false
			m.update.confirm = updateConfirmNone
			m.update.relation = updateRelationUnknown
			m.update.addLog(tuiText("app.selected") + result.Paths[0])
			m.update.addLog(tuiText("app.verifying_signature_and_file_hashes"))
			return m, m.update.loadCmd(result.Paths[0])
		}
	case ScreenBackupVerify:
		m.backupPath = result.Paths[0]
		m.backupLoading = true
		m.backupResult = nil
		m.backupErr = nil
		return m, loadBackupVerifyCmd(m.service, m.backupPath)
	case ScreenBackupCreate:
		if m.backupCreate == nil {
			m.backupCreate = newBackupCreateForm()
		}
		dir := result.Paths[0]
		m.backupCreate.dir.value = dir
		m.backupCreate.dir.cursor = len([]rune(dir))
		if strings.TrimSpace(m.backupCreate.name.value) == "" {
			name := defaultBackupFilename()
			m.backupCreate.name.value = name
			m.backupCreate.name.cursor = len([]rune(name))
		}
		m.backupCreate.focus = 1
		m.backupCreate.err = nil
		return m, nil
	case ScreenBackupRestore:
		if m.backupPickTarget {
			m.backupPickTarget = false
			if m.backupRestore == nil {
				m.backupRestore = newBackupRestoreForm()
			}
			target := defaultRestoreTarget(result.Paths[0])
			m.backupRestore.target.value = target
			m.backupRestore.target.cursor = len([]rune(target))
			m.backupRestore.focus = 1
			m.backupRestore.err = nil
			return m, nil
		}
		if m.backupRestore == nil {
			m.backupRestore = newBackupRestoreForm()
		}
		m.backupRestore.archive.value = result.Paths[0]
		m.backupRestore.archive.cursor = len([]rune(result.Paths[0]))
		m.backupRestore.verify = nil
		m.backupRestore.verifyErr = nil
		m.backupRestore.verifying = true
		m.backupRestore.err = nil
		m.backupRestore.focus = 1
		return m, loadBackupRestoreVerifyCmd(m.service, result.Paths[0])
	}
	return m, nil
}

func (m Model) updateView() string {
	if m.update == nil {
		return tuiText("app.update_window_not_initialized")
	}
	return m.update.view(m.width-4, m.height-4)
}

func (m Model) filePickerView() string {
	if m.filePicker == nil {
		return tuiText("app.file_picker_window_not_initialized")
	}
	return m.filePicker.View(m.width-4, m.height-4)
}

func (m Model) aboutView() string {
	if m.about == nil {
		return tuiText("app.about_window_not_initialized")
	}
	return m.about.view(m.width-4, m.height-4)
}

func (m *Model) navRows() []navRow {
	rows := []navRow{
		{label: tuiText("app.overview"), depth: 0, target: ScreenHome},
		{label: tuiText("app.certificates"), depth: 0, parent: true, id: "cert"},
	}
	if m.navCertOpen {
		rows = append(rows, navRow{label: tuiText("list.title"), depth: 1, target: ScreenList})
		rows = append(rows, navRow{label: tuiText("app.expiring"), depth: 1, target: ScreenExpiring})
		rows = append(rows, navRow{label: tuiText("app.verify"), depth: 1, target: ScreenVerify})
		rows = append(rows, navRow{label: tuiText("app.trash"), depth: 1, target: ScreenTrash})
		rows = append(rows, navRow{label: tuiText("app.downloads"), depth: 1, target: ScreenDownloads})
		rows = append(rows, navRow{label: tuiText("actions.issue_certificate"), depth: 1, target: ScreenIssue})
	}
	rows = append(rows, navRow{label: tuiText("app.settings"), depth: 0, parent: true, id: "settings"})
	if m.navSettingsOpen {
		rows = append(rows, navRow{label: tuiText("app.language"), depth: 1, target: ScreenLanguage})
		rows = append(rows, navRow{label: tuiText("app.config"), depth: 1, target: ScreenConfig})
		rows = append(rows, navRow{label: tuiText("app.web_status"), depth: 1, target: ScreenWeb})
		rows = append(rows, navRow{label: tuiText("app.backup_verify"), depth: 1, target: ScreenBackupVerify})
		rows = append(rows, navRow{label: tuiText("app.backup_create"), depth: 1, target: ScreenBackupCreate})
		rows = append(rows, navRow{label: tuiText("app.backup_restore"), depth: 1, target: ScreenBackupRestore})
		rows = append(rows, navRow{label: tuiText("app.update_software"), depth: 1, target: ScreenUpdate})
		rows = append(rows, navRow{label: tuiText("app.about"), depth: 1, target: ScreenAbout})
		rows = append(rows, navRow{label: tuiText("app.maintenance"), depth: 1, target: ScreenMaintenance})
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
	case "g":
		m.navIndex = 0
	case "G":
		m.navIndex = len(rows) - 1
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
			case ScreenExpiring:
				m.expiringLoading = true
				m.expiringErr = nil
				return m, loadExpiringCmd(m.service, m.expiryDays)
			case ScreenVerify:
				m.verifyLoading = true
				m.verifyErr = nil
				return m, loadVerifyCmd(m.service)
			case ScreenTrash:
				m.trashLoading = true
				m.trashErr = nil
				return m, loadTrashCmd(m.service)
			case ScreenDownloads:
				m.downloadsLoading = true
				m.downloadsErr = nil
				m.downloadsNotice = ""
				return m, loadDownloadsCmd(m.service)
			case ScreenIssue:
				m.issue = newIssueForm()
			case ScreenUpdate:
				m.update = newUpdateModel()
			case ScreenConfig:
				m.configLoading = true
				m.configErr = nil
				return m, loadConfigCmd(m.service)
			case ScreenWeb:
				m.webLoading = true
				m.webErr = nil
				return m, loadWebStatusCmd(m.service)
			case ScreenBackupVerify:
				m.backupErr = nil
			case ScreenBackupCreate:
				m.backupCreate = newBackupCreateForm()
			case ScreenBackupRestore:
				m.backupRestore = newBackupRestoreForm()
			case ScreenAbout:
				m.about = newAboutModel(m.service)
				return m, m.about.loadCmd()
			case ScreenMaintenance:
				m.maintenanceLoading = true
				m.maintenanceErr = nil
				return m, loadMaintenanceCmd(m.service)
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

// platformsFromSummary 把列表中的平台摘要还原为多选值，忽略未知/空项。
func platformsFromSummary(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '，' })
	platforms, err := core.NormalizePlatforms(parts)
	if err != nil {
		return nil
	}
	return platforms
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
		view := tea.NewView(fmt.Sprintf(tuiText("app.terminal_too_small_current_minimum_72_18"), m.width, m.height))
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
	case ScreenExpiring:
		return m.expiringView()
	case ScreenVerify:
		return m.verifyView()
	case ScreenTrash:
		return m.trashView()
	case ScreenDownloads:
		return m.downloadsView()
	case ScreenDeleteConfirm:
		return m.deleteView()
	case ScreenBackupVerify:
		return m.backupVerifyView()
	case ScreenBackupCreate:
		return m.backupCreateView()
	case ScreenBackupRestore:
		return m.backupRestoreView()
	case ScreenBackupResult:
		return m.backupResultView()
	case ScreenConfig:
		return m.configView()
	case ScreenWeb:
		return m.webView()
	case ScreenMaintenance:
		return m.maintenanceView()
	case ScreenDoctor:
		return m.doctorView()
	case ScreenExport:
		return m.exportView()
	case ScreenImport:
		return m.importView()
	case ScreenImportReview:
		return m.importReviewView()
	case ScreenImportBatch:
		return m.importBatchView()
	case ScreenImportBatchReview:
		return m.importBatchReviewView()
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
	case ScreenLanguage:
		return m.languageView()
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
	return fmt.Sprintf(tuiText("app.neca_necat_running_root_ca"), version.Get().Version, m.caState())
}

func (m Model) footerHint() string {
	switch {
	case m.busy:
		if m.lastAction == actionBackupCreate || m.lastAction == actionBackupRestore {
			return tuiText("app.backup_working_ctrl_c_disabled")
		}
		return tuiText("app.quit")
	case m.pending != actionNone:
		return tuiText("app.select_enter_confirm_y_n_shortcut_esc_cancel_quit")
	case m.screen == ScreenResult:
		return tuiText("app.footer_back_list")
	case m.nav:
		return tuiText("app.select_open_close_quit")
	case m.help:
		return tuiText("app.close_quit")
	case m.screen == ScreenUpdate && m.update != nil && m.update.downloading:
		if m.quitAfterDownload {
			return tuiText("app.cancelling_download_and_quitting")
		}
		if m.update.downloadCanceled {
			return tuiText("app.cancelling_download")
		}
		return tuiText("app.esc_cancel_download_ctrl_c_cancel_and_quit")
	case m.screen == ScreenUpdate && m.update != nil && m.update.verifying:
		return tuiText("app.verifying_please_wait")
	case m.screen == ScreenUpdate && m.update != nil && m.update.installing:
		return tuiText("app.installing_please_wait")
	case m.screen == ScreenUpdate && m.update != nil && m.update.installed:
		return tuiText("app.back_quit")
	case m.screen == ScreenUpdate && m.update != nil && m.update.confirm != updateConfirmNone:
		return tuiText("app.select_enter_confirm_y_n_shortcut_esc_cancel_quit")
	case m.screen == ScreenUpdate && m.update != nil && m.update.pkg != nil:
		return tuiText("update.footer_confirm")
	case m.screen == ScreenUpdate:
		return tuiText("app.footer_select")
	case m.screen == ScreenAbout:
		return tuiText("app.back_navigate_quit")
	case m.screen == ScreenLanguage:
		return tuiText("app.select_enter_apply_esc_back_ctrl_c_quit")
	case m.screen == ScreenExpiring:
		return tuiText("app.footer_expiring")
	case m.screen == ScreenVerify:
		return tuiText("app.footer_verify")
	case m.screen == ScreenTrash:
		return tuiText("app.footer_trash")
	case m.screen == ScreenDownloads:
		return tuiText("app.footer_downloads")
	case m.screen == ScreenDeleteConfirm:
		return tuiText("app.footer_delete_confirm")
	case m.screen == ScreenBackupVerify:
		return tuiText("app.footer_backup_verify")
	case m.screen == ScreenBackupCreate:
		return tuiText("app.footer_backup_create")
	case m.screen == ScreenBackupRestore:
		return tuiText("app.footer_backup_restore")
	case m.screen == ScreenBackupResult:
		return tuiText("app.footer_backup_result")
	case m.screen == ScreenConfig:
		return tuiText("app.footer_config")
	case m.screen == ScreenWeb:
		return tuiText("app.footer_web")
	case m.screen == ScreenMaintenance:
		return tuiText("app.footer_maintenance")
	case m.screen == ScreenDoctor:
		return tuiText("app.footer_doctor")
	case m.screen == ScreenExport:
		return tuiText("app.footer_export")
	case m.screen == ScreenImport:
		return tuiText("app.footer_import")
	case m.screen == ScreenImportReview:
		return tuiText("app.footer_import_review")
	case m.screen == ScreenImportBatch:
		return tuiText("app.footer_import_batch")
	case m.screen == ScreenImportBatchReview:
		return tuiText("app.footer_import_batch_review")
	case m.screen == ScreenFilePicker:
		if m.filePicker != nil && m.filePicker.detailOpen {
			return tuiText("app.select_enter_confirm_esc_back_ctrl_c_quit")
		}
		if m.filePicker != nil && m.filePicker.pathEditing {
			return tuiText("app.enter_jump_ctrl_u_clear_esc_cancel_edit_ctrl_c_quit")
		}
		if m.filePicker != nil && m.filePicker.focus == filePickSelected {
			return tuiText("app.move_space_delete_remove_i_details_tab_button_esc_canc")
		}
		return tuiText("app.move_enter_open_select_space_mark_i_details_path_tab_b")
	}
	switch m.screen {
	case ScreenList:
		if m.listTable().maxOffset > 0 {
			return tuiText("app.footer_details")
		}
		return tuiText("app.footer_details_jk")
	case ScreenDetail:
		return tuiText("app.detail_actions")
	case ScreenIssue:
		if m.issue != nil && m.issue.editing {
			if m.issue.focus == issueFieldPlatforms {
				return tuiText("app.space_toggle_move_enter_finish_esc_cancel_field_ctrl_c")
			}
			if m.issue.focus == issueFieldInstallers || m.issue.focus == issueFieldP12 {
				return tuiText("app.select_space_choose_enter_finish_esc_cancel_field_ctrl")
			}
			return tuiText("app.move_enter_finish_esc_cancel_field_ctrl_c_quit")
		}
		return tuiText("app.select_enter_edit_review_esc_back_f1_navigate_ctrl_c_q")
	case ScreenIssueReview:
		return tuiText("app.enter_confirm_issue_esc_back_to_edit_ctrl_c_quit")
	default:
		return tuiText("app.footer_list")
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
			if n := runewidth.StringWidth(clean(tuiStatusText(c.Status))); n > table.status {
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
		return tuiText("app.unavailable")
	}
	return tuiText("app.ok")
}

func (m Model) homeView() string {
	var b strings.Builder
	b.WriteString(tuiText("app.certificate_status_summary"))
	if m.loading {
		b.WriteString(tuiText("app.reading_certificates"))
		return b.String()
	}
	if m.err != nil {
		width := m.width - 4
		if width < 24 {
			width = 24
		}
		b.WriteString(strings.Join(eventLines(tuiText("app.failed_to_read_certificates")+cleanErr(m.err), width), "\n"))
		b.WriteString("\n")
		return b.String()
	}
	total, valid, revoked, unindexed := m.counts()
	fmt.Fprintf(&b, tuiText("app.total_valid_revoked_unindexed"), total, valid, revoked, unindexed)
	crl := 0
	if m.result != nil {
		crl = m.result.CRLRevoked
	}
	fmt.Fprintf(&b, tuiText("app.crl_entries"), crl)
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
	b.WriteString(m.header(tuiText("list.title")))
	if m.loading {
		b.WriteString(tuiText("app.reading_certificates"))
		return b.String()
	}
	if m.err != nil {
		width := m.width - 4
		if width < 24 {
			width = 24
		}
		b.WriteString(strings.Join(eventLines(tuiText("app.failed_to_read_certificates")+cleanErr(m.err), width), "\n"))
		b.WriteString("\n")
		return b.String()
	}
	if m.result == nil || len(m.result.Certs) == 0 {
		b.WriteString(tuiText("app.no_certificates_yet"))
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
	header := fmt.Sprintf("  %s %s %s %s", pad("CN", table.cn), pad(tuiText("list.status_header"), table.status), pad(tuiText("list.status_expired"), table.expires), pad(tuiText("list.serial_header"), table.serial))
	b.WriteString(windowDisplay(header, table.offset, table.available))
	b.WriteByte('\n')
	for i := m.listOffset; i < end; i++ {
		c := m.result.Certs[i]
		marker := " "
		if i == m.selected {
			marker = ">"
		}
		row := fmt.Sprintf("%s %s %s %s %s", marker, pad(cut(clean(c.CN), table.cn), table.cn), pad(cut(clean(tuiStatusText(c.Status)), table.status), table.status), pad(cut(clean(c.Expires), table.expires), table.expires), pad(cut(clean(c.Serial), table.serial), table.serial))
		b.WriteString(selectableRow(windowDisplay(row, table.offset, table.available), table.available, i == m.selected))
		b.WriteByte('\n')
	}
	fmt.Fprintf(&b, tuiText("app.rows_of"), m.listOffset+1, end, len(m.result.Certs))
	return b.String()
}

func (m Model) detailView() string {
	var b strings.Builder
	b.WriteString(m.header(tuiText("list.detail_title")))
	if !m.hasSelection() {
		b.WriteString(tuiText("app.no_certificate_selected"))
		return b.String()
	}
	c := m.result.Certs[m.selected]
	fmt.Fprintf(&b, "CN:      %s\n", clean(c.CN))
	fmt.Fprintf(&b, tuiText("app.status"), tuiStatusText(c.Status))
	fmt.Fprintf(&b, tuiText("actions.serial_2"), c.Serial)
	fmt.Fprintf(&b, tuiText("app.platforms"), clean(c.Platforms))
	fmt.Fprintf(&b, tuiText("app.expires"), clean(c.Expires))
	if c.Note != "" {
		fmt.Fprintf(&b, tuiText("app.note"), clean(c.Note))
	}
	return b.String()
}

func (m Model) navView() string {
	var b strings.Builder
	b.WriteString(tuiText("nav.title"))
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
	return tuiText("help.title") +
		tuiText("app.f1_quick_navigation") +
		tuiText("help.hint") +
		tuiText("app.esc_back_close") +
		tuiText("common.footer_quit") +
		tuiText("app.r_refresh") +
		tuiText("app.j_k_move_pgup_pgdn_page_enter_open")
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
