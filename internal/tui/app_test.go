// 本文件覆盖只读 TUI 的加载、列表/详情导航、F1 窗口树和退出键。
package tui

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode"

	"github.com/hyhdsl/neca/internal/core"
	necaI18n "github.com/hyhdsl/neca/internal/i18n"
	necaupdate "github.com/hyhdsl/neca/internal/update"
	"github.com/hyhdsl/neca/internal/version"
)

type fakeService struct {
	result        *core.ListResult
	err           error
	revoked       string
	trashed       string
	issued        string
	language      string
	expiry        *ExpiryView
	expiryErr     error
	expiryDays    int
	verify        *core.VerifyResult
	verifyErr     error
	trash         []core.TrashEntry
	trashErr      error
	unrevoked     string
	restored      string
	reissued      string
	packaged      string
	platformAdded string
	deleted       string
	purge         bool
	cleaned       int
	cleanAll      bool
	purgedTrash   string
	purgedExpired bool
	synced        bool
	downloads     []core.DownloadEntry
	backup        *core.BackupVerifyResult
	backupPath    string

	backupCreateRecipient string
	backupCreateOut       string
	backupCreateResult    *BackupCreateResult
	backupCreateErr       error
	backupRestoreArchive  string
	backupRestoreOut      string
	backupRestoreResult   *core.BackupRestoreResult
	backupRestoreErr      error
	configSnap            map[string]any
	configValidated       bool
	configMigrated        bool
	configMigrateWrite    bool
	configExported        bool
	configInitForce       bool
	configInitCalled      bool
	webStatus             *WebStatusView
	webReadOnly           *bool
	webExport             *bool
	webLocked             bool
	webLockedDown         bool
	webIdleTimeout        string
	exportedKind          core.ExportKind
	exportedOut           string
	exportedRecipients    []string
	exportedHome          string
	importValidated       bool
	importedCN            string
	batchDryRun           bool
	batchImported         bool
	status                *P0Status
	statusErr             error
	doctor                *DoctorReport
	doctorErr             error
}

func (f *fakeService) List(context.Context) (*core.ListResult, error) {
	return f.result, f.err
}

func (f *fakeService) Expiring(_ context.Context, days int) (*ExpiryView, error) {
	f.expiryDays = days
	if f.expiry != nil {
		return f.expiry, f.expiryErr
	}
	return &ExpiryView{Days: days}, f.expiryErr
}

func (f *fakeService) Verify(context.Context) (*core.VerifyResult, error) {
	if f.verify != nil {
		return f.verify, f.verifyErr
	}
	return &core.VerifyResult{}, f.verifyErr
}

func (f *fakeService) TrashList(context.Context) ([]core.TrashEntry, error) {
	return f.trash, f.trashErr
}

func (f *fakeService) Status(context.Context) (*P0Status, error) {
	if f.status != nil {
		return f.status, f.statusErr
	}
	return &P0Status{}, f.statusErr
}

func (f *fakeService) Doctor(context.Context) (*DoctorReport, error) {
	if f.doctor != nil {
		return f.doctor, f.doctorErr
	}
	return &DoctorReport{OK: true, Checks: []DoctorCheck{{Name: "config", Status: "OK", Detail: "/tmp/neca.json"}}}, f.doctorErr
}

func (f *fakeService) Issue(_ context.Context, in IssueInput) (*core.CertificateResult, error) {
	f.issued = in.CN
	return &core.CertificateResult{CN: in.CN, Serial: "ISSUED"}, nil
}

func (f *fakeService) Revoke(_ context.Context, cn string) (*core.CertificateResult, error) {
	f.revoked = cn
	return &core.CertificateResult{CN: cn, Serial: "REVOKED"}, nil
}

func (f *fakeService) Trash(_ context.Context, cn string) (*core.CertificateResult, error) {
	f.trashed = cn
	return &core.CertificateResult{CN: cn, Serial: "TRASHED"}, nil
}

func (f *fakeService) Unrevoke(_ context.Context, cn string) (*core.CertificateResult, error) {
	f.unrevoked = cn
	return &core.CertificateResult{CN: cn, Serial: "UNREVOKED"}, nil
}

func (f *fakeService) Restore(_ context.Context, id string) (*core.CertificateResult, error) {
	f.restored = id
	return &core.CertificateResult{CN: id}, nil
}

func (f *fakeService) PurgeTrash(_ context.Context, id string) (*MaintenanceResult, error) {
	f.purgedTrash = id
	return &MaintenanceResult{Message: "purged " + id}, nil
}

func (f *fakeService) PurgeExpiredTrash(context.Context) (*MaintenanceResult, error) {
	f.purgedExpired = true
	return &MaintenanceResult{Message: "purged expired"}, nil
}

func (f *fakeService) SyncIndex(context.Context) (*MaintenanceResult, error) {
	f.synced = true
	return &MaintenanceResult{Message: "synced"}, nil
}

func (f *fakeService) Reissue(_ context.Context, in IssueInput) (*core.CertificateResult, error) {
	f.reissued = in.CN
	return &core.CertificateResult{CN: in.CN, Serial: "REISSUED"}, nil
}

func (f *fakeService) Package(_ context.Context, in IssueInput) (*core.CertificateResult, error) {
	f.packaged = in.CN
	return &core.CertificateResult{CN: in.CN, Serial: "PACKAGED"}, nil
}

func (f *fakeService) AddPlatforms(_ context.Context, in IssueInput) (*core.CertificateResult, error) {
	f.platformAdded = in.CN
	return &core.CertificateResult{CN: in.CN, Serial: "PLATFORM"}, nil
}

func (f *fakeService) Downloads(context.Context) ([]core.DownloadEntry, error) {
	return f.downloads, nil
}

func (f *fakeService) CleanDownloads(_ context.Context, all bool) (int, error) {
	f.cleanAll = all
	return f.cleaned, nil
}

func (f *fakeService) Delete(_ context.Context, cn string, purge bool) (*core.CertificateResult, error) {
	f.deleted = cn
	f.purge = purge
	return &core.CertificateResult{CN: cn}, nil
}

func (f *fakeService) VerifyBackup(_ context.Context, path string) (*core.BackupVerifyResult, error) {
	f.backupPath = path
	if f.backup != nil {
		return f.backup, nil
	}
	return &core.BackupVerifyResult{Path: path, Files: 1, Bytes: 2, ChecksumVerified: true}, nil
}

func (f *fakeService) CreateBackup(_ context.Context, recipient, out string) (*BackupCreateResult, error) {
	f.backupCreateRecipient = recipient
	f.backupCreateOut = out
	if f.backupCreateResult != nil || f.backupCreateErr != nil {
		return f.backupCreateResult, f.backupCreateErr
	}
	return &BackupCreateResult{Path: out, Files: 2, Bytes: 4096, ChecksumPath: out + ".sha256"}, nil
}

func (f *fakeService) RestoreBackup(_ context.Context, archive, out string) (*core.BackupRestoreResult, error) {
	f.backupRestoreArchive = archive
	f.backupRestoreOut = out
	if f.backupRestoreResult != nil || f.backupRestoreErr != nil {
		return f.backupRestoreResult, f.backupRestoreErr
	}
	return &core.BackupRestoreResult{OutPath: out, Files: 2, Bytes: 4096}, nil
}

func (f *fakeService) Config(context.Context) (map[string]any, error) {
	if f.configSnap != nil {
		return f.configSnap, nil
	}
	return map[string]any{"schemaVersion": 2, "pkiDir": "/tmp/pki"}, nil
}

func (f *fakeService) ConfigPath() string { return "/tmp/neca.json" }

func (f *fakeService) ValidateConfig(context.Context) (*MaintenanceResult, error) {
	f.configValidated = true
	return &MaintenanceResult{Message: "config valid"}, nil
}

func (f *fakeService) MigrateConfig(_ context.Context, write bool) (*MaintenanceResult, error) {
	f.configMigrated = true
	f.configMigrateWrite = write
	return &MaintenanceResult{Message: "migrated"}, nil
}

func (f *fakeService) ExportConfigEnv(context.Context) (*MaintenanceResult, error) {
	f.configExported = true
	return &MaintenanceResult{Message: "NECA_LANG='zh-CN'\n"}, nil
}

func (f *fakeService) InitConfig(_ context.Context, force bool) (*MaintenanceResult, error) {
	f.configInitCalled = true
	f.configInitForce = force
	return &MaintenanceResult{Message: "init"}, nil
}

func (f *fakeService) ExportCerts(_ context.Context, kind core.ExportKind, out string, recipients []string, home string) (*core.ExportResult, error) {
	f.exportedKind = kind
	f.exportedOut = out
	f.exportedRecipients = recipients
	f.exportedHome = home
	return &core.ExportResult{Kind: kind, Path: "/tmp/export.csv", Count: 2}, nil
}

func (f *fakeService) ValidateImport(_ context.Context, req core.ImportRequest) (*core.ImportValidation, error) {
	f.importValidated = true
	return &core.ImportValidation{CN: req.CN, Serial: "VALIDATED", Source: core.ImportSourceP12}, nil
}

func (f *fakeService) ImportCertificate(_ context.Context, req core.ImportRequest, _ bool) (*core.ImportResult, error) {
	f.importedCN = req.CN
	return &core.ImportResult{CN: req.CN, Serial: "IMPORTED"}, nil
}

func (f *fakeService) ImportBatch(_ context.Context, opts core.BatchOptions) (*core.BatchImportResult, error) {
	f.batchDryRun = opts.DryRun
	status := "validated"
	if !opts.DryRun {
		f.batchImported = true
		status = "imported"
	}
	return &core.BatchImportResult{Entries: []core.BatchEntryResult{{CN: "alice", Status: status}}, Succeeded: 1}, nil
}

func (f *fakeService) SetWebReadOnly(_ context.Context, readOnly bool) (*MaintenanceResult, error) {
	f.webReadOnly = &readOnly
	return &MaintenanceResult{Message: "web readonly"}, nil
}

func (f *fakeService) SetWebExport(_ context.Context, enabled bool) (*MaintenanceResult, error) {
	f.webExport = &enabled
	return &MaintenanceResult{Message: "web export"}, nil
}

func (f *fakeService) LockWeb(context.Context) (*MaintenanceResult, error) {
	f.webLocked = true
	return &MaintenanceResult{Message: "web locked"}, nil
}

func (f *fakeService) LockdownWeb(context.Context) (*MaintenanceResult, error) {
	f.webLockedDown = true
	return &MaintenanceResult{Message: "web lockdown"}, nil
}

func (f *fakeService) SetWebIdleTimeout(_ context.Context, raw string) (*MaintenanceResult, error) {
	f.webIdleTimeout = raw
	return &MaintenanceResult{Message: "web idle"}, nil
}

func (f *fakeService) WebStatus(context.Context) (*WebStatusView, error) {
	if f.webStatus != nil {
		return f.webStatus, nil
	}
	return &WebStatusView{Enabled: false, Listen: "127.0.0.1:8443", ReadOnly: true, IdleTimeout: "30m", AbsoluteLimit: "8h", HelperSocket: "/run/test.sock"}, nil
}

func (f *fakeService) SetLanguage(lang string) error {
	f.language = lang
	return nil
}

func newLoadedModel() Model {
	m := NewModel(&fakeService{result: &core.ListResult{
		Certs: []core.CertInfo{
			{CN: "alice", Status: "有效", Serial: "A1B2C3D4", Expires: "2027-06-01", Platforms: "linux"},
			{CN: "bob", Status: "已吊销", Serial: "E5F6", Expires: "2026-12-15", Platforms: "windows"},
		},
		CRLRevoked: 1,
	}})
	m.loading = false
	m.result = &core.ListResult{
		Certs: []core.CertInfo{
			{CN: "alice", Status: "有效", Serial: "A1B2C3D4", Expires: "2027-06-01", Platforms: "linux"},
			{CN: "bob", Status: "已吊销", Serial: "E5F6", Expires: "2026-12-15", Platforms: "windows"},
		},
		CRLRevoked: 1,
	}
	m.width = 100
	m.height = 30
	return m
}

