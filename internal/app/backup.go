// 本文件实现完整备份的创建、校验与安全恢复。
package app

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/i18n"
	"github.com/hyhdsl/neca/internal/store"
)

const backupVersion = 2

type fullBackupEntry struct {
	Name   string
	Source string
	SHA256 string
	Bytes  int
}

type fullBackupManifest struct {
	Version   int
	CreatedAt string
	Files     []fullBackupEntry
}

type backupSource struct {
	archive string
	path    string
	source  string
}

// RestoreResult 描述一次恢复。
type RestoreResult struct {
	Out     string
	InPlace bool
	DryRun  bool
	Count   int
	Backup  string
	Targets map[string]string
}

// CreateBackup 打包配置、CA 文件、SQLite 与审计；out 为空时使用 backup.dir。
func (a *App) CreateBackup(ctx context.Context, out string) (string, error) {
	if out == "" {
		if a.set.Global.Backup.Dir == "" {
			return "", errf("backup_need_out_or_dir")
		}
		out = filepath.Join(a.set.Global.Backup.Dir, "neca-backup-"+time.Now().UTC().Format("20060102-150405")+".tar.gz")
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o700); err != nil {
		return "", i18n.WrapError("app.backup_failed", nil, err)
	}
	if _, err := os.Stat(out); err == nil {
		return "", errf("backup_exists", out)
	}
	sources := a.backupSources()
	storePath := ""
	if a.set.Global != nil {
		storePath = a.set.Global.StorePath
	}
	if storePath == "" {
		storePath = config.DefaultStorePath
	}
	tmpDB, err := os.CreateTemp("", "neca-backup-*.db")
	if err != nil {
		return "", i18n.WrapError("app.backup_failed", nil, err)
	}
	dbPath := tmpDB.Name()
	_ = tmpDB.Close()
	if err := os.Remove(dbPath); err != nil {
		return "", i18n.WrapError("app.backup_failed", nil, err)
	}
	defer func() { _ = os.Remove(dbPath) }()
	if a.store != nil {
		if err := a.store.BackupTo(ctx, dbPath); err != nil {
			return "", err
		}
		sources = append(sources, backupSource{archive: "db/neca.db", path: dbPath, source: storePath})
	}

	tmp := out + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", i18n.WrapError("app.backup_failed", nil, err)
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
			return "", i18n.WrapError("app.backup_failed", nil, err)
		}
		seen[src.archive] = true
		if err := addTar(tw, src.archive, data); err != nil {
			_ = tw.Close()
			_ = gz.Close()
			_ = f.Close()
			_ = os.Remove(tmp)
			return "", err
		}
		source := src.source
		if source == "" {
			source = src.path
		}
		sum := sha256.Sum256(data)
		entries = append(entries, fullBackupEntry{Name: src.archive, Source: source, SHA256: hex.EncodeToString(sum[:]), Bytes: len(data)})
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

func (a *App) backupSources() []backupSource {
	var out []backupSource
	seen := map[string]bool{}
	add := func(archive, file string) {
		if file == "" || seen[archive] {
			return
		}
		if _, err := os.Stat(file); err != nil {
			return
		}
		seen[archive] = true
		out = append(out, backupSource{archive: archive, path: file, source: file})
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
			if cfg == nil {
				continue
			}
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
		return i18n.WrapError("app.backup_failed", nil, err)
	}
	if _, err := tw.Write(data); err != nil {
		return i18n.WrapError("app.backup_failed", nil, err)
	}
	return nil
}

func readBackup(file string) (*fullBackupManifest, map[string][]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, nil, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	files := map[string][]byte{}
	var manifest *fullBackupManifest
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		if hdr.Typeflag != tar.TypeReg || hdr.Size < 0 || hdr.Size > 1<<30 {
			continue
		}
		if !safeArchiveName(hdr.Name) {
			return nil, nil, errf("backup_invalid_archive", hdr.Name)
		}
		if _, exists := files[hdr.Name]; exists {
			return nil, nil, errf("backup_duplicate_entry", hdr.Name)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			return nil, nil, err
		}
		files[hdr.Name] = data
		if hdr.Name == "manifest.json" {
			var m fullBackupManifest
			if err := json.Unmarshal(data, &m); err != nil {
				return nil, nil, i18n.WrapError("app.backup_failed", nil, err)
			}
			manifest = &m
		}
	}
	if manifest == nil {
		return nil, nil, errf("backup_missing_manifest")
	}
	for _, entry := range manifest.Files {
		data, ok := files[entry.Name]
		if !ok {
			return nil, nil, errf("backup_missing_entry", entry.Name)
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != entry.SHA256 {
			return nil, nil, errf("backup_checksum_failed", entry.Name)
		}
	}
	return manifest, files, nil
}

func safeArchiveName(name string) bool {
	if name == "" || strings.ContainsRune(name, 0) || strings.Contains(name, "\\") {
		return false
	}
	clean := path.Clean(name)
	return clean == name && clean != "." && !strings.HasPrefix(clean, "../") && !strings.HasPrefix(clean, "/")
}

// VerifyBackup 校验归档内每个文件的 sha256 与 manifest。
func (a *App) VerifyBackup(file string) (int, error) {
	manifest, _, err := readBackup(file)
	if err != nil {
		return 0, err
	}
	return len(manifest.Files), nil
}

