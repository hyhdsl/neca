# 🖥️ Web 面板

> **維護狀態（2026-12-04）**：Web 面板自下一次穩定版起功能凍結／維護暫停；僅保留安全與必要相容修復，不再新增 Web 功能。開發重點為 necat TUI 與 neca 核心，待其完備後再評估 Web。

## 定位

Web 面板是選用元件，預設**唯讀**，用於檢視憑證、驗證 p12、檢視下載與管理工作階段。
它不取代 strongSwan，預設只監聽回送位址，不直接對公網提供服務。

| 元件 | 角色 | 權限 |
|---|---|---|
| `necad` | Web 伺服器 | 非 root；唯讀掛載設定、索引、meta、clients、downloads |
| `web-helper` | 寫入操作與稽核代理 | root；白名單操作、Web 稽核附加；不持有 Docker socket |
| lite CLI | 管理指令 | root；`neca web ...` |

Web 容器沒有 `ca.key`、用戶端私鑰或 `docker.sock`；helper 掛載 PKI／用戶端資產和 helper/reload socket，但不掛載 `docker.sock`；憑證重新載入由主機 broker 執行。

## 啟用唯讀 Web

### 1. 設定

在 `/opt/ipsec/config/neca.json` 中：

~~~json
{
  "schemaVersion": 2,
  "web": {
    "enabled": true,
    "listen": "127.0.0.1:18080",
    "readOnly": true,
    "idleTimeout": "30m",
    "adminCNs": [],
    "passkey": { "enabled": false, "rpId": "", "rpName": "neca Admin" }
  }
}
~~~

- `idleTimeout` 允許 5m–24h；絕對工作階段上限固定 24h。
- `readOnly` 預設 true。
- `adminCNs` 僅在反向代理 mTLS 情境使用。

### 2. 初始化 secrets

~~~bash
cd /opt/ipsec
NECA_IMAGE=ghcr.io/hyhdsl/neca:v2.2.1 ./init-web-secrets.sh
~~~

指令碼會以互動方式讀取管理員密碼並建立 `web-secrets/`、`session.key`、
`password.hash`，以及 root-only 的 `web-audit/` 目錄，並確保 `neca-web` 群組
GID=10001。v2.1.0 不再建立 `web-audit.log`，稽核 JSONL 由 helper 建立。密碼不回顯，
也不寫入 `neca.env`；請保存到密碼管理員。若部署流程另外產生了初始密碼檔案，
首次登入後刪除它。

### 3. 安裝主機 reload broker（v2.1.0 起）

v2.1.0 的 helper 不再直接存取 Docker socket；憑證重新載入透過主機 `neca-reloadd` 的固定
`load-creds` 介面執行。在發布資產目錄以 root 安裝：

~~~bash
sudo ./install-neca-reloadd.sh --container <VPN容器名> \\
  --binary ./neca-reloadd-linux-amd64 --start
systemctl is-active neca-reloadd
test -S /run/neca/reload.sock
stat -c '%a %U:%G' /run/neca/reload.sock
~~~