func TestReadOnlyNavigation(t *testing.T) {
	m := newLoadedModel()
	next, _ := m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenList {
		t.Fatalf("expected list, got %v", m.screen)
	}
	next, _ = m.handleKey("j")
	m = next.(Model)
	if m.selected != 1 {
		t.Fatalf("expected selected 1, got %d", m.selected)
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenDetail {
		t.Fatalf("expected detail, got %v", m.screen)
	}
	next, _ = m.handleKey("esc")
	m = next.(Model)
	if m.screen != ScreenList {
		t.Fatalf("expected list, got %v", m.screen)
	}
}

func TestF1WindowNavigation(t *testing.T) {
	m := newLoadedModel()
	next, _ := m.handleKey("f1")
	m = next.(Model)
	if !m.nav {
		t.Fatal("expected nav open")
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.nav || m.screen != ScreenHome {
		t.Fatalf("expected home after nav, got nav=%v screen=%v", m.nav, m.screen)
	}
}

func TestExpiringScreen(t *testing.T) {
	fake := &fakeService{
		result: &core.ListResult{},
		expiry: &ExpiryView{
			Days:    30,
			Summary: core.ExpirySummary{Expired: 1, Within30: 2, Within60: 3, Within90: 4},
			Certs:   []core.ExpiringCert{{CN: "alice", Expires: "2026-12-20", DaysLeft: 17}},
		},
	}
	m := NewModel(fake)
	m.loading = false
	m.result = &core.ListResult{}
	m.width = 100
	m.height = 30
	m.nav = true
	m.navIndex = 3
	next, cmd := m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenExpiring || cmd == nil {
		t.Fatalf("expiring screen not opened: screen=%v cmd=%v", m.screen, cmd)
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if m.expiring == nil || m.expiringLoading {
		t.Fatalf("expiring data not loaded: %+v loading=%v", m.expiring, m.expiringLoading)
	}
	if got := m.View().Content; !strings.Contains(got, tuiText("expiring.title")) || !strings.Contains(got, "alice") {
		t.Fatalf("expiring view missing content: %q", got)
	}
	fake.expiry = nil
	next, cmd = m.handleKey("2")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("60-day reload command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if fake.expiryDays != 60 || m.expiring == nil || m.expiring.Days != 60 {
		t.Fatalf("60-day reload not applied: days=%d data=%+v", fake.expiryDays, m.expiring)
	}
}

func TestP0ReadOnlyScreens(t *testing.T) {
	fake := &fakeService{
		result: &core.ListResult{},
		verify: &core.VerifyResult{Reports: []core.VerifyReport{{CN: "alice", CertCount: 2, PasswordLen: 12, ChainChecked: true, ChainOK: true, OKMessage: "alice"}}},
		trash:  []core.TrashEntry{{ID: "trash-1", CN: "bob", Files: []core.TrashFile{{Source: "/x"}}}},
		status: &P0Status{ReloadMode: "creds", ReloadSocket: "/run/neca-reload.sock", BrokerReachable: true, IndexRows: 7, TrashEntries: 1, DownloadCount: 2, DownloadBytes: 2048},
	}
	m := NewModel(fake)
	m.width = 100
	m.height = 30
	m.screen = ScreenVerify
	m.verify = fake.verify
	if got := m.View().Content; !strings.Contains(got, tuiText("verify.title")) || !strings.Contains(got, "alice") {
		t.Fatalf("verify view missing content: %q", got)
	}
	m.screen = ScreenTrash
	m.trashEntries = fake.trash
	if got := m.View().Content; !strings.Contains(got, tuiText("trash.title")) || !strings.Contains(got, "bob") {
		t.Fatalf("trash view missing content: %q", got)
	}
	m.screen = ScreenAbout
	m.about = &aboutModel{loading: false, info: aboutInfo{Status: fake.status}}
	if got := m.View().Content; !strings.Contains(got, strings.TrimSpace(tuiText("about.runtime_status"))) || !strings.Contains(got, "creds") || !strings.Contains(got, "2.0 KB") {
		t.Fatalf("about status missing content: %q", got)
	}
}

func TestPackageFromDetail(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{Certs: []core.CertInfo{{CN: "alice", Status: "有效", Serial: "A1", Platforms: "windows,linux"}}}}
	m := NewModel(fake)
	m.loading = false
	m.result = fake.result
	m.screen = ScreenDetail
	m.selected = 0
	next, _ := m.handleKey("p")
	m = next.(Model)
	if m.screen != ScreenIssue || m.issue == nil || !m.issue.packageMode || m.issue.cn != "alice" {
		t.Fatalf("package form not opened: screen=%v issue=%+v", m.screen, m.issue)
	}
	if len(m.issue.platforms) != 2 {
		t.Fatalf("package platforms not prefilled: %v", m.issue.platforms)
	}
	next, cmd := m.handleIssueReview("enter")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("package command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if fake.packaged != "alice" || m.lastAction != actionPackage {
		t.Fatalf("package not executed: fake=%q action=%v", fake.packaged, m.lastAction)
	}
}

func TestDownloadsCleanConfirmation(t *testing.T) {
	fake := &fakeService{cleaned: 2, downloads: []core.DownloadEntry{{CN: "alice", Path: "/tmp/alice.zip"}}}
	m := NewModel(fake)
	m.screen = ScreenDownloads
	m.downloads = fake.downloads
	next, _ := m.handleKey("x")
	m = next.(Model)
	if m.pending != actionCleanExpired {
		t.Fatalf("x did not open expired-clean confirmation: %v", m.pending)
	}
	next, cmd := m.handleKey("y")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("clean command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if fake.cleaned != 2 || fake.cleanAll || m.downloadsNotice == "" {
		t.Fatalf("clean not executed: cleaned=%d all=%v notice=%q", fake.cleaned, fake.cleanAll, m.downloadsNotice)
	}
	if m.screen != ScreenDownloads {
		t.Fatalf("clean should stay on downloads screen: %v", m.screen)
	}
}

func TestDeleteRequiresExactCN(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{Certs: []core.CertInfo{{CN: "alice", Status: "有效", Serial: "A1"}}}}
	m := NewModel(fake)
	m.loading = false
	m.result = fake.result
	m.screen = ScreenDetail
	m.selected = 0
	next, _ := m.handleKey("d")
	m = next.(Model)
	if m.screen != ScreenDeleteConfirm || m.deleteTarget != "alice" || m.deletePurge {
		t.Fatalf("delete confirmation not opened: screen=%v target=%q purge=%v", m.screen, m.deleteTarget, m.deletePurge)
	}
	m.deleteInput = "wrong"
	next, cmd := m.handleDeleteConfirm("enter")
	m = next.(Model)
	if cmd != nil || fake.deleted != "" || m.deleteErr == nil {
		t.Fatalf("mismatched CN must not delete: cmd=%v deleted=%q err=%v", cmd, fake.deleted, m.deleteErr)
	}
	m.deleteInput = "alice"
	next, cmd = m.handleDeleteConfirm("enter")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("matched CN did not issue delete")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if fake.deleted != "alice" || fake.purge || m.lastAction != actionDelete {
		t.Fatalf("delete not executed: deleted=%q purge=%v action=%v", fake.deleted, fake.purge, m.lastAction)
	}
}

func TestPurgeFromDetail(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{Certs: []core.CertInfo{{CN: "alice", Status: "已吊销", Serial: "A1"}}}}
	m := NewModel(fake)
	m.loading = false
	m.result = fake.result
	m.screen = ScreenDetail
	m.selected = 0
	next, _ := m.handleKey("D")
	m = next.(Model)
	if !m.deletePurge || m.deleteTarget != "alice" {
		t.Fatalf("purge confirmation not opened: purge=%v target=%q", m.deletePurge, m.deleteTarget)
	}
	m.deleteInput = "alice"
	next, cmd := m.handleDeleteConfirm("enter")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("purge command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if fake.deleted != "alice" || !fake.purge || m.lastAction != actionPurge {
		t.Fatalf("purge not executed: deleted=%q purge=%v action=%v", fake.deleted, fake.purge, m.lastAction)
	}
}

func TestPackageFormSkipsValidity(t *testing.T) {
	m := NewModel(&fakeService{})
	m.screen = ScreenDetail
	m.issue = newIssueForm()
	m.issue.packageMode = true
	m.issue.cn = "alice"
	m.moveIssueFocus(1)
	if m.issue.focus != issueFieldPlatforms {
		t.Fatalf("package form should skip validity: focus=%d", m.issue.focus)
	}
	m.moveIssueFocus(-1)
	if m.issue.focus != issueFieldCN {
		t.Fatalf("package form should skip validity backwards: focus=%d", m.issue.focus)
	}
}

func TestP3ConfigAndWebStatus(t *testing.T) {
	fake := &fakeService{
		configSnap: map[string]any{"schemaVersion": 2, "pkiDir": "/tmp/pki"},
		webStatus:  &WebStatusView{Enabled: false, Listen: "127.0.0.1:8443", ReadOnly: true, IdleTimeout: "30m", AbsoluteLimit: "8h", HelperSocket: "/run/test.sock"},
	}
	m := NewModel(fake)
	m.screen = ScreenConfig
	next, cmd := m.Update(loadConfigCmd(fake)())
	m = next.(Model)
	if cmd != nil || len(m.configRows) != 2 || m.configSelected != 0 {
		t.Fatalf("config rows not loaded: rows=%v selected=%d", m.configRows, m.configSelected)
	}
	if !strings.Contains(m.configView(), "schemaVersion: 2") {
		t.Fatalf("config view missing snapshot: %q", m.configView())
	}
	next, _ = m.Update(loadWebStatusCmd(fake)())
	m = next.(Model)
	view := m.webView()
	if !strings.Contains(view, "127.0.0.1:8443") || !strings.Contains(view, "只读") {
		t.Fatalf("web view missing status: %q", view)
	}
}

func TestP3BackupVerify(t *testing.T) {
	fake := &fakeService{backup: &core.BackupVerifyResult{Path: "/root/test.tar.gz.gpg", Files: 3, Bytes: 2048, ChecksumVerified: true, ChecksumPath: "/root/test.tar.gz.gpg.sha256"}}
	m := NewModel(fake)
	m.backupPath = "/root/test.tar.gz.gpg"
	next, cmd := m.Update(loadBackupVerifyCmd(fake, "/root/test.tar.gz.gpg")())
	m = next.(Model)
	if cmd != nil || m.backupResult == nil || m.backupResult.Files != 3 {
		t.Fatalf("backup result not loaded: %+v", m.backupResult)
	}
	view := m.backupVerifyView()
	if !strings.Contains(view, "3") || !strings.Contains(view, "sha256") {
		t.Fatalf("backup view missing result: %q", view)
	}
	if m.backupPath != "/root/test.tar.gz.gpg" {
		t.Fatalf("backup path not retained: %q", m.backupPath)
	}
}

func TestP3NavLabels(t *testing.T) {
	m := NewModel(&fakeService{})
	m.nav = true
	view := m.navView()
	for _, label := range []string{"有效配置", "Web 状态", "备份校验", "备份创建", "备份恢复"} {
		if !strings.Contains(view, label) {
			t.Fatalf("P3 nav label %q missing: %q", label, view)
		}
	}
}

func TestBackupCreateOpensFolderPicker(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{}}
	m := NewModel(fake)
	m.screen = ScreenBackupCreate
	m.backupCreate = newBackupCreateForm()
	next, cmd := m.handleBackupCreate("ctrl+o")
	m = next.(Model)
	if m.screen != ScreenFilePicker || m.filePicker == nil || m.filePickReturn != ScreenBackupCreate || m.backupPickTarget || cmd == nil {
		t.Fatalf("create folder picker not opened: screen=%v picker=%v return=%v target=%v cmd=%v", m.screen, m.filePicker, m.filePickReturn, m.backupPickTarget, cmd)
	}
}