// RestoreBackup 恢复：默认展开到 out（安全），inPlace 需要 --yes 且先做恢复前快照。
func (a *App) RestoreBackup(ctx context.Context, file, out string, inPlace, yes, dryRun bool) (*RestoreResult, error) {
	manifest, files, err := readBackup(file)
	if err != nil {
		return nil, err
	}
	result := &RestoreResult{Out: out, InPlace: inPlace, DryRun: dryRun, Count: len(manifest.Files), Targets: map[string]string{}}
	for _, entry := range manifest.Files {
		if inPlace {
			if entry.Source == "" || !filepath.IsAbs(entry.Source) {
				return nil, errf("backup_source_missing", entry.Name)
			}
			result.Targets[entry.Name] = entry.Source
		} else {
			result.Targets[entry.Name] = filepath.Join(out, filepath.FromSlash(entry.Name))
		}
	}
	if dryRun {
		return result, nil
	}
	if inPlace {
		_ = ctx
		if !yes {
			return nil, errf("backup_inplace_requires_yes")
		}
		backupDir := a.set.Global.Backup.Dir
		if backupDir == "" {
			backupDir = filepath.Dir(file)
		}
		if a.closer != nil {
			_ = a.closer.Close()
			a.closer = nil
		}
		if a.store != nil {
			if err := a.store.Close(); err != nil {
				return nil, i18n.WrapError("app.backup_failed", nil, err)
			}
			a.store = nil
		}
		pre, err := createPreRestoreSnapshot(manifest, file, backupDir)
		if err != nil {
			return nil, i18n.WrapError("app.backup_failed", nil, err)
		}
		result.Backup = pre
		for _, entry := range manifest.Files {
			if err := atomicWrite(entry.Source, files[entry.Name]); err != nil {
				return result, err
			}
		}
		storePath := ""
		for _, entry := range manifest.Files {
			if entry.Name == "db/neca.db" && entry.Source != "" {
				storePath = entry.Source
			}
		}
		if storePath == "" {
			storePath = config.DefaultStorePath
			if a.set.Global != nil && a.set.Global.StorePath != "" {
				storePath = a.set.Global.StorePath
			}
		}
		st, err := store.Open(storePath)
		if err != nil {
			return result, i18n.WrapError("app.backup_failed", nil, err)
		}
		a.store = st
		return result, nil
	}
	if out == "" {
		return nil, errf("backup_need_out_or_inplace")
	}
	if entries, err := os.ReadDir(out); err == nil && len(entries) > 0 {
		return nil, errf("backup_out_not_empty", out)
	}
	if err := os.MkdirAll(out, 0o700); err != nil {
		return nil, i18n.WrapError("app.backup_failed", nil, err)
	}
	mapping := make([]fullBackupEntry, 0, len(manifest.Files))
	for _, entry := range manifest.Files {
		target := filepath.Join(out, filepath.FromSlash(entry.Name))
		if err := atomicWrite(target, files[entry.Name]); err != nil {
			return result, err
		}
		updated := entry
		updated.Source = entry.Source
		mapping = append(mapping, updated)
	}
	body, err := json.MarshalIndent(mapping, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(out, "restore-map.json"), append(body, byte(10)), 0o600); err != nil {
		return nil, i18n.WrapError("app.backup_failed", nil, err)
	}
	return result, nil
}

func createPreRestoreSnapshot(manifest *fullBackupManifest, archive, backupDir string) (string, error) {
	if backupDir == "" {
		backupDir = filepath.Dir(archive)
	}
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return "", err
	}
	out := filepath.Join(backupDir, "pre-restore-"+time.Now().UTC().Format("20060102-150405.000000000")+".tar.gz")
	tmp := out + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	entries := make([]fullBackupEntry, 0, len(manifest.Files))
	for _, entry := range manifest.Files {
		if entry.Source == "" {
			continue
		}
		data, err := os.ReadFile(entry.Source)
		if err != nil {
			continue
		}
		if err := addTar(tw, entry.Name, data); err != nil {
			_ = tw.Close()
			_ = gz.Close()
			_ = f.Close()
			_ = os.Remove(tmp)
			return "", err
		}
		sum := sha256.Sum256(data)
		entries = append(entries, fullBackupEntry{Name: entry.Name, Source: entry.Source, SHA256: hex.EncodeToString(sum[:]), Bytes: len(data)})
	}
	manifestBody, err := json.MarshalIndent(fullBackupManifest{Version: backupVersion, CreatedAt: time.Now().UTC().Format(time.RFC3339), Files: entries}, "", "  ")
	if err != nil {
		_ = tw.Close()
		_ = gz.Close()
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	if err := addTar(tw, "manifest.json", append(manifestBody, byte(10))); err != nil {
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

func atomicWrite(target string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return i18n.WrapError("app.backup_failed", nil, err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".neca-restore-*")
	if err != nil {
		return i18n.WrapError("app.backup_failed", nil, err)
	}
	name := tmp.Name()
	defer func() { _ = os.Remove(name) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return i18n.WrapError("app.backup_failed", nil, err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return i18n.WrapError("app.backup_failed", nil, err)
	}
	if err := tmp.Close(); err != nil {
		return i18n.WrapError("app.backup_failed", nil, err)
	}
	if err := os.Rename(name, target); err != nil {
		return i18n.WrapError("app.backup_failed", nil, err)
	}
	_ = os.Chmod(target, 0o600)
	return nil
}
