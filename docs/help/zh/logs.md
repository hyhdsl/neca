# 审计日志

## 审计文件

全局配置 `audit.file` 指向 JSONL 文件，目录 0700、文件 0600。每条事件包含 service/event/outcome/platform/credential/source/detail 等字段。

~~~json
{
  "audit": {
    "file": "/var/log/neca/audit.jsonl",
    "maxBytes": 10485760,
    "keep": 5,
    "maxAgeDays": 90,
    "maxTotalBytes": 104857600
  }
}
~~~

轮转文件为 `audit.jsonl.1` 等；保留策略只清理轮转文件，当前文件不自动删除。

## 阅读

~~~bash
neca logs
neca logs --tail 100
neca logs convert --file /var/log/neca/audit.jsonl --color never
neca logs export --file /var/log/neca/audit.jsonl --out /secure/audit.log
~~~

- `logs` 默认回放最近 50 条后持续输出；
- `convert` 一次性转换；
- `export` 原子导出 `.log`；
- 审计读取不要求 CA 操作权限。

## 事件

常见事件：

- `cert.issue` / `cert.revoke`
- `ca.adopt` / `ca.status` / `ca.backup`
- `ca.rotate.*`
- `reload`

审计写入失败当前不会回滚业务操作；对审计完整性要求高的环境应监控日志写入错误/磁盘空间。

## 边界

- 审计字段是机器契约，不翻译；
- 不记录私钥、口令或完整凭据；
- 审计文件权限必须受控；
- 跨进程审计写入/轮转已加文件锁；锁竞争会等待，不丢事件。