func TestBackupRestoreOpensTargetParentPicker(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{}}
	m := NewModel(fake)
	m.screen = ScreenBackupRestore
	m.backupRestore = newBackupRestoreForm()
	next, cmd := m.handleBackupRestore("ctrl+t")
	m = next.(Model)
	if m.screen != ScreenFilePicker || m.filePicker == nil || m.filePickReturn != ScreenBackupRestore || !m.backupPickTarget || cmd == nil {
		t.Fatalf("target parent picker not opened: screen=%v picker=%v return=%v target=%v cmd=%v", m.screen, m.filePicker, m.filePickReturn, m.backupPickTarget, cmd)
	}
}

func TestBackupCreateSeparateFieldsRejectPathInFilename(t *testing.T) {
	fake := &fakeService{}
	m := NewModel(fake)
	m.screen = ScreenBackupCreate
	m.backupCreate = newBackupCreateForm()
	m.backupCreate.recipient.value = "0123456789ABCDEF"
	m.backupCreate.dir.value = "/root"
	m.backupCreate.name.value = "nested/neca.tar.gz.gpg"
	m.backupCreate.focus = 2
	next, _ := m.handleBackupCreate("enter")
	m = next.(Model)
	if m.pending != actionNone || m.backupCreate.err == nil {
		t.Fatalf("filename with separators must be rejected: pending=%v err=%v", m.pending, m.backupCreate.err)
	}
}

func TestWriteBackupWrappedHonorsWidth(t *testing.T) {
	var b strings.Builder
	writeBackupWrapped(&b, "这是一段用于验证备份页面自动换行的较长中文提示文本，必须在窄终端中按宽度换行。", 24)
	lines := strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected wrapped lines, got %q", b.String())
	}
	for _, line := range lines {
		if len([]rune(line)) > 24 {
			t.Fatalf("line exceeds width: %q", line)
		}
	}
}

func TestP4BackupCreateFlow(t *testing.T) {
	fake := &fakeService{}
	m := NewModel(fake)
	m.screen = ScreenBackupCreate
	m.backupCreate = newBackupCreateForm()
	m.backupCreate.recipient.value = "0123456789ABCDEF"
	m.backupCreate.recipient.cursor = len([]rune(m.backupCreate.recipient.value))
	m.backupCreate.dir.value = "/root"
	m.backupCreate.dir.cursor = len([]rune(m.backupCreate.dir.value))
	m.backupCreate.name.value = "neca-p4.tar.gz.gpg"
	m.backupCreate.name.cursor = len([]rune(m.backupCreate.name.value))
	m.backupCreate.focus = 2

	next, _ := m.handleBackupCreate("enter")
	m = next.(Model)
	if m.pending != actionBackupCreate {
		t.Fatalf("create confirmation not opened: %v", m.pending)
	}
	if !strings.Contains(m.confirmView(), "/root/neca-p4.tar.gz.gpg") {
		t.Fatalf("create confirmation misses output: %q", m.confirmView())
	}
	next, cmd := m.handleKey("y")
	m = next.(Model)
	if cmd == nil || !m.busy {
		t.Fatalf("create command not started: busy=%v cmd=%v", m.busy, cmd)
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if m.screen != ScreenBackupResult {
		t.Fatalf("create did not open result: screen=%v err=%v", m.screen, m.backupResultErr)
	}
	if fake.backupCreateRecipient != "0123456789ABCDEF" || fake.backupCreateOut != "/root/neca-p4.tar.gz.gpg" {
		t.Fatalf("create args not passed: recipient=%q out=%q", fake.backupCreateRecipient, fake.backupCreateOut)
	}
	view := m.backupResultView()
	if !strings.Contains(view, "/root/neca-p4.tar.gz.gpg") || !strings.Contains(view, "sha256") {
		t.Fatalf("create result missing summary: %q", view)
	}
}

func TestP4BackupRestoreFlow(t *testing.T) {
	fake := &fakeService{}
	m := NewModel(fake)
	m.screen = ScreenBackupRestore
	m.backupRestore = newBackupRestoreForm()
	m.backupRestore.archive.value = "/root/neca-p4.tar.gz.gpg"
	m.backupRestore.archive.cursor = len([]rune(m.backupRestore.archive.value))
	m.backupRestore.verify = &core.BackupVerifyResult{Files: 2, Bytes: 2048}
	m.backupRestore.target.value = "/root/neca-restore-p4"
	m.backupRestore.target.cursor = len([]rune(m.backupRestore.target.value))
	m.backupRestore.focus = 1

	next, _ := m.handleBackupRestore("enter")
	m = next.(Model)
	if m.pending != actionBackupRestore {
		t.Fatalf("restore confirmation not opened: %v", m.pending)
	}
	if !strings.Contains(m.confirmView(), "/root/neca-restore-p4") {
		t.Fatalf("restore confirmation misses target: %q", m.confirmView())
	}
	next, cmd := m.handleKey("y")
	m = next.(Model)
	if cmd == nil || !m.busy {
		t.Fatalf("restore command not started: busy=%v cmd=%v", m.busy, cmd)
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if m.screen != ScreenBackupResult {
		t.Fatalf("restore did not open result: screen=%v err=%v", m.screen, m.backupResultErr)
	}
	if fake.backupRestoreArchive != "/root/neca-p4.tar.gz.gpg" || fake.backupRestoreOut != "/root/neca-restore-p4" {
		t.Fatalf("restore args not passed: archive=%q out=%q", fake.backupRestoreArchive, fake.backupRestoreOut)
	}
	view := m.backupResultView()
	if !strings.Contains(view, "/root/neca-restore-p4") || !strings.Contains(view, "2") {
		t.Fatalf("restore result missing summary: %q", view)
	}
}

func TestP4BackupRestoreRequiresVerificationAndAllowsOAndR(t *testing.T) {
	m := NewModel(&fakeService{})
	m.screen = ScreenBackupRestore
	m.backupRestore = newBackupRestoreForm()
	m.backupRestore.archive.value = "/root/neca-p4.tar.gz.gpg"
	m.backupRestore.target.value = "/root/neca-restore-p4"
	m.backupRestore.focus = 1
	next, _ := m.handleBackupRestore("enter")
	m = next.(Model)
	if m.pending != actionNone || m.backupRestore.err == nil {
		t.Fatalf("restore must require verification: pending=%v err=%v", m.pending, m.backupRestore.err)
	}

	m.backupRestore.verify = &core.BackupVerifyResult{Files: 1, Bytes: 1}
	m.backupRestore.target.value = ""
	m.backupRestore.target.cursor = 0
	next, _ = m.handleBackupRestore("o")
	m = next.(Model)
	if m.backupRestore.target.value != "o" {
		t.Fatalf("o must be typeable in target: %q", m.backupRestore.target.value)
	}
	next, _ = m.handleBackupRestore("r")
	m = next.(Model)
	if m.backupRestore.target.value != "or" {
		t.Fatalf("r must be typeable in target: %q", m.backupRestore.target.value)
	}
}

func TestP4BackupBusyDisablesQuit(t *testing.T) {
	m := NewModel(&fakeService{})
	m.busy = true
	m.lastAction = actionBackupCreate
	next, cmd := m.handleKey("ctrl+c")
	m = next.(Model)
	if cmd != nil || !m.busy {
		t.Fatalf("backup busy must ignore Ctrl+C: busy=%v cmd=%v", m.busy, cmd)
	}
	if m.footerHint() != tuiText("app.backup_working_ctrl_c_disabled") {
		t.Fatalf("backup busy footer missing disabled notice: %q", m.footerHint())
	}
}

func TestP4NavLabels(t *testing.T) {
	m := NewModel(&fakeService{})
	m.nav = true
	view := m.navView()
	for _, label := range []string{"备份创建", "备份恢复"} {
		if !strings.Contains(view, label) {
			t.Fatalf("P4 nav label %q missing: %q", label, view)
		}
	}
}

func TestUnrevokeAction(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{Certs: []core.CertInfo{{CN: "alice", Status: "已吊销", Serial: "A1"}}}}
	m := NewModel(fake)
	m.loading = false
	m.result = fake.result
	m.screen = ScreenDetail
	m.selected = 0
	next, _ := m.handleKey("u")
	m = next.(Model)
	if m.pending != actionUnrevoke {
		t.Fatalf("u did not open unrevoke confirmation: pending=%v", m.pending)
	}
	next, cmd := m.handleKey("y")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("unrevoke command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if fake.unrevoked != "alice" || m.lastAction != actionUnrevoke {
		t.Fatalf("unrevoke not executed: fake=%q action=%v", fake.unrevoked, m.lastAction)
	}
}

func TestTrashPurgeActions(t *testing.T) {
	fake := &fakeService{trash: []core.TrashEntry{{ID: "trash-1", CN: "bob"}}}
	m := NewModel(fake)
	m.screen = ScreenTrash
	m.trashEntries = fake.trash
	m.trashSelected = 0
	next, _ := m.handleKey("x")
	m = next.(Model)
	if m.pending != actionPurgeTrash || m.pendingTrashID != "trash-1" {
		t.Fatalf("purge confirmation missing: pending=%v id=%q", m.pending, m.pendingTrashID)
	}
	next, cmd := m.handleKey("y")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("purge command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if fake.purgedTrash != "trash-1" || m.screen != ScreenResult {
		t.Fatalf("purge not executed: fake=%q screen=%v", fake.purgedTrash, m.screen)
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenTrash {
		t.Fatalf("purge result should return to trash: %v", m.screen)
	}

	next, _ = m.handleKey("X")
	m = next.(Model)
	if m.pending != actionPurgeExpired {
		t.Fatalf("expired purge confirmation missing: %v", m.pending)
	}
	next, cmd = m.handleKey("y")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("expired purge command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if !fake.purgedExpired {
		t.Fatal("expired purge was not executed")
	}
}

func TestMaintenanceIndexSync(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{}, status: &P0Status{IndexRows: 3}}
	m := NewModel(fake)
	m.screen = ScreenMaintenance
	next, _ := m.handleKey("s")
	m = next.(Model)
	if m.pending != actionIndexSync {
		t.Fatalf("index confirmation missing: %v", m.pending)
	}
	next, cmd := m.handleKey("y")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("index command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if !fake.synced || m.screen != ScreenResult {
		t.Fatalf("index sync not executed: synced=%v screen=%v", fake.synced, m.screen)
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenMaintenance {
		t.Fatalf("index result should return to maintenance: %v", m.screen)
	}
}

func TestWebIdleTimeoutEditor(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{}, webStatus: &WebStatusView{ReadOnly: true, IdleTimeout: "30m"}}
	m := NewModel(fake)
	m.screen = ScreenWeb
	m.webStatus = fake.webStatus
	next, _ := m.handleKey("i")
	m = next.(Model)
	if !m.webIdleEditing || m.webIdle == nil {
		t.Fatalf("idle editor not opened: %+v", m.webIdle)
	}
	m.handleKey("ctrl+u")
	for _, key := range []string{"4", "5", "m"} {
		next, _ = m.handleKey(key)
		m = next.(Model)
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.pending != actionWebIdleTimeout || m.pendingWebIdle != "45m" {
		t.Fatalf("idle confirmation missing: pending=%v value=%q", m.pending, m.pendingWebIdle)
	}
	next, cmd := m.handleKey("y")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("idle command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if fake.webIdleTimeout != "45m" {
		t.Fatalf("idle not applied: %q", fake.webIdleTimeout)
	}
}

func TestImportBatchPreviewAndRun(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{}}
	m := NewModel(fake)
	m.screen = ScreenImportBatch
	m.importBatchForm = newImportBatchForm()
	m.importBatchForm.dir.value = "/tmp/batch"
	next, cmd := m.handleImportBatch("enter")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("batch preview command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if !fake.batchDryRun || m.screen != ScreenImportBatchReview {
		t.Fatalf("batch preview missing: dryRun=%v screen=%v", fake.batchDryRun, m.screen)
	}
	next, cmd = m.handleImportBatchReview("enter")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("batch import command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if !fake.batchImported || m.importNotice == "" {
		t.Fatalf("batch import not executed: imported=%v notice=%q", fake.batchImported, m.importNotice)
	}
}

func TestImportFormAndReview(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{}}
	m := NewModel(fake)
	m.screen = ScreenImport
	m.importForm = newImportForm()
	m.importForm.cn.value = "alice"
	next, cmd := m.handleImport("enter")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("validation command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if !fake.importValidated || m.screen != ScreenImportReview || m.importValidation == nil {
		t.Fatalf("validation review missing: validated=%v screen=%v", fake.importValidated, m.screen)
	}
	next, cmd = m.handleImportReview("enter")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("import command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if fake.importedCN != "alice" || !strings.Contains(m.importNotice, "IMPORTED") {
		t.Fatalf("import not executed: cn=%q notice=%q", fake.importedCN, m.importNotice)
	}
}

