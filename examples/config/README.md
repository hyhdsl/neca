# neca 配置样板

这些文件是**泛例**，只用于复制后修改，不是可直接用于生产的配置。

## 放置位置

默认配置目录是 `/etc/neca`：

~~~bash
sudo install -d -m 0700 /etc/neca
sudo install -m 0600 examples/config/neca.json /etc/neca/neca.json
sudo install -m 0600 examples/config/ss.json /etc/neca/ss.json
~~~

只复制实际使用的平台：

| 文件 | 放到 | 适用 |
|---|---|---|
| `neca.json` | `/etc/neca/neca.json` | 所有安装 |
| `ss.json` | `/etc/neca/ss.json` | strongSwan |
| `op.json` | `/etc/neca/op.json` | OpenVPN |
| `wg.json` | `/etc/neca/wg.json` | WireGuard |

也可以用 `--config-dir` 或 `NECA_CONFIG_DIR` 指定其他目录；目录 0700、文件 0600。

## 使用前必须修改

- 所有 `/etc/...`、`/var/...` 路径按实际部署替换；
- 示例里的 `vpn.example`、`client.example`、`203.0.113.10` 是占位值；
- 不需要的 `exec` / `paths` 可选键删除；
- `caPassphraseFile`、`clientCABundleFile`、`trustBundleFile`、`trustCRLDir` 等只在对应功能启用时保留；
- `variables` 中的变量名只能由字母/数字/下划线组成，值不能嵌套；
- 不要把真实口令、私钥或生产主机信息写进样板文件。

## 重要

neca **不会**在首次启动时自动生成这些文件。复制、修改、校验路径后再运行：

~~~bash
sudo neca --config-dir /etc/neca ss list
~~~
