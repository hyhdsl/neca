# 部署与日常运维

## 日常检查

~~~bash
neca version
neca cert list
neca web status
docker compose -f /opt/ipsec/docker-compose.neca.yml ps
systemctl is-active neca-reloadd
test -S /run/neca/reload.sock
~~~

关注：

- Web 是否仍为 `readOnly=true`（除非已确认开启写能力）；
- helper 是否健康；
- 证书到期时间与 CRL 条数；
- `/opt/ipsec` 磁盘空间；
- 审计日志是否持续增长；
- broker 是否 active、reload socket 是否存在；
- `downloads` 是否积压。

## Web 日志

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web logs -f web
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web --profile web-write logs -f web-helper
~~~

日志可能包含 CN、路径和错误信息；不要公开粘贴包含密码、Cookie 或私钥的片段。

## 备份

v2.0.0 起使用 `neca backup create` 创建 GPG 公钥加密备份；备份私钥不应放在生产服务器：

~~~bash
neca backup create \
  --gpg-recipient <接收者指纹> \
  --out /root/neca-backup-$(date +%Y%m%d-%H%M%S).tar.gz.gpg
~~~

- 命令需要 root；`--gpg-recipient` 只接受已导入公钥的指纹（16–64 位十六进制），不接受模糊 uid。
- 默认备份 `config`、`pki`、`clients`、`downloads`、`swanctl`、`web-secrets` 等；可用 `--root` 与 `--include` 调整。
- 成功后在归档旁生成 `<归档>.sha256`。若边车写入失败会显示 WARN，但不会删除已生成的加密归档。
- 备份文件至少保留一份在异机；不要把归档、私钥或口令上传到公开仓库、公开网盘或 CI artifact。

在持有私钥的受控管理终端校验（`backup verify` 需要 root，且只读、不恢复文件）：

~~~bash
neca backup verify --archive /root/neca-backup-<时间>.tar.gz.gpg
(cd /root && sha256sum -c neca-backup-<时间>.tar.gz.gpg.sha256)
~~~

- `backup verify` 校验可选 `.sha256`、GPG 解密、gzip/tar、manifest 以及归档路径/符号链接安全；不会写出明文文件。
- 未找到 `.sha256` 时仍执行 GPG/tar/manifest 结构校验；`sha256sum -c` 需要边车存在。
- 验证需要私钥/私钥卡；不要把私钥复制到生产服务器。私钥、口令和恢复材料应存入密码管理器或离线介质。

备份包含 CA 私钥与 Web 会话密钥，必须按最高敏感级别保护：

- 存放在加密磁盘或加密归档；
- 限制 root 读取；
- 不要上传到公开仓库、公开网盘或 CI artifact；
- 定期做恢复演练。

## 恢复

先用 `neca backup restore` 恢复到独立 staging 目录，不直接覆盖生产目录：

~~~bash
neca backup restore \
  --archive /root/neca-backup-<时间>.tar.gz.gpg \
  --out /root/neca-restore-<时间>
~~~

- `backup restore` 需要 root 与私钥/私钥卡；目标目录必须尚不存在，父目录必须已存在。
- 恢复会校验可选 `.sha256`、GPG、gzip/tar、manifest、归档路径与符号链接安全；全部通过后才把 staging 目录原子改名成 `--out`。失败不会留下半成品目标目录。
- 恢复的是加密归档中的文件，不包含 manifest；权限按归档模式恢复，属主为当前 root。
- 若进程被强杀或断电，可能残留权限 0700 的隐藏 `.restore-*` staging 目录；确认后手动清理，避免明文长期滞留。
- 检查 staging 内容、权限与哈希后，停止 Web/helper，再用 staging 目录替换生产数据；不要直接让恢复命令覆盖正在运行的数据目录。
- 以只读模式启动 Web，验证登录、证书列表与下载，再决定是否开启写能力。

## 部署权限检查

升级、迁移或恢复后，在宿主机 root 执行：

