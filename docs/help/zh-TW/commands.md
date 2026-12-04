# 子指令參考

> 適用於 **neca v2.2.1**。本文涵蓋全部內建子指令、參數、互動確認與結束代碼。
> 全域旗標可放在指令任意位置；在任一指令後加上 `--help` 可查看該層用法。
> 寫入操作建議先加 `--dry-run`，確認輸出後再實際執行。

## 全域旗標

| 旗標 | 作用 |
|---|---|
| `--json` | 輸出結構化 JSON；互動式指令在 JSON 模式下通常要求同時提供 `--yes` |
| `--dry-run` | 只印出將要執行的寫入指令，不執行、不修改檔案 |
| `--yes` / `-y` | 跳過 Y/N 確認；稽核記錄會標記為明確確認 |
| `-q` / `--quiet` | 僅輸出錯誤；與 `--json` 並用時以 JSON 為準 |
| `--lang zh-CN\|zh-TW\|en-US` | 覆寫本次指令語言；未指定時讀取設定 |
| `--config <檔案>` | 本次指令使用指定設定檔（等同設定 `NECA_CONFIG`） |
| `--reload-mode creds\|restart` | 覆寫 CRL 重新載入方式（等同設定 `NECA_RELOAD_MODE`） |
| `--actor <名稱>` | v2：記錄本次操作的責任人（預設作業系統使用者） |
| `--target <識別>` | v2：記錄操作對象（資產／租戶）；憑證指令仍以 CN 與序號為目標 |
| `--version` / `-V` | 顯示版本、提交號、建置時間與平台 |
| `-h` / `--help` | 顯示目前層級說明 |

`--dry-run` 只攔截會寫入狀態的指令：cert 的 issue/reissue/revoke/unrevoke/trash/platform/package/export，pki index sync、pki downloads clean，trash restore/purge，以及 web 的 readonly on/off、idle-timeout 修改、export on/off、lock、lockdown。唯讀指令不受影響。`cert import` 是例外：`--dry-run` 由指令本身執行唯讀校驗並輸出計畫，不寫入。

**結束代碼**：`0` 成功（允許附帶 WARN）；`1` 用法錯誤；`2` 執行期失敗；`3` 前置條件不滿足（憑證已存在、缺 CA、helper 不可用、權限不足等）。

### 操作者、目標與 root 邊界（v2）

~~~bash
neca --actor alice --target vpn-gw-01 cert issue TMP01 --platforms windows
neca --actor alice cert revoke TMP01
~~~

- `--actor` 記錄「誰負責這次操作」；預設取目前作業系統使用者，透過 sudo 執行時建議明確填寫真實操作者。
- `--target` 記錄操作對象（資產、租戶或閘道識別），寫入稽核 `detail.target`；憑證操作仍優先使用序號作為憑證目標。
- 稽核 JSONL 同時記錄 `detail.os_user`、`detail.root`、`detail.actor_explicit`，可區分登入身分、實際執行身分與 root 提權。

**root 邊界**：只有 `neca web readonly on|off`、`neca web idle-timeout <時長>`、`neca web export on|off`、`neca web lock`、`neca web lockdown`、`neca backup create|verify|restore` 與 `neca pass`（necap 因素管理）要求 root。憑證簽發、撤銷、解除撤銷、刪除、匯入匯出與回收桶操作都不要求 root；以 root 執行時稽核會標記 `detail.root=true`，請配合 `--actor` 保留真實責任人，不要用 root 日常簽發憑證。

## 頂層指令

### neca version

~~~bash
neca version
neca --json version
~~~

顯示版本、提交號、建置時間、目標平台。

### neca help

~~~bash
neca help
neca cert --help
neca cert issue --help
~~~

不帶參數執行 `neca` 會顯示版本、`neca web` / `neca tui` 安裝狀態和簡易指令說明，不進入互動精靈；`neca wizard` 已移除。日常憑證管理、匯入／匯出、維護和設定優先使用 `neca tui`；CLI 子指令保留給腳本化與自動化情境。

### neca tui

~~~bash
neca tui
neca tui update
~~~

