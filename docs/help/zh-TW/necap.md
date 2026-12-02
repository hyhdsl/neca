# necap 認證元件（v2.1）

> 適用於 v2.1 necap。v1.7.0 起包含單一管理員密碼、TOTP 與 Passkey；多使用者隔離與權限模型尚未實作。

necap 是獨立的選用認證服務，負責密碼、TOTP、Passkey、恢復碼與第二因素原則。Web 只做 UI 與工作階段；所有認證請求經 helper 透過 Unix socket 轉送。necap 不監聽 TCP，不掛載 CA、私鑰或 docker.sock。

## 支援範圍

- 密碼
- 密碼 + TOTP
- 密碼 + Passkey
- 密碼 + 任一已註冊第二因素
- 不支援 TOTP-only 或 Passkey-only 無密碼登入。

每位使用者可以同時註冊 TOTP 和 Passkey；資料庫已依多使用者模型設計，但 v1.7 只開放單一管理員 UI。

## 前置條件

- 已有可用的 Web 面板和 web-helper。
- 已有 bcrypt 管理員密碼雜湊檔，預設路徑 /opt/ipsec/web-secrets/password.hash。
- RP ID 與 Origin；例如 RP ID 為 neca.example.com，Origin 為 https://neca.example.com。
- 獨立目錄 /opt/ipsec/necap 和 /run/necap，屬主為 necap 執行使用者 10002。

~~~bash
install -d -m 0700 -o 10002 -g 10002 /opt/ipsec/necap
install -d -m 0700 -o 10002 -g 10002 /run/necap
~~~

如果沒有密碼雜湊檔，先在受控終端產生：

~~~bash
neca web hash-password > /opt/ipsec/web-secrets/password.hash
chmod 600 /opt/ipsec/web-secrets/password.hash
~~~

## 本機存取與 SSH 通道

WebAuthn 的 RP ID 必須與瀏覽器網址列中的主機一致。透過 SSH 本機轉送存取時：

- 瀏覽器使用 `http://localhost:<連接埠>`，不要使用 `127.0.0.1`。
- necap 使用 `--rp-id localhost`，`--origins` 精確寫 `http://localhost:<連接埠>`；修改後重新啟動 necap。
- TOTP 不受影響；Passkey 憑證綁定 localhost 入口，換入口需重新註冊。
- 公網 HTTPS 入口需要個別設定 RP/Origin 並重新註冊，不能與 localhost 共用同一 RP ID。

## 初始化

先停止現有一鍵啟動的 Web/helper，然後執行一次離線初始化：

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile necap run --rm   --user 0:0 --entrypoint /usr/local/bin/necap necap init   --config /opt/ipsec/necap/necap.json   --rp-id neca.example.com   --rp-name "neca Admin"   --origins https://neca.example.com   --uid 10002 --gid 10002
~~~

初始化會建立：

- necap.json（0600）
- necap.db（0600）
- master.key（0600）

三個檔案會 chown 到 10002:10002；設定目錄會收緊為 0700。不要把 master.key 放在與資料庫一起備份之外的地方。

## 啟用

在 /opt/ipsec/neca.env 增加：

~~~text
NECA_NECAP_ENABLED=1
NECA_NECAP_USERNAME=admin
~~~

啟動 Web、寫入 helper 和 necap：

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml   --profile web --profile web-write --profile necap   up -d web web-helper necap
~~~

Web 登入流程：

1. 輸入密碼；密碼由 necap 校驗。
2. 已設定第二因素時進入 TOTP/Passkey/恢復碼頁面。
3. 第二因素成功後才簽發 Web 工作階段。

打開「設定 → 安全」可以：

- 重新驗證管理身分
- 管理唯一一個 TOTP，支援自訂名稱與穩定 UUID；註冊頁顯示 QR 碼與可複製的 otpauth URI
- 註冊／重新命名／列出／刪除 Passkey，每條 Passkey 有獨立 UUID
- 在獨立的「恢復碼」頁檢視剩餘數量並重新產生；明文只在產生／重設後顯示一次
- 修改第二因素原則

安全設定的重新驗證使用密碼，然後從 Passkey、TOTP、恢復碼中選擇任一種完成。若目前原則只要求密碼，請使用密碼登入按鈕；明確點選 Passkey 時始終要求完成 Passkey 斷言，不會僅憑密碼直接進入。驗證器新增、替換或刪除後會在目前頁面彈出恢復碼處理對話框：選擇保留則留在目前頁面；選擇重新產生則前往恢復碼頁並立即產生。首次啟用時產生的新恢復碼只在對話框中顯示一次。刪除 TOTP 不會刪除恢復碼；受原則保護的最後一項刪除失敗時會在原本頁面提示。

