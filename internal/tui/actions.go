// 本文件实现 necat 的危险操作确认、异步执行和结果页。
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/hyhdsl/neca/internal/core"
)

type pendingAction int

const (
	actionNone pendingAction = iota
	actionRevoke
	actionUnrevoke
	actionTrash
	actionRestoreTrash
	actionIssue
	actionReissue
	actionPackage
	actionPlatformAdd
	actionCleanExpired
	actionCleanAll
	actionDelete
	actionPurge
	actionDiscardIssue
	actionBackupCreate
	actionBackupRestore
	actionPurgeTrash
	actionPurgeExpired
	actionIndexSync
	actionConfigMigrateWrite
	actionConfigInit
	actionWebReadOnlyOn
	actionWebReadOnlyOff
	actionWebExportOn
	actionWebExportOff
	actionWebLock
	actionWebIdleTimeout
	actionWebLockdown
)

type actionDoneMsg struct {
	action   pendingAction
	result   *core.CertificateResult
	detail   string
	warnings []string
	err      error
}

func (m Model) selectedCN() string {
	if !m.hasSelection() {
		return ""
	}
	return m.result.Certs[m.selected].CN
}

// beginAction 打开危险操作确认框，默认停在“否”。
func (m *Model) beginAction(action pendingAction) {
	m.pending = action
	m.confirmFocus = confirmNo
	m.actionDetail = ""
	m.actionWarnings = nil
}

// actionConfirmDialog 构建当前危险操作的确认框；正文按操作类型生成。
func (m Model) actionConfirmDialog() yesNoDialog {
	body := []string{}
	if m.pending == actionBackupCreate {
		body = append(body, tuiText("backup.create_confirm_body"),
			tuiText("backup.create_confirm_recipient")+clean(m.pendingBackupRecipient),
			tuiText("backup.create_confirm_out")+clean(m.pendingBackupOut), "")
	} else if m.pending == actionBackupRestore {
		body = append(body, tuiText("backup.restore_confirm_body"),
			tuiText("backup.restore_confirm_archive")+clean(m.pendingBackupArchive),
			tuiText("backup.restore_confirm_target")+clean(m.pendingBackupTarget), "",
			tuiText("backup.restore_confirm_no_overwrite"))
	} else if m.pending == actionCleanExpired || m.pending == actionCleanAll || m.pending == actionPurgeExpired || m.pending == actionIndexSync || m.pending == actionConfigMigrateWrite || m.pending == actionConfigInit || m.pending == actionWebReadOnlyOn || m.pending == actionWebReadOnlyOff || m.pending == actionWebExportOn || m.pending == actionWebExportOff || m.pending == actionWebLock || m.pending == actionWebIdleTimeout || m.pending == actionWebLockdown {
		// 维护动作与当前证书选择无关，不显示选中证书目标。
	} else if m.pending == actionRestoreTrash {
		body = append(body, tuiText("actions.target_cn")+clean(m.pendingTrashCN), "")
	} else if m.pending == actionPurgeTrash {
		body = append(body, tuiText("actions.target_cn")+clean(m.pendingTrashCN), tuiText("trash.table_id")+clean(m.pendingTrashID), "")
	} else if m.hasSelection() {
		c := m.result.Certs[m.selected]
		body = append(body, tuiText("actions.target_cn")+clean(c.CN), tuiText("actions.serial")+clean(c.Serial), "")
	}
	switch m.pending {
	case actionDiscardIssue:
		body = append(body, tuiText("actions.the_issue_form_has_unsaved_content_discard_it_before_o"), "")
	case actionRevoke:
		body = append(body, tuiText("actions.this_revokes_the_certificate_and_updates_the_crl_conne"), tuiText("actions.this_operation_cannot_be_undone_in_this_tui"), "")
	case actionUnrevoke:
		body = append(body, tuiText("actions.this_unrevokes_the_certificate_and_updates_the_crl"), "")
	case actionTrash:
		body = append(body, tuiText("actions.this_moves_the_certificate_and_related_files_to_the_tr"), tuiText("actions.not_physically_deleted_this_initial_tui_does_not_provi"), "")
	case actionRestoreTrash:
		body = append(body, tuiText("actions.this_restores_the_trash_entry_and_related_files"), "")
	case actionCleanExpired:
		body = append(body, fmt.Sprintf(tuiText("downloads.clean_expired_body"), len(m.downloads)), "")
	case actionCleanAll:
		body = append(body, fmt.Sprintf(tuiText("downloads.clean_all_body"), len(m.downloads)), tuiText("actions.this_operation_cannot_be_undone_in_this_tui"), "")
	case actionPurgeTrash:
		body = append(body, tuiText("trash.purge_selected_body"), tuiText("actions.this_operation_cannot_be_undone_in_this_tui"), "")
	case actionPurgeExpired:
		body = append(body, tuiText("trash.purge_expired_body"), tuiText("actions.this_operation_cannot_be_undone_in_this_tui"), "")
	case actionIndexSync:
		body = append(body, tuiText("maintenance.sync_body"), "")
	case actionConfigMigrateWrite:
		body = append(body, tuiText("config.migrate_write_body"), "")
	case actionConfigInit:
		if m.pendingConfigForce {
			body = append(body, tuiText("config.init_force_body"), "")
		} else {
			body = append(body, tuiText("config.init_body"), "")
		}
	case actionWebReadOnlyOn:
		body = append(body, tuiText("web.control_readonly_on_body"), "")
	case actionWebReadOnlyOff:
		body = append(body, tuiText("web.control_readonly_off_body"), "")
	case actionWebExportOn:
		body = append(body, tuiText("web.control_export_on_body"), "")
	case actionWebExportOff:
		body = append(body, tuiText("web.control_export_off_body"), "")
	case actionWebLock:
		body = append(body, tuiText("web.control_lock_body"), "")
	case actionWebIdleTimeout:
		body = append(body, fmt.Sprintf(tuiText("web.control_idle_body"), clean(m.pendingWebIdle)), "")
	case actionWebLockdown:
		body = append(body, tuiText("web.control_lockdown_body"), "")
	}
	return yesNoDialog{
		Title:    actionLabel(m.pending),
		Body:     body,
		YesLabel: tuiText("actions.continue"),
		NoLabel:  tuiText("actions.cancel"),
		Focus:    m.confirmFocus,
	}
}

