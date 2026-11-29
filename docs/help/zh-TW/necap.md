# necap 認證元件（v1.7）

> 本頁適用於 v1.7 necap。v1.7.0 穩定版包含單一管理員密碼、TOTP 與 Passkey；多使用者隔離與權限模型尚未實作。

necap 是獨立的可選認證服務，負責密碼、TOTP、Passkey、恢復碼與第二因素策略。Web 只負責 UI 與工作階段；認證請求透過 helper 經 Unix socket 轉送。necap 不監聽 TCP，也不掛載 CA、私鑰或 docker.sock。

## 支援流程

- 僅密碼
- 密碼 + TOTP
- 密碼 + Passkey
- 密碼 + 任一已註冊第二因素
- v1.7 不支援 TOTP-only 或 Passkey-only 無密碼登入。

## 前置條件

- 已有可用的 Web 面板與 web-helper。
- 已有 bcrypt 管理員密碼雜湊，預設 /opt/ipsec/web-secrets/password.hash。
- RP ID 與 Origin，例如 neca.example.com 與 https://neca.example.com。
- /opt/ipsec/necap 與 /run/necap 屬主為 UID/GID 10002。

~~~bash
install -d -m 0700 -o 10002 -g 10002 /opt/ipsec/necap
install -d -m 0700 -o 10002 -g 10002 /run/necap
~~~

必要時產生密碼雜湊：

~~~bash
neca web hash-password > /opt/ipsec/web-secrets/password.hash
chmod 600 /opt/ipsec/web-secrets/password.hash
~~~

## 本機存取與 SSH 通道

WebAuthn 的 RP ID 必須與瀏覽器網址列中的主機一致。使用 SSH 本機轉送時：

- 瀏覽器使用 `http://localhost:<連接埠>`，不要使用 `127.0.0.1`。
- necap 使用 `--rp-id localhost`，`--origins` 精確填寫 `http://localhost:<連接埠>`；修改後重新啟動 necap。
- TOTP 不受影響；Passkey 憑證綁定 localhost 入口，換入口需重新註冊。
- 公網 HTTPS 入口需要另外設定 RP/Origin 並重新註冊，不能與 localhost 共用同一個 RP ID。

## 初始化

以 root 執行一次性初始化，完成後檔案會 chown 到 10002：

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile necap run --rm   --user 0:0 --entrypoint /usr/local/bin/necap necap init   --config /opt/ipsec/necap/necap.json   --rp-id neca.example.com   --rp-name "neca Admin"   --origins https://neca.example.com   --uid 10002 --gid 10002
~~~

會建立 necap.json、necap.db 與 master.key，權限均為 0600。master.key 必須另外備份；遺失後已儲存的 TOTP secret 無法解密。

## 啟用

在 /opt/ipsec/neca.env 增加：

~~~text
NECA_NECAP_ENABLED=1
NECA_NECAP_USERNAME=admin
~~~

啟動服務：

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml   --profile web --profile web-write --profile necap   up -d web web-helper necap
~~~

登入時先驗證密碼，再使用 TOTP、Passkey 或恢復碼；第二因素成功後才簽發完整 Web 工作階段。

在「設定 → 安全性」可以重新驗證、管理唯一一個 TOTP（自訂名稱與穩定 UUID）；註冊頁顯示 QR code 與可複製的 otpauth URI、註冊/重新命名/列出/刪除 Passkey（每條有獨立 UUID）、在獨立分頁管理恢復碼，以及修改策略。設定再驗證使用密碼，再從 Passkey、TOTP、恢復碼中任選一種完成。若目前策略只要求密碼，請使用密碼登入按鈕；明確點擊 Passkey 時一定要求完成 Passkey 斷言，不會只憑密碼直接進入。新增、替換或刪除驗證器後會在目前頁面跳出恢復碼處理彈窗：保留則留在目前頁面；重新產生則前往恢復碼頁並立即產生。首次啟用時產生的新恢復碼只在彈窗中顯示一次。刪除 TOTP 不會刪除恢復碼；受策略保護的最後一項刪除失敗時會在原本頁面提示。

