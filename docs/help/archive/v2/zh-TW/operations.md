# 部署與日常維運

## 日常檢查

~~~bash
neca version
neca cert list
neca web status
docker compose -f /opt/ipsec/docker-compose.neca.yml ps
systemctl is-active neca-reloadd
test -S /run/neca/reload.sock
~~~

關注：

- Web 是否仍為 `readOnly=true`（除非已確認開啟寫入能力）；
- helper 是否健康；
- 憑證到期時間與 CRL 條目數；
- `/opt/ipsec` 磁碟空間；
- 稽核日誌是否持續成長；
- broker 是否 active、reload socket 是否存在；
- `downloads` 是否積壓。

## Web 日誌

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web logs -f web
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web --profile web-write logs -f web-helper
~~~

日誌可能包含 CN、路徑和錯誤資訊；不要公開貼出含密碼、Cookie 或私鑰的片段。

## 備份

v2.0.0 起使用 `neca backup create` 建立 GPG 公鑰加密備份；備份私鑰不應放在正式伺服器：

~~~bash
neca backup create \
  --gpg-recipient <接收者指紋> \
  --out /root/neca-backup-$(date +%Y%m%d-%H%M%S).tar.gz.gpg
~~~

- 指令需要 root；`--gpg-recipient` 只接受已匯入公鑰的指紋（16–64 位十六進位），不接受模糊 uid。
- 預設備份 `config`、`pki`、`clients`、`downloads`、`swanctl`、`web-secrets` 等；可用 `--root` 與 `--include` 調整。
- 成功後會在封存檔旁產生 `<封存檔>.sha256`。若 sidecar 寫入失敗會顯示 WARN，但不會刪除已產生的加密封存檔。
- 備份檔至少保留一份在異機；不要把封存檔、私鑰或口令上傳到公開儲存庫、公開網路磁碟或 CI artifact。

在持有私鑰的受控管理終端校驗（`backup verify` 需要 root，且唯讀、不還原檔案）：

~~~bash
neca backup verify --archive /root/neca-backup-<時間>.tar.gz.gpg
(cd /root && sha256sum -c neca-backup-<時間>.tar.gz.gpg.sha256)
~~~

- `backup verify` 校驗可選 `.sha256`、GPG 解密、gzip/tar、manifest 以及封存路徑／符號連結安全；不會寫出明文檔。
- 未找到 `.sha256` 時仍執行 GPG/tar/manifest 結構校驗；`sha256sum -c` 需要 sidecar 存在。
- 驗證需要私鑰／智慧卡；不要把私鑰複製到正式伺服器。私鑰、口令和恢復材料應存入密碼管理器或離線媒介。

備份包含 CA 私鑰與 Web 工作階段金鑰，必須依最高敏感層級保護：

- 存放在加密磁碟或加密封存檔；
- 限制 root 讀取；
- 不要上傳到公開儲存庫、公開網路磁碟或 CI artifact；
- 定期進行還原演練。

## 還原

先以 `neca backup restore` 還原到獨立 staging 目錄，不直接覆蓋正式目錄：

~~~bash
neca backup restore \
  --archive /root/neca-backup-<時間>.tar.gz.gpg \
  --out /root/neca-restore-<時間>
~~~

- `backup restore` 需要 root 與私鑰／智慧卡；目標目錄必須尚不存在，父目錄必須已存在。
- 還原會校驗可選 `.sha256`、GPG、gzip/tar、manifest、封存路徑與符號連結安全；全部通過後才把 staging 目錄原子改名成 `--out`。失敗不會留下半成品目標目錄。
- 還原的是加密封存檔中的檔案，不含 manifest；權限依封存模式還原，屬主為目前 root。
- 若程序被強制終止或斷電，可能殘留權限 0700 的隱藏 `.restore-*` staging 目錄；確認後手動清理，避免明文長期滯留。
- 檢查 staging 內容、權限與雜湊後，停止 Web/helper，再用 staging 目錄替換正式資料；不要直接讓還原指令覆蓋執行中的資料目錄。
- 以唯讀模式啟動 Web，驗證登入、憑證清單與下載，再決定是否開啟寫入能力。

## 部署權限檢查

