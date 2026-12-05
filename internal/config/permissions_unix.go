//go:build !windows

// 本文件实现 Unix 下的配置文件属主/权限检查。
package config

import (
	"os"
	"syscall"
)

// CheckFilePermissions 要求配置文件仅属主可读写（0600），root 运行时还要求属主为 root。
func CheckFilePermissions(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return newError("config.insecure_permissions", path, "配置文件必须仅属主可读写（0600）")
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && os.Geteuid() == 0 && st.Uid != 0 {
		return newError("config.insecure_owner", path, "配置文件必须属于 root")
	}
	return nil
}