切換 TOTP/Passkey 原則前，需在原則頁先用對應因素完成一次驗證：TOTP 輸入目前驗證碼，Passkey 執行一次瀏覽器斷言；驗證在頁內非同步完成，不重新整理頁面。選擇「任一因素」時必須同時驗證 TOTP 和 Passkey，只驗證一種會被拒絕。

## 稽核日誌

v1.7 起 necap 與憑證稽核使用版本化 JSONL；v2.1.0 起 Web 稽核改由 root helper 附加到 `/opt/ipsec/web-audit/web-audit.jsonl`，目錄 `0700 root:root`，帶 `prevHash`/`hash` 鏈與 head sidecar；Web 程序不再直接寫入稽核檔。necap 檔案由 `NECA_NECAP_AUDIT_LOG` 指定，並可用 `NECA_NECAP_AUDIT_MAX_BYTES`（預設 10485760）與 `NECA_NECAP_AUDIT_KEEP`（預設 5）輪替。

~~~json
{"schema":1,"ts":"2026-11-29T06:00:00Z","service":"necap","event":"auth.login","outcome":"success","actor":{"user_id":"..."},"method":"passkey","factor":{"type":"passkey","id":"..."},"source":{"origin":"web","request_id":"..."}}
~~~

常用事件為 `auth.primary`、`auth.login`、`auth.reauth`、`factor.*` 與 `policy.change`。`factor.id` 只寫公開 UUID 或 TOTP ID，不寫 WebAuthn credential ID；不記錄密碼、驗證碼、恢復碼、私鑰或公鑰。Web 入口記錄 IP/CN，necap 透過 Unix socket 不偽造 IP，只記錄 `origin` 與 `request_id`。Web 和 CLI 都會產生並傳遞 requestId；CLI 直連 necap 的操作也會進入 necap 稽核。

necap 稽核檔權限為 0600；Web 稽核目錄與檔案為 root-only，Web 不能寫入。helper 啟動與寫入時校驗鏈，10MB/5 輪替；舊 `web-audit.log` 在 helper 啟動時改名為 legacy。寫入失敗只寫 stderr，不阻斷登入，因此需要監控 stderr 與稽核檔。JSONL 可直接交給日誌收集器或 SIEM，程式本身不主動送出網路請求。本機鏈不抵抗宿主 root、root helper/broker、SSH、雲端主控台或其他宿主軟體被入侵；遠端／離線錨點目前未實作。

## CLI

在 root/helper 可用且已完成重新驗證後：

~~~bash
neca pass status
neca pass totp add
neca pass totp remove
neca pass passkey list
neca pass passkey remove <ID>
neca pass recovery regenerate
neca pass policy <password|totp>
~~~

Passkey 註冊只在 Web 完成；CLI 只列出和刪除。CLI 寫入操作會重新要求密碼和現有第二因素／恢復碼。CLI 不能完成 Passkey 斷言，因此 passkey/any 原則只能在 Web 安全設定頁驗證後切換；password/totp 原則在 CLI 中也會要求目標 TOTP 驗證。

## 回滾

1. 從 /opt/ipsec/neca.env 移除 NECA_NECAP_ENABLED。
2. 停止 necap 容器。
3. 重新啟動 web 與 web-helper。
4. 保留或備份 /opt/ipsec/necap 目錄；回滾不需要修改 neca.json 或 Web 密碼雜湊。

回滾後 Web 恢復原密碼雜湊登入。necap 資料庫、TOTP secret、Passkey 公鑰和恢復碼不會自動刪除。

## 邊界與注意

- necap 不監聽 TCP，不存取 CA 私鑰或 docker.sock。
- necap.db 與 master.key 必須 0600；設定目錄 0700。
- master.key 遺失會導致 TOTP secret 無法解密；必須個別備份。
- 恢復碼只存雜湊，明文只顯示一次。
- 刪除目前原則依賴的唯一第二因素會被拒絕，避免管理員鎖死。
- v1.7 不提供無密碼登入，也不提供多使用者 Web UI。
- 已驗證：密碼→TOTP 的真實 necap+helper+Web HTTP E2E；Edge 虛擬驗證器與使用者確認的 Windows Hello/Bitwarden Passkey；2026-11-29 複測確認 Passkey 安全設定重新驗證會實際呼叫斷言。
- 真實瀏覽器 Passkey 流程與發布前安全審查仍待完成。