預期 socket 為 `600 root root`。broker 只執行固定的 `load-creds`；不要擴充為任意
Docker 指令。具體升級順序見 [安裝、升級與復原](install.md#c1-升級)。

### 4. 啟動

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web up -d web
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web logs -f web
~~~

### 5. 存取

Web 預設只監聽回送位址。建議先連上 VPN，再從 VPN 內經穩定網域名稱存取面板；也可以使用系統原生 OpenSSH 本機轉送：

~~~bash
ssh -L 18080:127.0.0.1:18080 root@<SERVER>
# 瀏覽器開啟 http://127.0.0.1:18080
~~~

公網或一般內網存取屬於受支援但非建議的部署方式，必須由部署者於同一主機以 TLS 反向代理轉送到回送連接埠，並自行承擔 TLS、存取控制、限流與稽核責任。應用程式本身始終只綁定回送位址，不允許直接監聽 `0.0.0.0`；反向代理見下一節。

## 登入與工作階段

- 管理員密碼以 bcrypt 雜湊保存，不保存明文。
- 工作階段 Cookie 使用 HMAC 簽章；HttpOnly、SameSite=Lax，HTTPS 下加 Secure。
- 閒置逾時預設 30 分鐘；登入後絕對上限 24 小時。
- 登入失敗有限流；寫入操作強制 CSRF。
- 登出後工作階段失效；重新啟動 necad 也會使記憶體中的工作階段失效（除非實作持久化）。

## Web 稽核

- v2.1.0 起稽核由 helper 附加到 `/opt/ipsec/web-audit/web-audit.jsonl`；目錄
  `0700 root:root`、檔案 `0600`，Web 程序不能寫入。
- 每行包含 `prevHash`/`hash`，`web-audit.jsonl.head.json` 記錄末筆；helper 啟動與寫入時
  驗證鏈，10MB/5 輪替，舊 `web-audit.log` 改名為 legacy。
- 本機鏈不抵抗主機 root、root helper/broker、SSH、雲端主控台或其他主機軟體被入侵；
  目前未實作遠端／離線錨點。
- Web 沒有讀取稽核的 API；需要取證時由 root 另行複製／驗證。

### 相依不可用時的 fail-closed（v2.2.1 起）

- helper 在寫入前檢查 root Web 稽核與 reload broker；任一無法使用時，`/v1/execute` 與 `/v1/settings` 回傳 503，不執行簽發或修改。
- `/healthz` 始終可存取，並以 `auditOK`、`brokerOK` 與 `dependencyError` 揭露相依狀態；相依故障時 `ok=false`。
- `/v1/audit` 在稽核儲存無法使用時回傳 503，寫入失敗回傳 500；操作稽核寫入失敗會回傳 500，且不會把成功回應放入快取。

## 到期概覽

登入後的概覽頁顯示 30/60/90 天累計到期卡片；點選卡片進入憑證頁並套用對應
到期區間。憑證頁可組合搜尋、狀態與到期區間篩選。

概覽與篩選都是唯讀操作：不會自動續期、撤銷或修改憑證。已撤銷／未索引憑證
不進入到期提醒；已過期憑證單獨計數。

## 寫入能力（選用）

預設唯讀。需要在 Web 內簽發／撤銷／重新簽發時：

~~~bash
cd /opt/ipsec
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web --profile web-write up -d web web-helper
neca web status
neca web readonly off
docker kill --signal=HUP neca-web
~~~

關閉寫入能力：

~~~bash
neca web readonly on
docker kill --signal=HUP neca-web
~~~

**重要**：修改 `readOnly` / `idleTimeout` 後發送 SIGHUP 即可讓執行中的 necad 重新載入：
`docker kill --signal=HUP neca-web`。`web.listen`、`adminCNs`、passkey 變更仍需
重新啟動 web 容器。

Web 寫入操作包含 issue/revoke/unrevoke/reissue，以及「移入回收桶」；簽發頁平台使用核取方塊（windows/linux/macos/android/ios），並可單獨勾選「一鍵安裝指令碼」；預設不產生，僅 Windows/Linux/macOS 支援，由使用者本次簽發決定，不受全域 `NECA_INSTALLERS` 自動影響。設定頁僅支援白名單高風險項目（readOnly/idleTimeout/匯出）；**不支援實體 purge 或 package**。
helper 的 `readOnly` 檢查是第二道關卡，不能只依賴 UI 隱藏按鈕。

## 管理指令

~~~bash
neca web status
neca web readonly status
neca web readonly on
neca web readonly off
neca web idle-timeout status
neca web idle-timeout 30m
neca web hash-password
neca web export on
neca web export off
neca web lock
neca web lockdown
~~~

- `web lock`：原子設定唯讀並遞增 `web.sessionEpoch`，發送 SIGHUP；舊工作階段全部失效，服務保留。預設 Y/N 為 N；背景自動化可用 `--yes`。
- `web lockdown`：只停止明確命名的 `web` 與 `web-helper`，不觸碰 SSH/strongSwan/VPN；預設 Y/N 為 N。
- `web export on/off`：預設關閉；只提供 issued/revoked CSV。關閉時 `/export/*.csv` 與 `/api/v1/export/*.csv` 回傳 404。開啟後憑證頁顯示「匯出已簽發 CSV」和「匯出已撤銷 CSV」按鈕；也可直接存取對應 URL。

側欄「設定」可展開，下分為「一般」「安全」「關於」。一般頁使用下拉式選單選擇佈景主題與語言；關於頁顯示版本、儲存庫、說明、授權條款與著作權；右上角重複的下載中心按鈕已移除。高風險設定預設唯讀。若後台在設定中設定 `web.allowHighRiskSettings=true`，且 Web/helper 可寫，可在「安全」頁用下拉式選單修改 readOnly、idleTimeout 與 CSV 匯出；點選「儲存設定」後，在確認對話方塊重新輸入管理員密碼、勾選 Y 並確認儲存。未儲存離開頁面會觸發瀏覽器原生提醒。把唯讀改為「是」會立即關閉 Web 寫入模式和高風險修改，頁面隨後顯示唯讀狀態；恢復寫入模式只能由後台 root 執行。`adminCNs`、passkey 與 helper 設定不支援 Web 修改。

`readonly off` 只允許 root，並檢查：

1. helper 健康；
2. helper socket 權限；
3. `ca.key` 存在；
4. 設定原子寫入成功。

任何一步失敗都不應產生「半開啟」狀態。

## 反向代理與 mTLS（選用）

如果設定了 `web.adminCNs`，必須同時設定 `NECA_WEB_PROXY_SECRET`，由反向代理
轉送：

~~~text
X-Neca-Proxy-Secret: <共享金鑰>
X-Neca-Client-CN:   <已驗證的管理員憑證 CN>
~~~

necad 只接受來自回送代理的請求，並清除用戶端偽造標頭。TLS 終止後設定
`NECA_WEB_SECURE_COOKIES=1` 並重新啟動 web；OpenSSH 本機轉送 HTTP 時保持未設定。
公網或一般內網存取必須由部署者於同一主機終止 TLS 並轉送到回送連接埠；憑證、存取控制、
限流與稽核由部署者負責，本文件不提供具體網域名稱設定。

### 公網／一般內網反向代理（受支援，非建議）

- 應用程式仍只綁定回送；反向代理監聽受控位址（公網入口只開放 HTTPS 連接埠），並只轉送到 `127.0.0.1`。
- TLS 在反向代理終止時必須設定 `NECA_WEB_SECURE_COOKIES=1`；設定可信代理但未開啟安全 Cookie 時 necad 拒絕啟動。
- 設定 `NECA_WEB_TRUSTED_PROXIES=127.0.0.1/32`（同機代理）：只有來自可信網段的請求才會解析 `X-Forwarded-For`，真實用戶端 IP 用於稽核與登入限流；入站偽造的 `X-Neca-Real-IP` 會被清除。
- 反向代理必須覆寫寫入單跳 `X-Forwarded-For`，不要透傳用戶端自帶的鏈；公網入口建議同時限制來源、啟用速率限制並保留存取日誌。
- Passkey 公網入口需要與 DNS 一致的 RP ID/Origin（HTTPS）；localhost 註冊的 Passkey 不能重用。
- TLS 憑證續期、存取控制、限流閾值與稽核留存由部署者負責。

## 語言與佈景主題

- 頁面支援 zh-CN / zh-TW / en-US 切換，使用 `neca_lang` Cookie。
- 預設語言跟隨 `neca.json` 的 `language`。
- 支援淺色／深色佈景主題，選擇保存在瀏覽器 localStorage。
- 佈景主題與語言切換位於「設定 → 一般」，不改變伺服器端權限或唯讀狀態。

## 安全邊界

- Web 容器非 root、唯讀根檔案系統、`no-new-privileges`、`cap_drop: ALL`。
- 不掛載 `ca.key`、用戶端私鑰、`docker.sock`。
- helper 不掛載 `docker.sock`；reload 只經主機 broker。
- Web 不能寫入稽核目錄；稽核由 helper 附加。

在 v2 多使用者模式中，檢視與下載分離：`view` 能力可檢視憑證中繼資料與 p12 驗證結果；憑證套件下載與 CSV 匯出需要 `download` 能力。簽發、撤銷、解除撤銷、刪除分別需要 `issue`/`revoke`/`unrevoke`/`delete`。Web 同時依能力隱藏入口並在伺服器端拒絕越權請求。若 zip 帶 GPG 分離簽章，下載清單和憑證詳情頁會顯示簽章者指紋並提供 `.asc` 下載；公開金鑰仍需透過獨立管道散布。

管理員可在「設定 → 使用者與群組」建立使用者、指派固定群組、停用或啟用帳號；變更群組或狀態會立即讓該使用者的舊 Web 工作階段失效。
- helper 是唯一 root 寫入邊界；取得 helper 等同取得高權限，必須限制 socket 存取。
- helper 冪等快取預設落盤到 `/run/neca/web-helper-cache.json`（0600，TTL 24h）；
  檔案損壞時忽略並重建，不會阻塞寫入操作。
- 應用程式只綁定回送，不發布連接埠；建議 VPN 內存取，公網或一般內網存取由部署者自管 TLS 反向代理。
- Passkey 已作為 necap 第二因素實作；公網 HTTPS 入口需要設定相符的 RP ID/Origin 並重新註冊，localhost 入口的舊 Passkey 不能重用。
- SIGHUP 支援 readOnly/idleTimeout 熱重載；listen/adminCNs/passkey 變更需重新啟動。

## 疑難排解入口

- [疑難排解](troubleshooting.md)
- [安全、權限與備份](security.md)
- 部署、升級與復原見安裝頁。
