// 本文件把 necat 的只读列表与危险操作接入 core，避免 TUI 复制证书业务逻辑。
package tui

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hyhdsl/neca/internal/core"
	"github.com/hyhdsl/neca/internal/deps"
	"github.com/hyhdsl/neca/internal/helper"
	necaI18n "github.com/hyhdsl/neca/internal/i18n"
)

// ExpiryView 是 TUI 只读到期概览；Days 是当前列表窗口。
type ExpiryView struct {
	Days    int
	Summary core.ExpirySummary
	Certs   []core.ExpiringCert
}

// P0Status 是 TUI P0 只读运行状态；不包含证书私钥或密码内容。
type P0Status struct {
	ReloadMode      string
	ReloadSocket    string
	BrokerReachable bool
	IndexRows       int
	TrashEntries    int
	DownloadCount   int
	DownloadBytes   int64
	Warnings        []string
}

// Service 是 TUI 需要的最小业务接口，便于测试替换。
type Service interface {
	List(ctx context.Context) (*core.ListResult, error)
	Expiring(ctx context.Context, days int) (*ExpiryView, error)
	Verify(ctx context.Context) (*core.VerifyResult, error)
	TrashList(ctx context.Context) ([]core.TrashEntry, error)
	Status(ctx context.Context) (*P0Status, error)
	Doctor(ctx context.Context) (*DoctorReport, error)
	Issue(ctx context.Context, in IssueInput) (*core.CertificateResult, error)
	Reissue(ctx context.Context, in IssueInput) (*core.CertificateResult, error)
	Package(ctx context.Context, in IssueInput) (*core.CertificateResult, error)
	AddPlatforms(ctx context.Context, in IssueInput) (*core.CertificateResult, error)
	Downloads(ctx context.Context) ([]core.DownloadEntry, error)
	CleanDownloads(ctx context.Context, all bool) (int, error)
	Delete(ctx context.Context, cn string, purge bool) (*core.CertificateResult, error)
	Revoke(ctx context.Context, cn string) (*core.CertificateResult, error)
	Unrevoke(ctx context.Context, cn string) (*core.CertificateResult, error)
	Trash(ctx context.Context, cn string) (*core.CertificateResult, error)
	Restore(ctx context.Context, id string) (*core.CertificateResult, error)
	PurgeTrash(ctx context.Context, id string) (*MaintenanceResult, error)
	PurgeExpiredTrash(ctx context.Context) (*MaintenanceResult, error)
	SyncIndex(ctx context.Context) (*MaintenanceResult, error)
	ExportCerts(ctx context.Context, kind core.ExportKind, out string, recipients []string, gpgHome string) (*core.ExportResult, error)
	ValidateImport(ctx context.Context, req core.ImportRequest) (*core.ImportValidation, error)
	ImportCertificate(ctx context.Context, req core.ImportRequest, zip bool) (*core.ImportResult, error)
	ImportBatch(ctx context.Context, opts core.BatchOptions) (*core.BatchImportResult, error)
	VerifyBackup(ctx context.Context, path string) (*core.BackupVerifyResult, error)
	CreateBackup(ctx context.Context, recipient, out string) (*BackupCreateResult, error)
	RestoreBackup(ctx context.Context, archive, out string) (*core.BackupRestoreResult, error)
	Config(ctx context.Context) (map[string]any, error)
	ConfigPath() string
	ValidateConfig(ctx context.Context) (*MaintenanceResult, error)
	MigrateConfig(ctx context.Context, write bool) (*MaintenanceResult, error)
	ExportConfigEnv(ctx context.Context) (*MaintenanceResult, error)
	InitConfig(ctx context.Context, force bool) (*MaintenanceResult, error)
	WebStatus(ctx context.Context) (*WebStatusView, error)
	SetWebReadOnly(ctx context.Context, readOnly bool) (*MaintenanceResult, error)
	SetWebExport(ctx context.Context, enabled bool) (*MaintenanceResult, error)
	SetWebIdleTimeout(ctx context.Context, raw string) (*MaintenanceResult, error)
	LockWeb(ctx context.Context) (*MaintenanceResult, error)
	LockdownWeb(ctx context.Context) (*MaintenanceResult, error)
	SetLanguage(lang string) error
}