在呼叫它的終端機或 SSH 工作階段中全螢幕執行，不是獨立 GUI 視窗；可以另開終端機視窗、SSH 工作階段或 tmux 視窗執行。介面使用實線矩形邊框鋪滿終端機，只有首頁頂端顯示 NECA 狀態／版本摘要，其他視窗不重複顯示；所有視窗底部為目前視窗按鍵列。視窗尺寸變化時依新寬高重新排列。

- 需要填寫的欄位使用單行 `[ 值 ]` 輸入框；聚焦欄位的標籤反白，輸入框本身不反白，框內使用插入游標 `▌` 表示編輯位置。支援左右、Home/End、Backspace/Delete。
- 目前清單或導覽項目整列反白，並保留 `>` 前綴；無色終端仍可依靠前綴識別。切換選取項目後舊項目恢復預設樣式。
- 通用鍵位：F1 導覽，? 說明，Esc 返回，Ctrl+C 結束；清單用 j/k 或 ↑/↓、g/G、PgUp/PgDn 移動，Enter 開啟；唯讀頁與憑證詳情用 r 重新整理；憑證詳情 v 撤銷、u 恢復、e 重簽、p 打包、a 增加平台、t 回收桶、d/D 刪除；維護頁 s 同步索引、d 環境診斷、e 匯出清單、i 單筆匯入、b 批次匯入；Web 頁 o 唯讀、e 匯出開關、l 鎖定、L 停止 Web/helper、i 閒置逾時。
- 憑證清單依內容自動分配欄寬；表格超出內容區時用 ←/→ 或 h/l 水平移動，用 j/k 上下移動、PgUp/PgDn 翻頁。
- F1 → 憑證 → 到期憑證顯示已過期、30/60/90 天內到期的計數與清單；按 1/2/3 切換視窗，r 重新整理。此頁只讀，不修改憑證。
- F1 → 憑證 → 用戶端校驗只讀檢查用戶端 p12；回收桶按 Enter 恢復選取項目；下載包頁按 x 清理過期、X 清理全部。憑證詳情支援 v 撤銷、u 恢復撤銷、e 重新簽發、p 重新打包、a 增加平台、t 移至回收桶、d 刪除、D 徹底刪除；重新簽發／重新打包沿用簽發表單並鎖定 CN，重新打包使用所選平台與 P12 設定，可填 GPG 簽署者產生 `.asc` 分離簽章；一般簽發／重簽可勾選下載 zip。刪除／徹底刪除必須在確認頁輸入完整 CN；徹底刪除還會從 CRL 移除撤銷記錄。F1 → 設定 → 關於額外顯示 reload 模式／socket、索引列、回收桶與下載包數量。
- F1 → 設定新增「有效設定」「Web 狀態」「備份校驗」三個唯讀頁，以及「備份建立」「備份還原」兩個加密維運頁：有效設定顯示已脫敏快照；Web 狀態顯示啟用／監聽／唯讀模式、sessionEpoch、閒置逾時、Passkey 與 helper 可用性；備份校驗按 o 選擇 `.tar.gz.gpg`，校驗 GPG/tar/manifest 與可選 sha256 邊車，不寫出明文；備份建立輸入 GPG 接收者指紋，按 Ctrl+O 用目錄選擇器選輸出目錄；目錄與檔名分兩欄填寫，預設產生可編輯檔名，使用目前 PKI 上層目錄為根產生加密封存檔與 sha256 邊車；備份還原按 Ctrl+O 選擇歸檔、自動校驗，按 Ctrl+T 選擇父目錄產生尚不存在的最終目標；還原先寫同目錄 staging，成功後才原子改名為最終目錄，失敗清理 staging，不覆蓋現有目錄。
- 維護頁匯出按「已簽發／已撤銷」產生 CSV，可填輸出路徑、GPG 接收者與 GPG home；單筆匯入支援 P12 或 PEM cert+key，先唯讀校驗並在複核頁確認，平台／安裝腳本／P12 設定／下載 zip 可選，密碼只透過密碼檔路徑提供；批次匯入先 dry-run 預覽，再確認實際匯入。`config init` 覆寫現有設定前會自動產生帶時間戳的 0600 備份。
- F1 導覽的「設定」子項包含「語言」「有效設定」「Web 狀態」「備份校驗」「備份建立」「備份還原」「更新軟體」和「關於」，順序為「語言 / 有效設定 / Web 狀態 / 備份校驗 / 備份建立 / 備份還原 / 更新軟體 / 關於」。`neca tui update` 直接開啟升級頁；也可以從 F1 → 設定 → 更新軟體進入。按 o 選擇簽章 `.tar.gz` 套件，安裝前驗證固定 GPG 簽章指紋、manifest 和檔案雜湊，備份後原子替換主機上的 `neca`/`necat`；也可從 GitHub 下載穩定版更新套件（固定 HTTPS 入口、大小限制，仍執行相同簽章／雜湊驗證），該下載僅在穩定版 Release 提供更新套件後可用。下載時顯示百分比和已下載／總大小；下載中按 Esc 取消並清理暫存套件；閒置時按 x 清除 GitHub 下載快取。安裝階段暫時無法使用 Ctrl+C。
- 介面語言跟隨設定檔的 `language` 或 `NECA_LANG`；F1 → 設定 → 語言可即時切換簡體中文、繁體中文和 English；TUI 不提供 `--lang` 參數。
- 安裝前會並排顯示目前版本與升級套件版本，要求 Y/N 確認；兩者一致時提示「版本一致，是否重新安裝」，套件版本較低時提示復原並在真正寫入前再次確認。確認區固定在內容最下方；`[WARN]` 為黃色高亮（復原為紅色），`[Y] 繼續` 為綠色、`[N]/[Esc] 取消` 為紅色；`NO_COLOR`/啞終端保留這些文字標記。
- 手動升級套件會開啟檔案選擇視窗：提示下方是目前路徑，按 `/` 編輯路徑，Enter 確認跳轉、Esc 取消編輯；路徑較長時輸入框會水平捲動。瀏覽區顯示名稱、大小、權限和修改時間，清單頂端有 `📁../` 返回上層目錄，僅在存在上層目錄時顯示；底部是已選檔案面板和確定／取消按鈕，再下方是目前視窗按鍵列。Space 選擇，Enter 開啟目錄或確認，Tab 在已選、確定、取消之間切換，Esc 取消。按 `i` 開啟中繼資料詳情（名稱、大小、權限、修改時間、路徑；不讀取檔案內容）。選擇器只讀取目錄項目；允許 root 瀏覽全盤。
- F1 → 設定 → 關於顯示 neca、necat、neca-reloadd 的主機安裝狀態，以及 necad、neca-web-helper、necap 的 Docker 容器探測狀態；已安裝元件的版本來自各自版本指令，未安裝／未執行的元件會明確標示，頁面底部提供儲存庫網址。此處的 reload 項目只代表安裝狀態，不代表 broker 服務正在執行或 socket 可用；請以系統服務／socket 檢查為準。
- 維護者可用 `make update-package GPG_SIGNER=<指紋>` 產生升級套件；產生和驗證都需要系統 `gpg`。

