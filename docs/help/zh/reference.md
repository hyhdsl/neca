# 命令参考

## 入口

~~~text
neca [--config-dir DIR] [--lang LANG] [--json] <command>
~~~

- `--config-dir` > `NECA_CONFIG_DIR` > `/etc/neca`
- `--lang` 使用语言包文件名（如 `zh-CN`、`zh-TW`、`en-US`）
- `--json` 输出结构化结果/错误

## 平台命令

~~~bash
neca ss list|show|issue|revoke|renew|import|status|reload
neca op list|show|issue|revoke|renew|import|status|reload
neca wg list|show|issue|revoke|status|reload
~~~

运行态：

~~~bash
neca ss clients [--sync]
neca ss connections [--sync]
neca ss pools [--sync]
neca ss crls
~~~

## CA

~~~bash
neca ca create --out DIR --cn NAME [--days N] [--key-bits B] [--passphrase-file FILE] --yes
neca ca verify --dir DIR
neca ss|op ca adopt
neca ss|op ca status
neca ss|op ca backup --dir DIR
neca ss|op ca restore --file FILE --out DIR
neca ss|op ca crl refresh
neca ss|op ca rotate prepare --new-dir DIR --yes
neca ss|op ca rotate status
neca ss|op ca rotate activate --generation N --yes
neca ss|op ca rotate retire --generation N --yes
neca ss|op ca rotate trust --out DIR
neca ss|op ca rotate deploy [--dry-run] [--no-reload] --yes
neca op ca rotate clients --out DIR
neca ss|op ca rotate crl --generation N
~~~

## 其他

~~~bash
neca backup create --out FILE
neca backup verify --file FILE
neca backup restore --file FILE --out DIR
neca backup restore --file FILE --in-place --yes
neca logs
neca logs convert --file FILE [--color auto|always|never]
neca logs export --file FILE --out FILE
~~~

## 多平台只读

~~~bash
neca ss+op list
neca ss+op+wg list
neca ss+op+wg status
~~~

仅 `list`/`status`；输出带 `platform` 字段/列。

## 退出码

| 码 | 含义 |
|---|---|
| 0 | 成功 |
| 2 | 用法/参数错误 |
| 4 | 执行失败 |

JSON 错误：

~~~json
{"ok":false,"error":{"code":"app.issue_failed","message":"签发失败"}}
~~~

`code` 是语义 ID；稳定表格/JSON 字段名不翻译。

## 限制

- v3 不含 TUI/Web。
- HSM/PKCS#11 未实现。
- CA 轮换为实验性。
- 多平台聚合只读。
- Windows 锁已实现但未做运行时实测。