func TestPlatformAddFromDetail(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{Certs: []core.CertInfo{{CN: "alice", Status: "有效", Serial: "A1", Platforms: "windows,linux"}}}}
	m := NewModel(fake)
	m.loading = false
	m.result = fake.result
	m.screen = ScreenDetail
	m.selected = 0
	next, _ := m.handleKey("a")
	m = next.(Model)
	if m.screen != ScreenIssue || m.issue == nil || !m.issue.addMode || m.issue.cn != "alice" {
		t.Fatalf("platform add form not opened: screen=%v issue=%+v", m.screen, m.issue)
	}
	next, cmd := m.handleIssueReview("enter")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("platform add command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if fake.platformAdded != "alice" || m.lastAction != actionPlatformAdd {
		t.Fatalf("platform add not executed: fake=%q action=%v", fake.platformAdded, m.lastAction)
	}
}

func TestExportForm(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{}}
	m := NewModel(fake)
	m.screen = ScreenExport
	m.exportForm = newExportForm()
	next, cmd := m.handleExport("enter")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("export command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if fake.exportedKind != core.ExportIssued || !strings.Contains(m.exportNotice, "export.csv") {
		t.Fatalf("export not executed: kind=%v notice=%q", fake.exportedKind, m.exportNotice)
	}
}

func TestWebLocalControls(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{}, webStatus: &WebStatusView{ReadOnly: true, ExportEnabled: false, IdleTimeout: "30m"}}
	m := NewModel(fake)
	m.screen = ScreenWeb
	m.webStatus = fake.webStatus
	next, _ := m.handleKey("o")
	m = next.(Model)
	if m.pending != actionWebReadOnlyOff {
		t.Fatalf("readonly-off confirmation missing: %v", m.pending)
	}
	next, cmd := m.handleKey("y")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("readonly-off command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if fake.webReadOnly == nil || *fake.webReadOnly {
		t.Fatalf("readonly-off not executed: %+v", fake.webReadOnly)
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenWeb {
		t.Fatalf("web result should return to Web: %v", m.screen)
	}
	next, _ = m.handleKey("e")
	m = next.(Model)
	if m.pending != actionWebExportOn {
		t.Fatalf("export-on confirmation missing: %v", m.pending)
	}
	next, cmd = m.handleKey("y")
	m = next.(Model)
	next, _ = m.Update(cmd())
	m = next.(Model)
	if fake.webExport == nil || !*fake.webExport {
		t.Fatalf("export-on not executed: %+v", fake.webExport)
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	next, _ = m.handleKey("l")
	m = next.(Model)
	if m.pending != actionWebLock {
		t.Fatalf("lock confirmation missing: %v", m.pending)
	}
	next, cmd = m.handleKey("y")
	m = next.(Model)
	next, _ = m.Update(cmd())
	m = next.(Model)
	if !fake.webLocked {
		t.Fatal("web lock not executed")
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	next, _ = m.handleKey("L")
	m = next.(Model)
	if m.pending != actionWebLockdown {
		t.Fatalf("lockdown confirmation missing: %v", m.pending)
	}
	next, cmd = m.handleKey("y")
	m = next.(Model)
	next, _ = m.Update(cmd())
	m = next.(Model)
	if !fake.webLockedDown {
		t.Fatal("web lockdown not executed")
	}
}

func TestDoctorScreen(t *testing.T) {
	fake := &fakeService{doctor: &DoctorReport{OK: true, Checks: []DoctorCheck{{Name: "config", Status: "OK", Detail: "/tmp/neca.json"}}}}
	m := NewModel(fake)
	m.screen = ScreenMaintenance
	next, cmd := m.handleKey("d")
	m = next.(Model)
	if m.screen != ScreenDoctor || cmd == nil {
		t.Fatalf("doctor screen not opened: screen=%v cmd=%v", m.screen, cmd)
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if m.doctorReport == nil || !strings.Contains(m.doctorView(), "config") || !strings.Contains(m.doctorView(), "诊断通过") {
		t.Fatalf("doctor result missing: %+v", m.doctorReport)
	}
}

func TestConfigReadActions(t *testing.T) {
	fake := &fakeService{configSnap: map[string]any{"schemaVersion": 2}}
	m := NewModel(fake)
	m.screen = ScreenConfig
	next, cmd := m.handleKey("v")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("config validate command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if !fake.configValidated || m.configNotice != "config valid" {
		t.Fatalf("config validate failed: called=%v notice=%q", fake.configValidated, m.configNotice)
	}
	next, cmd = m.handleKey("m")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("config migrate check command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if !fake.configMigrated || fake.configMigrateWrite {
		t.Fatalf("migrate check passed wrong mode: migrated=%v write=%v", fake.configMigrated, fake.configMigrateWrite)
	}
	next, cmd = m.handleKey("e")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("config export command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if !fake.configExported {
		t.Fatal("config export was not executed")
	}
}

func TestConfigWriteActions(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{}, configSnap: map[string]any{"schemaVersion": 2}}
	m := NewModel(fake)
	m.screen = ScreenConfig
	next, _ := m.handleKey("M")
	m = next.(Model)
	if m.pending != actionConfigMigrateWrite {
		t.Fatalf("migrate write confirmation missing: %v", m.pending)
	}
	next, cmd := m.handleKey("y")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("migrate write command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if !fake.configMigrateWrite || m.screen != ScreenResult {
		t.Fatalf("migrate write not executed: write=%v screen=%v", fake.configMigrateWrite, m.screen)
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenConfig {
		t.Fatalf("migrate write should return to config: %v", m.screen)
	}
	next, _ = m.handleKey("I")
	m = next.(Model)
	if m.pending != actionConfigInit || !m.pendingConfigForce {
		t.Fatalf("force init confirmation missing: pending=%v force=%v", m.pending, m.pendingConfigForce)
	}
	next, cmd = m.handleKey("y")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("init command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if !fake.configInitCalled || !fake.configInitForce {
		t.Fatalf("force init not executed: called=%v force=%v", fake.configInitCalled, fake.configInitForce)
	}
}

func TestTrashRestoreAction(t *testing.T) {
	fake := &fakeService{trash: []core.TrashEntry{{ID: "trash-1", CN: "bob"}}}
	m := NewModel(fake)
	m.screen = ScreenTrash
	m.trashEntries = fake.trash
	m.trashSelected = 0
	next, _ := m.handleKey("enter")
	m = next.(Model)
	if m.pending != actionRestoreTrash || m.pendingTrashID != "trash-1" {
		t.Fatalf("restore confirmation missing: pending=%v id=%q", m.pending, m.pendingTrashID)
	}
	next, cmd := m.handleKey("y")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("restore command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if fake.restored != "trash-1" || m.lastAction != actionRestoreTrash {
		t.Fatalf("restore not executed: fake=%q action=%v", fake.restored, m.lastAction)
	}
}

func TestReissueFromDetail(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{Certs: []core.CertInfo{{CN: "alice", Status: "有效", Serial: "A1"}}}}
	m := NewModel(fake)
	m.loading = false
	m.result = fake.result
	m.screen = ScreenDetail
	m.selected = 0
	next, _ := m.handleKey("e")
	m = next.(Model)
	if m.screen != ScreenIssue || m.issue == nil || !m.issue.reissue || m.issue.cn != "alice" {
		t.Fatalf("reissue form not opened: screen=%v issue=%+v", m.screen, m.issue)
	}
	next, cmd := m.handleIssueReview("enter")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("reissue command missing")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if fake.reissued != "alice" || m.lastAction != actionReissue {
		t.Fatalf("reissue not executed: fake=%q action=%v", fake.reissued, m.lastAction)
	}
}

func TestRevokeYNAndResult(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{Certs: []core.CertInfo{{CN: "alice", Status: "有效", Serial: "A1B2"}}}}
	m := NewModel(fake)
	m.loading = false
	m.result = fake.result
	m.width = 100
	m.height = 30
	m.screen = ScreenDetail

	next, _ := m.handleKey("v")
	m = next.(Model)
	if m.pending != actionRevoke {
		t.Fatalf("expected revoke pending, got %v", m.pending)
	}
	next, _ = m.handleKey("n")
	m = next.(Model)
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.pending != actionNone || fake.revoked != "" {
		t.Fatal("N must cancel without mutation")
	}

	next, _ = m.handleKey("v")
	m = next.(Model)
	next, cmd := m.handleKey("y")
	m = next.(Model)
	if cmd == nil || !m.busy {
		t.Fatal("expected async revoke command")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if m.screen != ScreenResult || fake.revoked != "alice" || m.actionErr != nil {
		t.Fatalf("unexpected result: screen=%v revoked=%q err=%v", m.screen, fake.revoked, m.actionErr)
	}
}

func TestDetailRefreshDoesNotRevoke(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{Certs: []core.CertInfo{{CN: "alice", Status: "有效", Serial: "A1B2"}}}}
	m := NewModel(fake)
	m.loading = false
	m.result = fake.result
	m.screen = ScreenDetail
	m.selected = 0
	next, cmd := m.handleKey("r")
	m = next.(Model)
	if cmd == nil || m.pending != actionNone || !m.loading {
		t.Fatalf("detail r must refresh, not revoke: cmd=%v pending=%v loading=%v", cmd, m.pending, m.loading)
	}
}

func TestHelpOnReadOnlyScreens(t *testing.T) {
	m := NewModel(&fakeService{})
	m.screen = ScreenExpiring
	next, _ := m.handleKey("?")
	m = next.(Model)
	if !m.help {
		t.Fatal("question mark must open help on a read-only screen")
	}
	next, _ = m.handleKey("?")
	m = next.(Model)
	if m.help {
		t.Fatal("question mark must close help")
	}
}

func TestQuestionMarkStaysTextWhileEditing(t *testing.T) {
	m := NewModel(&fakeService{})
	m.screen = ScreenIssue
	m.issue = &issueForm{editing: true, focus: issueFieldCN}
	next, _ := m.handleKey("?")
	m = next.(Model)
	if m.help {
		t.Fatal("? must not open help while editing an issue field")
	}
	if !strings.Contains(m.issue.cn, "?") {
		t.Fatalf("? was not inserted into the field: %q", m.issue.cn)
	}
}

func TestNavGG(t *testing.T) {
	m := NewModel(&fakeService{})
	m.nav = true
	next, _ := m.handleKey("G")
	m = next.(Model)
	if m.navIndex != len(m.navRows())-1 {
		t.Fatalf("G should jump to last nav row: index=%d", m.navIndex)
	}
	next, _ = m.handleKey("g")
	m = next.(Model)
	if m.navIndex != 0 {
		t.Fatalf("g should jump to first nav row: index=%d", m.navIndex)
	}
}

func TestAboutRefresh(t *testing.T) {
	m := NewModel(&fakeService{})
	m.about = newAboutModel(nil)
	m.about.loading = false
	m.screen = ScreenAbout
	next, cmd := m.handleKey("r")
	m = next.(Model)
	if cmd == nil || !m.about.loading {
		t.Fatalf("About r must refresh: cmd=%v loading=%v", cmd, m.about.loading)
	}
}

func TestUpdateOOpensPicker(t *testing.T) {
	m := NewModel(&fakeService{})
	m.screen = ScreenUpdate
	m.update = newUpdateModel()
	next, cmd := m.handleKey("o")
	m = next.(Model)
	if m.screen != ScreenFilePicker || m.filePicker == nil || cmd == nil {
		t.Fatalf("Update o must open file picker: screen=%v picker=%v cmd=%v", m.screen, m.filePicker, cmd)
	}
}

func TestIssueFlow(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{}}
	m := NewModel(fake)
	m.loading = false
	m.width = 100
	m.height = 30

	next, _ := m.handleKey("i")
	m = next.(Model)
	if m.screen != ScreenIssue {
		t.Fatalf("expected issue screen, got %v", m.screen)
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if !m.issue.editing {
		t.Fatal("Enter on CN must enter edit mode")
	}
	for _, key := range []string{"a", "l", "i", "c", "e"} {
		next, _ = m.handleKey(key)
		m = next.(Model)
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.issue.editing {
		t.Fatal("Enter must finish CN editing")
	}
	for i := 0; i < 6; i++ {
		next, _ = m.handleKey("down")
		m = next.(Model)
	}
	if m.issue.focus != issueFieldReview {
		t.Fatalf("focus = %d, want review row", m.issue.focus)
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenIssueReview {
		t.Fatalf("expected issue review, got %v", m.screen)
	}
	next, cmd := m.handleKey("enter")
	m = next.(Model)
	if cmd == nil || !m.busy {
		t.Fatal("expected issue command")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if m.screen != ScreenResult || fake.issued != "alice" || m.actionErr != nil {
		t.Fatalf("unexpected issue result: screen=%v issued=%q err=%v", m.screen, fake.issued, m.actionErr)
	}
}

func TestIssueF1DiscardGuard(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{}}
	m := NewModel(fake)
	m.loading = false
	m.width = 100
	m.height = 30
	m.screen = ScreenIssue
	m.issue = newIssueForm()
	m.issue.cn = "alice"

	next, _ := m.handleKey("f1")
	m = next.(Model)
	if m.pending != actionDiscardIssue {
		t.Fatalf("expected discard pending, got %v", m.pending)
	}
	next, _ = m.handleKey("n")
	m = next.(Model)
	if m.screen != ScreenIssue || m.issue == nil || m.issue.cn != "alice" {
		t.Fatal("N must preserve the form")
	}

	next, _ = m.handleKey("f1")
	m = next.(Model)
	next, _ = m.handleKey("y")
	m = next.(Model)
	if !m.nav || m.issue != nil {
		t.Fatal("Y must discard the form and open navigation")
	}
}

func TestPagingAndDefaultNoConfirmation(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{Certs: []core.CertInfo{
		{CN: "a", Status: "有效"}, {CN: "b", Status: "有效"}, {CN: "c", Status: "有效"},
		{CN: "d", Status: "有效"}, {CN: "e", Status: "有效"}, {CN: "f", Status: "有效"},
	}}}
	m := NewModel(fake)
	m.loading = false
	m.result = fake.result
	m.width = 100
	m.height = 30
	m.screen = ScreenList
	next, _ := m.handleKey("pgdown")
	m = next.(Model)
	if m.selected == 0 {
		t.Fatal("PgDown should move selection")
	}
	m.screen = ScreenDetail
	m.beginAction(actionRevoke)
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.pending != actionNone || m.confirmFocus != confirmNo {
		t.Fatal("Enter on the default No must cancel without mutation")
	}
}

func TestListAndCtrlCQuit(t *testing.T) {
	m := newLoadedModel()
	view := m.listView()
	if !strings.Contains(view, "alice") || !strings.Contains(view, "bob") {
		t.Fatalf("list view missing certs: %s", view)
	}
	if _, cmd := m.handleKey("q"); cmd != nil {
		t.Fatal("q must not quit")
	}
	_, cmd := m.handleKey("ctrl+c")
	if cmd == nil {
		t.Fatal("expected quit command from ctrl+c")
	}
}

func TestViewUsesSolidFrame(t *testing.T) {
	m := newLoadedModel()
	m.screen = ScreenList
	view := m.View()
	if !view.AltScreen {
		t.Fatal("view must use the alternate screen")
	}
	lines := strings.Split(view.Content, "\n")
	if len(lines) != m.height {
		t.Fatalf("frame height = %d, want %d", len(lines), m.height)
	}
	if !strings.HasPrefix(lines[0], "┌") || !strings.HasSuffix(lines[0], "┐") {
		t.Fatalf("bad top border: %q", lines[0])
	}
	if got := len([]rune(lines[0])); got != m.width {
		t.Fatalf("top border width = %d, want %d", got, m.width)
	}
	last := lines[len(lines)-1]
	if !strings.HasPrefix(last, "└") || !strings.HasSuffix(last, "┘") {
		t.Fatalf("bad bottom border: %q", last)
	}
	for i, line := range lines[1 : len(lines)-1] {
		side := strings.HasPrefix(line, "│ ") && strings.HasSuffix(line, " │")
		separator := strings.HasPrefix(line, "├") && strings.HasSuffix(line, "┤")
		if !side && !separator {
			t.Fatalf("bad border at %d: %q", i+1, line)
		}
	}
	if strings.Count(view.Content, "[Ctrl+C] 退出") != 1 {
		t.Fatal("expected exactly one shared exit hint in the key band")
	}
	if !strings.Contains(view.Content, "[Esc]") {
		t.Fatal("expected Esc hint in the list key band")
	}
	if !strings.Contains(view.Content, "alice") {
		t.Fatal("framed list view missing certificate content")
	}
}

func TestHomeStatusBand(t *testing.T) {
	m := newLoadedModel()
	view := m.View()
	if !strings.Contains(view.Content, "NECA "+version.Get().Version) || !strings.Contains(view.Content, "CA: 正常") {
		t.Fatal("home status band missing version or CA status")
	}
	if !strings.Contains(view.Content, "证书状态摘要") {
		t.Fatal("home content missing summary heading")
	}
	if !strings.Contains(view.Content, "├") {
		t.Fatal("home view missing status/content separator")
	}
}

func TestViewFitsMinimumSize(t *testing.T) {
	m := newLoadedModel()
	m.width = 72
	m.height = 18
	lines := strings.Split(m.View().Content, "\n")
	if len(lines) != m.height {
		t.Fatalf("minimum frame height = %d, want %d", len(lines), m.height)
	}
	if got := len([]rune(lines[0])); got != m.width {
		t.Fatalf("minimum top border width = %d, want %d", got, m.width)
	}
	m.screen = ScreenList
	listView := m.View().Content
	if !strings.Contains(listView, "[Esc] 返回") || !strings.Contains(listView, "[Ctrl+C] 退出") {
		t.Fatal("minimum-width list must keep both Esc and Ctrl+C hints")
	}
}

func TestListColumnsScale(t *testing.T) {
	m := newLoadedModel()
	m.width = 72
	narrow, _, _, _ := m.listColumns()
	m.width = 140
	wide, _, _, _ := m.listColumns()
	if wide <= narrow {
		t.Fatalf("CN column did not scale: narrow=%d wide=%d", narrow, wide)
	}
}

func TestNoColorKeepsPrefix(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	row := selectableRow("> test", 20, true)
	if strings.Contains(row, "\x1b[") {
		t.Fatalf("NO_COLOR row contains ANSI: %q", row)
	}
	if !strings.HasPrefix(row, "> test") {
		t.Fatalf("NO_COLOR row lost prefix: %q", row)
	}
}

func TestSelectedListRowReverse(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	m := newLoadedModel()
	m.screen = ScreenList
	view := m.listView()
	if got := strings.Count(view, "\x1b[7m"); got != 1 {
		t.Fatalf("selected row reverse count = %d, want 1: %q", got, view)
	}
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, "alice") && !strings.HasPrefix(line, "\x1b[7m") {
			t.Fatal("alice row must be reversed")
		}
		if strings.Contains(line, "bob") && strings.Contains(line, "\x1b[7m") {
			t.Fatal("bob row must not be reversed")
		}
	}
	m.selected = 1
	view = m.listView()
	if got := strings.Count(view, "\x1b[7m"); got != 1 {
		t.Fatalf("after move reverse count = %d, want 1", got)
	}
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, "alice") && strings.Contains(line, "\x1b[7m") {
			t.Fatal("old row left reverse residue")
		}
		if strings.Contains(line, "bob") && !strings.HasPrefix(line, "\x1b[7m") {
			t.Fatal("new row is not reversed")
		}
	}
}