結束使用 Ctrl+C；Esc 用於返回或關閉目前層級；不提供 q 結束。

TUI 的範圍是單機維運：Web RBAC／使用者／工作階段、Passkey/TOTP/necap 認證管理、`web hash-password` 與 `config init --from-env` 仍不在 TUI 中，繼續使用 CLI 或保持不在本階段範圍；Web 面板本身仍處於功能凍結／維護暫停。

### neca completion

~~~bash
source <(neca completion bash)
source <(neca completion zsh)   # 需要先啟用 compinit
neca completion fish | source
neca completion powershell | Out-String | Invoke-Expression
~~~

產生 bash、zsh、fish、PowerShell 補齊指令碼，輸出到 stdout，不修改 shell 設定。補齊涵蓋頂層指令、命名空間子指令、別名與主要旗標；PowerShell 也可使用簡寫 `pwsh`。持久安裝時依所用 shell 的補齊目錄保存指令碼即可。

## backup

備份指令需要 root；只處理本機資料目錄，不透過 Web/helper 暴露。

### backup create

~~~bash
neca backup create --gpg-recipient <接收者指紋> \
  --out /root/neca-backup-$(date +%Y%m%d-%H%M%S).tar.gz.gpg
neca backup create --root /opt/ipsec --include pki,clients --gpg-recipient <指紋> --out <檔案>
~~~

