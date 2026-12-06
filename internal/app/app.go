// 本文件组装全局配置、平台驱动、SQLite store 与审计。
package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hyhdsl/neca/internal/audit"
	"github.com/hyhdsl/neca/internal/ca"
	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/credential"
	"github.com/hyhdsl/neca/internal/i18n"
	"github.com/hyhdsl/neca/internal/platform"
	opdriver "github.com/hyhdsl/neca/internal/platform/op"
	ssdriver "github.com/hyhdsl/neca/internal/platform/ss"
	wgdriver "github.com/hyhdsl/neca/internal/platform/wg"
	"github.com/hyhdsl/neca/internal/store"
)

// Logger 是审计写入接口。
type Logger interface {
	Log(audit.Event) error
}

// App 是 CLI/TUI 共用的用例层。
type App struct {
	set     *config.Set
	store   *store.Store
	audit   Logger
	closer  io.Closer
	drivers map[string]platform.Driver
}

// Open 加载配置、打开 SQLite 与审计，并构造已配置的平台驱动。
func Open(dir string) (*App, error) {
	dir = config.ResolveDir(dir)
	set, err := config.LoadSet(dir)
	if err != nil {
		return nil, err
	}
	storePath := set.Global.StorePath
	if storePath == "" {
		storePath = config.DefaultStorePath
	}
	st, err := store.Open(storePath)
	if err != nil {
		return nil, err
	}
	var sink Logger = audit.NewLogger(nil)
	var closer io.Closer
	if set.Global.Audit.File != "" {
		fl, err := audit.OpenFile(set.Global.Audit.File, set.Global.Audit.MaxBytes, set.Global.Audit.Keep)
		if err != nil {
			_ = st.Close()
			return nil, err
		}
		fl.SetRetention(set.Global.Audit.MaxAgeDays, set.Global.Audit.MaxTotalBytes)
		sink = fl
		closer = fl
	}
	a := &App{set: set, store: st, audit: sink, closer: closer, drivers: make(map[string]platform.Driver)}
	for p, cfg := range set.Platforms {
		d, err := buildDriver(cfg)
		if err != nil {
			_ = a.Close()
			return nil, err
		}
		a.drivers[string(p)] = d
	}
	return a, nil
}

func buildDriver(cfg *config.Config) (platform.Driver, error) {
	switch cfg.Platform {
	case config.PlatformSS:
		return ssdriver.New(cfg)
	case config.PlatformOP:
		return opdriver.New(cfg)
	case config.PlatformWG:
		return wgdriver.New(cfg)
	default:
		return nil, errf("unsupported_platform", cfg.Platform)
	}
}

// UseDriver 覆盖平台驱动（测试用）。
func (a *App) UseDriver(d platform.Driver) { a.drivers[d.Platform()] = d }

