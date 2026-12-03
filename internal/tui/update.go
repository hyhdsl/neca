// 本文件实现 necat 的升级页面：本地签名包校验、安装日志和状态展示。
package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	tea "charm.land/bubbletea/v2"
	necaupdate "github.com/hyhdsl/neca/internal/update"
	"github.com/hyhdsl/neca/internal/version"
)

const maxUpdateLogLines = 120

type updateRelation int

const (
	updateRelationUnknown updateRelation = iota
	updateRelationUpgrade
	updateRelationSame
	updateRelationRollback
)

func (r updateRelation) label() string {
	switch r {
	case updateRelationUpgrade:
		return tuiText("update.upgrade")
	case updateRelationSame:
		return tuiText("update.same_version")
	case updateRelationRollback:
		return tuiText("update.rollback")
	default:
		return tuiText("update.versions_not_comparable")
	}
}

type updateConfirm int

const (
	updateConfirmNone updateConfirm = iota
	updateConfirmVersion
	updateConfirmRollback
)

type updateModel struct {
	cursor      int
	pkgPath     string
	pkg         *necaupdate.Package
	log         []string
	logOffset   int
	installing  bool
	downloading bool
	verifying   bool
	installed   bool
	err         string

	currentVersion   string
	relation         updateRelation
	confirm          updateConfirm
	confirmFocus     confirmChoice
	downloadProgress int64
	downloadTotal    int64
	downloadCancel   context.CancelFunc
	downloadCh       chan necaupdate.DownloadProgress
	downloadCanceled bool
	pkgFromGitHub    bool
}

type updateLoadedMsg struct {
	path        string
	pkg         *necaupdate.Package
	err         error
	removeAfter bool
}

type updateDownloadedMsg struct {
	path string
	err  error
}

type updateProgressMsg struct {
	received int64
	total    int64
	done     bool
}

type updateInstalledMsg struct {
	err error
}

func newUpdateModel() *updateModel {
	return &updateModel{
		currentVersion: version.Get().Version,
		log:            []string{tuiText("update.select_an_update_method")},
	}
}

func classifyVersion(current, pkg string) updateRelation {
	if !necaupdate.VersionsComparable(current, pkg) {
		return updateRelationUnknown
	}
	switch necaupdate.CompareVersions(pkg, current) {
	case 1:
		return updateRelationUpgrade
	case 0:
		return updateRelationSame
	default:
		return updateRelationRollback
	}
}

func (u *updateModel) needsSecondConfirm() bool {
	return u.relation == updateRelationRollback || u.relation == updateRelationUnknown
}

func (u *updateModel) addLog(line string) {
	line = canonicalEventLine(line)
	if line == "[INFO] " || line == "" {
		return
	}
	u.log = append(u.log, line)
	if len(u.log) > maxUpdateLogLines {
		u.log = u.log[len(u.log)-maxUpdateLogLines:]
	}
	u.logOffset = 0
}

func (u *updateModel) loadCmd(path string) tea.Cmd {
	return u.loadCmdWithCleanup(path, false)
}

func (u *updateModel) loadDownloadedCmd(path string) tea.Cmd {
	return u.loadCmdWithCleanup(path, false)
}

func (u *updateModel) loadCmdWithCleanup(path string, removeAfter bool) tea.Cmd {
	return func() tea.Msg {
		pkg, err := necaupdate.LoadPackage(path)
		return updateLoadedMsg{path: path, pkg: pkg, err: err, removeAfter: removeAfter}
	}
}

func (u *updateModel) downloadCmd() tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	u.downloadCancel = cancel
	u.downloadCanceled = false
	u.downloadProgress = 0
	u.downloadTotal = 0
	ch := make(chan necaupdate.DownloadProgress, 16)
	u.downloadCh = ch
	return tea.Batch(
		func() tea.Msg {
			path, err := necaupdate.DownloadGitHubPackageWithProgress(ctx, runtime.GOARCH, func(progress necaupdate.DownloadProgress) {
				select {
				case ch <- progress:
				default:
				}
			})
			close(ch)
			return updateDownloadedMsg{path: path, err: err}
		},
		waitDownloadProgress(ch),
	)
}

func waitDownloadProgress(ch <-chan necaupdate.DownloadProgress) tea.Cmd {
	return func() tea.Msg {
		progress, ok := <-ch
		if !ok {
			return updateProgressMsg{done: true}
		}
		return updateProgressMsg{received: progress.Received, total: progress.Total}
	}
}

