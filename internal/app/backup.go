// 本文件实现完整备份的创建与校验（不含恢复）。
package app

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/hyhdsl/neca/internal/config"
)

const backupVersion = 1

type fullBackupEntry struct {
	Name   string
	SHA256 string
	Bytes  int
}

type fullBackupManifest struct {
	Version   int
	CreatedAt string
	Files     []fullBackupEntry
}

// CreateBackup 打包配置、CA 文件、SQLite 与审计；out 为空时使用 backup.dir。
func (a *App) CreateBackup(ctx context.Context, out string) (string, error) {
	if out == "" {
		if a.set.Global.Backup.Dir == "" {
			return "", fmt.Errorf("app.backup: 需要 --out 或全局 backup.dir")
		}
		out = filepath.Join(a.set.Global.Backup.Dir, "neca-backup-"+time.Now().UTC().Format("20060102-150405")+".tar.gz")
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o700); err != nil {
		return "", fmt.Errorf("app.backup: %w", err)
	}
	if _, err := os.Stat(out); err == nil {
		return "", fmt.Errorf("app.backup: %s 已存在", out)
	}
	sources := a.backupSources()
	tmpDB, err := os.CreateTemp("", "neca-backup-*.db")
	if err != nil {
		return "", fmt.Errorf("app.backup: %w", err)
	}
	dbPath := tmpDB.Name()
	_ = tmpDB.Close()
	if err := os.Remove(dbPath); err != nil {
		return "", fmt.Errorf("app.backup: %w", err)
	}
	defer func() { _ = os.Remove(dbPath) }()
	if a.store != nil {
		if err := a.store.BackupTo(ctx, dbPath); err != nil {
			return "", err
		}
		sources = append(sources, backupSource{archive: "db/neca.db", path: dbPath})
	}

	tmp := out + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", fmt.Errorf("app.backup: %w", err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	entries := make([]fullBackupEntry, 0, len(sources))
	seen := map[string]bool{}
	for _, src := range sources {
		if src.path == "" || seen[src.archive] {
			continue
		}
		data, err := os.ReadFile(src.path)
		if err != nil {
			_ = tw.Close()
			_ = gz.Close()
			_ = f.Close()
			_ = os.Remove(tmp)
			return "", fmt.Errorf("app.backup: %w", err)
		}
		seen[src.archive] = true
		if err := addTar(tw, src.archive, data); err != nil {
			_ = tw.Close()
			_ = gz.Close()
			_ = f.Close()
			_ = os.Remove(tmp)
			return "", err
		}
		sum := sha256.Sum256(data)
		entries = append(entries, fullBackupEntry{Name: src.archive, SHA256: hex.EncodeToString(sum[:]), Bytes: len(data)})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	manifest, err := json.MarshalIndent(fullBackupManifest{Version: backupVersion, CreatedAt: time.Now().UTC().Format(time.RFC3339), Files: entries}, "", "  ")
	if err != nil {
		_ = tw.Close()
		_ = gz.Close()
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	if err := addTar(tw, "manifest.json", append(manifest, byte(10))); err != nil {
		_ = tw.Close()
		_ = gz.Close()
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	if err := tw.Close(); err != nil {
		_ = gz.Close()
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	if err := gz.Close(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, out); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	_ = os.Chmod(out, 0o600)
	return out, nil
}

type backupSource struct {
	archive string
	path    string
}

func (a *App) backupSources() []backupSource {
	var out []backupSource
	seen := map[string]bool{}
	add := func(archive, path string) {
		if path == "" || seen[path] {
			return
		}
		if _, err := os.Stat(path); err != nil {
			return
		}
		seen[path] = true
		out = append(out, backupSource{archive: archive, path: path})
	}
	if a.set != nil {
		for _, name := range []string{"neca.json", "ss.json", "op.json", "wg.json"} {
			add("config/"+name, filepath.Join(a.set.Dir, name))
		}
		keys := []string{"caCert", "caKey", "caConf", "indexFile", "serialFile", "crlNumFile", "crlFile", "tlsCryptKey", "configFile", "serverPublicKey"}
		platforms := make([]string, 0, len(a.set.Platforms))
		for p := range a.set.Platforms {
			platforms = append(platforms, string(p))
		}
		sort.Strings(platforms)
		for _, p := range platforms {
			cfg := a.set.Platforms[config.Platform(p)]
			for _, key := range keys {
				add("pki/"+p+"/"+key, cfg.Paths[key])
			}
		}
		if a.set.Global != nil && a.set.Global.Audit.File != "" {
			add("audit/"+filepath.Base(a.set.Global.Audit.File), a.set.Global.Audit.File)
		}
	}
	return out
}

func addTar(tw *tar.Writer, name string, data []byte) error {
	hdr := &tar.Header{Name: name, Mode: 0o600, Size: int64(len(data)), ModTime: time.Now().UTC()}
	if err := tw.WriteHeader(hdr); err != nil {
		return fmt.Errorf("app.backup: %w", err)
	}
	if _, err := tw.Write(data); err != nil {
		return fmt.Errorf("app.backup: %w", err)
	}
	return nil
}

// VerifyBackup 校验归档内每个文件的 sha256 与 manifest。
func (a *App) VerifyBackup(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return 0, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	observed := map[string]string{}
	var manifest *fullBackupManifest
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, err
		}
		if hdr.Typeflag != tar.TypeReg || hdr.Size < 0 || hdr.Size > 1<<30 {
			continue
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			return 0, err
		}
		sum := sha256.Sum256(data)
		observed[hdr.Name] = hex.EncodeToString(sum[:])
		if hdr.Name == "manifest.json" {
			var m fullBackupManifest
			if err := json.Unmarshal(data, &m); err != nil {
				return 0, fmt.Errorf("app.backup: manifest: %w", err)
			}
			manifest = &m
		}
	}
	if manifest == nil {
		return 0, fmt.Errorf("app.backup: 缺少 manifest.json")
	}
	for _, entry := range manifest.Files {
		if observed[entry.Name] != entry.SHA256 {
			return 0, fmt.Errorf("app.backup: %s 校验失败", entry.Name)
		}
	}
	return len(manifest.Files), nil
}
