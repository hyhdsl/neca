# 快速开始

以下示例使用通用路径；实际路径以平台配置为准。

## 1. 准备配置

~~~bash
sudo install -d -m 0700 /etc/neca
sudo install -m 0600 neca.json /etc/neca/neca.json
sudo install -m 0600 ss.json /etc/neca/ss.json
~~~

最小全局配置：

~~~json
{
  "schemaVersion": 1,
  "storePath": "/var/lib/neca/neca.db",
  "audit": { "file": "/var/log/neca/audit.jsonl" },
  "language": "zh-CN"
}
~~~

平台配置见 [配置](config.md)。

## 2. 采用现有 CA

如果平台已有 CA：

~~~bash
neca ss ca adopt
neca ss ca status
~~~

`ca adopt` 只读采用，不复制私钥。

## 3. 签发与查看

~~~bash
neca ss issue alice --profile client
neca ss list
neca ss show alice
~~~

服务端证书：

~~~bash
neca ss issue gateway --server
~~~

## 4. 吊销与续期

~~~bash
neca ss revoke alice --reason keyCompromise
neca ss renew alice --profile client
~~~

## 5. 备份

~~~bash
neca backup create --out /secure/neca-backup.tar.gz
neca backup verify --file /secure/neca-backup.tar.gz
~~~

完整操作见 [凭据管理](credentials.md) 与 [备份与恢复](backup.md)。