func (u *updateModel) cancelDownload() {
	if !u.downloading || u.downloadCanceled {
		return
	}
	u.downloadCanceled = true
	if u.downloadCancel != nil {
		u.downloadCancel()
		u.downloadCancel = nil
	}
	u.addLog(tuiText("update.cancelling_download_waiting_for_temporary_file_cleanup"))
}

func (u *updateModel) clearCache() {
	if u.downloading {
		u.cancelDownload()
		return
	}
	if u.pkgPath == "" {
		u.addLog(tuiText("update.there_is_no_download_cache_to_clear"))
		return
	}
	if !u.pkgFromGitHub {
		u.addLog(tuiText("update.the_current_package_was_selected_manually_local_file_n"))
		return
	}
	if err := os.Remove(u.pkgPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		u.addLog(tuiText("update.failed_to_clear_download_cache") + err.Error())
		return
	}
	u.addLog(tuiText("update.download_cache_cleared"))
	u.pkg = nil
	u.pkgPath = ""
	u.pkgFromGitHub = false
	u.installed = false
	u.relation = updateRelationUnknown
	u.err = ""
}

func (u *updateModel) startDownload() {
	u.downloading = true
	u.verifying = false
	u.pkg = nil
	u.pkgPath = ""
	u.pkgFromGitHub = false
	u.downloadProgress = 0
	u.downloadTotal = 0
	u.downloadCanceled = false
	u.installed = false
	u.confirm = updateConfirmNone
	u.relation = updateRelationUnknown
	u.err = ""
	u.addLog(tuiText("update.downloading_the_stable_update_package_from_github"))
}

func (u *updateModel) handleDownloaded(msg updateDownloadedMsg) tea.Cmd {
	u.downloading = false
	u.downloadCancel = nil
	u.downloadCh = nil
	u.downloadProgress = 0
	u.downloadTotal = 0
	u.verifying = false
	if u.downloadCanceled {
		u.downloadCanceled = false
		if msg.path != "" {
			_ = os.Remove(msg.path)
		}
		u.addLog(tuiText("update.download_cancelled_temporary_file_cleaned_up"))
		return nil
	}
	if msg.err != nil {
		u.err = msg.err.Error()
		u.addLog(tuiText("update.github_download_failed") + msg.err.Error())
		return nil
	}
	u.pkgFromGitHub = true
	u.pkgPath = msg.path
	u.verifying = true
	u.pkg = nil
	u.installed = false
	u.confirm = updateConfirmNone
	u.relation = updateRelationUnknown
	u.err = ""
	u.addLog(tuiText("update.download_complete_verifying_signature_and_file_hashes"))
	return u.loadDownloadedCmd(msg.path)
}

func (u *updateModel) downloadStatus() string {
	if u.downloadCanceled {
		return tuiText("app.cancelling_download")
	}
	received := formatDownloadSize(u.downloadProgress)
	if u.downloadTotal <= 0 {
		return "--% " + received
	}
	percent := int(float64(u.downloadProgress) * 100 / float64(u.downloadTotal))
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	return fmt.Sprintf("%d%% %s/%s", percent, received, formatDownloadSize(u.downloadTotal))
}

func formatDownloadSize(n int64) string {
	if n < 0 {
		n = 0
	}
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1fG", float64(n)/float64(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1fM", float64(n)/float64(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0fK", float64(n)/float64(1<<10))
	default:
		return fmt.Sprintf("%dB", n)
	}
}

func (u *updateModel) installCmd() tea.Cmd {
	pkg := u.pkg
	current := u.currentVersion
	if current == "" {
		current = version.Get().Version
	}
	allowDowngrade := u.relation == updateRelationRollback || u.relation == updateRelationUnknown
	return func() tea.Msg {
		if pkg == nil {
			return updateInstalledMsg{err: fmt.Errorf("%s", tuiText("update.no_installable_update_package"))}
		}
		err := necaupdate.InstallPackage(pkg, necaupdate.InstallOptions{
			CurrentVersion: current,
			AllowDowngrade: allowDowngrade,
		})
		return updateInstalledMsg{err: err}
	}
}

