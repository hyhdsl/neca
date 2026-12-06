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

## WireGuard 重载 helper

WireGuard 的 wg0.conf 含 Address 等 wg-quick 专用字段，不能直接交给 wg syncconf。使用 helper：

~~~bash
cat > /usr/local/sbin/neca-wg-reload <<'EOF'
#!/bin/sh
set -eu
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
wg-quick strip wg0 > "$tmp"
wg syncconf wg0 "$tmp"
EOF
chmod 0755 /usr/local/sbin/neca-wg-reload
~~~

样例 wg.json 的 reload 指向该 helper。

## 写模式

`necah.json` 样板已按发布决定启用 `writeMode`，并只允许 `credential.issue`、`credential.revoke`、`credential.renew`。启用前必须确认 `allowedWriteOperations` 与部署策略一致；不要为了省事放开不存在的操作。helper 仍只接受 root/受信 peer，并继续校验 confirm、Origin/CSRF（Web）和共享写锁。

## 重要

neca **不会**在首次启动时自动生成这些文件。复制、修改、校验路径后再运行：

~~~bash
sudo neca --config-dir /etc/neca ss list
~~~