// WebStatusView 是 TUI 只读展示的 Web 运行状态，不含密码、密钥或会话内容。
type WebStatusView struct {
	Enabled         bool
	Listen          string
	ReadOnly        bool
	Writable        bool
	SessionEpoch    int
	ExportEnabled   bool
	AllowHighRisk   bool
	IdleTimeout     string
	AbsoluteLimit   string
	AdminCNs        []string
	PasskeyEnabled  bool
	PasskeyRPID     string
	PasskeyRPName   string
	ValidationErr   string
	HelperSocket    string
	HelperAvailable bool
	HelperReadOnly  bool
	HelperVersion   string
	HelperErr       string
}

// BackupCreateResult 是一次加密备份的结果摘要；不含归档内的敏感内容。
// MaintenanceResult 是回收站清理与索引同步的结果摘要。
type MaintenanceResult struct {
	Message  string
	Warnings []string
}

type BackupCreateResult struct {
	Path         string
	Files        int
	Bytes        int64
	Includes     []string
	Skipped      []string
	ChecksumPath string
	Checksum     string
	Warnings     []string
}

type coreService struct {
	d *deps.Deps
}

// NewService 加载现有配置并构造 TUI 业务适配器。
func NewService() (Service, error) {
	d, err := deps.New()
	if err != nil {
		return nil, err
	}
	return &coreService{d: d}, nil
}

func (s *coreService) List(ctx context.Context) (*core.ListResult, error) {
	return core.ListCerts(ctx, s.d.Config, s.d.Store, s.d.OpenSSL)
}

// Verify 只读取客户端 p12 并执行现有校验逻辑，不修改证书或密码。
func (s *coreService) Verify(ctx context.Context) (*core.VerifyResult, error) {
	return core.VerifyClients(ctx, s.d.Config, s.d.OpenSSL, nil)
}

// TrashList 只读取回收站 manifest，不恢复或删除条目。
func (s *coreService) TrashList(context.Context) ([]core.TrashEntry, error) {
	return core.ListTrash(s.d.Config)
}

// Status 读取 reload/index/trash/downloads 的只读状态。
func (s *coreService) Status(ctx context.Context) (*P0Status, error) {
	status := &P0Status{
		ReloadMode:   s.d.Config.ReloadMode,
		ReloadSocket: s.d.Config.ReloadSocket,
	}
	if status.ReloadSocket != "" {
		conn, err := net.DialTimeout("unix", status.ReloadSocket, 250*time.Millisecond)
		if err == nil {
			status.BrokerReachable = true
			_ = conn.Close()
		}
	}
	rows, err := s.d.Store.Load(ctx)
	if err != nil {
		status.Warnings = append(status.Warnings, err.Error())
	} else {
		status.IndexRows = len(rows)
	}
	trash, err := core.ListTrash(s.d.Config)
	if err != nil {
		status.Warnings = append(status.Warnings, err.Error())
	} else {
		status.TrashEntries = len(trash)
	}
	downloads, err := core.ListDownloads(s.d.Config)
	if err != nil {
		status.Warnings = append(status.Warnings, err.Error())
	} else {
		status.DownloadCount = len(downloads)
		for _, item := range downloads {
			status.DownloadBytes += item.Size
		}
	}
	return status, nil
}

// Expiring 只读取 Web 证书列表并计算 30/60/90 天到期窗口，不修改证书。
func (s *coreService) Expiring(ctx context.Context, days int) (*ExpiryView, error) {
	if days != 30 && days != 60 && days != 90 {
		days = 30
	}
	list, err := core.ListWebCerts(ctx, s.d.Config, s.d.Store, s.d.OpenSSL)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	return &ExpiryView{
		Days:    days,
		Summary: core.BuildExpirySummary(list.Certs, now),
		Certs:   core.ExpiringWithin(list.Certs, now, days),
	}, nil
}

