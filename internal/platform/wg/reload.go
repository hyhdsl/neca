// 本文件实现 WireGuard 配置热加载。
package wg

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hyhdsl/neca/internal/runner"
)

func (d *Driver) Reload(ctx context.Context) error {
	if action, ok := d.cfg.Exec.Actions["reload"]; ok {
		cmd := runner.Command{Argv: action.Argv, Host: action.Host}
		if action.Timeout != "" {
			if parsed, err := time.ParseDuration(action.Timeout); err == nil {
				cmd.Timeout = parsed
			}
		}
		if _, err := d.run.Run(ctx, cmd); err != nil {
			return fmt.Errorf("wg.reload: %w", err)
		}
		return nil
	}
	iface := d.interfaceName()
	res, err := d.run.Run(ctx, runner.Command{Argv: []string{"wg-quick", "strip", iface}})
	if err != nil {
		return fmt.Errorf("wg.reload strip: %w", err)
	}
	stripped := res.Stdout
	if strings.TrimSpace(stripped) == "" {
		return fmt.Errorf("wg.reload strip: 输出为空")
	}
	if _, err := d.run.Run(ctx, runner.Command{Argv: []string{"wg", "syncconf", iface, "/dev/stdin"}, Stdin: stripped}); err != nil {
		return fmt.Errorf("wg.reload syncconf: %w", err)
	}
	return nil
}
