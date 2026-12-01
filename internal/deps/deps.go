// 本文件提供 neca CLI 与 necat TUI 共用的 core 依赖构造，避免重复加载配置与引擎。
package deps

import "github.com/hyhdsl/neca/internal/core"

// Deps 是启动一次命令/TUI 所需的 core 组件。
type Deps struct {
	Config  *core.Config
	Store   *core.FileIndexStore
	OpenSSL *core.OpenSSL
	Engine  *core.Engine
}

// New 加载配置并构造共享依赖；配置或 CA 校验失败时返回错误。
func New() (*Deps, error) {
	cfg, err := core.LoadConfig()
	if err != nil {
		return nil, err
	}
	runner := core.NewExecRunner()
	return &Deps{
		Config:  cfg,
		Store:   core.NewFileIndexStore(cfg.IndexFile, cfg.LockFile),
		OpenSSL: core.NewOpenSSL(runner),
		Engine:  core.NewEngine(cfg, runner),
	}, nil
}