切換 TOTP/Passkey 策略前，需在策略頁先用對應因素完成一次驗證：TOTP 輸入目前驗證碼，Passkey 執行一次瀏覽器斷言；驗證在頁內非同步完成，不重新整理頁面。選擇「任一因素」時必須同時驗證 TOTP 和 Passkey，只驗證一種會被拒絕。

## 稽核日誌

v1.7 起 Web 與 necap 使用版本化 JSONL 稽核，每行一個事件，欄位帶 `schema: 1`。Web 檔案由 `NECA_WEB_AUDIT_LOG` 指定，且父目錄必須可寫；部署腳本預設使用獨立的 `/opt/ipsec/web-audit`（0770，root:neca-web），初始化日誌檔案為 0660。necap 檔案由 `NECA_NECAP_AUDIT_LOG` 指定，並可用 `NECA_NECAP_AUDIT_MAX_BYTES`（預設 10485760）與 `NECA_NECAP_AUDIT_KEEP`（預設 5）輪替。

~~~json
{"schema":1,"ts":"2026-11-29T06:00:00Z","service":"necap","event":"auth.login","outcome":"success","actor":{"user_id":"..."},"method":"passkey","factor":{"type":"passkey","id":"..."},"source":{"origin":"web","request_id":"..."}}
~~~

常用事件為 `auth.primary`、`auth.login`、`auth.reauth`、`factor.*` 與 `policy.change`。`factor.id` 只寫公開 UUID 或 TOTP ID，不寫 WebAuthn credential ID；不記錄密碼、驗證碼、恢復碼、私鑰或公鑰。Web 入口記錄 IP/CN；necap 經 Unix socket，不偽造 IP，只記錄 `origin` 與 `request_id`。Web 與 CLI 都會產生並傳遞 requestId；CLI 直連 necap 的操作也會進入 necap 稽核。

necap 稽核檔案權限為 0600；Web 稽核檔案位於獨立的 `web-audit` 目錄，父目錄必須對 `neca-web` 群組可寫，否則無法建立 `.1` 等輪替檔案。寫入失敗只寫 stderr，不阻斷登入，因此需要監控 stderr 與稽核檔案。JSONL 可直接交給日誌收集器或 SIEM，程式本身不主動發送網路請求。升級前既有的空格分隔 Web 稽核檔案會在啟動時嘗試改名為 `.legacy-時間戳`；舊部署的 `web-secrets/web-audit.log` 由初始化腳本遷移到新目錄。

## CLI

在 root/helper 可用且完成再驗證後：

~~~bash
neca pass status
neca pass totp add
neca pass totp remove
neca pass passkey list
neca pass passkey remove <ID>
neca pass recovery regenerate
neca pass policy <password|totp>
~~~

Passkey 註冊只在 Web 完成；CLI 僅列出與刪除。CLI 無法完成 Passkey 斷言，因此 passkey/any 策略只能在 Web 安全設定頁驗證後切換；password/totp 策略在 CLI 中仍會要求目標 TOTP 驗證。

## 回滾

1. 從 /opt/ipsec/neca.env 移除 NECA_NECAP_ENABLED。
2. 停止 necap 容器。
3. 重新啟動 web 與 web-helper。
4. 保留或備份 /opt/ipsec/necap；不需要修改 neca.json 或密碼雜湊。

回滾後 Web 恢復舊密碼雜湊登入，necap 資料不會自動刪除。

## 邊界

- necap 無 TCP、CA 私鑰、私鑰或 docker.sock。
- necap.db 與 master.key 必須 0600；目錄必須 0700。
- 恢復碼只儲存雜湊，明文只顯示一次。
- 刪除目前策略依賴的唯一第二因素會被拒絕。
- v1.7 不提供無密碼登入與多使用者 Web UI。
- 已驗證：密碼→TOTP 的真實 necap+helper+Web HTTP E2E；Edge 虛擬認證器與使用者確認的 Windows Hello/Bitwarden Passkey；2026-11-29 複測確認安全設定再驗證會實際呼叫斷言。
- Windows Hello 與 Bitwarden Passkey 已由使用者確認可用；發布前外部安全審查仍待完成。