func TestViewHidesStatusOutsideHome(t *testing.T) {
	m := newLoadedModel()
	m.screen = ScreenList
	view := m.View().Content
	if strings.Contains(view, "NECA "+version.Get().Version) || strings.Contains(view, "CA:") {
		t.Fatal("non-home screen must not show NECA status summary")
	}
	m.screen = ScreenHome
	view = m.View().Content
	if !strings.Contains(view, "NECA "+version.Get().Version) || !strings.Contains(view, "CA:") {
		t.Fatal("home must show NECA status summary")
	}
}

func TestIssueFieldBoxAndLabelOnlyReverse(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	m := NewModel(&fakeService{})
	m.width = 100
	m.height = 30
	m.screen = ScreenIssue
	m.issue = newIssueForm()
	m.issue.cn = "abc"
	m.issue.cursor[0] = 1
	m.issue.editing = true
	view := m.issueView()
	if got := strings.Count(view, "\x1b[7m"); got != 1 {
		t.Fatalf("issue label reverse count = %d, want 1: %q", got, view)
	}
	if !strings.Contains(view, "\x1b[7m> CN") {
		t.Fatal("focused CN label must be reversed with marker")
	}
	if !strings.Contains(view, "[a▌bc") {
		t.Fatalf("input box/cursor missing: %q", view)
	}
}

func TestIssueCursorEditing(t *testing.T) {
	m := NewModel(&fakeService{})
	m.screen = ScreenIssue
	m.issue = newIssueForm()
	m.issue.cn = "abc"
	m.issue.cursor[0] = 1
	m.issue.editing = true
	next, _ := m.handleKey("X")
	m = next.(Model)
	if m.issue.cn != "aXbc" || m.issue.cursor[0] != 2 {
		t.Fatalf("insert failed: %q cursor=%d", m.issue.cn, m.issue.cursor[0])
	}
	next, _ = m.handleKey("left")
	m = next.(Model)
	next, _ = m.handleKey("backspace")
	m = next.(Model)
	if m.issue.cn != "Xbc" || m.issue.cursor[0] != 0 {
		t.Fatalf("backspace after left failed: %q cursor=%d", m.issue.cn, m.issue.cursor[0])
	}
}

func TestIssuePlatformCheckboxAndEscRollback(t *testing.T) {
	m := NewModel(&fakeService{})
	m.width = 100
	m.height = 30
	m.screen = ScreenIssue
	m.issue = newIssueForm()
	m.issue.cn = "alice"
	m.issue.focus = issueFieldPlatforms

	next, _ := m.handleKey("enter")
	m = next.(Model)
	if !m.issue.editing {
		t.Fatal("Enter on platform must enter edit mode")
	}
	next, _ = m.handleKey("space")
	m = next.(Model)
	next, _ = m.handleKey("down")
	m = next.(Model)
	next, _ = m.handleKey("space")
	m = next.(Model)
	if !m.issue.platformChecked(core.PlatformWindows) || !m.issue.platformChecked(core.PlatformLinux) {
		t.Fatalf("space must toggle platforms: %v", m.issue.platforms)
	}
	view := m.issueView()
	if !strings.Contains(view, "[*] Windows") || !strings.Contains(view, "[*] Linux") {
		t.Fatalf("checked platform boxes missing: %q", view)
	}
	if !strings.Contains(m.footerHint(), "Space 勾选") {
		t.Fatalf("platform edit footer missing: %q", m.footerHint())
	}

	next, _ = m.handleKey("esc")
	m = next.(Model)
	if m.issue.editing || len(m.issue.platforms) != 0 {
		t.Fatalf("Esc must roll back the platform field: editing=%v platforms=%v", m.issue.editing, m.issue.platforms)
	}

	next, _ = m.handleKey("enter")
	m = next.(Model)
	next, _ = m.handleKey("space")
	m = next.(Model)
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.issue.editing || len(m.issue.platforms) != 1 || !m.issue.platformChecked(core.PlatformWindows) {
		t.Fatalf("Enter must save the platform field: editing=%v platforms=%v", m.issue.editing, m.issue.platforms)
	}
}

