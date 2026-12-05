# 故障排查

## 配置

- `config.insecure_permissions`：配置必须 0600。
- `config.insecure_owner`：root 运行时配置必须属于 root。
- `config.invalid_json`：JSON 语法/未知字段；使用 `python3 -m json.tool` 检查。
- 平台未配置：确认 `ss.json/op.json/wg.json` 位于配置目录。

## CA

- `ca.missing_file` / `ca.invalid_key`：检查 CA 证书、私钥路径与权限。
- `ca.insecure_key_permissions`：私钥 0600。
- `ca.expired`：CA 证书过期；不要继续签发。
- 口令 CA：确认 `caPassphraseFile` 0600，且 OpenSSL 可读取。
- 轮换：激活要求新代 CRL；退役要求该代无活动凭据。

## 签发/吊销

- `platform.path_missing`：平台配置缺路径。
- `platform.layout_unsupported`：layout 不支持。
- `platform.reload_missing`：配置缺 reload 动作。
- OpenSSL 失败：确认 `openssl` 在 PATH、CA 配置/index/serial/crlnumber 可读写。
- 锁冲突：另一个 neca 进程正在写同一 CA/平台；等待或排查残留进程。

## SQLite

- `database is locked`：并发写冲突；确认没有多个长事务，必要时重试。
- 元数据异常：先用 `backup verify` 检查备份，再做 staged restore。

## OpenVPN

- `.ovpn` 缺 CA：检查 `clientCABundleFile` 或 `caCert`。
- 双 CA 客户端：确认 bundle 包含旧+新证书。
- 单 `crl-verify`：多代 CRL 需部署方确认消费方式。

## 帮助

- 命令参考：[reference.md](reference.md)
- CA：[ca.md](ca.md)
- 配置：[config.md](config.md)
