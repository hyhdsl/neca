//go:build linux

// 本文件校验 neca 更新包：签名、manifest、文件哈希与归档边界。
package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
)

const (
	maxPackageSize   = 256 << 20
	maxManifestSize  = 64 << 10
	maxSignatureSize = 64 << 10
	maxBinarySize    = 128 << 20
)

var allowedPackageFiles = map[string]bool{
	"manifest.json":     true,
	"manifest.json.asc": true,
	"neca":              true,
	"necat":             true,
}

// Manifest 是更新包内 manifest.json 的结构。
type Manifest struct {
	Schema  int               `json:"schema"`
	Version string            `json:"version"`
	OS      string            `json:"os"`
	Arch    string            `json:"arch"`
	Files   map[string]string `json:"files"`
}

// PackageInfo 是已验证更新包的可展示元数据。
type PackageInfo struct {
	Version string
	OS      string
	Arch    string
	Files   map[string]string
}

// Package 是已通过签名、manifest 与哈希校验的更新包。
type Package struct {
	Info  PackageInfo
	neca  []byte
	necat []byte
}

// SignatureVerifier 校验分离签名；生产实现使用固定公钥指纹。
type SignatureVerifier interface {
	Verify(data, signature []byte) error
}

// LoadPackage 使用内置发布公钥加载并校验更新包。
func LoadPackage(path string) (*Package, error) {
	return LoadPackageWithVerifier(path, nil)
}

// LoadPackageWithVerifier 允许测试注入签名校验器，但仍执行相同的归档和哈希校验。
func LoadPackageWithVerifier(path string, verifier SignatureVerifier) (*Package, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("检查更新包: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() || info.Size() > maxPackageSize {
		return nil, errors.New("更新包必须是大小受限的普通文件")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开更新包: %w", err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("解压更新包: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	entries := make(map[string][]byte)
	var total int64
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("读取更新包条目: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg {
			return nil, fmt.Errorf("更新包包含非普通文件: %s", hdr.Name)
		}
		name := strings.TrimPrefix(hdr.Name, "./")
		if !allowedPackageFiles[name] {
			return nil, fmt.Errorf("更新包包含未知文件: %s", hdr.Name)
		}
		if _, exists := entries[name]; exists {
			return nil, fmt.Errorf("更新包包含重复文件: %s", name)
		}
		limit := int64(maxBinarySize)
		switch name {
		case "manifest.json":
			limit = maxManifestSize
		case "manifest.json.asc":
			limit = maxSignatureSize
		}
		data, err := io.ReadAll(io.LimitReader(tr, limit+1))
		if err != nil {
			return nil, fmt.Errorf("读取 %s: %w", name, err)
		}
		if int64(len(data)) > limit {
			return nil, fmt.Errorf("更新包文件过大: %s", name)
		}
		total += int64(len(data))
		if total > maxPackageSize {
			return nil, errors.New("更新包解压后过大")
		}
		entries[name] = data
	}
	for name := range allowedPackageFiles {
		if _, ok := entries[name]; !ok {
			return nil, fmt.Errorf("更新包缺少 %s", name)
		}
	}
	if verifier == nil {
		verifier = &GPGVerifier{}
	}
	if err := verifier.Verify(entries["manifest.json"], entries["manifest.json.asc"]); err != nil {
		return nil, fmt.Errorf("更新包签名校验失败: %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(entries["manifest.json"], &m); err != nil {
		return nil, fmt.Errorf("解析更新包 manifest: %w", err)
	}
	if m.Schema != 1 {
		return nil, fmt.Errorf("不支持的更新包 schema: %d", m.Schema)
	}
	if m.Version == "" || strings.ContainsAny(m.Version, "\r\n\t ") {
		return nil, errors.New("更新包版本无效")
	}
	if m.OS != "linux" {
		return nil, fmt.Errorf("更新包目标系统不支持: %s", m.OS)
	}
	if m.Arch != runtime.GOARCH {
		return nil, fmt.Errorf("更新包目标架构 %s 与当前 %s 不一致", m.Arch, runtime.GOARCH)
	}
	if len(m.Files) != 2 {
		return nil, errors.New("更新包 manifest 必须只包含 neca 和 necat")
	}
	for _, name := range []string{"neca", "necat"} {
		hash, ok := m.Files[name]
		if !ok || len(hash) != sha256.Size*2 {
			return nil, fmt.Errorf("更新包 manifest 缺少有效的 %s 哈希", name)
		}
		if _, err := hex.DecodeString(hash); err != nil {
			return nil, fmt.Errorf("更新包 %s 哈希格式无效", name)
		}
		actual := sha256.Sum256(entries[name])
		if !strings.EqualFold(hex.EncodeToString(actual[:]), hash) {
			return nil, fmt.Errorf("更新包 %s 哈希不匹配", name)
		}
	}
	files := make(map[string]string, len(m.Files))
	for name, hash := range m.Files {
		files[name] = strings.ToLower(hash)
	}
	return &Package{
		Info:  PackageInfo{Version: m.Version, OS: m.OS, Arch: m.Arch, Files: files},
		neca:  bytes.Clone(entries["neca"]),
		necat: bytes.Clone(entries["necat"]),
	}, nil
}
