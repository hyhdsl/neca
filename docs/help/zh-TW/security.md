# 🛡️ 安全、權限與備份

## 資產分級

| 資產 | 敏感等級 | 要求 |
|---|---|---|
| `pki/ca.key` | 最高 | `0600 root:root`；不進入 Web 容器、不備份到公開位置 |
| 用戶端私鑰 / p12 | 高 | 僅授權使用者可取；下載套件有 TTL |
| `web-secrets/session.key` | 高 | 可偽造工作階段，請視同金鑰管理 |
| `web-secrets/password.hash` | 高 | 只存 bcrypt 雜湊，不存明文 |
| `pki/ca/index.txt`、CRL | 中 | 完整性重要；CRL 可公開 |
| 稽核日誌 | 高 | 只附加，限制讀取，保留足夠時間 |

## 目錄與權限

啟用 Web 時的典型權限：

~~~text
/opt/ipsec/config/neca.json       root:neca-web 0640
/opt/ipsec/pki/ca/                root:neca-web 2755 (setgid)
  index.txt                       root:neca-web 0640
/opt/ipsec/clients/               root:neca-web 2750 (setgid)
/opt/ipsec/pki/meta/              root:neca-web 2750 (setgid)
  *.env                           root:neca-web 0640
/opt/ipsec/downloads/             root:neca-web 2750 (setgid)
/opt/ipsec/exports/               root:root     0700
  *.csv                           root:root     0600
/opt/ipsec/web-secrets/           root:neca-web 0710
  session.key                     root:neca-web 0640
  password.hash                   root:neca-web 0640
/opt/ipsec/web-audit/             root:root     0700
  web-audit.jsonl                 root:root     0600
  web-audit.jsonl.head.json       root:root     0600
/run/neca/web-helper.sock         root:neca-web 0660
/run/neca/reload.sock             root:root     0600
~~~

v2.1.0 起 Web 稽核由 root helper 附加到 `/opt/ipsec/web-audit/web-audit.jsonl`，逐行 `prevHash`/`hash` 鏈並由 `web-audit.jsonl.head.json` 記錄末筆；目錄 `0700 root:root`、檔案 `0600`，Web 程序不能寫入稽核目錄。helper 啟動與寫入時校驗鏈，10MB/5 輪替；舊 `web-audit.log` 改名為 legacy。necap 與憑證稽核仍為 v1.7 起的版本化 JSONL，necap 檔案位於 `/opt/ipsec/necap/necap-audit.jsonl`。

Web 程序固定 UID/GID 10001，非 root。CLI 以 root 執行 CA 操作，lite 容器仍掛載
`docker.sock`，等同宿主 root，必須限制誰能執行 `neca`。v2.1.0 helper 不掛載
Docker socket；憑證重新載入經宿主 `neca-reloadd` 的固定 `load-creds` 介面執行。

`pki/ca` 使用 setgid 與 `neca-web` 群組：CLI 原子重寫 `index.txt` 時，新檔案仍繼承
該群組；否則 Web 會回報 `讀取索引: ... permission denied`。

## Web 的邊界

- Web 容器唯讀掛載必要檔案；不整體掛載 `/opt/ipsec/pki`。
- 不掛載 `ca.key`、用戶端私鑰、`docker.sock`。
- 寫入操作交給 root helper；helper 只接受允許清單操作，並透過宿主 broker 觸發固定 reload。
- helper 不持有 Docker 控制權；broker socket 只接受允許的 UID。
- Web 不能寫入稽核目錄；Web 稽核由 helper 附加。
- 本機稽核鏈只用於偵測非 root 竄改與啟動損壞；不抵抗宿主 root、root helper/broker、SSH、雲端主控台或其他宿主軟體被入侵。目前未實作遠端／離線稽核錨點。
- Web 側 `readOnly` 與 helper 側 `readOnly` 雙重檢查。
- UI 隱藏按鈕不是安全邊界；伺服器端必須拒絕。
- 應用程式始終只監聽 `127.0.0.1`（程式碼強制），不發布連接埠；不允許直接監聽 `0.0.0.0`。

## 網路存取

Web 預設只監聽回送位址。建議先連線 VPN，再從 VPN 內經穩定網域名稱存取面板。公網或一般
內網存取屬於受支援但非建議的部署方式，必須由部署者在同一主機以 TLS 反向代理轉送到
回送連接埠，並自行承擔 TLS、存取控制、限流與稽核責任。

