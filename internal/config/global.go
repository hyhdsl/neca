// 本文件定义全局 neca.json 与加载逻辑。
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// Audit 是审计日志配置。
type Audit struct {
	File          string
	MaxBytes      int64
	Keep          int
	MaxAgeDays    int
	MaxTotalBytes int64
}

// Backup 是备份目录配置。
type Backup struct {
	Dir string
}

// Global 是 /etc/neca/neca.json。
type Global struct {
	SchemaVersion int
	Language      string
	StorePath     string
	Audit         Audit
	Backup        Backup
}

// DefaultStorePath 是元数据数据库默认路径。
const DefaultStorePath = "/var/lib/neca/neca.db"

// DefaultGlobal 返回缺失全局文件时的默认值。
func DefaultGlobal() *Global {
	return &Global{SchemaVersion: 1}
}

// ParseGlobal 解析全局 JSON 并校验。
func ParseGlobal(data []byte) (*Global, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	g := DefaultGlobal()
	if err := dec.Decode(g); err != nil {
		return nil, newError("config.invalid_json", "", err.Error())
	}
	if err := g.Validate(); err != nil {
		return nil, err
	}
	return g, nil
}

// Validate 校验全局配置。
func (g *Global) Validate() error {
	if g.SchemaVersion == 0 {
		g.SchemaVersion = 1
	}
	if g.SchemaVersion != 1 {
		return newError("config.invalid_schema", "schemaVersion", "只支持 1")
	}
	switch g.Language {
	case "", "zh-CN", "en-US", "zh-TW":
	default:
		return newError("config.invalid_language", "language", g.Language)
	}
	if g.Audit.MaxBytes < 0 || g.Audit.Keep < 0 || g.Audit.MaxAgeDays < 0 || g.Audit.MaxTotalBytes < 0 {
		return newError("config.invalid_audit", "audit", "maxBytes/keep/maxAgeDays/maxTotalBytes 不能为负")
	}
	if g.Audit.File != "" && !path.IsAbs(g.Audit.File) && !filepath.IsAbs(g.Audit.File) {
		return newError("config.relative_path", "audit.file", g.Audit.File)
	}
	if g.StorePath != "" && !path.IsAbs(g.StorePath) && !filepath.IsAbs(g.StorePath) {
		return newError("config.relative_path", "storePath", g.StorePath)
	}
	if g.Backup.Dir != "" && !path.IsAbs(g.Backup.Dir) && !filepath.IsAbs(g.Backup.Dir) {
		return newError("config.relative_path", "backup.dir", g.Backup.Dir)
	}
	return nil
}

// LoadGlobalSecure 先校验文件权限，再读取全局配置；文件不存在时返回默认值。
func LoadGlobalSecure(file string) (*Global, error) {
	if _, err := os.Stat(file); err == nil {
		if err := CheckFilePermissions(file); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return LoadGlobal(file)
}

// LoadGlobal 读取全局配置；文件不存在时返回默认值。
func LoadGlobal(file string) (*Global, error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return DefaultGlobal(), nil
	}
	if err != nil {
		return nil, newError("config.read_failed", file, err.Error())
	}
	return ParseGlobal(data)
}
