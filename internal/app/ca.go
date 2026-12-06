// 本文件实现 CA 状态与文件备份。
package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/hyhdsl/neca/internal/audit"
	"github.com/hyhdsl/neca/internal/ca"
	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/i18n"
	"github.com/hyhdsl/neca/internal/store"
)

// CAInfo 是 ca status 的展示结构。
type CAInfo struct {
	Platform      string
	Subject       string
	Fingerprint   string
	CertPath      string
	KeyPath       string
	NotBefore     time.Time
	NotAfter      time.Time
	AdoptedAt     time.Time
	CRLPath       string
	CRLNextUpdate time.Time
	CRLSHA256     string
}

func caPaths(cfg *config.Config) ca.Paths {
	p := ca.Paths{
		Cert: cfg.Paths["caCert"], Key: cfg.Paths["caKey"], Index: cfg.Paths["indexFile"],
		Serial: cfg.Paths["serialFile"], CRLNumber: cfg.Paths["crlNumFile"],
		CRL: cfg.Paths["crlFile"], Config: cfg.Paths["caConf"],
	}
	if _, err := os.Stat(p.CRL); err != nil {
		p.CRL = ""
	}
	return p
}

// CAStatus 校验并返回 CA 状态；未采用过的 CA 会写入元数据。
func (a *App) CAStatus(ctx context.Context, platformName string) (*CAInfo, error) {
	cfg := a.set.Platforms[config.Platform(platformName)]
	if cfg == nil {
		return nil, i18n.NewError("app.platform_not_configured", platformName)
	}
	paths := caPaths(cfg)
	certPath, keyPath := cfg.Paths["caCert"], cfg.Paths["caKey"]
	if gen, gerr := a.activeCAGeneration(ctx, platformName); gerr != nil {
		return nil, gerr
	} else if gen != nil {
		paths = caPathsForGeneration(gen)
		certPath, keyPath = gen.CertPath, gen.KeyPath
	}
	adopted, err := ca.Adopt(paths)
	if err != nil {
		return nil, err
	}
	info := &CAInfo{
		Platform: string(cfg.Platform), Subject: adopted.Subject, Fingerprint: adopted.Fingerprint,
		CertPath: certPath, KeyPath: keyPath,
		NotBefore: adopted.NotBefore, NotAfter: adopted.NotAfter,
	}
	stored, err := a.store.GetCA(ctx, platformName)
	if err == sql.ErrNoRows {
		now := time.Now().UTC()
		if err := a.store.SaveCA(ctx, store.CA{
			Platform: platformName, CertPath: info.CertPath, KeyPath: info.KeyPath,
			Subject: info.Subject, Fingerprint: info.Fingerprint, NotBefore: info.NotBefore,
			NotAfter: info.NotAfter, AdoptedAt: now,
		}); err != nil {
			return nil, i18n.WrapError("app.store_write_failed", nil, err)
		}
		info.AdoptedAt = now
	} else if err != nil {
		return nil, i18n.WrapError("app.store_read_failed", nil, err)
	} else {
		info.AdoptedAt = stored.AdoptedAt
	}
	if crls, err := a.store.ListCRLs(ctx); err == nil {
		for _, c := range crls {
			if c.Issuer == adopted.Subject {
				info.CRLPath = c.Path
				info.CRLNextUpdate = c.NextUpdate
				info.CRLSHA256 = c.SHA256
			}
		}
	}
	return info, nil
}

type backupFile struct {
	Path   string
	SHA256 string
	Bytes  int
}

type backupManifest struct {
	Platform    string
	CreatedAt   string
	Subject     string
	Fingerprint string
	Files       map[string]backupFile
}

type crlRefresher interface {
	GenCRL(context.Context) (string, error)
}

// RefreshCRL 重新生成并部署当前平台/active CA 的 CRL，然后 reload。
func (a *App) RefreshCRL(ctx context.Context, platformName string) (string, error) {
	d, ok := a.drivers[platformName]
	if !ok {
		return "", i18n.NewError("app.platform_not_configured", platformName)
	}
	if gen, err := a.activeCAGeneration(ctx, platformName); err != nil {
		return "", err
	} else if gen != nil {
		var derr error
		d, derr = a.driverForCA(gen)
		if derr != nil {
			return "", derr
		}
	}
	refresher, ok := d.(crlRefresher)
	if !ok {
		return "", i18n.NewError("app.crl_refresh_unsupported", platformName)
	}
	path, err := refresher.GenCRL(ctx)
	if err != nil {
		a.logContext(ctx, "ca.crl.refresh", audit.OutcomeFailure, platformName, "", map[string]string{"error": err.Error()})
		return "", platformError("app.crl_refresh_failed", err)
	}
	a.logContext(ctx, "ca.crl.refresh", audit.OutcomeSuccess, platformName, "", map[string]string{"path": path})
	_ = a.syncCRLPath(ctx, platformName, path)
	return path, nil
}

// BackupCA 将 CA 相关文件复制到带时间戳的目录；不包含恢复操作。
func (a *App) BackupCA(ctx context.Context, platformName, dir string) (string, error) {
	cfg := a.set.Platforms[config.Platform(platformName)]
	if cfg == nil {
		return "", i18n.NewError("app.platform_not_configured", platformName)
	}
	if dir == "" {
		dir = a.set.Global.Backup.Dir
	}
	if dir == "" {
		return "", errf("ca_backup_need_dir")
	}
	paths := caPaths(cfg)
	if gen, gerr := a.activeCAGeneration(ctx, platformName); gerr != nil {
		return "", gerr
	} else if gen != nil {
		paths = caPathsForGeneration(gen)
	}
	adopted, err := ca.Adopt(paths)
	if err != nil {
		return "", err
	}
	target := filepath.Join(dir, fmt.Sprintf("%s-ca-%s", platformName, time.Now().UTC().Format("20060102-150405")))
	if err := os.MkdirAll(target, 0o700); err != nil {
		return "", i18n.WrapError("app.ca_backup_failed", nil, err)
	}
	files := map[string]string{
		"caCert": paths.Cert, "caKey": paths.Key, "caConf": paths.Config,
		"indexFile": paths.Index, "serialFile": paths.Serial,
		"crlNumFile": paths.CRLNumber, "crlFile": paths.CRL,
	}
	manifest := backupManifest{Platform: platformName, CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Subject: adopted.Subject, Fingerprint: adopted.Fingerprint, Files: map[string]backupFile{}}
	for key, path := range files {
		if path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) && key == "crlFile" {
				continue
			}
			return "", i18n.WrapError("app.ca_backup_failed", nil, err)
		}
		name := filepath.Base(path)
		if err := os.WriteFile(filepath.Join(target, name), data, 0o600); err != nil {
			return "", i18n.WrapError("app.ca_backup_failed", nil, err)
		}
		sum := sha256.Sum256(data)
		manifest.Files[key] = backupFile{Path: name, SHA256: hex.EncodeToString(sum[:]), Bytes: len(data)}
	}
	body, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(target, "manifest.json"), append(body, byte(10)), 0o600); err != nil {
		return "", i18n.WrapError("app.ca_backup_failed", nil, err)
	}
	return target, nil
}
