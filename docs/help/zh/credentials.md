# 凭据管理

## 平台与命令

~~~bash
neca <ss|op|wg> list
neca <ss|op|wg> show NAME
neca <ss|op|wg> issue NAME [--profile P] [--days N] [--server]
neca <ss|op|wg> revoke NAME [--reason R]
neca <ss|op|wg> renew NAME [--profile P]
~~~

平台只来自命令路径；不支持 `--platform`。

## 签发

~~~bash
neca ss issue alice --profile client
neca ss issue gateway --server
neca op issue bob --profile client
neca wg issue carol
~~~

- strongSwan 生成证书/私钥；服务端证书使用 `--server` 与 `profiles.server.san`。
- OpenVPN 生成证书/私钥与每个实例的 `.ovpn`。
- WireGuard 生成 peer 密钥与客户端 `.conf`，只管理标记块。
- 默认使用 active CA 代；`--ca-generation N` 指定代。

## 查看

~~~bash
neca ss list
neca ss show alice
~~~

文本输出使用稳定表头；`--json` 输出结构化结果。凭据状态：

- `active`
- `revoked`
- `expired`

## 吊销与续期

~~~bash
neca ss revoke alice --reason keyCompromise
neca ss renew alice --profile client
~~~

`renew` 先签发新证书，成功后再吊销旧证书；旧证书吊销失败会返回错误，不会静默成功。

## 外部导入（仅 strongSwan）

~~~bash
neca ss import --cert ext.crt --key ext.key --name ext
neca ss import --p12 ext.p12 --password-file pass.txt --name extp12
~~~

- 私钥文件要求 0600；
- p12 口令文件 0600；
- 导入凭据不能通过 neca 续期/吊销，需原平台处理。
- Web 面板不提供证书导入；请使用 CLI。
- 除非必须保留外部生命周期，否则更推荐吊销旧凭据后由 nEca 重新签发，以便续期、吊销和审计统一由 nEca 管理。

## 运行态

~~~bash
neca ss clients --sync
neca ss connections --sync
neca ss pools --sync
neca ss crls
~~~

`--sync` 从平台命令刷新 SQLite 快照；不配置运行态命令时，仍可查看历史快照。

## 多平台只读聚合

~~~bash
neca ss+op list
neca ss+op+wg list
neca ss+op+wg status
~~~

- `+` 分隔平台，禁止 `&`；
- 仅 `list` / `status`；
- 输出带 `PLATFORM` 列/JSON `platform` 字段；
- 不提供跨平台写操作。
