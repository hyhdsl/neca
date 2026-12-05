// 本文件提供配置文件安全属性检查入口。
package config

// LoadFileSecure 先校验文件属主/权限，再加载配置。
func LoadFileSecure(path string) (*Config, error) {
	if err := CheckFilePermissions(path); err != nil {
		return nil, err
	}
	return LoadFile(path)
}
