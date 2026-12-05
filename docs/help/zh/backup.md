# 备份与恢复

## 完整备份

~~~bash
neca backup create --out /secure/neca-backup.tar.gz
neca backup verify --file /secure/neca-backup.tar.gz
~~~

备份包含配置、CA 文件、SQLite 与审计；目标文件 0600。先备份 CA/索引/CRL，再执行生产写操作。

## staged 恢复

恢复到空目录，人工核对后再切换：

~~~bash
neca backup restore --file /secure/neca-backup.tar.gz --out /secure/restore
~~~

- 目标目录必须为空；
- 不自动覆盖运行配置；
- 核对 `restore-map.json` 与文件权限后再部署。

## in-place 恢复

~~~bash
neca backup restore --file /secure/neca-backup.tar.gz --in-place --yes
~~~

- 会先创建恢复前快照；
- 会关闭/重开 SQLite；
- 只用于配置损坏或明确需要回滚的场景；
- 执行前必须有可用备份，并确认服务可停机。

## 边界

- 备份包含 CA 私钥，必须放在受控位置（目录 0700、文件 0600）。
- 不要把备份提交到 Git 或公开位置。
- 恢复不替代 CA 轮换/客户端分发。