func (u *updateModel) handleLoaded(msg updateLoadedMsg) {
	u.verifying = false
	if msg.removeAfter {
		defer os.Remove(msg.path)
	}
	if msg.err != nil {
		u.pkg = nil
		u.err = msg.err.Error()
		u.confirm = updateConfirmNone
		u.relation = updateRelationUnknown
		u.addLog("[ERROR] " + msg.err.Error())
		return
	}
	u.pkg = msg.pkg
	u.pkgPath = msg.path
	u.err = ""
	u.installed = false
	u.confirm = updateConfirmNone
	u.currentVersion = version.Get().Version
	u.relation = classifyVersion(u.currentVersion, msg.pkg.Info.Version)
	u.addLog(fmt.Sprintf(tuiText("update.verification_passed"), msg.pkg.Info.Version, msg.pkg.Info.OS, msg.pkg.Info.Arch))
	u.addLog(tuiText("update.current_version") + u.currentVersion + tuiText("update.package_version") + msg.pkg.Info.Version)
	switch u.relation {
	case updateRelationSame:
		u.addLog(tuiText("update.same_version_the_package_matches_the_current_version_r_2"))
	case updateRelationRollback:
		u.addLog(tuiText("update.the_package_version_is_lower_this_is_a_rollback_you_wi"))
	case updateRelationUnknown:
		u.addLog(tuiText("update.version_relationship_could_not_be_parsed_this_may_be_a"))
	default:
		u.addLog(tuiText("update.the_package_version_is_higher_upgrade_available"))
	}
	u.addLog(tuiText("update.press_enter_to_confirm_the_version_the_current_binarie"))
}

func (u *updateModel) handleInstalled(msg updateInstalledMsg) {
	u.installing = false
	if msg.err != nil {
		u.err = msg.err.Error()
		u.addLog(tuiText("update.installation_failed") + msg.err.Error())
		return
	}
	u.installed = true
	u.err = ""
	u.confirm = updateConfirmNone
	if u.pkgFromGitHub && u.pkgPath != "" {
		_ = os.Remove(u.pkgPath)
		u.pkgPath = ""
		u.pkgFromGitHub = false
	}
	u.addLog(tuiText("update.installation_complete_exit_and_restart_neca_tui_to_use"))
}

func (u *updateModel) confirmBand(width int, currentVersion, pkgVersion string) []string {
	if u.confirm == updateConfirmNone {
		return nil
	}
	title := tuiText("update.version_confirmation")
	warning := ""
	switch {
	case u.confirm == updateConfirmRollback:
		title = tuiText("update.rollback_second_confirmation")
		warning = tuiText("update.after_rollback_restart_and_verify_manually_continue")
	case u.relation == updateRelationSame:
		warning = tuiText("update.same_version_the_package_matches_the_current_version_r")
	case u.relation == updateRelationRollback:
		warning = tuiText("update.the_package_version_is_lower_this_is_a_rollback_a_seco")
	case u.relation == updateRelationUnknown:
		warning = tuiText("update.version_relationship_could_not_be_parsed_this_may_be_a_2")
	default:
		warning = tuiText("update.the_package_version_is_higher")
	}
	dialog := yesNoDialog{
		Title:    title,
		Body:     append([]string{tuiText("update.current_version_3") + currentVersion + tuiText("update.package") + pkgVersion}, eventLines(warning, width)...),
		YesLabel: tuiText("actions.continue"),
		NoLabel:  tuiText("actions.cancel"),
		Focus:    u.confirmFocus,
	}
	return dialog.Render(width)
}

