// 本文件实现双 CA 轮换原型：登记、按代签发与独立 CRL。
package app

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/hyhdsl/neca/internal/audit"
	"github.com/hyhdsl/neca/internal/ca"
	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/credential"
	"github.com/hyhdsl/neca/internal/i18n"
	"github.com/hyhdsl/neca/internal/platform"
	"github.com/hyhdsl/neca/internal/runner"
	"github.com/hyhdsl/neca/internal/store"
)

const (
	CAGenerationActive   = "active"
	CAGenerationPrepared = "prepared"
	CAGenerationRetiring = "retiring"
	CAGenerationRetired  = "retired"
)

// CARotationResult 是 prepare 的结果。
type CARotationResult struct {
	Generations []store.CAGeneration
}

// PrepareCARotation 登记旧 CA（active）与新 CA（prepared）；不改平台配置。
func (a *App) PrepareCARotation(ctx context.Context, platformName, newDir string, yes bool) (*CARotationResult, error) {
	if !yes {
		return nil, i18n.NewError("app.ca_rotate.yes_required")
	}
	cfg := a.set.Platforms[config.Platform(platformName)]
	if cfg == nil {
		return nil, i18n.NewError("app.platform_not_configured", platformName)
	}
	if cfg.Platform != config.PlatformSS && cfg.Platform != config.PlatformOP {
		return nil, i18n.NewError("app.ca_rotate.platform_unsupported", platformName, cfg.Platform)
	}
	crlPath := cfg.Paths["crlFile"]
	if crlPath != "" {
		if _, err := os.Stat(crlPath); err != nil {
			crlPath = ""
		}
	}
	oldPaths := ca.Paths{
		Cert: cfg.Paths["caCert"], Key: cfg.Paths["caKey"], Index: cfg.Paths["indexFile"],
		Serial: cfg.Paths["serialFile"], CRLNumber: cfg.Paths["crlNumFile"],
		CRL: crlPath, Config: cfg.Paths["caConf"],
	}
	oldCA, err := ca.Adopt(oldPaths)
	if err != nil {
		return nil, i18n.WrapError("app.ca_rotate.old_verify_failed", nil, err)
	}
	newCA, err := ca.Verify(newDir)
	if err != nil {
		return nil, i18n.WrapError("app.ca_rotate.new_verify_failed", nil, err)
	}
	if oldCA.Fingerprint == newCA.Fingerprint {
		return nil, i18n.NewError("app.ca_rotate.same_fingerprint")
	}
	existing, err := a.store.ListCAGenerations(ctx, platformName)
	if err != nil {
		return nil, err
	}
	for _, g := range existing {
		if g.Fingerprint == newCA.Fingerprint {
			return nil, i18n.NewError("app.ca_rotate.already_registered", g.Generation)
		}
	}
	next, err := a.store.NextCAGeneration(ctx, platformName)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	activeExists := false
	for _, g := range existing {
		if g.Fingerprint == oldCA.Fingerprint {
			activeExists = true
		}
	}
	if !activeExists {
		oldCRL := cfg.Paths["crlFile"]
		if oldCRL == "" {
			oldCRL = filepath.Join(filepath.Dir(oldPaths.Cert), "crl.pem")
		}
		oldGen := store.CAGeneration{
			Platform: platformName, Generation: next, Dir: filepath.Dir(oldPaths.Cert),
			CertPath: oldPaths.Cert, KeyPath: oldPaths.Key, ConfigPath: oldPaths.Config,
			IndexFile: oldPaths.Index, SerialFile: oldPaths.Serial, CRLNumberFile: oldPaths.CRLNumber,
			CRLFile: oldCRL, Fingerprint: oldCA.Fingerprint, Subject: oldCA.Subject,
			NotBefore: oldCA.NotBefore, NotAfter: oldCA.NotAfter, Status: CAGenerationActive, CreatedAt: now,
		}
		if err := a.store.SaveCAGeneration(ctx, oldGen); err != nil {
			return nil, err
		}
		next++
	}
	newAbs, err := filepath.Abs(newDir)
	if err != nil {
		return nil, err
	}
	newCRL := newCA.Paths.CRL
	if newCRL == "" {
		newCRL = filepath.Join(newAbs, "crl.pem")
	}
	newGen := store.CAGeneration{
		Platform: platformName, Generation: next, Dir: newAbs,
		CertPath: newCA.Paths.Cert, KeyPath: newCA.Paths.Key, ConfigPath: newCA.Paths.Config,
		IndexFile: newCA.Paths.Index, SerialFile: newCA.Paths.Serial, CRLNumberFile: newCA.Paths.CRLNumber,
		CRLFile: newCRL, Fingerprint: newCA.Fingerprint, Subject: newCA.Subject,
		NotBefore: newCA.NotBefore, NotAfter: newCA.NotAfter, Status: CAGenerationPrepared, CreatedAt: now,
	}
	if err := a.store.SaveCAGeneration(ctx, newGen); err != nil {
		return nil, err
	}
	a.log("ca.rotate.prepare", audit.OutcomeSuccess, platformName, "",
		map[string]string{"old": oldCA.Fingerprint, "new": newCA.Fingerprint})
	all, err := a.store.ListCAGenerations(ctx, platformName)
	if err != nil {
		return nil, err
	}
	return &CARotationResult{Generations: all}, nil
}