func TestListHorizontalPan(t *testing.T) {
	m := newLoadedModel()
	m.width = 72
	m.height = 24
	m.result.Certs[0].CN = strings.Repeat("长", 40)
	m.screen = ScreenList
	if m.listTable().maxOffset == 0 {
		t.Fatal("long CN should overflow the table")
	}
	next, _ := m.handleKey("right")
	m = next.(Model)
	if m.hOffset != 1 {
		t.Fatalf("horizontal offset = %d, want 1", m.hOffset)
	}
	if !strings.Contains(m.footerHint(), "横移") || !strings.Contains(m.footerHint(), "[Esc] 返回") || !strings.Contains(m.footerHint(), "[Ctrl+C] 退出") {
		t.Fatalf("overflow footer missing hints: %q", m.footerHint())
	}
	lines := strings.Split(m.View().Content, "\n")
	if len(lines) != m.height {
		t.Fatalf("view height = %d, want %d", len(lines), m.height)
	}
}

func TestFilePickerSingleAndMulti(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "neca-update.tar.gz")
	if err := os.WriteFile(file, []byte("pkg"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, cmd := newFilePicker(filePickRequest{Prompt: "选择更新包", Mode: filePickSingle, StartDir: root, AllowedExts: []string{".tar.gz"}})
	p.handleLoaded(cmd().(fileDirLoadedMsg))
	if len(p.entries) != 3 || !p.entries[0].Parent || !p.entries[1].Dir {
		t.Fatalf("unexpected entries: %+v", p.entries)
	}
	view := p.View(80, 24)
	if !strings.Contains(view, "📁../") || !strings.Contains(view, "📁folder") || !strings.Contains(view, "📄neca-update.tar.gz") {
		t.Fatalf("file picker icons missing: %q", view)
	}
	if !strings.Contains(view, "修改时间") {
		t.Fatalf("file picker modification time header missing: %q", view)
	}
	if info, err := os.Stat(file); err == nil && !strings.Contains(view, formatFileModTime(info.ModTime())) {
		t.Fatalf("file picker modification time missing: %q", view)
	}
	p.cursor = 2
	if !strings.Contains(p.View(80, 24), "> 📄") {
		t.Fatal("focused file row must keep a > prefix")
	}
	p.handleKey("enter")
	if len(p.selected) != 1 {
		t.Fatal("first single selection missing")
	}
	second := filepath.Join(root, "second.tar.gz")
	if err := os.WriteFile(second, []byte("pkg2"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.handleLoaded(cmd().(fileDirLoadedMsg))
	p.cursor = 3
	p.handleKey("enter")
	if len(p.selected) != 1 || p.selected[0] != second {
		t.Fatalf("single selection did not replace: %+v", p.selected)
	}
	_, result := p.handleKey("c")
	if result == nil || result.Canceled || len(result.Paths) != 1 || result.Paths[0] != second {
		t.Fatalf("single confirm failed: %+v", result)
	}

	p2, cmd2 := newFilePicker(filePickRequest{Prompt: "多选", Mode: filePickMulti, StartDir: root, AllowedExts: []string{".tar.gz", ".tgz"}})
	p2.handleLoaded(cmd2().(fileDirLoadedMsg))
	for i := range p2.entries {
		if !p2.entries[i].Dir {
			p2.cursor = i
			p2.handleKey("space")
		}
	}
	_, result = p2.handleKey("c")
	if result == nil || len(result.Paths) != 2 {
		t.Fatalf("multi confirm failed: %+v", result)
	}
}

func TestFilePickerParentNavigationAndModificationTime(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "a.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, cmd := newFilePicker(filePickRequest{Prompt: "文件", Mode: filePickSingle, StartDir: root})
	p.handleLoaded(cmd().(fileDirLoadedMsg))
	if len(p.entries) == 0 || !p.entries[0].Parent || p.entries[0].Name != ".." {
		t.Fatalf("parent entry missing: %+v", p.entries)
	}
	if p.entries[0].ModTime.IsZero() {
		t.Fatal("parent modification time missing")
	}
	p.cursor = 0
	parentCmd, _ := p.handleKey("enter")
	if parentCmd == nil || p.cwd != filepath.Dir(root) {
		t.Fatalf("parent navigation failed: cwd=%q cmd=%v", p.cwd, parentCmd)
	}
	p.handleLoaded(parentCmd().(fileDirLoadedMsg))

	entries, err := readFileEntries("/", true, nil)
	if err == nil && len(entries) > 0 && entries[0].Parent {
		t.Fatalf("filesystem root must not show a parent row: %+v", entries[0])
	}
}

func TestAboutViewAndSettingsNavigation(t *testing.T) {
	m := newLoadedModel()
	next, _ := m.handleKey("f1")
	m = next.(Model)
	if !strings.Contains(m.navView(), "设置") || !strings.Contains(m.navView(), "更新软件") || !strings.Contains(m.navView(), "关于") {
		t.Fatalf("settings navigation entries missing: %q", m.navView())
	}
	m.navIndex = 8
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.navSettingsOpen {
		t.Fatal("settings group should collapse")
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if !m.navSettingsOpen {
		t.Fatal("settings group should reopen")
	}
	m.nav = true
	m.navIndex = 0
	for i, row := range m.navRows() {
		if row.target == ScreenAbout {
			m.navIndex = i
			break
		}
	}
	next, cmd := m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenAbout || m.about == nil || cmd == nil {
		t.Fatalf("about screen not opened: screen=%v about=%v cmd=%v", m.screen, m.about, cmd)
	}
	m.about = &aboutModel{loading: false, info: aboutInfo{
		Components: []aboutComponent{
			{Name: "neca", Installed: true, Version: "neca v2.2.0"},
			{Name: "necat", Installed: true, Version: "necat v2.2.0"},
			{Name: "neca-reloadd", Note: "未安装"},
			{Name: "necad", Container: true, Note: "容器未运行"},
			{Name: "neca-web-helper", Container: true, Note: "容器未运行"},
			{Name: "necap", Container: true, Note: "容器未运行"},
		},
	}}
	view := m.View().Content
	if !strings.Contains(view, "关于 neca") || !strings.Contains(view, "仓库地址") || !strings.Contains(view, "已安装") || !strings.Contains(view, "未检测") {
		t.Fatalf("about view missing content: %q", view)
	}
	if strings.Contains(view, "CA:") {
		t.Fatal("about page must not show home status")
	}
	next, _ = m.handleKey("f1")
	m = next.(Model)
	if !m.nav {
		t.Fatal("F1 from about should open navigation")
	}
	next, _ = m.handleKey("esc")
	m = next.(Model)
	next, _ = m.handleKey("esc")
	m = next.(Model)
	if m.nav || m.screen != ScreenHome || m.about != nil {
		t.Fatalf("about return failed: nav=%v screen=%v about=%v", m.nav, m.screen, m.about)
	}

	m = newLoadedModel()
	m.screen = ScreenUpdate
	m.update = newUpdateModel()
	next, _ = m.handleKey("f1")
	m = next.(Model)
	if !m.nav {
		t.Fatal("F1 from update should open navigation")
	}
}

func TestLanguageNavIsAboveUpdate(t *testing.T) {
	m := newLoadedModel()
	m.nav = true
	rows := m.navRows()
	language, update := -1, -1
	for i, row := range rows {
		switch row.target {
		case ScreenLanguage:
			language = i
		case ScreenUpdate:
			update = i
		}
	}
	if language < 0 || update < 0 || language >= update {
		t.Fatalf("language must be above update: language=%d update=%d rows=%+v", language, update, rows)
	}
}

func TestF1NavKeepsArrowKeysOnUpdateAndAbout(t *testing.T) {
	m := newLoadedModel()
	m.screen = ScreenUpdate
	m.update = newUpdateModel()
	next, _ := m.handleKey("f1")
	m = next.(Model)
	next, _ = m.handleKey("down")
	m = next.(Model)
	if !m.nav || m.navIndex != 1 || m.update.cursor != 0 {
		t.Fatalf("update F1 nav arrows broken: nav=%v navIndex=%d updateCursor=%d", m.nav, m.navIndex, m.update.cursor)
	}
	next, _ = m.handleKey("esc")
	m = next.(Model)

	m.screen = ScreenAbout
	m.about = &aboutModel{loading: false}
	next, _ = m.handleKey("f1")
	m = next.(Model)
	next, _ = m.handleKey("down")
	m = next.(Model)
	if !m.nav || m.navIndex != 1 {
		t.Fatalf("about F1 nav arrows broken: nav=%v navIndex=%d", m.nav, m.navIndex)
	}
}

func TestF1NavFromUpdateAndAboutFullPath(t *testing.T) {
	m := NewModelForUpdate(&fakeService{})
	m.width = 100
	m.height = 30
	next, _ := m.handleKey("f1")
	m = next.(Model)
	aboutIndex, updateIndex := -1, -1
	for i, row := range m.navRows() {
		switch row.target {
		case ScreenAbout:
			aboutIndex = i
		case ScreenUpdate:
			updateIndex = i
		}
	}
	if aboutIndex < 0 || updateIndex < 0 {
		t.Fatalf("missing nav targets: about=%d update=%d rows=%+v", aboutIndex, updateIndex, m.navRows())
	}
	for i := 0; i < aboutIndex; i++ {
		next, _ = m.handleKey("down")
		m = next.(Model)
	}
	next, cmd := m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenAbout || m.about == nil || cmd == nil || m.nav {
		t.Fatalf("navigation to about failed: screen=%v about=%v cmd=%v nav=%v", m.screen, m.about, cmd, m.nav)
	}

	next, _ = m.handleKey("f1")
	m = next.(Model)
	for i := 0; i < updateIndex; i++ {
		next, _ = m.handleKey("down")
		m = next.(Model)
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenUpdate || m.nav {
		t.Fatalf("navigation to update failed: screen=%v nav=%v", m.screen, m.nav)
	}
}

func TestUpdateVersionConfirmation(t *testing.T) {
	m := NewModel(&fakeService{})
	m.width = 100
	m.height = 30
	m.screen = ScreenUpdate
	m.update = newUpdateModel()
	m.update.currentVersion = "v2.2.0"
	m.update.relation = updateRelationSame
	m.update.pkg = &necaupdate.Package{Info: necaupdate.PackageInfo{Version: "v2.2.0"}}
	m.update.pkgPath = "same-version.tar.gz"

	next, cmd := m.handleKey("enter")
	m = next.(Model)
	if m.update.confirm != updateConfirmVersion || m.update.installing || cmd != nil {
		t.Fatalf("Enter should request version confirmation: confirm=%v installing=%v cmd=%v", m.update.confirm, m.update.installing, cmd)
	}
	view := m.View().Content
	for _, needle := range []string{"版本确认", "当前版本", "v2.2.0", "版本一致", "[Y] 继续"} {
		if !strings.Contains(view, needle) {
			t.Fatalf("version confirmation missing %q: %q", needle, view)
		}
	}
	if got := m.footerHint(); !strings.Contains(got, "Enter 确认") {
		t.Fatalf("unexpected confirmation footer: %q", got)
	}

	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.update.confirm != updateConfirmNone || m.update.installing {
		t.Fatalf("Enter on default No must cancel without installing: confirm=%v installing=%v", m.update.confirm, m.update.installing)
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	next, cmd = m.handleKey("y")
	m = next.(Model)
	if !m.update.installing || cmd == nil {
		t.Fatalf("same-version Y should start installation: installing=%v cmd=%v", m.update.installing, cmd)
	}
}

func TestUpdateConfirmationUsesColorAndSitsAtBottom(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	m := NewModel(&fakeService{})
	m.width = 100
	m.height = 30
	m.screen = ScreenUpdate
	m.update = newUpdateModel()
	m.update.currentVersion = "v2.2.0"
	m.update.relation = updateRelationSame
	m.update.pkg = &necaupdate.Package{Info: necaupdate.PackageInfo{Version: "v2.2.0"}}
	m.update.pkgPath = "same-version.tar.gz"
	m.update.confirm = updateConfirmVersion
	m.update.addLog("[WARN] 测试警告")

	view := m.update.view(96, 26)
	lines := strings.Split(view, string(rune(10)))
	if len(lines) != 26 {
		t.Fatalf("update view height = %d, want 26", len(lines))
	}
	if last := stripANSI(lines[len(lines)-1]); !strings.Contains(last, "[Y] 继续") {
		t.Fatalf("Y/N prompt is not the last content line: %q", last)
	}
	for _, code := range []string{"\x1b[33m", "\x1b[7m"} {
		if !strings.Contains(view, code) {
			t.Fatalf("confirmation missing ANSI code %q: %q", code, view)
		}
	}

	m.update.confirm = updateConfirmNone
	logView := m.update.view(96, 26)
	if !strings.Contains(logView, "\x1b[33m") {
		t.Fatalf("WARN log is not colored: %q", logView)
	}

	t.Setenv("NO_COLOR", "1")
	plainView := m.update.view(96, 26)
	if strings.Contains(plainView, "\x1b[") {
		t.Fatalf("NO_COLOR view contains ANSI: %q", plainView)
	}
}

func TestUpdateRollbackRequiresSecondConfirmation(t *testing.T) {
	m := NewModel(&fakeService{})
	m.width = 100
	m.height = 30
	m.screen = ScreenUpdate
	m.update = newUpdateModel()
	m.update.currentVersion = "v2.2.0"
	m.update.relation = updateRelationRollback
	m.update.pkg = &necaupdate.Package{Info: necaupdate.PackageInfo{Version: "v2.1.0"}}
	m.update.pkgPath = "rollback.tar.gz"

	next, _ := m.handleKey("enter")
	m = next.(Model)
	next, _ = m.handleKey("y")
	m = next.(Model)
	if m.update.confirm != updateConfirmRollback || m.update.installing {
		t.Fatalf("rollback first Y must require second confirmation: confirm=%v installing=%v", m.update.confirm, m.update.installing)
	}
	if !strings.Contains(m.View().Content, "回滚二次确认") {
		t.Fatalf("rollback second confirmation missing: %q", m.View().Content)
	}
	next, cmd := m.handleKey("y")
	m = next.(Model)
	if !m.update.installing || cmd == nil {
		t.Fatalf("rollback second Y should start installation: installing=%v cmd=%v", m.update.installing, cmd)
	}
}

func TestFrameWidthWithReverse(t *testing.T) {
	m := newLoadedModel()
	m.screen = ScreenList
	for i, line := range strings.Split(m.View().Content, "\n") {
		if width := ansiWidth(line); width != m.width {
			t.Fatalf("line %d display width = %d, want %d: %q", i, width, m.width, line)
		}
	}
}

func TestUpdateGitHubDownloadCancelAndQuit(t *testing.T) {
	m := NewModelForUpdate(&fakeService{})
	m.width = 100
	m.height = 30
	m.update.cursor = 1
	next, cmd := m.handleKey("enter")
	m = next.(Model)
	if !m.update.downloading || cmd == nil || m.update.pkg != nil || m.update.pkgPath != "" {
		t.Fatalf("GitHub choice should start download: downloading=%v cmd=%v pkg=%v path=%q", m.update.downloading, cmd, m.update.pkg, m.update.pkgPath)
	}
	if view := m.View().Content; !strings.Contains(view, "GitHub 下载中") {
		t.Fatalf("download state missing from view: %q", view)
	}
	if got := m.footerHint(); got != "Esc 取消下载  Ctrl+C 取消并退出" {
		t.Fatalf("unexpected download footer: %q", got)
	}
	next, _ = m.handleKey("esc")
	m = next.(Model)
	if !m.update.downloading || !m.update.downloadCanceled {
		t.Fatalf("Esc must request download cancellation: downloading=%v canceled=%v", m.update.downloading, m.update.downloadCanceled)
	}
	next, exitCmd := m.handleKey("ctrl+c")
	m = next.(Model)
	if exitCmd != nil || !m.update.downloading || !m.quitAfterDownload {
		t.Fatalf("Ctrl+C must request cancellation before quitting: downloading=%v quit=%v cmd=%v", m.update.downloading, m.quitAfterDownload, exitCmd)
	}
	next, exitCmd = m.Update(updateDownloadedMsg{err: context.Canceled})
	m = next.(Model)
	if exitCmd == nil || m.quitAfterDownload || m.update.downloading {
		t.Fatalf("cancel completion must quit: cmd=%v quit=%v downloading=%v", exitCmd, m.quitAfterDownload, m.update.downloading)
	}
}

func TestUpdateManualSelectionStartsVerification(t *testing.T) {
	m := NewModelForUpdate(&fakeService{})
	m.width = 100
	m.height = 30
	next, _ := m.handleKey("enter")
	m = next.(Model)
	m.filePicker.selected = []string{"/tmp/neca-update-test.tar.gz"}
	next, cmd := m.handleFilePicker("c")
	m = next.(Model)
	if !m.update.verifying || cmd == nil || m.update.pkg != nil {
		t.Fatalf("manual picker should start verification: verifying=%v cmd=%v pkg=%v", m.update.verifying, cmd, m.update.pkg)
	}
	if got := m.footerHint(); got != "校验中，请稍候（Ctrl+C 暂不可用）" {
		t.Fatalf("unexpected verification footer: %q", got)
	}
}

func TestUpdatePickerOpenAndCancel(t *testing.T) {
	m := NewModelForUpdate(&fakeService{})
	m.width = 100
	m.height = 30
	next, _ := m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenFilePicker || m.filePicker == nil {
		t.Fatalf("Enter should open picker, screen=%v picker=%v", m.screen, m.filePicker)
	}
	next, _ = m.handleFilePicker("esc")
	m = next.(Model)
	if m.screen != ScreenUpdate || m.filePicker != nil {
		t.Fatalf("Esc should return to update, screen=%v picker=%v", m.screen, m.filePicker)
	}
}

func TestUpdatePageStartsInManualMode(t *testing.T) {
	m := NewModel(&fakeService{})
	m.width = 100
	m.height = 30
	m.screen = ScreenUpdate
	m.update = newUpdateModel()
	view := m.View().Content
	if !strings.Contains(view, "更新方式") || !strings.Contains(view, "手动升级包") {
		t.Fatalf("update page missing options: %q", view)
	}
	if strings.Contains(view, "CA:") {
		t.Fatal("update page must not show home status")
	}
	if !strings.Contains(m.footerHint(), "[Enter] 选择") {
		t.Fatalf("unexpected update footer: %q", m.footerHint())
	}
}

func TestFilePickerBottomPanelAndDetail(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "server.tar.gz")
	if err := os.WriteFile(file, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, cmd := newFilePicker(filePickRequest{Prompt: "选择更新包", Mode: filePickSingle, StartDir: root})
	p.handleLoaded(cmd().(fileDirLoadedMsg))
	p.cursor = 2
	p.handleKey("space")
	view := p.View(80, 24)
	if got := len(strings.Split(view, "\n")); got != 24 {
		t.Fatalf("picker height = %d, want 24: %q", got, view)
	}
	for _, want := range []string{"已选文件", "文件名", "大小", "权限", "路径", "server.tar.gz"} {
		if !strings.Contains(view, want) {
			t.Fatalf("picker view missing %q: %q", want, view)
		}
	}
	if strings.Index(view, "已选文件") < strings.Index(view, "文件浏览区") {
		t.Fatalf("selected panel must be below browser: %q", view)
	}
	t.Log("\n" + view)

	p.handleKey("i")
	if !p.detailOpen {
		t.Fatal("i must open metadata detail")
	}
	detail := p.View(80, 24)
	if got := len(strings.Split(detail, "\n")); got != 24 {
		t.Fatalf("detail height = %d, want 24", got)
	}
	t.Log("\n" + detail)
	for _, want := range []string{"文件详情", "名称:", "大小:", "权限:", "修改时间:", "路径:", "rw-------", "是否选择该文件？", "[N] 否"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("detail view missing %q: %q", want, detail)
		}
	}
	if strings.Contains(detail, "类型:") {
		t.Fatalf("detail view must not show file type: %q", detail)
	}
	p.handleKey("esc")
	if p.detailOpen {
		t.Fatal("Esc must close metadata detail")
	}

	p.handleKey("space")
	if len(p.selected) != 0 {
		t.Fatalf("space should clear the selection before detail-add test: %v", p.selected)
	}
	p.handleKey("i")
	p.handleKey("right")
	p.handleKey("enter")
	if p.detailOpen || len(p.selected) != 1 || p.selected[0] != file {
		t.Fatalf("detail Yes must add the file: open=%v selected=%v", p.detailOpen, p.selected)
	}
}

func TestFilePickerSelectedFocusRemoval(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.tar.gz", "b.tar.gz"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p, cmd := newFilePicker(filePickRequest{Prompt: "文件", Mode: filePickMulti, StartDir: root})
	p.handleLoaded(cmd().(fileDirLoadedMsg))
	p.cursor = 1
	p.handleKey("space")
	p.cursor = 2
	p.handleKey("space")
	if len(p.selected) != 2 {
		t.Fatalf("selected = %v, want 2", p.selected)
	}
	p.handleKey("tab")
	if p.focus != filePickSelected {
		t.Fatalf("focus = %v, want selected list", p.focus)
	}
	if view := p.View(80, 24); !strings.Contains(view, "> ") {
		t.Fatalf("selected row should be highlighted: %q", view)
	}
	p.handleKey("space")
	if len(p.selected) != 1 {
		t.Fatalf("space should remove focused selection, got %v", p.selected)
	}
	p.handleKey("space")
	if len(p.selected) != 0 || p.focus != filePickBrowser {
		t.Fatalf("last removal should return to browser: selected=%v focus=%v", p.selected, p.focus)
	}
}

func TestFilePickerNarrowLayout(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "a.tar.gz")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, cmd := newFilePicker(filePickRequest{Prompt: "文件", Mode: filePickSingle, StartDir: root})
	p.handleLoaded(cmd().(fileDirLoadedMsg))
	for _, tc := range []struct{ width, height int }{{68, 14}, {40, 10}, {24, 8}} {
		view := p.View(tc.width, tc.height)
		if got := len(strings.Split(view, "\n")); got != tc.height {
			t.Fatalf("%dx%d height = %d: %q", tc.width, tc.height, got, view)
		}
		for _, line := range strings.Split(view, "\n") {
			if ansiWidth(line) > tc.width {
				t.Fatalf("%dx%d line exceeds width: %q", tc.width, tc.height, line)
			}
		}
		if !strings.Contains(view, "当前路径") {
			t.Fatalf("%dx%d path field missing: %q", tc.width, tc.height, view)
		}
	}
}

func TestFormatFileSize(t *testing.T) {
	tests := []struct {
		n    int64
		want string
	}{
		{0, "0 B"},
		{1023, "1023 B"},
		{1024, "1.0 KB"},
		{10 * 1024, "10 KB"},
		{1 << 20, "1.0 MB"},
		{1 << 30, "1.0 GB"},
		{1 << 50, "1.0 PB"},
	}
	for _, tc := range tests {
		if got := formatFileSize(tc.n); got != tc.want {
			t.Errorf("formatFileSize(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}

func TestFilePickerPathEditRequiresEnter(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	p, cmd := newFilePicker(filePickRequest{Prompt: "文件", Mode: filePickSingle, StartDir: root})
	p.handleLoaded(cmd().(fileDirLoadedMsg))

	p.handleKey("/")
	if !p.pathEditing {
		t.Fatal("/ must enter path edit mode")
	}
	p.handleKey("ctrl+u")
	for _, r := range target {
		p.handleKey(string(r))
	}
	if p.cwd != root {
		t.Fatalf("typing must not navigate before Enter: cwd=%q", p.cwd)
	}
	p.handleKey("enter")
	if p.pathEditing {
		t.Fatal("Enter must leave path edit mode")
	}
	if p.cwd != target {
		t.Fatalf("Enter must jump to %q, got %q", target, p.cwd)
	}

	other, otherCmd := newFilePicker(filePickRequest{Prompt: "文件", Mode: filePickSingle, StartDir: root})
	other.handleLoaded(otherCmd().(fileDirLoadedMsg))
	other.handleKey("/")
	other.handleKey("esc")
	if other.pathEditing || other.cwd != root {
		t.Fatal("Esc must cancel path edit without navigation")
	}
}

func TestEventWrappingUsesTypeColumnHangingIndent(t *testing.T) {
	const width = 32
	lines := eventLines("[WARN] "+strings.Repeat("中文事件", 12), width)
	if len(lines) < 2 {
		t.Fatalf("long event did not wrap: %v", lines)
	}
	for i, line := range lines {
		if got := ansiWidth(line); got > width {
			t.Fatalf("line %d width = %d, want <= %d: %q", i, got, width, line)
		}
		if i > 0 {
			plain := stripANSI(line)
			if !strings.HasPrefix(plain, strings.Repeat(" ", eventColumnWidth)) {
				t.Fatalf("continuation must start after the type column: %q", plain)
			}
		}
	}
	if !strings.HasPrefix(stripANSI(lines[0]), "[WARN]") {
		t.Fatalf("wrapped event lost its type tag: %q", lines[0])
	}
	legacy := eventLines("[ERR] legacy error", 80)
	if !strings.HasPrefix(stripANSI(legacy[0]), "[ERROR]") {
		t.Fatalf("legacy [ERR] was not normalized: %q", legacy)
	}
}

func TestLanguageScreenPersistsAndSwitches(t *testing.T) {
	old := necaI18n.Current()
	defer func() { _ = necaI18n.SetLanguage(old) }()
	if err := necaI18n.SetLanguage("zh-CN"); err != nil {
		t.Fatal(err)
	}
	fake := &fakeService{}
	m := NewModel(fake)
	m.screen = ScreenLanguage
	m.languageIndex = 2
	next, _ := m.handleKey("enter")
	m = next.(Model)
	if fake.language != "en-US" || necaI18n.Current() != "en-US" {
		t.Fatalf("language not persisted/switched: fake=%q current=%q", fake.language, necaI18n.Current())
	}
	if view := m.languageView(); !strings.Contains(view, "Language settings") {
		t.Fatalf("English language screen missing: %q", view)
	}
}

func TestEnglishUIRendersWithoutHanFallback(t *testing.T) {
	old := necaI18n.Current()
	defer func() { _ = necaI18n.SetLanguage(old) }()
	if err := necaI18n.SetLanguage("en-US"); err != nil {
		t.Fatal(err)
	}
	m := NewModel(&fakeService{result: &core.ListResult{Certs: []core.CertInfo{{CN: "alice", Status: "有效", Serial: "A1"}}}})
	m.loading = false
	m.width = 100
	m.height = 30
	views := map[string]string{}
	m.screen = ScreenHome
	views["home"] = m.View().Content
	m.screen = ScreenList
	m.selected = 0
	views["list"] = m.View().Content
	m.screen = ScreenDetail
	views["detail"] = m.View().Content
	m.screen = ScreenIssue
	m.issue = newIssueForm()
	views["issue"] = m.View().Content
	m.screen = ScreenUpdate
	m.update = newUpdateModel()
	views["update"] = m.View().Content
	root := t.TempDir()
	fp, cmd := newFilePicker(filePickRequest{Prompt: "Select a file", Mode: filePickSingle, StartDir: root})
	fp.handleLoaded(cmd().(fileDirLoadedMsg))
	m.screen = ScreenFilePicker
	m.filePicker = fp
	views["filepicker"] = m.View().Content
	m.screen = ScreenAbout
	m.about = newAboutModel(nil)
	views["about"] = m.View().Content
	m.nav = true
	views["nav"] = m.navView()
	m.nav = false
	m.help = true
	views["help"] = m.helpView()
	for name, view := range views {
		if idx := strings.IndexFunc(view, func(r rune) bool { return unicode.Is(unicode.Han, r) }); idx >= 0 {
			// strings.IndexFunc lacks rune context; report a short window.
			start := idx - 20
			if start < 0 {
				start = 0
			}
			end := idx + 40
			if end > len(view) {
				end = len(view)
			}
			t.Fatalf("%s has untranslated Han text near %q", name, view[start:end])
		}
	}
}

func TestTUICatalogsAlign(t *testing.T) {
	en := tuiTranslations["en-US"]
	zh := tuiTranslations["zh-TW"]
	cn := tuiTranslations["zh-CN"]
	if len(en) == 0 || len(zh) == 0 || len(cn) == 0 {
		t.Fatal("TUI translation catalogs are empty")
	}
	if len(en) != len(zh) || len(en) != len(cn) {
		t.Fatalf("catalog sizes differ: en=%d zh-TW=%d zh-CN=%d", len(en), len(zh), len(cn))
	}
	keyPattern := regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z0-9_]+)+$`)
	for key := range en {
		if !keyPattern.MatchString(key) {
			t.Errorf("invalid semantic message ID %q", key)
		}
		if cn[key] == "" || zh[key] == "" {
			t.Errorf("catalog missing key %q", key)
		}
		if cn[key] == key {
			t.Errorf("zh-CN catalog should contain a translation, not the ID: %q", key)
		}
		if formatVerbs(en[key]) != formatVerbs(cn[key]) || formatVerbs(en[key]) != formatVerbs(zh[key]) {
			t.Errorf("format placeholders differ for %q: en=%v zh-CN=%v zh-TW=%v", key, formatVerbs(en[key]), formatVerbs(cn[key]), formatVerbs(zh[key]))
		}
	}
	for key := range zh {
		if en[key] == "" {
			t.Errorf("en-US catalog missing key %q", key)
		}
	}
}

func formatVerbs(s string) string {
	matches := regexp.MustCompile(`%[-+#0-9.]*[a-zA-Z]`).FindAllString(s, -1)
	sort.Strings(matches)
	return strings.Join(matches, ",")
}

func TestYesNoDialogDefaultsToNo(t *testing.T) {
	d := newYesNoDialog("确认", nil)
	if d.Focus != confirmNo {
		t.Fatalf("default focus = %v, want No", d.Focus)
	}
	if got := d.HandleKey("enter"); got != confirmCanceled {
		t.Fatalf("Enter on default No = %v, want canceled", got)
	}
	d = newYesNoDialog("确认", nil)
	if got := d.HandleKey("right"); got != confirmPending || d.Focus != confirmYes {
		t.Fatalf("right should move to Yes: decision=%v focus=%v", got, d.Focus)
	}
	if got := d.HandleKey("enter"); got != confirmAccepted {
		t.Fatalf("Enter on Yes = %v, want accepted", got)
	}
}

func TestIssueInstallerAndP12Choices(t *testing.T) {
	m := NewModel(&fakeService{})
	m.width = 100
	m.height = 30
	m.screen = ScreenIssue
	m.issue = newIssueForm()
	m.issue.cn = "alice"

	m.issue.focus = issueFieldInstallers
	next, _ := m.handleKey("enter")
	m = next.(Model)
	if !m.issue.editing {
		t.Fatal("Enter on installers must enter choice mode")
	}
	next, _ = m.handleKey("down")
	m = next.(Model)
	next, _ = m.handleKey("space")
	m = next.(Model)
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.issue.editing || !m.issue.installers || m.issue.input().Installers != "all" {
		t.Fatalf("installer choice failed: editing=%v installers=%v input=%+v", m.issue.editing, m.issue.installers, m.issue.input())
	}

	m.issue.focus = issueFieldP12
	next, _ = m.handleKey("enter")
	m = next.(Model)
	next, _ = m.handleKey("down")
	m = next.(Model)
	next, _ = m.handleKey("space")
	m = next.(Model)
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.issue.editing || m.issue.input().P12Profile != "compat" {
		t.Fatalf("P12 choice failed: editing=%v input=%+v", m.issue.editing, m.issue.input())
	}
	view := m.issueView()
	for _, want := range []string{"安装脚本", "P12 加密方式"} {
		if !strings.Contains(view, want) {
			t.Fatalf("issue view missing choice label %q: %q", want, view)
		}
	}
	if strings.Contains(view, "↑/↓ 选择字段") {
		t.Fatalf("duplicate key hint must be removed: %q", view)
	}
}

func TestUpdateProgressAndClearCache(t *testing.T) {
	m := NewModelForUpdate(&fakeService{})
	m.width = 100
	m.height = 30
	m.update.downloading = true
	m.update.downloadProgress = 42 * 1024
	m.update.downloadTotal = 100 * 1024
	view := m.update.view(96, 26)
	if !strings.Contains(stripANSI(view), "42% 42K/100K") {
		t.Fatalf("download progress missing: %q", view)
	}

	path := filepath.Join(t.TempDir(), "cache.tar.gz")
	if err := os.WriteFile(path, []byte("cache"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.update.downloading = false
	m.update.pkgPath = path
	m.update.pkgFromGitHub = true
	next, _ := m.handleKey("x")
	m = next.(Model)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("downloaded cache was not removed: %v", err)
	}
	if m.update.pkgPath != "" || m.update.pkgFromGitHub {
		t.Fatalf("cache state not reset: path=%q fromGitHub=%v", m.update.pkgPath, m.update.pkgFromGitHub)
	}

	manual := filepath.Join(t.TempDir(), "manual.tar.gz")
	if err := os.WriteFile(manual, []byte("manual"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.update.pkgPath = manual
	m.update.pkgFromGitHub = false
	next, _ = m.handleKey("x")
	m = next.(Model)
	if _, err := os.Stat(manual); err != nil {
		t.Fatalf("manual package must not be deleted: %v", err)
	}
}

func TestFilePickerFolderModeAndDetail(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	p, cmd := newFilePicker(filePickRequest{Mode: filePickFolder, StartDir: root})
	p.handleLoaded(cmd().(fileDirLoadedMsg))
	for i := range p.entries {
		if p.entries[i].Name == "sub" {
			p.cursor = i
		}
	}
	p.handleKey("space")
	if len(p.selected) != 1 || p.selected[0] != sub {
		t.Fatalf("folder selection failed: %v", p.selected)
	}
	if view := p.View(80, 24); !strings.Contains(view, "已选文件夹") {
		t.Fatalf("folder panel label missing: %q", view)
	}
	p.handleKey("i")
	detail := p.View(80, 24)
	for _, want := range []string{"文件详情", "是否选择该文件夹？", "[N] 否"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("folder detail missing %q: %q", want, detail)
		}
	}
	p.handleKey("esc")
	if p.detailOpen {
		t.Fatal("Esc must close folder detail")
	}
	p.handleKey("space")
	if len(p.selected) != 0 {
		t.Fatalf("space should clear folder selection: %v", p.selected)
	}
	p.handleKey("i")
	p.handleKey("right")
	p.handleKey("enter")
	if p.detailOpen || len(p.selected) != 1 || p.selected[0] != sub {
		t.Fatalf("detail Yes must add the folder: open=%v selected=%v", p.detailOpen, p.selected)
	}
}

func TestUpdateLogWrapsLongEventWithinWidth(t *testing.T) {
	m := NewModel(&fakeService{})
	m.update = newUpdateModel()
	m.update.log = []string{"[WARN] " + strings.Repeat("长事件", 40)}
	view := m.update.view(96, 26)
	lines := strings.Split(view, string(rune(10)))
	if len(lines) != 26 {
		t.Fatalf("update view height = %d, want 26", len(lines))
	}
	for i, line := range lines {
		if got := ansiWidth(line); got > 96 {
			t.Fatalf("line %d width = %d, want <= 96: %q", i, got, line)
		}
	}
	if !strings.Contains(stripANSI(view), "[WARN]") {
		t.Fatalf("wrapped update event missing tag: %q", view)
	}
}