- `--gpg-recipient` 可重複；只接受 16–64 位十六進位指紋，不接受模糊 uid。
- 預設包含 `config`、`pki`、`clients`、`downloads`、`swanctl`、`web-secrets` 等；缺少的可選項跳過，預設模式要求 `pki/ca.key`。
- 成功後產生 `<封存檔>.sha256`；附屬檔寫入失敗會顯示 WARN，不回滾已產生的加密封存檔。
- 輸出為 GPG 公開金鑰加密的 `tar.gz.gpg`；不會寫出明文 tar。

### backup verify

~~~bash
neca backup verify --archive /root/neca-backup-<時間>.tar.gz.gpg
neca backup verify --archive <檔案> --gpg-homedir <目錄> --json
~~~

- 唯讀校驗：可選 `.sha256`、GPG 解密、gzip/tar、manifest、封存路徑與符號連結安全；不還原檔案，不寫出明文。
- 需要私鑰；未找到 `.sha256` 時仍執行結構校驗，結果中 `checksumVerified=false`。
- 失敗回傳非零結束代碼：用法錯誤 1、執行期失敗 2、前置條件不滿足 3。

### backup restore

~~~bash
neca backup restore --archive /root/neca-backup-<時間>.tar.gz.gpg \
  --out /root/neca-restore-<時間>
neca backup restore --archive <檔案> --out <新目錄> --gpg-homedir <目錄> --json
~~~

- 還原需要 root；目標目錄必須尚不存在，父目錄必須已存在，還原指令不會覆寫現有目錄。
- 先寫入同目錄下的暫存 staging，校驗 GPG/tar/manifest、路徑與符號連結安全後，才原子改名為 `--out`；失敗會清理 staging。
- 可選 `.sha256` 附屬檔存在時先校驗；未找到時仍執行結構校驗。還原目錄是 staging，確認內容和權限後再人工切換正式資料。
- TUI：F1 → 設定 → 備份建立／備份還原。建立頁要求 GPG 指紋；Ctrl+O 透過目錄選擇器選擇輸出目錄，輸出目錄與檔名分兩欄填寫（預設檔名可編輯），root 固定為目前 PKI 上層目錄，包含項目使用預設值；還原頁選擇歸檔後自動校驗（Ctrl+R 可重新校驗），Ctrl+T 選擇父目錄並產生一個尚不存在的最終目標；目標不是 staging，還原先寫同目錄 staging，校驗後原子改名，失敗清理，不覆蓋現有目錄。

## config

### config init

~~~bash
neca config init
neca config init --force
neca config init --from-env
~~~

- 寫入設定檔；已存在時需 `--force`。
- 新檔案權限為 0600；覆寫時保留原權限。
- `--from-env` 以目前環境／預設值產生設定，而不是範例範本。
- 產生 `schemaVersion: 2` 設定；v1/0 設定仍可讀取。
- 升級舊設定先執行 `neca config migrate` 檢查；確認後用 `--write` 遷移，寫入前自動產生 0600 備份。

### config migrate

~~~bash
neca config migrate --check
neca config migrate --write
~~~

- 預設只檢查；`--check` 明確唯讀，不修改檔案。
- `--write` 將 v1/0 遷移到 schema v2，保留原檔案權限並建立帶時間戳記的備份。
- v2 嚴格拒絕未知欄位、重複鍵、非法列舉／範圍、相對路徑與 Web 安全邊界；v1 保持寬容讀取。
- 含 v2 不識別欄位的 v1 設定會拒絕遷移，避免靜默遺失欄位。

### config show / validate / path

~~~bash
neca config show
neca config validate
neca config path
~~~

- `show`：輸出目前生效設定的 JSON 快照，包含 `schemaVersion`、遷移狀態、路徑與 Web 設定。
- `validate`：載入並校驗設定；v2 嚴格檢查未知欄位與非法值，通過時輸出設定檔路徑。
- `path`：只輸出目前設定檔路徑。

### config export-env

~~~bash
neca config export-env
~~~

