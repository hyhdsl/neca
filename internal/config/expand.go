// 本文件实现配置变量展开。
package config

import (
	"regexp"
	"strings"
)

var (
	reDollar = regexp.MustCompile(`${([A-Za-z_][A-Za-z0-9_]*)}`)
	reBrace  = regexp.MustCompile(`{([A-Za-z_][A-Za-z0-9_]*)}`)
	reVar    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

func (c *Config) expand() error {
	for name, value := range c.Variables {
		if !reVar.MatchString(name) {
			return newError("config.invalid_variable", "variables."+name, "变量名不合法")
		}
		if strings.Contains(value, "{") {
			return newError("config.invalid_variable", "variables."+name, "变量值不支持嵌套")
		}
	}
	for key, value := range c.Paths {
		expanded, err := c.expandString(value)
		if err != nil {
			return err
		}
		c.Paths[key] = expanded
	}
	for i := range c.Exec.Prefix {
		expanded, err := c.expandString(c.Exec.Prefix[i])
		if err != nil {
			return err
		}
		c.Exec.Prefix[i] = expanded
	}
	for name, action := range c.Exec.Actions {
		if err := c.expandAction(&action); err != nil {
			return err
		}
		c.Exec.Actions[name] = action
	}
	for i := range c.Instances {
		if c.Instances[i].Reload != nil {
			if err := c.expandAction(c.Instances[i].Reload); err != nil {
				return err
			}
		}
		if c.Instances[i].Status != nil {
			if err := c.expandAction(c.Instances[i].Status); err != nil {
				return err
			}
		}
	}
	for name, tool := range c.Tools {
		for i := range tool.Argv {
			expanded, err := c.expandString(tool.Argv[i])
			if err != nil {
				return err
			}
			tool.Argv[i] = expanded
		}
		c.Tools[name] = tool
	}
	for name, profile := range c.Profiles {
		for i := range profile.EKU {
			expanded, err := c.expandString(profile.EKU[i])
			if err != nil {
				return err
			}
			profile.EKU[i] = expanded
		}
		for i := range profile.SAN {
			expanded, err := c.expandString(profile.SAN[i])
			if err != nil {
				return err
			}
			profile.SAN[i] = expanded
		}
		c.Profiles[name] = profile
	}
	return nil
}

func (c *Config) expandAction(action *Action) error {
	for i := range action.Argv {
		expanded, err := c.expandString(action.Argv[i])
		if err != nil {
			return err
		}
		action.Argv[i] = expanded
	}
	return nil
}

func (c *Config) expandString(value string) (string, error) {
	for _, re := range []*regexp.Regexp{reDollar, reBrace} {
		var unknown string
		out := re.ReplaceAllStringFunc(value, func(match string) string {
			name := re.FindStringSubmatch(match)[1]
			v, ok := c.Variables[name]
			if !ok {
				unknown = name
				return match
			}
			return v
		})
		if unknown != "" {
			return "", newError("config.unknown_variable", "", "未定义变量 "+unknown)
		}
		value = out
	}
	return value, nil
}