~~~bash
NECA_ROOT=/opt/ipsec bash scripts/check-deploy-permissions.sh
~~~

等价入口：`make check-permissions`。脚本检查 CA 私钥、CA 索引、`pki/meta`、
`clients`、`downloads`、配置、Web secrets、导出 CSV 与 `.env` 的权限/属主；
发现世界可读的私钥、p12、元数据或导出文件时退出 1。

## 升级与回滚

固定版本标签，不使用 `latest` 作为生产依赖：

~~~bash
docker pull ghcr.io/hyhdsl/neca:v2.1.0
docker pull ghcr.io/hyhdsl/neca-web:v2.1.0
~~~

升级前备份；升级后验证：

~~~bash
neca version
neca cert list
neca web status
curl -fsS http://127.0.0.1:18080/healthz
~~~

`healthz` 只用于回环健康检查。回滚时恢复旧镜像标签与对应备份，不要混用版本。

## PKI 完整性

可在变更前后记录：

~~~bash
sha256sum /opt/ipsec/pki/ca/index.txt
sha256sum /opt/ipsec/swanctl/x509crl/ca.crl.pem
~~~

在变更前后记录哈希，用于确认操作可解释：

- `index.txt`
- CRL

哈希变化不一定代表故障；签发、吊销、重签都会改变它们。关键是变更可解释、
有审计、有备份。

## Reload broker

v2.1.0 的 helper 通过宿主 `neca-reloadd` 的 Unix socket 触发固定
`docker exec <VPN容器> swanctl --load-creds`，不再持有 Docker socket。检查：

~~~bash
systemctl is-active neca-reloadd
test -S /run/neca/reload.sock
stat -c '%a %U:%G' /run/neca/reload.sock
journalctl -u neca-reloadd -n 50 --no-pager
~~~

socket 应为 `600 root root`。broker 只接受固定命令；不要把它改成任意 Docker 执行器。
若 broker 不可用，helper 的写操作和证书重载应明确失败，不要手工给 helper 加回
`docker.sock`。

## CRL 与 strongSwan

默认 `creds` 模式通过 `swanctl --load-creds` 热加载，不重启 strongSwan。除非
排障明确需要，不要随意重启 `ipsec-vpn` 容器；重启会中断现有连接。

~~~bash
docker exec ipsec-vpn swanctl --list-crls
docker logs ipsec-vpn --since 5m 2>&1 | grep -i crl
~~~

## 清理

~~~bash
neca pki downloads clean --expired
~~~

定期检查 `/opt/ipsec/downloads`。不要删除 `pki`、`clients` 或 `swanctl` 中的
文件来“清理空间”；先确认业务含义。

## 审计

- 证书审计：默认 `/opt/ipsec/pki/audit.log`，从 v1.7 起为版本化 JSONL，包含 `request_id`；不要用旧文本解析器。
- Web 审计：v2.1.0 起由 helper 追加到 `/opt/ipsec/web-audit/web-audit.jsonl`，目录 `0700 root:root`、文件 `0600`；每行 `prevHash`/`hash`，`web-audit.jsonl.head.json` 记录末条，10MB/5 轮转。
- Web 没有读取审计的 API；取证时由 root 复制并校验链。
- 本地链不抵抗宿主 root、root helper/broker、SSH、云控制台或其他宿主软件被攻陷；远程/离线锚点当前未实现。
- 建议：只追加、不手工编辑；定期归档并限制访问；与系统日志/监控一起保留；发生异常时先保存日志再排障。

## 事故处理顺序

1. 停止进一步写操作（`neca web readonly on`，必要时停 Web）；
2. 保存日志、审计、当前 PKI 哈希与备份；
3. 判断是证书、CRL、容器还是权限问题；
4. 在测试环境复现；
5. 恢复服务后补做根因与审计记录。

不要在没有备份时执行 `delete`、`reissue` 或大范围 `downloads clean --all`。