// SetLanguage 持久化控制台语言；写盘成功后才更新内存配置。
func (s *coreService) SetLanguage(lang string) error {
	normalized, err := necaI18n.NormalizeLanguage(lang)
	if err != nil {
		return err
	}
	cfg := *s.d.Config
	cfg.Language = normalized
	data, err := core.ConfigFileJSON(&cfg)
	if err != nil {
		return err
	}
	if err := core.WriteConfigFile(core.ConfigFilePath(), data); err != nil {
		return err
	}
	s.d.Config.Language = normalized
	return nil
}

func (s *coreService) Issue(ctx context.Context, in IssueInput) (*core.CertificateResult, error) {
	installersRaw := strings.TrimSpace(in.Installers)
	if installersRaw == "" {
		installersRaw = s.d.Config.Installers
	}
	installers, err := core.ParseInstallers(installersRaw)
	if err != nil {
		return nil, err
	}
	profile := s.d.Config.P12Profile
	if strings.TrimSpace(in.P12Profile) != "" {
		profile, err = core.ParseP12Profile(strings.TrimSpace(in.P12Profile))
		if err != nil {
			return nil, err
		}
	}
	result, err := core.IssueCertificate(ctx, s.d.Config, s.d.Store, s.d.OpenSSL, core.IssueRequest{
		CN:         in.CN,
		Days:       in.Days,
		Platforms:  in.Platforms,
		Installers: installers,
		P12Profile: profile,
	})
	if err != nil {
		return nil, err
	}
	if warning := s.audit("issue", in.CN, result); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	if in.Zip {
		s.appendDownloadZip(result, in.CN)
	}
	return result, nil
}

// Reissue 重签同一 CN 并沿用现有的归档、CRL 和 reload 行为。
func (s *coreService) Reissue(ctx context.Context, in IssueInput) (*core.CertificateResult, error) {
	installersRaw := strings.TrimSpace(in.Installers)
	if installersRaw == "" {
		installersRaw = s.d.Config.Installers
	}
	installers, err := core.ParseInstallers(installersRaw)
	if err != nil {
		return nil, err
	}
	profile := s.d.Config.P12Profile
	if strings.TrimSpace(in.P12Profile) != "" {
		profile, err = core.ParseP12Profile(strings.TrimSpace(in.P12Profile))
		if err != nil {
			return nil, err
		}
	}
	result, err := core.ReissueCertificate(ctx, s.d.Config, s.d.Store, s.d.OpenSSL, s.d.Engine, core.IssueRequest{
		CN:         in.CN,
		Days:       in.Days,
		Platforms:  in.Platforms,
		Installers: installers,
		P12Profile: profile,
	})
	if err != nil {
		return nil, err
	}
	if warning := s.audit("reissue", in.CN, result); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	if in.Zip {
		s.appendDownloadZip(result, in.CN)
	}
	return result, nil
}

func (s *coreService) appendDownloadZip(result *core.CertificateResult, cn string) {
	entry, err := core.CreateDownloadZip(s.d.Config, cn, result.Platforms)
	if err != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("下载 zip 创建失败: %v", err))
		return
	}
	result.Messages = append(result.Messages, tuiText("package.download_created")+entry.Path)
}

