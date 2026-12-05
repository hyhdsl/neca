// 本文件实现 CA 的 staged 恢复（不自动 adopt）。
package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/hyhdsl/neca/internal/audit"
	"github.com/hyhdsl/neca/internal/ca"
	"github.com/hyhdsl/neca/internal/i18n"
)

var caRestoreNames = map[string]string{
	"caCert": "ca.crt", "caKey": "ca.key", "caConf": "openssl.cnf",
	"indexFile": "index.txt", "serialFile": "serial", "crlNumFile": "crlnumber",
	"crlFile": "crl.pem",
}

// CARestoreResult 是 CA staged 恢复结果。
type CARestoreResult struct {
	Platform    string
	Out         string
	DryRun      bool
	Fingerprint string
	Subject     string
	NotAfter    string
	Files       map[string]string
}

// RestoreCA 从备份中提取指定平台的 CA 到空目录并校验；不自动 adopt。
func (a *App) RestoreCA(ctx context.Context, archive, platform, out string, dryRun bool) (res *CARestoreResult, err error) {
	defer func() {
		if err != nil {
			a.log("ca.restore", audit.OutcomeFailure, platform, "", map[string]string{"error": err.Error()})
		}
	}()
	_ = ctx
	if platform == "" || strings.ContainsAny(platform, "/\\") {
		return nil, i18n.NewError("app.ca_restore.platform_invalid")
	}
	manifest, files, err := readBackup(archive)
	if err != nil {
		return nil, err
	}
	_ = manifest
	res = &CARestoreResult{Platform: platform, Out: out, DryRun: dryRun, Files: map[string]string{}}
	required := []string{"caCert", "caKey", "caConf", "indexFile", "serialFile", "crlNumFile"}
	payload := map[string][]byte{}
	for key, name := range caRestoreNames {
		data, ok := files["pki/"+platform+"/"+key]
		if !ok {
			if key == "crlFile" {
				continue
			}
			return nil, i18n.NewError("app.ca_restore.missing_entry", platform, key)
		}
		payload[name] = data
		res.Files[key] = filepath.Join(out, name)
	}
	for _, key := range required {
		if _, ok := res.Files[key]; !ok {
			return nil, i18n.NewError("app.ca_restore.missing_field", key)
		}
	}
	if dryRun {
		return res, nil
	}
	if out == "" {
		return nil, i18n.NewError("app.ca_restore.out_required")
	}
	abs, err := filepath.Abs(out)
	if err != nil {
		return nil, err
	}
	if entries, err := os.ReadDir(abs); err == nil && len(entries) > 0 {
		return nil, i18n.NewError("app.ca_restore.out_not_empty", abs)
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, i18n.WrapError("app.ca_restore_failed", nil, err)
	}
	result := &CARestoreResult{Platform: platform, Out: abs, DryRun: false, Files: map[string]string{}}
	for key, name := range caRestoreNames {
		data, ok := payload[name]
		if !ok {
			continue
		}
		target := filepath.Join(abs, name)
		if err := atomicWrite(target, data); err != nil {
			return nil, err
		}
		result.Files[key] = target
	}
	verified, err := ca.Verify(abs)
	if err != nil {
		return nil, i18n.WrapError("app.ca_restore.verify_failed", nil, err)
	}
	result.Subject = verified.Subject
	result.Fingerprint = verified.Fingerprint
	result.NotAfter = verified.NotAfter.UTC().Format("2006-01-02T15:04:05Z")
	a.log("ca.restore", audit.OutcomeSuccess, platform, "", map[string]string{"fingerprint": verified.Fingerprint})
	return result, nil
}
