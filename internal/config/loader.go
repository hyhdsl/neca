// 本文件负责读取与解析平台配置文件。
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// LoadFile 读取并校验单个平台配置。
func LoadFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		return nil, newError("config.read_failed", path, err.Error())
	}
	return Parse(data)
}

// Parse 解析 JSON、展开变量并校验。
func Parse(data []byte) (*Config, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	cfg := &Config{}
	if err := dec.Decode(cfg); err != nil {
		return nil, newError("config.invalid_json", "", err.Error())
	}
	if err := cfg.expand(); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// LoadDir 读取目录下的 ss.json/op.json/wg.json，缺失的平台跳过。
func LoadDir(dir string) (map[Platform]*Config, error) {
	result := make(map[Platform]*Config)
	for _, p := range []Platform{PlatformSS, PlatformOP, PlatformWG} {
		path := filepath.Join(dir, string(p)+".json")
		cfg, err := LoadFileSecure(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		result[p] = cfg
	}
	return result, nil
}
