// 本文件实现双 CA 轮换原型：登记、按代签发与独立 CRL。
package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/hyhdsl/neca/internal/audit"
	"github.com/hyhdsl/neca/internal/ca"
	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/platform"
	"github.com/hyhdsl/neca/internal/runner"
	"github.com/hyhdsl/neca/internal/store"
)

const (
	CAGenerationActive   = "active"
	CAGenerationPrepared = "prepared"
)

// CARotationResult 是 prepare 的结果。
type CARotationResult struct {
	Generations []store.CAGeneration
}

// PrepareCARotation 登记旧 CA（active）与新 CA（prepared）；不改平台配置。
func (a *App) PrepareCARotation(ctx context.Context, platformName, newDir string, yes bool) (*CARotationResult, error) {
	if !yes {
		return nil, fmt.Errorf("app.ca_rotate: prepare 需要 --yes")
	}
	cfg := a.set.Platforms[config.Platform(platformName)]
	if cfg == nil {
		return nil, fmt.Errorf("app.ca_rotate: 平台 %s 未配置", platformName)
	}
	if cfg.Platform != config.PlatformSS && cfg.Platform != config.PlatformOP {
		return nil, fmt.Errorf("app.ca_rotate: 平台 %s 类型 %s 不支持", platformName, cfg.Platform)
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
		return nil, fmt.Errorf("app.ca_rotate: 旧 CA 校验失败: %w", err)
	}
	newCA, err := ca.Verify(newDir)
	if err != nil {
		return nil, fmt.Errorf("app.ca_rotate: 新 CA 校验失败: %w", err)
	}
	if oldCA.Fingerprint == newCA.Fingerprint {
		return nil, fmt.Errorf("app.ca_rotate: 新旧 CA 指纹相同")
	}
	existing, err := a.store.ListCAGenerations(ctx, platformName)
	if err != nil {
		return nil, err
	}
	for _, g := range existing {
		if g.Fingerprint == newCA.Fingerprint {
			return nil, fmt.Errorf("app.ca_rotate: 新 CA 已登记为 generation %d", g.Generation)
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
		return nil, fmt.Errorf("app.ca_rotate: 平台 %s 未配置", gen.Platform)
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
		return nil, nil, fmt.Errorf("app.ca_rotate: 找不到 CA 代 %s: %w", fingerprint, err)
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
		return nil, fmt.Errorf("app.ca_rotate: generation %d: %w", generation, err)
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
		return "", fmt.Errorf("app.ca_rotate: generation %d: %w", generation, err)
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
		return "", fmt.Errorf("app.ca_rotate crl: %w", err)
	}
	if _, err := os.Stat(crlFile); err != nil {
		return "", fmt.Errorf("app.ca_rotate crl: %w", err)
	}
	_ = os.Chmod(crlFile, 0o644)
	a.log("ca.rotate.crl", audit.OutcomeSuccess, platformName, "",
		map[string]string{"generation": fmt.Sprint(generation), "ca": gen.Fingerprint})
	return crlFile, nil
}