// resetActionConfirm 关闭确认框，不执行操作。
func (m *Model) resetActionConfirm() {
	m.pending = actionNone
	m.confirmFocus = confirmNo
	m.pendingTrashID = ""
	m.pendingTrashCN = ""
	m.pendingBackupRecipient = ""
	m.pendingBackupOut = ""
	m.pendingBackupArchive = ""
	m.pendingBackupTarget = ""
	m.pendingConfigForce = false
	m.pendingWebIdle = ""
}

func (m Model) handleYN(key string) (tea.Model, tea.Cmd) {
	dialog := m.actionConfirmDialog()
	decision := dialog.HandleKey(key)
	m.confirmFocus = dialog.Focus
	if decision == confirmCanceled {
		m.resetActionConfirm()
		return m, nil
	}
	if decision != confirmAccepted {
		return m, nil
	}
	action := m.pending
	configForce := m.pendingConfigForce
	webIdle := m.pendingWebIdle
	if action == actionDiscardIssue {
		m.resetActionConfirm()
		m.issue = nil
		m.screen = ScreenHome
		m.nav = true
		m.navIndex = 0
		return m, nil
	}
	if action == actionBackupCreate || action == actionBackupRestore {
		recipient, out := m.pendingBackupRecipient, m.pendingBackupOut
		archive, target := m.pendingBackupArchive, m.pendingBackupTarget
		m.resetActionConfirm()
		m.busy = true
		m.lastAction = action
		if action == actionBackupCreate {
			return m, backupCreateCmd(m.service, recipient, out)
		}
		return m, backupRestoreCmd(m.service, archive, target)
	}
	cn := m.selectedCN()
	trashID := m.pendingTrashID
	if action == actionRestoreTrash {
		cn = m.pendingTrashCN
	}
	noCN := action == actionCleanExpired || action == actionCleanAll || action == actionPurgeTrash || action == actionPurgeExpired || action == actionIndexSync || action == actionConfigMigrateWrite || action == actionConfigInit || action == actionWebReadOnlyOn || action == actionWebReadOnlyOff || action == actionWebExportOn || action == actionWebExportOff || action == actionWebLock || action == actionWebIdleTimeout || action == actionWebLockdown
	if action == actionNone || (cn == "" && !noCN) {
		m.resetActionConfirm()
		return m, nil
	}
	m.resetActionConfirm()
	m.busy = true
	m.lastAction = action
	return m, m.actionCmd(action, cn, trashID, configForce, webIdle)
}