- 應用程式本身始終只綁定回送位址，不允許直接監聽 `0.0.0.0`。
- 反向代理必須限制來源、校驗代理共享金鑰與用戶端 CN，並防止偽造標頭。
- 不要引入 Tailscale/WireGuard 等第三方 VPN 用戶端作為本專案的前提。

## 工作階段與金鑰輪替

- 閒置逾時預設 30m；絕對上限 24h。
- 修改 `readOnly` / `idleTimeout` 後送出 SIGHUP（`docker kill --signal=HUP neca-web`）；`web.listen`/`adminCNs`/passkey 仍需重新啟動。
- Passkey 已作為 necap 第二因素實作；公網 HTTPS 入口需要設定相符的 RP ID/Origin 並重新註冊，localhost 入口的舊 Passkey 不能重複使用。
- 輪替 `session.key` 會使現有工作階段失效；在維護視窗執行。
- 管理員密碼透過 `neca web hash-password` 產生雜湊，不要寫進 `neca.env`。
- 若部署流程產生了初始密碼檔，它只應短期存在；首次登入後刪除或轉移到密碼管理器。

## 回收站與安全刪除（已實作）

- Web 刪除只把已撤銷憑證**移入回收站**，實體清理只能由背景確認。
- 回收站預設不限時保存；保留期可由使用者設定；復原已撤銷憑證不會自動取消撤銷狀態。
- 背景 purge 需要二次確認。
- **不承諾安全抹除**：SSD、檔案系統快照、備份和物件儲存副本可能保留資料；回收站只用於隔離與防誤刪。

## 高風險設定（已實作）

- 高風險安全設定預設只允許在背景修改；Web 設定頁僅唯讀顯示。
- 即使背景開啟 Web 修改開關，前後台修改高風險設定也需要 Y/N 二次確認、重新驗證、CSRF 與稽核。
- 建議 `adminCNs`、passkey 與 helper 相關設定永遠保持背景-only。

## 備份安全

備份包含 CA 私鑰，必須：

- 使用 GPG 等工具加密後再落盤；
- 口令存入密碼管理器，不寫入指令、Git 或一般文件；
- 限制 root 讀取；
- 與正式主機分離保存；
- 定期驗證可還原；
- 不進入公開儲存庫、公開物件儲存或 CI artifact。

最小驗證：先解密到暫存目錄並檢查 `pki/ca/index.txt`、設定與 Web 金鑰可讀，
再清理暫存目錄；不要只檢查「檔案存在」。

## 稽核與監控

- 關注 `audit.log` 中的 issue/revoke/reissue/delete 與失敗記錄。
- 關注 Web 登入失敗、CSRF 拒絕、helper 不可用和唯讀切換。
- 記錄部署前後 `index.txt` / CRL 雜湊，便於解釋變化。
- 不記錄密碼、Cookie、私鑰內容。

## 供應鏈與授權

- 固定映像版本；正式環境不要用 `latest`。
- 只從官方儲存庫／GHCR 拉取；使用 [GPG 驗證](gpg.md) 核對 checksums 與簽章指紋。
- 專案以 **AGPL-3.0-only** 發布；散布或網路服務須履行原始碼公開義務。
- 程式碼與文件含 AI 輔助生成內容；使用前自行審查。

## 上線前檢查清單

- [ ] `ca.key` 仍為 `0600 root:root`
- [ ] Web 未掛載 `ca.key` / 用戶端私鑰 / `docker.sock`
- [ ] Web 只監聽回送位址（未直接監聽 `0.0.0.0`）；如需外部存取已設定 TLS 反向代理與存取控制
- [ ] `readOnly=true` 或已明確開啟寫入能力
- [ ] helper socket 僅 `root:neca-web` 可存取
- [ ] broker socket 為 `0600 root:root`，`neca-reloadd` 為 active
- [ ] Web 未掛載稽核目錄；`web-audit/` 為 `0700 root:root`
- [ ] 初始密碼檔已處理
- [ ] 備份與還原演練完成
- [ ] 稽核日誌與監控已納入
- [ ] 版本標籤固定，回滾映像可用
- [ ] `scripts/check-deploy-permissions.sh` 通過（或 `make check-permissions`）