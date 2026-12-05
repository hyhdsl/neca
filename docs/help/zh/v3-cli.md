# v3 CLI 总览

本页保留旧入口；v3 文档已按主题拆分。

## 入口

- [快速开始](quickstart.md)
- [安装](install.md)
- [配置](config.md)
- [凭据管理](credentials.md)
- [CA 操作](ca.md)
- [备份与恢复](backup.md)
- [审计日志](logs.md)
- [命令参考](reference.md)
- [故障排查](troubleshooting.md)
- [开发](development.md)

## 最常用

~~~bash
neca ss ca adopt
neca ss ca status
neca ss issue alice --profile client
neca ss list
neca ss revoke alice --reason keyCompromise
neca ss+op+wg list
~~~

v3 是 CLI-only；不含 TUI/Web。完整规则以各主题页为准。