func (m Model) actionCmd(action pendingAction, cn, trashID string, configForce bool, webIdle string) tea.Cmd {
	service := m.service
	return func() tea.Msg {
		if service == nil {
			return actionDoneMsg{action: action, err: fmt.Errorf("%s", tuiText("actions.tui_service_not_initialized"))}
		}
		switch action {
		case actionRevoke:
			result, err := service.Revoke(context.Background(), cn)
			return actionDoneMsg{action: action, result: result, err: err}
		case actionUnrevoke:
			result, err := service.Unrevoke(context.Background(), cn)
			return actionDoneMsg{action: action, result: result, err: err}
		case actionTrash:
			result, err := service.Trash(context.Background(), cn)
			return actionDoneMsg{action: action, result: result, err: err}
		case actionRestoreTrash:
			result, err := service.Restore(context.Background(), trashID)
			return actionDoneMsg{action: action, result: result, err: err}
		case actionCleanExpired:
			removed, err := service.CleanDownloads(context.Background(), false)
			return downloadsCleanedMsg{removed: removed, err: err}
		case actionCleanAll:
			removed, err := service.CleanDownloads(context.Background(), true)
			return downloadsCleanedMsg{all: true, removed: removed, err: err}
		case actionPurgeTrash:
			result, err := service.PurgeTrash(context.Background(), trashID)
			return actionDoneMsg{action: action, detail: maintenanceMessage(result), warnings: maintenanceWarnings(result), err: err}
		case actionPurgeExpired:
			result, err := service.PurgeExpiredTrash(context.Background())
			return actionDoneMsg{action: action, detail: maintenanceMessage(result), warnings: maintenanceWarnings(result), err: err}
		case actionIndexSync:
			result, err := service.SyncIndex(context.Background())
			return actionDoneMsg{action: action, detail: maintenanceMessage(result), warnings: maintenanceWarnings(result), err: err}
		case actionConfigMigrateWrite:
			result, err := service.MigrateConfig(context.Background(), true)
			return actionDoneMsg{action: action, detail: maintenanceMessage(result), warnings: maintenanceWarnings(result), err: err}
		case actionConfigInit:
			result, err := service.InitConfig(context.Background(), configForce)
			return actionDoneMsg{action: action, detail: maintenanceMessage(result), warnings: maintenanceWarnings(result), err: err}
		case actionWebReadOnlyOn:
			result, err := service.SetWebReadOnly(context.Background(), true)
			return actionDoneMsg{action: action, detail: maintenanceMessage(result), warnings: maintenanceWarnings(result), err: err}
		case actionWebReadOnlyOff:
			result, err := service.SetWebReadOnly(context.Background(), false)
			return actionDoneMsg{action: action, detail: maintenanceMessage(result), warnings: maintenanceWarnings(result), err: err}
		case actionWebExportOn:
			result, err := service.SetWebExport(context.Background(), true)
			return actionDoneMsg{action: action, detail: maintenanceMessage(result), warnings: maintenanceWarnings(result), err: err}
		case actionWebExportOff:
			result, err := service.SetWebExport(context.Background(), false)
			return actionDoneMsg{action: action, detail: maintenanceMessage(result), warnings: maintenanceWarnings(result), err: err}
		case actionWebLock:
			result, err := service.LockWeb(context.Background())
			return actionDoneMsg{action: action, detail: maintenanceMessage(result), warnings: maintenanceWarnings(result), err: err}
		case actionWebIdleTimeout:
			result, err := service.SetWebIdleTimeout(context.Background(), webIdle)
			return actionDoneMsg{action: action, detail: maintenanceMessage(result), warnings: maintenanceWarnings(result), err: err}
		case actionWebLockdown:
			result, err := service.LockdownWeb(context.Background())
			return actionDoneMsg{action: action, detail: maintenanceMessage(result), warnings: maintenanceWarnings(result), err: err}
		default:
			return actionDoneMsg{action: action, err: fmt.Errorf("%s", tuiText("actions.unknown_operation"))}
		}
	}
}

func maintenanceMessage(result *MaintenanceResult) string {
	if result == nil {
		return ""
	}
	return result.Message
}

func maintenanceWarnings(result *MaintenanceResult) []string {
	if result == nil {
		return nil
	}
	return result.Warnings
}

