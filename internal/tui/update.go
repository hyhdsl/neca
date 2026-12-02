// 本文件实现 necat 的升级页面：本地签名包校验、安装日志和状态展示。
package tui

import (
	"context"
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
		return "升级（包版本更高）"
	case updateRelationSame:
		return "版本一致"
	case updateRelationRollback:
		return "回滚（包版本更低）"
	default:
		return "版本无法比较"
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

	currentVersion string
	relation       updateRelation
	confirm        updateConfirm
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

type updateInstalledMsg struct {
	err error
}

func newUpdateModel() *updateModel {
	return &updateModel{
		currentVersion: version.Get().Version,
		log:            []string{"请选择更新方式。"},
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
	line = clean(line)
	if line == "" {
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
	return u.loadCmdWithCleanup(path, true)
}

func (u *updateModel) loadCmdWithCleanup(path string, removeAfter bool) tea.Cmd {
	return func() tea.Msg {
		pkg, err := necaupdate.LoadPackage(path)
		return updateLoadedMsg{path: path, pkg: pkg, err: err, removeAfter: removeAfter}
	}
}

func (u *updateModel) downloadCmd() tea.Cmd {
	return func() tea.Msg {
		path, err := necaupdate.DownloadGitHubPackage(context.Background(), runtime.GOARCH)
		return updateDownloadedMsg{path: path, err: err}
	}
}

func (u *updateModel) startDownload() {
	u.downloading = true
	u.verifying = false
	u.pkg = nil
	u.pkgPath = ""
	u.installed = false
	u.confirm = updateConfirmNone
	u.relation = updateRelationUnknown
	u.err = ""
	u.addLog("[INFO] 正在从 GitHub 下载稳定版更新包…")
}

func (u *updateModel) handleDownloaded(msg updateDownloadedMsg) tea.Cmd {
	u.downloading = false
	u.verifying = false
	if msg.err != nil {
		u.err = msg.err.Error()
		u.addLog("[ERR] GitHub 下载失败：" + msg.err.Error())
		return nil
	}
	u.pkgPath = msg.path
	u.verifying = true
	u.pkg = nil
	u.installed = false
	u.confirm = updateConfirmNone
	u.relation = updateRelationUnknown
	u.err = ""
	u.addLog("[INFO] 下载完成，正在校验签名与文件哈希…")
	return u.loadDownloadedCmd(msg.path)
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
			return updateInstalledMsg{err: fmt.Errorf("没有可安装的更新包")}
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
		u.addLog("[ERR] " + msg.err.Error())
		return
	}
	u.pkg = msg.pkg
	u.pkgPath = msg.path
	u.err = ""
	u.installed = false
	u.confirm = updateConfirmNone
	u.currentVersion = version.Get().Version
	u.relation = classifyVersion(u.currentVersion, msg.pkg.Info.Version)
	u.addLog(fmt.Sprintf("校验通过：%s  %s/%s", msg.pkg.Info.Version, msg.pkg.Info.OS, msg.pkg.Info.Arch))
	u.addLog("当前版本：" + u.currentVersion + "；升级包版本：" + msg.pkg.Info.Version)
	switch u.relation {
	case updateRelationSame:
		u.addLog("[WARN] 版本一致：升级包与当前版本相同，是否重新安装？")
	case updateRelationRollback:
		u.addLog("[WARN] 升级包版本低于当前版本：这是回滚，安装前会再次提醒。")
	case updateRelationUnknown:
		u.addLog("[WARN] 版本关系无法解析，可能为回滚；安装前会再次提醒。")
	default:
		u.addLog("升级包版本高于当前版本，可升级。")
	}
	u.addLog("按 Enter 进入版本确认；安装前会备份当前二进制。")
}

func (u *updateModel) handleInstalled(msg updateInstalledMsg) {
	u.installing = false
	if msg.err != nil {
		u.err = msg.err.Error()
		u.addLog("[ERR] 安装失败：" + msg.err.Error())
		return
	}
	u.installed = true
	u.err = ""
	u.confirm = updateConfirmNone
	u.addLog("安装完成。请退出并重新启动 neca tui 使用新版本。")
}

func updateLogStyle(line string) string {
	switch {
	case strings.HasPrefix(line, "[WARN]"):
		return warnStyle(line)
	case strings.HasPrefix(line, "[ERR]"):
		return dangerStyle(line)
	case strings.HasPrefix(line, "[INFO]"):
		return successStyle(line)
	default:
		return line
	}
}

func (u *updateModel) confirmBand(width int, currentVersion, pkgVersion string) []string {
	if u.confirm == updateConfirmNone {
		return nil
	}
	title := "版本确认"
	warning := ""
	code := ansiBold + ansiYellow
	switch {
	case u.confirm == updateConfirmRollback:
		title = "回滚二次确认"
		warning = "[WARN] 回滚后需重新启动并人工验证；确定继续？"
		code = ansiBold + ansiRed
	case u.relation == updateRelationSame:
		warning = "[WARN] 版本一致：当前与升级包相同，是否重新安装？"
	case u.relation == updateRelationRollback:
		warning = "[WARN] 升级包版本更低，这是回滚；确认后还需二次确认。"
		code = ansiBold + ansiRed
	case u.relation == updateRelationUnknown:
		warning = "[WARN] 版本关系无法解析，可能为回滚；确认后还需二次确认。"
		code = ansiBold + ansiRed
	default:
		warning = "[INFO] 升级包版本更高。"
		code = ansiBold + ansiGreen
	}
	titleLine := "── " + title + " "
	if rest := width - ansiWidth(titleLine); rest > 0 {
		titleLine += strings.Repeat("─", rest)
	} else {
		titleLine = cutStyled(titleLine, width)
	}
	versionLine := "当前版本 " + currentVersion + "    升级包 " + pkgVersion
	prompt := "  " + promptYesStyle("[Y] 继续") + "        " + promptNoStyle("[N]/[Esc] 取消")
	return []string{
		style(titleLine, code),
		pad(cut(clean(versionLine), width), width),
		style(pad(cut(clean(warning), width), width), code),
		pad(cutStyled(prompt, width), width),
	}
}

func (u *updateModel) view(width, height int) string {
	if width < 24 || height < 8 {
		return "升级窗口尺寸不足\n"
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
	leftLines := []string{"更新方式"}
	manual := "  [1] 手动升级包"
	if u.cursor == 0 {
		manual = "> [1] 手动升级包"
	}
	github := "  [2] GitHub 下载"
	if u.cursor == 1 {
		github = "> [2] GitHub 下载"
	}
	leftLines = append(leftLines, selectableRow(manual, left, u.cursor == 0), selectableRow(github, left, u.cursor == 1))
	currentVersion := u.currentVersion
	if currentVersion == "" {
		currentVersion = version.Get().Version
	}
	pkgVersion := "未选择"
	if u.downloading {
		pkgVersion = "下载中"
	} else if u.verifying {
		pkgVersion = "校验中"
	} else if u.pkg != nil {
		pkgVersion = u.pkg.Info.Version
	} else if u.pkgPath != "" {
		pkgVersion = "校验失败"
	}
	leftLines = append(leftLines, "", "当前版本", "  "+cut(clean(currentVersion), left-2))
	leftLines = append(leftLines, "升级包版本", "  "+cut(clean(pkgVersion), left-2))
	leftLines = append(leftLines, "版本关系", "  "+cut(u.relation.label(), left-2))
	leftLines = append(leftLines, "升级包文件")
	if u.downloading {
		leftLines = append(leftLines, "  GitHub 下载中")
	} else if u.verifying {
		leftLines = append(leftLines, "  正在校验")
	} else if u.pkgPath == "" {
		leftLines = append(leftLines, "  未选择")
	} else {
		leftLines = append(leftLines, "  "+cut(clean(filepath.Base(u.pkgPath)), left-2))
	}
	if u.pkg != nil {
		leftLines = append(leftLines, "  已校验  "+u.pkg.Info.Arch)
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
		progress = "GitHub 下载中…"
	case u.verifying:
		progress = "正在校验…"
	case u.installing:
		progress = "安装中…"
	case u.installed:
		progress = "已安装，等待重启"
	case u.confirm != updateConfirmNone:
		progress = "等待版本确认"
	case u.pkg != nil:
		progress = "校验通过，等待确认"
	default:
		progress = "等待选择升级包"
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
	rightLines := []string{"更新日志"}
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
	for _, line := range u.log[start:end] {
		line = pad(cut(clean(line), right), right)
		rightLines = append(rightLines, updateLogStyle(line))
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