輸出可直接交給 shell 的環境變數指派。輸出可能包含敏感設定，請在受控終端使用，不要寫入日誌、工單或公開聊天。

## pass：necap 認證管理

僅在 necap 已啟用且 helper 可用時使用；所有寫入操作都會要求重新驗證管理員密碼與現有 TOTP／恢復碼。

~~~bash
neca pass status
neca pass totp add
neca pass totp remove
neca pass passkey list
neca pass passkey remove <ID>
neca pass recovery regenerate
neca pass policy <password|totp>
~~~

- passkey 註冊只在 Web 安全設定完成；CLI 只列出和刪除。
- passkey/any 策略只能在 Web 安全設定頁驗證後切換；CLI 的 password/totp 策略也會要求目標 TOTP 驗證。
- 恢復碼只顯示一次。
- 目前策略依賴的唯一第二因素不能被刪除。
- 無密碼 TOTP-only/Passkey-only 登入不在 v1.7 範圍內。

## cert：憑證管理

### cert list

~~~bash
neca cert list
neca --json cert list
~~~

列出 CN、狀態、序號、平台、到期與備註，並顯示 CRL 撤銷項目數。不接受額外位置參數。

### cert expiring

~~~bash
neca cert expiring
neca cert expiring --days 60
neca --json cert expiring --days 30
~~~

唯讀列出未來 N 天內到期的有效憑證，預設 30 天；輸出 CN、到期時間與剩餘天數，
並顯示已過期憑證數量。僅包含 `valid` 狀態，已撤銷／未索引不進入提醒。

### cert verify

~~~bash
neca cert verify
neca cert verify alice
neca cert verify alice bob
~~~

檢查用戶端 p12：是否只含用戶端憑證、演算法是否符合預期、密碼長度是否合規，並使用 CA 憑證驗證用戶端憑證鏈。省略 CN 時檢查 `clients/` 下全部用戶端。CA 缺失或鏈驗證失敗會寫入 stderr 告警，但結束代碼仍為 0（與歷史指令碼一致）；它不能替代用戶端實機匯入測試。`--json` 的每個 report 額外包含 `chainChecked`、`chainOK` 與 `chainMessage`。鏈驗證只驗證信任鏈與有效期限，不檢查 CRL 撤銷狀態。

### cert issue

~~~bash
neca cert issue alice --platforms windows,android --days 365 --zip
neca cert issue alice --platforms windows,linux --installers windows --p12-profile compat --zip --dry-run
~~~

| 參數 | 說明 |
|---|---|
| `<CN>` | 必填；只允許 `A-Z a-z 0-9 . _ -` |
| `--platforms a,b` | 平台清單；省略時用設定預設值 |
| `--days N` | 有效期限天數；省略時用設定預設值 |
| `--installers none\|all\|清單` | 產生一鍵安裝指令碼；省略時用設定預設值（通常為 none） |
| `--p12-profile compat\|modern` | p12 演算法：compat 為 3DES/SHA1，modern 為 AES-256/SHA256 |
| `--zip` | 在下載目錄產生帶有效期限的 zip |
| `--no-reload` | 不自動重新載入 CRL，由你手動載入 |

私鑰只留在伺服器，不進入用戶端 zip。簽發會寫入稽核記錄。

### cert reissue

~~~bash
neca cert reissue alice --platforms windows,android --days 365 --zip
~~~

參數與 issue 相同。會封存舊憑證並產生新序號；用戶端必須重新匯入新套件。重新簽發前建議備份 `clients/alice/` 與 `pki/meta/alice.env`。

### cert revoke / cert unrevoke

~~~bash
neca cert revoke alice
neca cert unrevoke alice
neca cert revoke alice --no-reload
~~~

撤銷或恢復憑證並重建 CRL；預設透過 `swanctl --load-creds` 熱載入，不重新啟動 strongSwan。對已處於目標狀態的憑證會給出提示，不視為錯誤。`--no-reload` 跳過自動重新載入。

### cert trash

~~~bash
neca cert trash alice
~~~

把憑證、用戶端套件與中繼資料移入回收桶，不實體刪除，可還原。

### cert export

~~~bash
neca cert export issued
neca cert export revoked
neca cert export issued --out /tmp/issued.csv
~~~