// CARotationStatus 列出 CA 代。
func (a *App) CARotationStatus(ctx context.Context, platformName string) ([]store.CAGeneration, error) {
	return a.store.ListCAGenerations(ctx, platformName)
}

func (a *App) driverForCA(gen *store.CAGeneration) (platform.Driver, error) {
	cfg := a.set.Platforms[config.Platform(gen.Platform)]
	if cfg == nil {
		return nil, i18n.NewError("app.platform_not_configured", gen.Platform)
	}
	copyCfg := *cfg
	copyCfg.Paths = make(map[string]string, len(cfg.Paths))
	for k, v := range cfg.Paths {
		copyCfg.Paths[k] = v
	}
	copyCfg.Paths["caCert"] = gen.CertPath
	copyCfg.Paths["caKey"] = gen.KeyPath
	copyCfg.Paths["caConf"] = gen.ConfigPath
	copyCfg.Paths["indexFile"] = gen.IndexFile
	copyCfg.Paths["serialFile"] = gen.SerialFile
	copyCfg.Paths["crlNumFile"] = gen.CRLNumberFile
	crlFile := gen.CRLFile
	if crlFile == "" {
		crlFile = filepath.Join(gen.Dir, "crl.pem")
	}
	copyCfg.Paths["crlFile"] = crlFile
	return buildDriver(&copyCfg)
}

func (a *App) driverForGeneration(ctx context.Context, platformName, fingerprint string) (platform.Driver, *store.CAGeneration, error) {
	gen, err := a.store.FindCAGenerationByFingerprint(ctx, platformName, fingerprint)
	if err != nil {
		return nil, nil, i18n.WrapError("app.ca_rotate.generation_missing", nil, err)
	}
	drv, err := a.driverForCA(gen)
	if err != nil {
		return nil, nil, err
	}
	return drv, gen, nil
}

// IssueCARotation 使用指定代 CA 签发；不改变平台配置。
func (a *App) IssueCARotation(ctx context.Context, platformName string, generation int, req platform.IssueRequest) (*platform.IssueResult, error) {
	gen, err := a.store.GetCAGeneration(ctx, platformName, generation)
	if err != nil {
		return nil, i18n.WrapError("app.ca_rotate.generation_invalid", []any{generation}, err)
	}
	drv, err := a.driverForCA(gen)
	if err != nil {
		return nil, err
	}
	return a.issueWithDriver(ctx, platformName, drv, req, gen.Fingerprint, "ca.rotate.issue")
}

// GenerateCARotationCRL 为指定代 CA 生成 CRL；不部署、不覆盖旧 CRL。
func (a *App) GenerateCARotationCRL(ctx context.Context, platformName string, generation int) (string, error) {
	gen, err := a.store.GetCAGeneration(ctx, platformName, generation)
	if err != nil {
		return "", i18n.WrapError("app.ca_rotate.generation_invalid", []any{generation}, err)
	}
	crlFile := gen.CRLFile
	if crlFile == "" {
		crlFile = filepath.Join(gen.Dir, "crl.pem")
	}
	if err := os.MkdirAll(filepath.Dir(crlFile), 0o700); err != nil {
		return "", err
	}
	run := runner.Runner{}
	if _, err := run.Run(ctx, runner.Command{Argv: []string{
		"openssl", "ca", "-config", gen.ConfigPath, "-gencrl", "-out", crlFile,
	}}); err != nil {
		return "", i18n.WrapError("app.ca_rotate.crl_failed", nil, err)
	}
	if _, err := os.Stat(crlFile); err != nil {
		return "", i18n.WrapError("app.ca_rotate.crl_failed", nil, err)
	}
	_ = os.Chmod(crlFile, 0o644)
	a.log("ca.rotate.crl", audit.OutcomeSuccess, platformName, "",
		map[string]string{"generation": fmt.Sprint(generation), "ca": gen.Fingerprint})
	return crlFile, nil
}

// CATrustEntry 是信任包中的一代 CA 条目。
type CATrustEntry struct {
	Generation  int    `json:"generation"`
	Status      string `json:"status"`
	Subject     string `json:"subject"`
	Fingerprint string `json:"fingerprint"`
	CertSHA256  string `json:"cert_sha256"`
	CRLFile     string `json:"crl_file,omitempty"`
	CRLSHA256   string `json:"crl_sha256,omitempty"`
}

