// 本文件提供命令的 root 权限前置检查。
package cli

import (
	"fmt"
	"os"

	"github.com/hyhdsl/neca/internal/core"
)

// requireRoot 要求命令以 root 运行；返回 KindPrecondition 错误便于统一退出码。
func requireRoot() error {
	if os.Geteuid() == 0 {
		return nil
	}
	return &core.Error{Kind: core.KindPrecondition, Op: "权限检查", Err: fmt.Errorf("此操作只允许 root 执行")}
}