// Close 关闭 store 与审计文件。
func (a *App) Close() error {
	var first error
	if a.closer != nil {
		first = a.closer.Close()
	}
	if a.store != nil {
		if err := a.store.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// OpenRestore 为恢复命令打开最小 App：配置/数据库损坏时仍可运行。
func OpenRestore(dir string) (*App, error) {
	dir = config.ResolveDir(dir)
	global, err := config.LoadGlobalSecure(filepath.Join(dir, "neca.json"))
	if err != nil {
		global = config.DefaultGlobal()
	}
	platforms := map[config.Platform]*config.Config{}
	for _, p := range []config.Platform{config.PlatformSS, config.PlatformOP, config.PlatformWG} {
		if cfg, err := config.LoadFileSecure(filepath.Join(dir, string(p)+".json")); err == nil {
			platforms[p] = cfg
		}
	}
	set := &config.Set{Dir: dir, Global: global, Platforms: platforms}
	storePath := global.StorePath
	if storePath == "" {
		storePath = config.DefaultStorePath
	}
	st, _ := store.Open(storePath)
	return &App{set: set, store: st, audit: audit.NewLogger(nil), drivers: map[string]platform.Driver{}}, nil
}

// OpenCA 为顶层 CA 创建/校验打开最小 App（不依赖平台配置与数据库）。
func OpenCA(dir string) (*App, error) {
	dir = config.ResolveDir(dir)
	global, err := config.LoadGlobalSecure(filepath.Join(dir, "neca.json"))
	if err != nil {
		global = config.DefaultGlobal()
	}
	var sink Logger = audit.NewLogger(nil)
	var closer io.Closer
	if global.Audit.File != "" {
		if fl, err := audit.OpenFile(global.Audit.File, global.Audit.MaxBytes, global.Audit.Keep); err == nil {
			fl.SetRetention(global.Audit.MaxAgeDays, global.Audit.MaxTotalBytes)
			sink = fl
			closer = fl
		}
	}
	return &App{
		set:   &config.Set{Dir: dir, Global: global, Platforms: map[config.Platform]*config.Config{}},
		audit: sink, closer: closer, drivers: map[string]platform.Driver{},
	}, nil
}

// Language 返回全局配置的语言。
func (a *App) Language() string {
	if a.set == nil || a.set.Global == nil {
		return ""
	}
	return a.set.Global.Language
}

// Platforms 返回已配置的平台名。
func (a *App) Platforms() []string {
	names := make([]string, 0, len(a.drivers))
	for name := range a.drivers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Driver 返回平台驱动。
func (a *App) Driver(name string) (platform.Driver, bool) {
	d, ok := a.drivers[name]
	return d, ok
}

// List 列出平台凭据并同步元数据。
func (a *App) List(ctx context.Context, platformName string) ([]credential.Credential, error) {
	d, ok := a.drivers[platformName]
	if !ok {
		return nil, i18n.NewError("app.platform_not_configured", platformName)
	}
	creds, err := d.List(ctx)
	if err != nil {
		return nil, platformError("app.list_failed", err)
	}
	stored, err := a.store.ListCredentials(ctx, platformName)
	if err != nil {
		return nil, i18n.WrapError("app.store_read_failed", nil, err)
	}
	existing := make(map[string]credential.Credential, len(stored))
	for _, c := range stored {
		existing[c.ID] = c
	}
	for i := range creds {
		if creds[i].CreatedAt.IsZero() {
			creds[i].CreatedAt = time.Now().UTC()
		}
		if old, ok := existing[creds[i].ID]; ok && old.Status == creds[i].Status &&
			old.Serial == creds[i].Serial && old.Fingerprint == creds[i].Fingerprint &&
			old.NotAfter.Equal(creds[i].NotAfter) {
			continue
		}
		if err := a.store.SaveCredential(ctx, creds[i]); err != nil {
			return nil, i18n.WrapError("app.store_write_failed", nil, err)
		}
	}
	stored, err = a.store.ListCredentials(ctx, platformName)
	if err == nil {
		seen := make(map[string]bool, len(creds))
		for _, c := range creds {
			seen[c.Name] = true
		}
		for _, c := range stored {
			if (c.Profile == "imported" || c.CAFingerprint != "") && !seen[c.Name] {
				creds = append(creds, c)
			}
		}
	}
	return creds, nil
}

// Show 按名称查找凭据。
func (a *App) Show(ctx context.Context, platformName, name string) (*credential.Credential, error) {
	if c, err := a.store.FindCredentialByName(ctx, platformName, name); err == nil {
		return c, nil
	}
	creds, err := a.List(ctx, platformName)
	if err != nil {
		return nil, err
	}
	for i := range creds {
		if creds[i].Name == name {
			return &creds[i], nil
		}
	}
	return nil, i18n.NewError("app.credential_not_found", name)
}

// AdoptCA 校验并采用既有 CA，不复制私钥。
func (a *App) AdoptCA(ctx context.Context, platformName string) (*ca.CA, error) {
	cfg := a.set.Platforms[config.Platform(platformName)]
	if cfg == nil {
		return nil, i18n.NewError("app.platform_not_configured", platformName)
	}
	crl := cfg.Paths["crlFile"]
	if _, err := os.Stat(crl); err != nil {
		crl = ""
	}
	paths := ca.Paths{
		Cert: cfg.Paths["caCert"], Key: cfg.Paths["caKey"], Index: cfg.Paths["indexFile"],
		Serial: cfg.Paths["serialFile"], CRLNumber: cfg.Paths["crlNumFile"], CRL: crl, Config: cfg.Paths["caConf"],
	}
	adopted, err := ca.Adopt(paths)
	if err != nil {
		a.logContext(ctx, "ca.adopt", audit.OutcomeFailure, platformName, "", map[string]string{"error": err.Error()})
		return nil, err
	}
	if err := a.store.SaveCA(ctx, store.CA{
		Platform: platformName, CertPath: cfg.Paths["caCert"], KeyPath: cfg.Paths["caKey"],
		Subject: adopted.Subject, Fingerprint: adopted.Fingerprint, NotBefore: adopted.NotBefore,
		NotAfter: adopted.NotAfter, AdoptedAt: time.Now().UTC(),
	}); err != nil {
		a.logContext(ctx, "ca.adopt", audit.OutcomeFailure, platformName, "", map[string]string{"error": err.Error()})
		return nil, err
	}
	a.logContext(ctx, "ca.adopt", audit.OutcomeSuccess, platformName, "", map[string]string{"subject": adopted.Subject})
	return adopted, nil
}

// Issue 签发凭据并写入 store/审计。
func (a *App) Issue(ctx context.Context, platformName string, req platform.IssueRequest) (*platform.IssueResult, error) {
	if platformName != "wg" {
		drv, gen, err := a.activeDriver(ctx, platformName)
		if err != nil {
			return nil, err
		}
		if drv != nil {
			return a.issueWithDriver(ctx, platformName, drv, req, gen.Fingerprint, "cert.issue")
		}
		fingerprint, err := a.caFingerprintForIssue(ctx, platformName)
		if err != nil {
			return nil, err
		}
		d, ok := a.drivers[platformName]
		if !ok {
			return nil, i18n.NewError("app.platform_not_configured", platformName)
		}
		return a.issueWithDriver(ctx, platformName, d, req, fingerprint, "cert.issue")
	}
	d, ok := a.drivers[platformName]
	if !ok {
		return nil, i18n.NewError("app.platform_not_configured", platformName)
	}
	return a.issueWithDriver(ctx, platformName, d, req, "", "cert.issue")
}

// caFingerprintForIssue 返回当前应写入凭据的 CA 指纹。
// 优先使用 active 代；没有代时回退到已采用的 CA，最后从平台配置即时校验。
func (a *App) caFingerprintForIssue(ctx context.Context, platformName string) (string, error) {
	if gen, err := a.activeCAGeneration(ctx, platformName); err != nil {
		return "", err
	} else if gen != nil {
		return gen.Fingerprint, nil
	}
	if stored, err := a.store.GetCA(ctx, platformName); err == nil {
		return stored.Fingerprint, nil
	} else if err != sql.ErrNoRows {
		return "", i18n.WrapError("app.store_read_failed", nil, err)
	}
	cfg := a.set.Platforms[config.Platform(platformName)]
	if cfg == nil || cfg.Paths["caCert"] == "" || cfg.Paths["caKey"] == "" {
		return "", nil
	}
	adopted, err := ca.Adopt(caPaths(cfg))
	if err != nil {
		// 没有可用 CA 时仍让驱动返回具体签发错误；只有成功采用的 CA 才写指纹。
		return "", nil
	}
	return adopted.Fingerprint, nil
}

func (a *App) issueWithDriver(ctx context.Context, platformName string, d platform.Driver, req platform.IssueRequest, caFingerprint, event string) (*platform.IssueResult, error) {
	res, err := d.Issue(ctx, req)
	if err != nil {
		a.logContext(ctx, event, audit.OutcomeFailure, platformName, req.Name, map[string]string{"error": err.Error()})
		return nil, platformError("app.issue_failed", err)
	}
	res.Credential.CAFingerprint = caFingerprint
	res.Credential.CreatedAt = time.Now().UTC()
	arts := make([]credential.Artifact, 0, len(res.Files))
	for kind, path := range res.Files {
		arts = append(arts, credential.Artifact{
			ID: res.Credential.ID + "/" + kind, CredentialID: res.Credential.ID,
			InstanceID: res.Credential.InstanceID, Type: kind, Path: path, Mode: "0600",
			CreatedAt: time.Now().UTC(),
		})
	}
	var peer *store.WGPeer
	if platformName == "wg" && res.Metadata != nil {
		peer = &store.WGPeer{Platform: "wg", Interface: res.Credential.InstanceID, Name: res.Credential.Name, PublicKey: res.Metadata["publicKey"], AllowedIP: res.Metadata["allowedIp"], Status: "active", CreatedAt: res.Credential.CreatedAt}
	}
	if err := a.store.SaveIssueBundle(ctx, res.Credential, arts, peer); err != nil {
		return nil, i18n.WrapError("app.store_write_failed", nil, err)
	}
	a.logContext(ctx, event, audit.OutcomeSuccess, platformName, res.Credential.Name, nil)
	return res, nil
}

// Renew 先签发新证书，成功后再吊销旧证书。
func (a *App) Renew(ctx context.Context, platformName, name string, req platform.IssueRequest) (*platform.IssueResult, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errf("renew_name_empty")
	}
	old, oldErr := a.store.FindCredentialByName(ctx, platformName, name)
	if oldErr == nil && old.Profile == "imported" {
		return nil, errf("renew_imported", name)
	}
	req.Name = name + "-" + time.Now().UTC().Format("20060102-150405")
	var res *platform.IssueResult
	var err error
	if oldErr == nil && old.CAFingerprint != "" {
		gen, gerr := a.store.FindCAGenerationByFingerprint(ctx, platformName, old.CAFingerprint)
		if gerr == nil {
			res, err = a.IssueCARotation(ctx, platformName, gen.Generation, req)
		} else if errors.Is(gerr, sql.ErrNoRows) {
			// 初始改用的 CA 可能没有 generation 行；按普通证书续期处理。
			res, err = a.Issue(ctx, platformName, req)
		} else {
			return nil, i18n.WrapError("app.renew_generation_missing", nil, gerr)
		}
	} else {
		res, err = a.Issue(ctx, platformName, req)
	}
	if err != nil {
		return nil, err
	}
	if err := a.Revoke(ctx, platformName, platform.CredentialRef{Name: name}, "superseded"); err != nil {
		return res, i18n.WrapError("app.renew_revoke_failed", []any{req.Name}, err)
	}
	return res, nil
}

// Revoke 吊销凭据并更新 store/审计。
func (a *App) Revoke(ctx context.Context, platformName string, ref platform.CredentialRef, reason string) error {
	if err := validateRevokeReason(reason); err != nil {
		a.log("cert.revoke", audit.OutcomeFailure, platformName, ref.Name, map[string]string{"error": "invalid_reason"})
		return err
	}
	d, ok := a.drivers[platformName]
	if !ok {
		return i18n.NewError("app.platform_not_configured", platformName)
	}
	c, err := a.store.FindCredentialByName(ctx, platformName, ref.Name)
	if err == nil && c.Profile == "imported" {
		return errf("revoke_imported", ref.Name)
	}
	if err == nil && c.CAFingerprint != "" {
		gen, gerr := a.store.FindCAGenerationByFingerprint(ctx, platformName, c.CAFingerprint)
		if gerr == nil {
			drv, derr := a.driverForCA(gen)
			if derr != nil {
				return derr
			}
			if rerr := a.revokeWithDriver(ctx, platformName, drv, ref, reason); rerr != nil {
				return rerr
			}
			a.logContext(ctx, "ca.rotate.revoke", audit.OutcomeSuccess, platformName, ref.Name,
				map[string]string{"generation": fmt.Sprint(gen.Generation), "ca": gen.Fingerprint})
			return nil
		}
		if !errors.Is(gerr, sql.ErrNoRows) {
			return i18n.WrapError("app.ca_rotate.generation_missing", nil, gerr)
		}
		// 没有 generation 行时使用当前平台驱动吊销（例如初始 adopt 的 CA）。
	}
	if err := a.revokeWithDriver(ctx, platformName, d, ref, reason); err != nil {
		return err
	}
	_ = a.syncCRL(ctx, platformName)
	return nil
}

func (a *App) revokeWithDriver(ctx context.Context, platformName string, d platform.Driver, ref platform.CredentialRef, reason string) error {
	if err := d.Revoke(ctx, ref, reason); err != nil {
		a.logContext(ctx, "cert.revoke", audit.OutcomeFailure, platformName, ref.Name, map[string]string{"error": err.Error()})
		return platformError("app.revoke_failed", err)
	}
	instance := "pki"
	if cfg := a.set.Platforms[config.Platform(platformName)]; cfg != nil && len(cfg.Instances) > 0 {
		instance = cfg.Instances[0].ID
	}
	now := time.Now().UTC()
	var peer *store.WGPeer
	if platformName == "wg" {
		peer = &store.WGPeer{Platform: "wg", Interface: instance, Name: ref.Name, Status: "revoked", RevokedAt: now}
	}
	if err := a.store.MarkRevoked(ctx, credential.NewID(platformName, instance, ref.Name), now, peer); err != nil {
		return i18n.WrapError("app.store_write_failed", nil, err)
	}
	a.logContext(ctx, "cert.revoke", audit.OutcomeSuccess, platformName, ref.Name, nil)
	return nil
}

// Reload 触发平台重载并记录事件。
func (a *App) Reload(ctx context.Context, platformName string) error {
	d, ok := a.drivers[platformName]
	if !ok {
		return i18n.NewError("app.platform_not_configured", platformName)
	}
	if err := d.Reload(ctx); err != nil {
		a.log("reload", audit.OutcomeFailure, platformName, "", map[string]string{"error": err.Error()})
		return platformError("app.reload_failed", err)
	}
	instance := "pki"
	if cfg := a.set.Platforms[config.Platform(platformName)]; cfg != nil && len(cfg.Instances) > 0 {
		instance = cfg.Instances[0].ID
	}
	_ = a.store.AppendReloadEvent(ctx, instance, time.Now().UTC(), true, "")
	a.log("reload", audit.OutcomeSuccess, platformName, "", nil)
	return nil
}

// Status 返回平台只读状态。
func (a *App) Status(ctx context.Context, platformName string) (*platform.Status, error) {
	d, ok := a.drivers[platformName]
	if !ok {
		return nil, i18n.NewError("app.platform_not_configured", platformName)
	}
	st, err := d.Status(ctx)
	if err != nil {
		return nil, platformError("app.status_failed", err)
	}
	return st, nil
}

func (a *App) log(event string, outcome audit.Outcome, platformName, cred string, detail map[string]string) {
	a.logContext(context.Background(), event, outcome, platformName, cred, detail)
}

func (a *App) logContext(ctx context.Context, event string, outcome audit.Outcome, platformName, cred string, detail map[string]string) {
	source := audit.Source{Origin: "cli"}
	if value, ok := audit.SourceFromContext(ctx); ok {
		source.Origin = value.Origin
		source.RequestID = value.RequestID
	}
	_ = a.audit.Log(audit.Event{
		Service: "neca", Event: event, Outcome: outcome, Platform: platformName,
		Credential: cred, Source: source, Detail: audit.SanitizeDetail(detail),
	})
}