匯出 CSV，類型必須是 `issued` 或 `revoked`；`--out` 省略時使用預設匯出路徑。`issued`/`revoked` 與 `--out` 的順序可互換。

### cert platform

~~~bash
neca cert platform add alice --platforms linux --installers linux --zip
neca cert platform set alice --platforms windows,android,linux
~~~

- `add`：為已有憑證補產生新平台套件；支援 `--installers` 與 `--zip`。
- `set`：只修改平台標註，不重新產生套件；只接受 `--platforms`。

### cert package

~~~bash
neca cert package alice --platforms windows,android --installers windows --p12-profile compat --zip
~~~

從已有憑證重建平台套件，不簽發新憑證、不更換金鑰。參數與 issue 的平台／安裝器／p12 部分相同。

可選對整個 zip 做 GPG 分離簽章：

~~~bash
neca cert package alice --zip --gpg-signer <簽章金鑰指紋> [--gpg-homedir <目錄>]
~~~

- `--gpg-signer` 需要同時使用 `--zip`；只接受 16–64 位十六進位指紋，私鑰由本機 `gpg-agent` 使用。
- 成功後產生 `<zip>.asc`，並用本機公開金鑰自校驗簽章者指紋；失敗會刪除本次 zip。
- 簽章不提供加密；公開金鑰和指紋應透過獨立管道發布。Web 下載頁會顯示簽章者指紋並提供 `.asc` 下載，但不能取代獨立公開金鑰散布。

### cert import

~~~bash
neca cert import alice --p12 alice.p12 --password-file alice.p12.pass
neca cert import alice --cert alice.crt --key alice.key
neca cert import alice --cert alice.crt --key alice.key --key-password-file alice.key.pass --dry-run
~~~

v1.4 支援兩種互斥來源：由目前 CA 簽發、能通過憑證鏈驗證的 p12；或 PEM 格式的單張用戶端憑證 + PEM 私鑰。p12 或 cert/key 必須相符並恰好包含一個用戶端憑證和一個私鑰；CN、序號、clients 目錄、meta 或 CRL 衝突時拒絕，不覆寫、不 repair。密碼檔與私鑰檔必須是權限 0600 的一般檔案（Windows 僅記錄 ACL 限制）；加密私鑰需要 --key-password-file。

過期憑證預設拒絕；使用 `--allow-expired` 並完成 Y/N 再次確認後，以 index 狀態 E 匯入，並提示後續執行 `neca cert reissue <CN>` 或 `neca cert revoke <CN>`。JSON 模式需要同時提供 `--allow-expired`（僅過期時）和 `--yes`。`--zip` 可在匯入後產生下載套件；`--platforms`/`--installers`/`--p12-profile` 與 issue 語意一致。

### cert import-batch

~~~bash
neca cert import-batch ./batch --password-dir ./secrets --dry-run
neca cert import-batch ./batch --password-dir ./secrets --yes
~~~

批次目錄優先，不需要必填清單。每個 CN 一個目錄，檔名為固定約定：

~~~text
batch/
  alice/client.p12                 # p12 來源
  bob/client.crt                   # 或 cert+key 來源
  bob/client.key
  bob/entry.json                   # 選用覆寫
secrets/
  alice.pass                       # p12 密碼
  bob.key.pass                     # 加密私鑰密碼（如需要）
~~~

- p12 密碼檔支援 CN.pass；相容舊命名 CN.p12.pass。加密 key 使用 CN.key.pass。
- 可選 entry.json 僅覆寫 platforms、installers、p12Profile、allowExpired；不要寫入密碼或任意路徑。
- 單筆失敗不會回滾其他成功項目；結束代碼 3 表示至少一筆失敗，逐項結果仍會輸出。
- 過期憑證需要 allowExpired/--allow-expired；實際匯入仍必須明確 --yes，--dry-run 不寫入檔案。
- CN 目錄只放固定檔案；未知的非隱藏檔案、子目錄或符號連結會使該筆失敗。
- 批次匯入在 TUI 維護頁提供 dry-run 預覽與確認執行；Web/helper 仍不接收 p12、私鑰或口令，TUI 也只用密碼檔路徑。

