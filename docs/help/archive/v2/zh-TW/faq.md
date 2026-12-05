# 常見問題

## neca 是 VPN 伺服器嗎？

不是。neca 管理 strongSwan IKEv2 的使用者憑證與用戶端套件，不包含 VPN 伺服器本身。
strongSwan 的部署、防火牆和 IKEv2 設定不在本專案範圍內。

## lite 和 neca-web 一定要一起安裝嗎？

不必。lite 是預設形態；neca-web 是選用面板套件。需要 Web 時再拉取同版本映像；
不啟用 Web 不影響 CLI。

## Web 預設可以寫入嗎？

不行。`readOnly=true` 是預設值。需要 helper 健康並明確執行 `neca web readonly off`，
再送出 SIGHUP（`docker kill --signal=HUP neca-web`），才會開放 issue/revoke/unrevoke/reissue。

## Web 可以刪除憑證嗎？

不行。刪除只在 CLI 中提供，且需要 `--yes`；已撤銷憑證還需要 `--purge-revoked`。
這是刻意的風險控制。

## 為什麼 Web 連接埠是 18080？

程式碼預設監聽 `127.0.0.1:18080`；以 `neca.json` 的 `web.listen` 為準。若連接埠被占用，
可改為其他回送連接埠，並重新啟動 `neca-web`。

## Web 可以直接暴露公網嗎？

不支援把應用程式直接暴露到公網。Web 預設只監聽回送位址，應用程式本身始終只綁定回送位址，不允許直接監聽 `0.0.0.0`。建議先連線 VPN，再從 VPN 內經穩定網域名稱存取；公網或一般內網存取屬於受支援但非建議的部署方式，必須由部署者在同一主機以 TLS 反向代理轉送到回送連接埠，並自行承擔 TLS、存取控制、限流與稽核責任。

## 支援多使用者／RBAC 嗎？

目前是單一管理員模型，不支援多使用者、角色或依憑證歸屬授權。多使用者是後續階段。

## 支援 Passkey 嗎？

支援。v1.7 起 Passkey 已作為 necap 第二因素實作，密碼仍是第一因素並保留回退。
公網 HTTPS 入口需要設定相符的 RP ID/Origin 並重新註冊；localhost 入口的舊 Passkey
不能重複使用。

## 為什麼不用 SQLite？

M6 的唯讀查詢和簽章 Cookie 工作階段不需要資料庫；索引仍是 `index.txt`。SQLite 留到
有明確並行／多使用者需求時再評估。

## 資料在哪裡？

主要在 `/opt/ipsec`：

- `pki/`：CA、索引、meta、稽核；
- `clients/`：用戶端憑證套件；
- `swanctl/x509crl/`：CRL；
- `downloads/`：臨時 zip；
- `web-secrets/`：Web 工作階段金鑰與密碼雜湊。

## 升級會遺失憑證嗎？

不會，前提是保留 `/opt/ipsec` 資料並正確掛載。升級前仍應備份。不要執行刪除
資料目錄的指令，也不要在 lite/neca-web 之間混用不相容版本。

## 如何備份？

使用 `neca backup create` 產生 GPG 公鑰加密備份（需要 root；私鑰不應放在正式伺服器）：

~~~bash
neca backup create --gpg-recipient <接收者指紋> \
  --out /root/neca-backup-$(date +%Y%m%d-%H%M%S).tar.gz.gpg
~~~

指令預設包含 `config`、`pki`、`clients`、`downloads`、`swanctl`、`web-secrets` 等，成功後產生 `.sha256` sidecar。完整校驗與還原說明請見 [部署與日常維運](operations.md#備份)。

## 舊 bash 指令碼還能用嗎？

保留在 `legacy/`，用於回退、影子測試和歷史參考。新部署應使用 neca；舊指令碼的
遷移與回滾說明見儲存庫 legacy/ 目錄與 v0.5.0 遷移表（內部檔案，不隨儲存庫發布）。

## 如何參與貢獻？

請先透過 Issue 說明問題或變更範圍；提交 PR 前請閱讀開發政策與 AGPL 要求。維護者會
依範圍、測試與授權條款影響決定是否合併。

## 授權條款是什麼？

**AGPL-3.0-only**。允許商業使用，但散布、修改或透過網路提供服務時須履行原始碼
公開與授權條款保留義務。詳見 [LICENSE](https://github.com/hyhdsl/neca/blob/main/LICENSE)。

## 文件和程式碼是 AI 生成的嗎？

程式碼、測試與文件有 AI 程式設計助理參與；可能存在錯誤。使用前請審查、測試並自行
承擔風險。專案在 README 與 NOTICE 中有完整揭露。