升級、遷移或還原後，在主機 root 執行：

~~~bash
NECA_ROOT=/opt/ipsec bash scripts/check-deploy-permissions.sh
~~~

等價入口：`make check-permissions`。指令碼檢查 CA 私鑰、CA 索引、`pki/meta`、
`clients`、`downloads`、設定、Web secrets、匯出 CSV 與 `.env` 的權限／屬主；
發現世界可讀的私鑰、p12、中繼資料或匯出檔時會以 1 結束。

## 升級與回滾

固定版本標籤，不要以 `latest` 作為正式環境相依：

~~~bash
docker pull ghcr.io/hyhdsl/neca:v2.2.1
docker pull ghcr.io/hyhdsl/neca-web:v2.2.1
~~~

升級前備份；升級後驗證：

~~~bash
neca version
neca cert list
neca web status
curl -fsS http://127.0.0.1:18080/healthz
~~~

`healthz` 只用於回送健康檢查。回滾時還原舊映像標籤與對應備份，不要混用版本。

## PKI 完整性

可在變更前後記錄：

~~~bash
sha256sum /opt/ipsec/pki/ca/index.txt
sha256sum /opt/ipsec/swanctl/x509crl/ca.crl.pem
~~~

在變更前後記錄雜湊，用於確認操作可解釋：

- `index.txt`
- CRL

雜湊變化不一定代表故障；簽發、撤銷、重新簽發都會改變它們。關鍵是變更可解釋、
有稽核、有備份。

## Reload broker

v2.1.0 的 helper 透過宿主 `neca-reloadd` 的 Unix socket 觸發固定
`docker exec <VPN容器> swanctl --load-creds`，不再持有 Docker socket。檢查：

~~~bash
systemctl is-active neca-reloadd
test -S /run/neca/reload.sock
stat -c '%a %U:%G' /run/neca/reload.sock
journalctl -u neca-reloadd -n 50 --no-pager
~~~

socket 應為 `600 root root`。broker 只接受固定指令；不要把它改成任意 Docker 執行器。
若 broker 無法使用，helper 的寫入操作與憑證重新載入應明確失敗，不要手動給 helper 加回
`docker.sock`。

## CRL 與 strongSwan

預設 `creds` 模式透過 `swanctl --load-creds` 熱重載，不重新啟動 strongSwan。除非
排障明確需要，不要隨意重新啟動 `ipsec-vpn` 容器；重新啟動會中斷現有連線。

~~~bash
docker exec ipsec-vpn swanctl --list-crls
docker logs ipsec-vpn --since 5m 2>&1 | grep -i crl
~~~

## 清理

~~~bash
neca pki downloads clean --expired
~~~

定期檢查 `/opt/ipsec/downloads`。不要刪除 `pki`、`clients` 或 `swanctl` 中的
檔案來「清理空間」；先確認業務含義。

## 稽核

- 憑證稽核：預設 `/opt/ipsec/pki/audit.log`，自 v1.7 起為版本化 JSONL，包含 `request_id`；不要用舊文字解析器。
- Web 稽核：v2.1.0 起由 helper 附加到 `/opt/ipsec/web-audit/web-audit.jsonl`，目錄 `0700 root:root`、檔案 `0600`；每行 `prevHash`/`hash`，`web-audit.jsonl.head.json` 記錄末筆，10MB/5 輪替。
- Web 沒有讀取稽核的 API；取證時由 root 複製並校驗鏈。
- 本機鏈不抵抗宿主 root、root helper/broker、SSH、雲端主控台或其他宿主軟體被入侵；遠端／離線錨點目前未實作。
- 建議：只附加、不手動編輯；定期封存並限制存取；與系統日誌／監控一起保留；發生異常時先保存日誌再排障。

## 事故處理順序

1. 停止進一步寫入操作（`neca web readonly on`，必要時停 Web）；
2. 保存日誌、稽核、目前 PKI 雜湊與備份；
3. 判斷是憑證、CRL、容器還是權限問題；
4. 在測試環境重現；
5. 恢復服務後補做根因與稽核記錄。

不要在沒有備份時執行 `delete`、`reissue` 或大範圍 `downloads clean --all`。