// Package 为现有证书补平台并重建选中平台包，然后生成一个未签名下载 zip。
func (s *coreService) Package(ctx context.Context, in IssueInput) (*core.CertificateResult, error) {
	installersRaw := strings.TrimSpace(in.Installers)
	if installersRaw == "" {
		installersRaw = s.d.Config.Installers
	}
	installers, err := core.ParseInstallers(installersRaw)
	if err != nil {
		return nil, err
	}
	profile := s.d.Config.P12Profile
	if strings.TrimSpace(in.P12Profile) != "" {
		profile, err = core.ParseP12Profile(strings.TrimSpace(in.P12Profile))
		if err != nil {
			return nil, err
		}
	}
	result, err := core.RenderPackage(ctx, s.d.Config, s.d.OpenSSL, in.CN, in.Platforms, installers, profile)
	if err != nil {
		return nil, err
	}
	if _, err := core.SetPlatforms(s.d.Config, in.CN, result.Platforms); err != nil {
		return nil, err
	}
	var signer *core.GPGSignOptions
	if in.GPGSigner != "" {
		fingerprint, signerErr := core.NormalizeGPGSigner(in.GPGSigner)
		if signerErr != nil {
			return nil, signerErr
		}
		signer = &core.GPGSignOptions{Signer: fingerprint, HomeDir: in.GPGHome}
	}
	entry, err := core.CreateDownloadZipSigned(ctx, s.d.Config, in.CN, result.Platforms, signer)
	if err != nil {
		return nil, err
	}
	result.Messages = append(result.Messages, tuiText("package.download_created")+entry.Path)
	if warning := s.audit("package", in.CN, result); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

// AddPlatforms 在现有平台上追加平台并生成包；不替换已有平台。
func (s *coreService) AddPlatforms(ctx context.Context, in IssueInput) (*core.CertificateResult, error) {
	installersRaw := strings.TrimSpace(in.Installers)
	if installersRaw == "" {
		installersRaw = s.d.Config.Installers
	}
	installers, err := core.ParseInstallers(installersRaw)
	if err != nil {
		return nil, err
	}
	result, err := core.AddPlatforms(ctx, s.d.Config, s.d.Store, s.d.OpenSSL, in.CN, in.Platforms, installers)
	if err != nil {
		return nil, err
	}
	if warning := s.audit("platform-add", in.CN, result); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

func (s *coreService) Downloads(ctx context.Context) ([]core.DownloadEntry, error) {
	return core.ListDownloads(s.d.Config)
}

func (s *coreService) CleanDownloads(ctx context.Context, all bool) (int, error) {
	removed, err := core.CleanDownloads(s.d.Config, all)
	if err != nil {
		return removed, err
	}
	mode := "expired"
	if all {
		mode = "all"
	}
	_ = core.AppendAuditEntry(s.d.Config, core.AuditRequest{
		Origin:    "tui",
		RequestID: core.NewAuditRequestID(),
		Actor:     "root",
		Target:    "downloads:" + mode,
		Action:    "downloads-clean",
		Result:    fmt.Sprintf("removed=%d", removed),
	})
	return removed, nil
}

// Delete 仅在 TUI 已完成精确 CN 输入后调用；purge 会同时移除吊销记录。
func (s *coreService) Delete(ctx context.Context, cn string, purge bool) (*core.CertificateResult, error) {
	result, err := core.DeleteCertificate(ctx, s.d.Config, s.d.Store, s.d.OpenSSL, s.d.Engine, cn, purge, false)
	if err != nil {
		return nil, err
	}
	if warning := s.audit("delete", cn, result); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

func (s *coreService) VerifyBackup(ctx context.Context, path string) (*core.BackupVerifyResult, error) {
	return core.VerifyBackup(ctx, core.BackupVerifyOptions{ArchivePath: path})
}

// CreateBackup 使用配置根目录和当前 GPG 公钥指纹创建加密备份，并写入 sha256 边车。
func (s *coreService) CreateBackup(ctx context.Context, recipient, out string) (*BackupCreateResult, error) {
	recipients, err := core.NormalizeGPGRecipients([]string{recipient})
	if err != nil {
		return nil, err
	}
	root := filepath.Dir(s.d.Config.PKIDir)
	result, err := core.CreateBackup(ctx, core.BackupOptions{
		Root:    root,
		OutPath: out,
		GPG:     core.GPGEncryptOptions{Recipients: recipients},
	})
	if err != nil {
		_ = s.auditBackup("backup-create", "error")
		return nil, err
	}
	view := &BackupCreateResult{
		Path: result.Path, Files: result.Files, Bytes: result.Bytes,
		Includes: append([]string(nil), result.Includes...),
		Skipped:  append([]string(nil), result.Skipped...),
	}
	checksumPath, checksum, sidecarErr := core.WriteSHA256Sidecar(result.Path)
	if sidecarErr != nil {
		view.Warnings = append(view.Warnings, tuiText("service.sha256_sidecar_write_failed")+sidecarErr.Error())
	} else {
		view.ChecksumPath = checksumPath
		view.Checksum = checksum
	}
	if warning := s.auditBackup("backup-create", "ok"); warning != "" {
		view.Warnings = append(view.Warnings, warning)
	}
	return view, nil
}

// RestoreBackup 恢复到一个全新的目录；core 负责校验、staging 和拒绝覆盖。
func (s *coreService) RestoreBackup(ctx context.Context, archive, out string) (*core.BackupRestoreResult, error) {
	result, err := core.RestoreBackup(ctx, core.BackupRestoreOptions{ArchivePath: archive, OutPath: out})
	if err != nil {
		_ = s.auditBackup("backup-restore", "error")
		return nil, err
	}
	_ = s.auditBackup("backup-restore", "ok")
	return result, nil
}

// Config 重新读取只读配置并返回 core 已脱敏的有效配置快照。
func (s *coreService) Config(ctx context.Context) (map[string]any, error) {
	cfg, err := core.LoadConfigReadOnly()
	if err != nil {
		return nil, err
	}
	return core.ConfigSnapshot(cfg), nil
}

func (s *coreService) WebStatus(ctx context.Context) (*WebStatusView, error) {
	cfg, err := core.LoadConfigReadOnly()
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, fmt.Errorf("configuration is not loaded")
	}
	view := &WebStatusView{
		Enabled:        cfg.Web.Enabled,
		Listen:         cfg.Web.Listen,
		ReadOnly:       cfg.Web.ReadOnly,
		SessionEpoch:   cfg.Web.SessionEpoch,
		ExportEnabled:  cfg.Web.ExportEnabled,
		AllowHighRisk:  cfg.Web.AllowHighRiskSettings,
		AbsoluteLimit:  core.AbsoluteWebSessionTimeout.String(),
		AdminCNs:       append([]string(nil), cfg.Web.AdminCNs...),
		PasskeyEnabled: cfg.Web.Passkey.Enabled,
		PasskeyRPID:    cfg.Web.Passkey.RPID,
		PasskeyRPName:  cfg.Web.Passkey.RPName,
		HelperSocket:   helperSocketPath(),
	}
	if idle, err := cfg.Web.IdleTimeout(); err != nil {
		view.ValidationErr = err.Error()
	} else {
		view.IdleTimeout = idle.String()
	}
	if err := cfg.Web.Validate(); err != nil {
		view.ValidationErr = err.Error()
	}
	status, err := helper.NewClient(view.HelperSocket).Status(ctx)
	if err != nil {
		view.HelperErr = err.Error()
		return view, nil
	}
	view.HelperAvailable = true
	view.HelperReadOnly = status.ReadOnly
	view.HelperVersion = status.Version
	view.Writable = !cfg.Web.ReadOnly && !status.ReadOnly
	return view, nil
}

func helperSocketPath() string {
	if path := strings.TrimSpace(os.Getenv("NECA_WEB_HELPER_SOCKET")); path != "" {
		return path
	}
	return helper.DefaultSocketPath
}

func (s *coreService) Revoke(ctx context.Context, cn string) (*core.CertificateResult, error) {
	result, err := core.RevokeCertificate(ctx, s.d.Config, s.d.Store, s.d.OpenSSL, s.d.Engine, cn, false)
	if err != nil {
		return nil, err
	}
	if warning := s.audit("revoke", cn, result); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

// Unrevoke 恢复已吊销证书，沿用 core 的 CRL/reload 行为。
func (s *coreService) Unrevoke(ctx context.Context, cn string) (*core.CertificateResult, error) {
	result, err := core.UnrevokeCertificate(ctx, s.d.Config, s.d.Store, s.d.OpenSSL, s.d.Engine, cn, false)
	if err != nil {
		return nil, err
	}
	if warning := s.audit("unrevoke", cn, result); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

func (s *coreService) Trash(ctx context.Context, cn string) (*core.CertificateResult, error) {
	result, err := core.TrashCertificate(ctx, s.d.Config, s.d.Store, s.d.OpenSSL, s.d.Engine, cn)
	if err != nil {
		return nil, err
	}
	if warning := s.audit("trash", cn, result); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

// Restore 从回收站恢复一个条目；审计告警保留在结果中返回。
func (s *coreService) Restore(ctx context.Context, id string) (*core.CertificateResult, error) {
	entry, err := core.RestoreTrash(ctx, s.d.Config, s.d.Store, s.d.OpenSSL, s.d.Engine, id)
	if err != nil {
		return nil, err
	}
	result := &core.CertificateResult{CN: entry.CN}
	if warning := s.audit("restore", entry.CN, result); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

// PurgeTrash 永久删除一个回收站条目；审计失败作为告警返回，不回滚已完成的清理。
func (s *coreService) PurgeTrash(ctx context.Context, id string) (*MaintenanceResult, error) {
	if err := core.PurgeTrash(s.d.Config, id); err != nil {
		_ = s.maintenanceAudit("trash-purge", "trash:"+id, "error")
		return nil, err
	}
	result := &MaintenanceResult{Message: fmt.Sprintf(tuiText("trash.purged_selected"), id)}
	if warning := s.maintenanceAudit("trash-purge", "trash:"+id, "ok"); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

// PurgeExpiredTrash 清理回收站过期条目并返回数量摘要。
func (s *coreService) PurgeExpiredTrash(ctx context.Context) (*MaintenanceResult, error) {
	ids, err := core.PurgeExpiredTrash(s.d.Config, time.Now())
	if err != nil {
		_ = s.maintenanceAudit("trash-purge-expired", "trash:expired", "error")
		return nil, err
	}
	message := tuiText("trash.no_expired")
	if len(ids) > 0 {
		message = fmt.Sprintf(tuiText("trash.purged_expired"), len(ids))
	}
	result := &MaintenanceResult{Message: message}
	if warning := s.maintenanceAudit("trash-purge-expired", "trash:expired", fmt.Sprintf("purged=%d", len(ids))); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

// SyncIndex 补齐证书索引与元数据，并返回补充数量摘要。
func (s *coreService) SyncIndex(ctx context.Context) (*MaintenanceResult, error) {
	synced, err := core.SyncIndex(ctx, s.d.Config, s.d.Store, s.d.OpenSSL)
	if err != nil {
		_ = s.maintenanceAudit("index-sync", "index", "error")
		return nil, err
	}
	message := tuiText("maintenance.index_no_changes")
	if len(synced.AddedIndex) > 0 {
		message = fmt.Sprintf(tuiText("maintenance.index_synced"), len(synced.AddedIndex))
	}
	result := &MaintenanceResult{Message: message}
	if warning := s.maintenanceAudit("index-sync", "index", fmt.Sprintf("added=%d", len(synced.AddedIndex))); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

func (s *coreService) maintenanceAudit(action, target, outcome string) string {
	req := core.AuditRequest{
		Origin:    "tui",
		RequestID: core.NewAuditRequestID(),
		Actor:     "root",
		Target:    target,
		Action:    action,
		Result:    outcome,
	}
	if err := core.AppendAuditEntry(s.d.Config, req); err != nil {
		return tuiText("service.audit_log_write_failed_the_business_operation_complete")
	}
	return ""
}

func (s *coreService) auditBackup(action, outcome string) string {
	req := core.AuditRequest{
		Origin:    "tui",
		RequestID: core.NewAuditRequestID(),
		Actor:     "root",
		Action:    action,
		Result:    outcome,
	}
	if err := core.AppendAuditEntry(s.d.Config, req); err != nil {
		return tuiText("service.audit_log_write_failed_the_business_operation_complete")
	}
	return ""
}

func (s *coreService) audit(action, cn string, result *core.CertificateResult) string {
	if result == nil {
		return ""
	}
	outcome := "ok"
	if result.Already {
		outcome = "already"
	}
	req := core.AuditRequest{
		Origin:    "tui",
		RequestID: core.NewAuditRequestID(),
		Actor:     "root",
		Target:    cn,
		Action:    action,
		CN:        cn,
		Serial:    result.Serial,
		Result:    outcome,
	}
	if err := core.AppendAuditEntry(s.d.Config, req); err != nil {
		return tuiText("service.audit_log_write_failed_the_business_operation_complete")
	}
	return ""
}