func (u *updateModel) view(width, height int) string {
	if width < 24 || height < 8 {
		return tuiText("update.update_window_too_small")
	}
	left := width / 4
	if left < 22 {
		left = 22
	}
	if left > 32 {
		left = 32
	}
	if left > width-18 {
		left = width / 3
	}
	right := width - left - 3
	if right < 8 {
		right = 8
	}
	leftLines := []string{tuiText("update.update_method")}
	manual := tuiText("update.manual_package")
	if u.cursor == 0 {
		manual = tuiText("update.manual_package_2")
	}
	github := tuiText("update.github_download")
	if u.cursor == 1 {
		github = tuiText("update.github_download_2")
	}
	leftLines = append(leftLines, selectableRow(manual, left, u.cursor == 0), selectableRow(github, left, u.cursor == 1))
	currentVersion := u.currentVersion
	if currentVersion == "" {
		currentVersion = version.Get().Version
	}
	pkgVersion := tuiText("update.not_selected_2")
	if u.downloading {
		pkgVersion = tuiText("update.downloading")
	} else if u.verifying {
		pkgVersion = tuiText("update.verifying_2")
	} else if u.pkg != nil {
		pkgVersion = u.pkg.Info.Version
	} else if u.pkgPath != "" {
		pkgVersion = tuiText("update.verification_failed")
	}
	leftLines = append(leftLines, "", tuiText("update.current_version_2"), "  "+cut(clean(currentVersion), left-2))
	leftLines = append(leftLines, tuiText("update.package_version_2"), "  "+cut(clean(pkgVersion), left-2))
	leftLines = append(leftLines, tuiText("update.version_relationship"), "  "+cut(u.relation.label(), left-2))
	leftLines = append(leftLines, tuiText("update.package_file"))
	if u.downloading {
		leftLines = append(leftLines, tuiText("update.downloading_from_github"))
	} else if u.verifying {
		leftLines = append(leftLines, tuiText("update.verifying"))
	} else if u.pkgPath == "" {
		leftLines = append(leftLines, tuiText("update.not_selected"))
	} else {
		leftLines = append(leftLines, "  "+cut(clean(filepath.Base(u.pkgPath)), left-2))
	}
	if u.pkg != nil {
		leftLines = append(leftLines, tuiText("update.verified")+u.pkg.Info.Arch)
	}
	band := u.confirmBand(width, currentVersion, pkgVersion)
	bodyHeight := height - len(band)
	if bodyHeight < 1 {
		bodyHeight = 1
	}
	for len(leftLines) < bodyHeight {
		leftLines = append(leftLines, "")
	}
	var progress string
	switch {
	case u.downloading:
		progress = u.downloadStatus()
	case u.verifying:
		progress = tuiText("update.verifying_3")
	case u.installing:
		progress = tuiText("update.installing")
	case u.installed:
		progress = tuiText("update.installed_awaiting_restart")
	case u.confirm != updateConfirmNone:
		progress = tuiText("update.awaiting_version_confirmation")
	case u.pkg != nil:
		progress = tuiText("update.verified_awaiting_confirmation")
	default:
		progress = tuiText("update.awaiting_package_selection")
	}
	progressWidth := right - ansiWidth(progress) - 3
	if progressWidth < 4 {
		progressWidth = 4
	}
	bar := "["
	filled := 0
	if u.pkg != nil || u.installed {
		filled = progressWidth
	}
	if u.downloading {
		filled = progressWidth / 4
		if u.downloadTotal > 0 {
			filled = int(float64(progressWidth) * float64(u.downloadProgress) / float64(u.downloadTotal))
			if filled < 0 {
				filled = 0
			}
			if filled > progressWidth {
				filled = progressWidth
			}
		}
	}
	if u.verifying {
		filled = progressWidth / 2
	}
	if u.installing {
		filled = progressWidth / 3
	}
	bar += strings.Repeat("█", filled)
	bar += strings.Repeat("░", progressWidth-filled)
	bar += "] " + progress
	rightLines := []string{tuiText("update.update_log")}
	if len(rightLines) > bodyHeight-3 {
		rightLines = rightLines[:bodyHeight-3]
	}
	logRows := bodyHeight - 2 - len(rightLines)
	if logRows < 1 {
		logRows = 1
	}
	offset := u.logOffset
	if offset < 0 {
		offset = 0
	}
	if maxOffset := len(u.log) - 1; maxOffset >= 0 && offset > maxOffset {
		offset = maxOffset
	}
	end := len(u.log) - offset
	if end < 0 {
		end = 0
	}
	start := end - logRows
	if start < 0 {
		start = 0
	}
	var wrapped []string
	for _, line := range u.log[start:end] {
		wrapped = append(wrapped, eventLines(line, right)...)
	}
	if len(wrapped) > logRows {
		wrapped = wrapped[len(wrapped)-logRows:]
	}
	for _, line := range wrapped {
		rightLines = append(rightLines, pad(cut(line, right), right))
	}
	for len(rightLines) < bodyHeight-2 {
		rightLines = append(rightLines, "")
	}
	if len(rightLines) > bodyHeight-2 {
		rightLines = rightLines[:bodyHeight-2]
	}
	rightLines = append(rightLines, "", cut(bar, right))
	var b strings.Builder
	for i := 0; i < bodyHeight; i++ {
		l, r := "", ""
		if i < len(leftLines) {
			l = leftLines[i]
		}
		if i < len(rightLines) {
			r = rightLines[i]
		}
		b.WriteString(pad(cut(l, left), left) + " │ " + pad(cut(r, right), right))
		if i < bodyHeight-1 {
			b.WriteString("\n")
		}
	}
	for _, line := range band {
		b.WriteString("\n")
		b.WriteString(line)
	}
	return b.String()
}
