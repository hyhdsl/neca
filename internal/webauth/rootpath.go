// 本文件定义文件选择器根目录白名单的读写与校验。
package webauth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var rootIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

// RootPath 是一个允许文件选择器访问的根目录。
type RootPath struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	ReadOnly bool   `json:"readOnly"`
}

// RootPathConfig 是 rootpath.json 的内容。
type RootPathConfig struct {
	SchemaVersion int        `json:"schemaVersion"`
	Roots         []RootPath `json:"roots"`
}

// LoadRootPaths 读取根目录白名单；文件不存在时返回空配置。
func LoadRootPaths(path string) (RootPathConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return RootPathConfig{SchemaVersion: CurrentSchema}, nil
		}
		return RootPathConfig{}, fmt.Errorf("read rootpath: %w", err)
	}
	var cfg RootPathConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return RootPathConfig{}, fmt.Errorf("parse rootpath: %w", err)
	}
	if cfg.SchemaVersion == 0 {
		cfg.SchemaVersion = CurrentSchema
	}
	if err := cfg.Validate(); err != nil {
		return RootPathConfig{}, err
	}
	return cfg, nil
}

// Validate 校验根目录 ID、绝对路径与重复项。
func (c RootPathConfig) Validate() error {
	if c.SchemaVersion != CurrentSchema {
		return fmt.Errorf("rootpath schemaVersion: got %d want %d", c.SchemaVersion, CurrentSchema)
	}
	seenID := map[string]bool{}
	seenPath := map[string]bool{}
	for _, root := range c.Roots {
		if !rootIDPattern.MatchString(root.ID) {
			return fmt.Errorf("root id %q is invalid", root.ID)
		}
		if seenID[root.ID] {
			return fmt.Errorf("duplicate root id %q", root.ID)
		}
		seenID[root.ID] = true
		if !filepath.IsAbs(root.Path) {
			return fmt.Errorf("root %q path must be absolute", root.ID)
		}
		clean := filepath.Clean(root.Path)
		if clean == string(filepath.Separator) {
			return fmt.Errorf("root %q must not be filesystem root", root.ID)
		}
		if seenPath[clean] {
			return fmt.Errorf("duplicate root path %q", clean)
		}
		seenPath[clean] = true
	}
	return nil
}

// Add 添加根目录并校验重复。
func (c *RootPathConfig) Add(root RootPath) error {
	root.Path = filepath.Clean(strings.TrimSpace(root.Path))
	if err := (RootPathConfig{SchemaVersion: CurrentSchema, Roots: append(append([]RootPath{}, c.Roots...), root)}).Validate(); err != nil {
		return err
	}
	c.Roots = append(c.Roots, root)
	return nil
}

// Remove 按 ID 删除根目录。
func (c *RootPathConfig) Remove(id string) bool {
	for i, root := range c.Roots {
		if root.ID == id {
			c.Roots = append(c.Roots[:i], c.Roots[i+1:]...)
			return true
		}
	}
	return false
}

// SaveRootPaths 以 0600 权限原子写入 rootpath.json。
func SaveRootPaths(path string, cfg RootPathConfig) error {
	if cfg.SchemaVersion == 0 {
		cfg.SchemaVersion = CurrentSchema
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create rootpath dir: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), ".rootpath-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
