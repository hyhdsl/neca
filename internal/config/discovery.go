// 本文件实现配置目录发现与整体加载。
package config

import (
	"os"
	"path/filepath"
)

// DefaultDir 是默认配置目录。
const DefaultDir = "/etc/neca"

// Set 是全局配置与已加载平台配置的集合。
type Set struct {
	Dir       string
	Global    *Global
	Platforms map[Platform]*Config
}

// ResolveDir 按 显式参数 > NECA_CONFIG_DIR > 默认目录 解析配置目录。
func ResolveDir(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if env := os.Getenv("NECA_CONFIG_DIR"); env != "" {
		return env
	}
	return DefaultDir
}

// LoadSet 加载全局 neca.json 与存在的平台配置；缺失平台文件跳过。
func LoadSet(dir string) (*Set, error) {
	global, err := LoadGlobalSecure(filepath.Join(dir, "neca.json"))
	if err != nil {
		return nil, err
	}
	platforms, err := LoadDir(dir)
	if err != nil {
		return nil, err
	}
	return &Set{Dir: dir, Global: global, Platforms: platforms}, nil
}