func (m Model) handleResult(key string) (tea.Model, tea.Cmd) {
	if key != "enter" && key != "esc" {
		return m, nil
	}
	action := m.lastAction
	m.actionResult = nil
	m.actionErr = nil
	m.actionDetail = ""
	m.actionWarnings = nil
	switch action {
	case actionPurgeTrash, actionPurgeExpired, actionRestoreTrash:
		m.screen = ScreenTrash
		m.trashLoading = true
		m.trashErr = nil
		return m, loadTrashCmd(m.service)
	case actionIndexSync:
		m.screen = ScreenMaintenance
		m.maintenanceLoading = true
		m.maintenanceErr = nil
		return m, loadMaintenanceCmd(m.service)
	case actionConfigMigrateWrite, actionConfigInit:
		m.screen = ScreenConfig
		m.configLoading = true
		m.configErr = nil
		return m, loadConfigCmd(m.service)
	case actionWebReadOnlyOn, actionWebReadOnlyOff, actionWebExportOn, actionWebExportOff, actionWebLock, actionWebIdleTimeout, actionWebLockdown:
		m.screen = ScreenWeb
		m.webLoading = true
		m.webErr = nil
		return m, loadWebStatusCmd(m.service)
	default:
		m.screen = ScreenList
		return m, nil
	}
}

func actionLabel(action pendingAction) string {
	switch action {
	case actionRevoke:
		return tuiText("actions.revoke_certificate")
	case actionUnrevoke:
		return tuiText("actions.unrevoke_certificate")
	case actionTrash:
		return tuiText("actions.move_to_trash")
	case actionRestoreTrash:
		return tuiText("actions.restore_from_trash")
	case actionIssue:
		return tuiText("actions.issue_certificate")
	case actionReissue:
		return tuiText("actions.reissue_certificate")
	case actionPackage:
		return tuiText("actions.package_certificate")
	case actionPlatformAdd:
		return tuiText("actions.platform_add")
	case actionCleanExpired:
		return tuiText("downloads.clean_expired")
	case actionCleanAll:
		return tuiText("downloads.clean_all")
	case actionDelete:
		return tuiText("actions.delete_certificate")
	case actionPurge:
		return tuiText("actions.purge_certificate")
	case actionDiscardIssue:
		return tuiText("actions.discard_unsaved_content")
	case actionBackupCreate:
		return tuiText("actions.backup_create")
	case actionBackupRestore:
		return tuiText("actions.backup_restore")
	case actionPurgeTrash:
		return tuiText("actions.purge_trash")
	case actionPurgeExpired:
		return tuiText("actions.purge_expired_trash")
	case actionIndexSync:
		return tuiText("actions.sync_index")
	case actionConfigMigrateWrite:
		return tuiText("actions.config_migrate")
	case actionConfigInit:
		return tuiText("actions.config_init")
	case actionWebReadOnlyOn:
		return tuiText("actions.web_readonly_on")
	case actionWebReadOnlyOff:
		return tuiText("actions.web_readonly_off")
	case actionWebExportOn:
		return tuiText("actions.web_export_on")
	case actionWebExportOff:
		return tuiText("actions.web_export_off")
	case actionWebLock:
		return tuiText("actions.web_lock")
	case actionWebIdleTimeout:
		return tuiText("actions.web_idle_timeout")
	case actionWebLockdown:
		return tuiText("actions.web_lockdown")
	default:
		return tuiText("actions.operation")
	}
}

func (m Model) confirmView() string {
	width := m.width - 4
	if width < 24 {
		width = 24
	}
	return strings.Join(m.actionConfirmDialog().Render(width), "\n")
}

func (m Model) busyView() string {
	return actionLabel(m.lastAction) + tuiText("actions.working_please_wait")
}

func (m Model) resultView() string {
	var b strings.Builder
	width := m.width - 4
	if width < 24 {
		width = 24
	}
	b.WriteString(actionLabel(m.lastAction) + "\n\n")
	if m.actionErr != nil {
		b.WriteString(strings.Join(eventLines("[ERROR] "+cleanErr(m.actionErr), width), "\n"))
		b.WriteString("\n")
		return b.String()
	}
	b.WriteString(strings.Join(eventLines(tuiText("actions.operation_complete"), width), "\n"))
	b.WriteString("\n")
	if m.actionDetail != "" {
		b.WriteString(strings.Join(eventLines("[INFO] "+clean(m.actionDetail), width), "\n"))
		b.WriteString("\n")
	}
	for _, warning := range m.actionWarnings {
		b.WriteString(strings.Join(eventLines("[WARN] "+clean(warning), width), "\n"))
		b.WriteString("\n")
	}
	if m.actionResult != nil {
		if m.actionResult.CN != "" {
			fmt.Fprintf(&b, "CN:      %s\n", clean(m.actionResult.CN))
		}
		if m.actionResult.Serial != "" {
			fmt.Fprintf(&b, tuiText("actions.serial_2"), clean(m.actionResult.Serial))
		}
		for _, warning := range m.actionResult.Warnings {
			b.WriteString(strings.Join(eventLines("[WARN] "+clean(warning), width), "\n"))
			b.WriteString("\n")
		}
	}
	return b.String()
}
