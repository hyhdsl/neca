//go:build windows

// 本文件在 Windows 下跳过属主/权限检查（部署目标为 Linux）。
package config

// CheckFilePermissions 在 Windows 下不做校验。
func CheckFilePermissions(path string) error { return nil }