## pki：索引與下載目錄

### pki index sync

~~~bash
neca pki index sync
~~~

為手動放入的憑證補索引與中繼資料。不接受額外參數。

### pki downloads list

~~~bash
neca pki downloads list
~~~

列出下載目錄中的 zip、大小與到期時間。

### pki downloads clean

~~~bash
neca pki downloads clean
neca pki downloads clean --all
~~~

預設只刪除已過期的 zip；`--all` 刪除全部下載檔案。該指令不會觸碰憑證或平台套件。

## trash：回收桶

~~~bash
neca trash list
neca trash restore <項目ID>
neca trash purge <項目ID>
neca trash purge --expired
~~~

- `list`：顯示項目 ID、CN 與移入時間。
- `restore`：依項目 ID 還原憑證與檔案。
- `purge`：實體刪除；互動確認預設 N，自動化可加 `--yes`。`--expired` 依設定的保留期批次清理。
- `--json trash purge` 必須同時提供 `--yes`，否則回傳用法錯誤。

## web：Web 面板管理

### web status

~~~bash
neca web status
neca web
~~~

顯示 Web 是否啟用、監聽位址、唯讀／可寫模式、sessionEpoch、CSV 匯出、閒置逾時、Passkey 與 helper 狀態。

### web readonly

~~~bash
neca web readonly status
neca web readonly on
neca web readonly off
~~~

- `on`：切換為唯讀（需要 root）。
- `off`：切換為可寫（需要 root）；還要求 helper 可用、socket 權限正確、CA 私鑰存在，避免「設定可寫但沒有寫入邊界」的半狀態。
- 修改後依提示發送 SIGHUP 讓執行中的 Web 重新載入。

### web idle-timeout

~~~bash
neca web idle-timeout status
neca web idle-timeout 30m
neca web idle-timeout 1h
~~~

查看或修改閒置逾時。允許範圍 5m–24h，預設 30m；絕對工作階段上限為 24h。修改需要 root，並需 SIGHUP 重新載入。

### web export

~~~bash
neca web export on
neca web export off
~~~

開啟或關閉 Web 的 CSV 匯出（預設關閉）。需要 root；修改後需 SIGHUP 重新載入。

### web lock

~~~bash
neca web lock --yes
~~~

強制唯讀、遞增 `sessionEpoch` 使全部舊工作階段失效，並發送 SIGHUP。需要 root；互動確認預設 N，JSON 模式必須提供 `--yes`。

### web lockdown

~~~bash
neca web lockdown --yes
~~~

只停止明確命名的 `neca-web` 與 `neca-web-helper` 容器，不觸碰 SSH、strongSwan 或 VPN。需要 root；互動確認預設 N，JSON 模式必須提供 `--yes`。

### web hash-password

~~~bash
read -r -s pw
printf '%s' "$pw" | neca web hash-password
~~~

從 stdin 讀取密碼，輸出 bcrypt 雜湊（cost 12）；密碼至少 8 個字元。不讀取設定、不要求 root，供產生 `NECA_WEB_PASSWORD_HASH` 使用；密碼不會進入 argv 或日誌。

## doctor：診斷

~~~bash
neca doctor
neca --json doctor
~~~

檢查設定、CA 憑證、CA 私鑰、索引、CRL、Web 設定、docker 執行檔、稽核檔案與 helper。`WARN` 不影響結束代碼；任一 `FAIL` 回傳結束代碼 2。lite 環境沒有 CA／Web 檔案時出現 FAIL 屬於預期，請依部署形態判斷。

## 常見組合

~~~bash
# 先預演再簽發
neca --dry-run cert issue alice --platforms windows,android --zip
neca cert issue alice --platforms windows,android --zip

# 指令碼讀取結構化清單
neca --json cert list

# 撤銷並立即熱載入 CRL
neca cert revoke alice

# 自動化清理過期回收桶項目
neca trash purge --expired --yes

# 疑難排解
neca doctor
neca web status
~~~

> 安裝、升級和復原見 [安裝、升級與復原](install.md)；憑證資料模型見 [憑證管理](certificates.md)；Web 權限邊界見 [Web 面板](web.md) 與 [安全、權限與備份](security.md)。