// CATrustBundle 是导出结果。
type CATrustBundle struct {
	Path        string         `json:"path"`
	GeneratedAt time.Time      `json:"generated_at"`
	Entries     []CATrustEntry `json:"entries"`
}

// ActivateCAGeneration 将 prepared 代置为 active，旧 active 代置为 retiring；不修改平台配置。
func (a *App) ActivateCAGeneration(ctx context.Context, platformName string, generation int, yes bool) (*store.CAGeneration, error) {
	if !yes {
		return nil, i18n.NewError("app.ca_rotate.yes_required")
	}
	gen, err := a.store.GetCAGeneration(ctx, platformName, generation)
	if err != nil {
		return nil, i18n.WrapError("app.ca_rotate.generation_invalid", []any{generation}, err)
	}
	if gen.Status != CAGenerationPrepared {
		return nil, i18n.NewError("app.ca_rotate.activate_status", generation, gen.Status)
	}
	if _, err := os.Stat(gen.CertPath); err != nil {
		return nil, i18n.WrapError("app.ca_rotate.cert_missing", []any{generation}, err)
	}
	if gen.CRLFile == "" {
		return nil, i18n.NewError("app.ca_rotate.crl_missing", generation)
	}
	crlData, err := os.ReadFile(gen.CRLFile)
	if err != nil {
		return nil, i18n.WrapError("app.ca_rotate.crl_missing", []any{generation}, err)
	}
	block, _ := pem.Decode(crlData)
	if block == nil || block.Type != "X509 CRL" {
		return nil, i18n.NewError("app.ca_rotate.crl_invalid", generation)
	}
	if _, err := x509.ParseRevocationList(block.Bytes); err != nil {
		return nil, i18n.WrapError("app.ca_rotate.crl_invalid", []any{generation}, err)
	}
	if err := a.store.ActivateCAGeneration(ctx, platformName, generation, time.Now().UTC()); err != nil {
		return nil, i18n.WrapError("app.ca_rotate.activate_failed", nil, err)
	}
	a.log("ca.rotate.activate", audit.OutcomeSuccess, platformName, "",
		map[string]string{"generation": fmt.Sprint(generation), "ca": gen.Fingerprint})
	updated, err := a.store.GetCAGeneration(ctx, platformName, generation)
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// RetireCAGeneration 将非 active 代标记为 retired；不删除私钥，不修改平台配置。
func (a *App) RetireCAGeneration(ctx context.Context, platformName string, generation int, yes bool) (*store.CAGeneration, error) {
	if !yes {
		return nil, i18n.NewError("app.ca_rotate.yes_required")
	}
	gen, err := a.store.GetCAGeneration(ctx, platformName, generation)
	if err != nil {
		return nil, i18n.WrapError("app.ca_rotate.generation_invalid", []any{generation}, err)
	}
	if gen.Status == CAGenerationActive {
		return nil, i18n.NewError("app.ca_rotate.retire_status", generation, gen.Status)
	}
	if gen.Status != CAGenerationPrepared && gen.Status != CAGenerationRetiring {
		return nil, i18n.NewError("app.ca_rotate.retire_status", generation, gen.Status)
	}
	creds, err := a.store.ListCredentials(ctx, platformName)
	if err != nil {
		return nil, i18n.WrapError("app.ca_rotate.retire_failed", nil, err)
	}
	active := 0
	for _, cred := range creds {
		if cred.CAFingerprint == gen.Fingerprint && cred.Status == credential.StatusActive {
			active++
		}
	}
	if active > 0 {
		return nil, i18n.NewError("app.ca_rotate.retire_active_credentials", generation, active)
	}
	if err := a.store.RetireCAGeneration(ctx, platformName, generation, time.Now().UTC()); err != nil {
		return nil, i18n.WrapError("app.ca_rotate.retire_failed", nil, err)
	}
	a.log("ca.rotate.retire", audit.OutcomeSuccess, platformName, "",
		map[string]string{"generation": fmt.Sprint(generation), "ca": gen.Fingerprint})
	updated, err := a.store.GetCAGeneration(ctx, platformName, generation)
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// ExportCATrustBundle 导出非 retired 代的 CA 证书、各代 CRL 与 manifest；不部署、不修改平台配置。
func (a *App) ExportCATrustBundle(ctx context.Context, platformName, out string) (*CATrustBundle, error) {
	if out == "" {
		return nil, i18n.NewError("app.ca_rotate.trust_out_required")
	}
	if info, err := os.Lstat(out); err == nil {
		if !info.IsDir() {
			return nil, i18n.NewError("app.ca_rotate.trust_out_not_dir", out)
		}
		entries, err := os.ReadDir(out)
		if err != nil {
			return nil, i18n.WrapError("app.ca_rotate.trust_write_failed", nil, err)
		}
		if len(entries) > 0 {
			return nil, i18n.NewError("app.ca_rotate.trust_out_not_empty", out)
		}
	} else if !os.IsNotExist(err) {
		return nil, i18n.WrapError("app.ca_rotate.trust_write_failed", nil, err)
	}
	if err := os.MkdirAll(out, 0o700); err != nil {
		return nil, i18n.WrapError("app.ca_rotate.trust_write_failed", nil, err)
	}
	gens, err := a.store.ListCAGenerations(ctx, platformName)
	if err != nil {
		return nil, i18n.WrapError("app.ca_rotate.trust_failed", nil, err)
	}
	now := time.Now().UTC()
	var certBundle []byte
	entries := make([]CATrustEntry, 0, len(gens))
	activeCount := 0
	for _, gen := range gens {
		if gen.Status == CAGenerationRetired {
			continue
		}
		if gen.Status == CAGenerationActive {
			activeCount++
		}
		certData, err := os.ReadFile(gen.CertPath)
		if err != nil {
			return nil, i18n.WrapError("app.ca_rotate.trust_cert", []any{gen.Generation}, err)
		}
		block, _ := pem.Decode(certData)
		if block == nil || block.Type != "CERTIFICATE" {
			return nil, i18n.NewError("app.ca_rotate.trust_cert_invalid", gen.Generation)
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, i18n.WrapError("app.ca_rotate.trust_cert_invalid", []any{gen.Generation}, err)
		}
		sum := sha256.Sum256(cert.Raw)
		fingerprint := hex.EncodeToString(sum[:])
		if gen.Fingerprint != "" && gen.Fingerprint != fingerprint {
			return nil, i18n.NewError("app.ca_rotate.trust_fingerprint", gen.Generation)
		}
		certBundle = append(certBundle, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})...)
		entry := CATrustEntry{
			Generation: gen.Generation, Status: gen.Status, Subject: gen.Subject,
			Fingerprint: fingerprint, CertSHA256: fingerprint,
		}
		if gen.CRLFile != "" {
			crlData, err := os.ReadFile(gen.CRLFile)
			if err == nil {
				block, _ := pem.Decode(crlData)
				if block == nil || block.Type != "X509 CRL" {
					return nil, i18n.NewError("app.ca_rotate.trust_crl_invalid", gen.Generation)
				}
				if _, err := x509.ParseRevocationList(block.Bytes); err != nil {
					return nil, i18n.WrapError("app.ca_rotate.trust_crl_invalid", []any{gen.Generation}, err)
				}
				crlName := fmt.Sprintf("crl-%d.pem", gen.Generation)
				if err := os.WriteFile(filepath.Join(out, crlName), crlData, 0o600); err != nil {
					return nil, i18n.WrapError("app.ca_rotate.trust_write_failed", nil, err)
				}
				crlSum := sha256.Sum256(crlData)
				entry.CRLFile = crlName
				entry.CRLSHA256 = hex.EncodeToString(crlSum[:])
			} else if gen.Status == CAGenerationActive || gen.Status == CAGenerationRetiring {
				return nil, i18n.WrapError("app.ca_rotate.trust_crl_missing", []any{gen.Generation}, err)
			}
		} else if gen.Status == CAGenerationActive || gen.Status == CAGenerationRetiring {
			return nil, i18n.NewError("app.ca_rotate.trust_crl_missing", gen.Generation)
		}
		entries = append(entries, entry)
	}
	if activeCount == 0 {
		return nil, i18n.NewError("app.ca_rotate.trust_no_active")
	}
	if len(certBundle) == 0 {
		return nil, i18n.NewError("app.ca_rotate.trust_no_active")
	}
	if err := os.WriteFile(filepath.Join(out, "ca-bundle.pem"), certBundle, 0o600); err != nil {
		return nil, i18n.WrapError("app.ca_rotate.trust_write_failed", nil, err)
	}
	manifest := map[string]any{
		"version": 1, "platform": platformName, "generated_at": now.Format(time.RFC3339),
		"cert_bundle": "ca-bundle.pem", "entries": entries,
	}
	body, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, i18n.WrapError("app.ca_rotate.trust_write_failed", nil, err)
	}
	body = append(body, 0x0a)
	if err := os.WriteFile(filepath.Join(out, "manifest.json"), body, 0o600); err != nil {
		return nil, i18n.WrapError("app.ca_rotate.trust_write_failed", nil, err)
	}
	a.log("ca.rotate.trust", audit.OutcomeSuccess, platformName, "",
		map[string]string{"generations": fmt.Sprint(len(entries)), "cert_bundle": "ca-bundle.pem"})
	return &CATrustBundle{Path: out, GeneratedAt: now, Entries: entries}, nil
}
