# Neko's Efficient Certificate Administrator

**README 語言 / Language：** [繁體中文（臺灣，目前）](README_zh-TW.md) · [簡體中文](README.md) · [English](README_EN.md)

[![License: AGPL-3.0-only](https://img.shields.io/badge/license-AGPL--3.0--only-blue)](LICENSE)

> [!CAUTION]
> **v2 已停止支援（EOL）**：v2.x 不再提供修復。v2.3.0 存在已知問題，不建議正式環境使用；繼續使用 v2.2.1 也不再受支援。本儲存庫正在重寫為 v3（破壞性變更，不相容 v2）；v3.0.0 不包含 TUI/Web。升級風險自負。

> [!NOTE]
> 本文件為 **README.md 的繁體中文（臺灣）譯本**。其他語言版本已同步至 v2.2.1；v2.2.1 變更仍以簡體中文版本為權威。英文翻譯：[README_EN.md](README_EN.md)。

> [!WARNING]
> **AI 揭露（使用前必讀）**：本專案的程式碼、偵錯、測試、CI／建置／部署指令碼、說明文件與說明網站內容主要由 AI 程式設計助理完成；人類維護者負責需求、審查、功能驗收與正式環境操作。完整邊界見 [AI-DISCLOSURE.md](AI-DISCLOSURE.md)。
>
> **責任限制**：軟體依「現狀」提供，不提供明示或默示擔保；在適用法律允許的範圍內，作者與 AI 工具提供者不對使用或誤用造成的損失負責。
>
> **安全邊界**：安全性測試尚不完整，不建議用於商業用途或高風險正式環境；如使用，請自行完成獨立安全審查、備份與復原驗證。
>
> **貢獻與回饋**：請先透過 Issue 說明問題或需求（[選擇 Bug / Feature / Question 範本](https://github.com/hyhdsl/neca/issues/new/choose)）；提交 PR 前請閱讀 [開發政策](docs/SECONDARY-DEVELOPMENT.md)。二次開發須遵守 AGPL。
>
> 相關檔案：[LICENSE](LICENSE) · [NOTICE](NOTICE) · [SECURITY.md](SECURITY.md) · [AI-DISCLOSURE.md](AI-DISCLOSURE.md) · [docs/SECONDARY-DEVELOPMENT.md](docs/SECONDARY-DEVELOPMENT.md)

**Neko's Efficient Certificate Administrator（neca，亦寫作 NECA）** 是面向 strongSwan IKEv2 的輕量憑證管理工具。一個 Go CLI、一個選用且預設唯讀的 Web 面板，以及一條受控的 root helper 寫入邊界。

🌐 [首頁](https://neca.nekobiglazyer.work) · 🇨🇳 [簡體中文文件](https://neca.nekobiglazyer.work/zh/) · 🇬🇧 [English](https://neca.nekobiglazyer.work/en/) · 📦 [v2.2.1](https://github.com/hyhdsl/neca/releases/tag/v2.2.1)

## ✨ 特性

- 🔐 **安全預設**：Web 預設唯讀；Web 容器非 root、沒有 <code>ca.key</code>、沒有 <code>docker.sock</code>。
- 🧾 **完整生命週期**：issue / reissue / revoke / unrevoke / delete，自動維護 CRL。
- 📦 **平台套件**：Windows / Linux / macOS / Android / iOS；選用安裝指令碼、p12 profile 與 zip 下載。
- 🐳 **部署簡單**：單一靜態二進位檔；lite 與 neca-web 雙映像，支援 amd64 / arm64。
- ⏳ **到期概覽**：CLI 與 Web 提供 30/60/90 天唯讀到期檢視，不修改憑證或設定。
- ⚙️ **可維運**：JSON 設定、<code>--json</code> / <code>--dry-run</code>、稽核日誌、SIGHUP 熱重載與 requestId 冪等快取。
- ⌨️ **Shell completion**：bash / zsh / fish / PowerShell 補齊指令、子指令與主要旗標。
- 🔗 **憑證鏈驗證**：<code>neca cert verify</code> 使用 CA 驗證憑證鏈；鏈驗證失敗只告警，不改變結束代碼約定。
- 📥 **批次匯入**：依 CN 目錄批次匯入 p12 或 cert+key；可選 <code>entry.json</code> 覆寫，單筆失敗不影響其他成功項目。
- 🖥️ **主機 TUI**：<code>neca tui</code> 提供概覽、憑證清單／詳情、簽發、撤銷、回收桶、檔案選擇、語言設定與簽章更新；p12/PEM 匯入仍僅限 CLI。
- 📥 **簽章更新**：主機 necat 可從本機簽章套件或 GitHub 穩定版下載更新，驗證 manifest／雜湊並保留復原備份。
- 🧩 **可擴充**：<code>internal/core/ports</code> 提供索引儲存與設定來源介面。

## 🚀 快速開始

固定版本標籤，先 dry-run，再簽發：

~~~bash
docker pull ghcr.io/hyhdsl/neca:v2.2.1
neca version
neca cert list
neca cert issue alice --platforms windows,android --zip --dry-run
neca cert issue alice --platforms windows,android --zip

# 批次匯入（建議先 dry-run）
neca cert import-batch ./batch --password-dir ./secrets --dry-run
~~~

部署時把 <code>/opt/ipsec</code> 掛載給容器，並透過 wrapper 或 compose 執行；完整步驟見 [安裝、升級與復原](https://neca.nekobiglazyer.work/zh-TW/#/install)。

## 🔐 驗證發布簽章

從 v1.5.1 起，正式 Release 提供 GPG 簽章的 <code>checksums.txt.asc</code> 與公開金鑰 <code>neca-gpg-key.asc</code>。Release 資產由專用 Ed25519 發布金鑰簽章，Git tag 使用既有個人 neca 金鑰，兩條鏈相互獨立。Git tag 簽章存在歷史缺口：v1.6.0、v1.7.0 與 v1.7 preview tags 未簽章，不要對 v1.7.0 使用 <code>git tag -v</code>；詳細說明見 GPG 驗證。

~~~bash
gh release download v2.2.1 --repo hyhdsl/neca --pattern checksums.txt --pattern checksums.txt.asc --pattern neca-gpg-key.asc
gpg --import neca-gpg-key.asc
gpg --fingerprint E514EB7C153AA24A3E4241F846CC03EE21F66795
gpg --verify checksums.txt.asc checksums.txt
sha256sum -c checksums.txt
git fetch --tags && git tag -v v1.5.2
~~~

驗證時必須核對發布金鑰指紋 <code>E514EB7C153AA24A3E4241F846CC03EE21F66795</code>；Git tag 的簽章者指紋為 <code>4DE8259A9C3E832137506D3C9398D6D10FD5A903</code>。完整說明、常見問題與公開金鑰來源見 [GPG 驗證](https://neca.nekobiglazyer.work/zh-TW/#/gpg)。

## 🧮 執行資源基線

> 以下為 2026-11-28 在 Linux amd64、2 vCPU、1.6 GiB 記憶體環境下的低負載實測與安全餘量；CLI 與 Web 分開列出，不包含主機 Docker、strongSwan、反向代理或高併發／大憑證庫的額外開銷。

| 元件 | 最低（低負載餘量） | 建議 |
|---|---|---|
| `neca` CLI | 1 vCPU / 64 MiB 記憶體 / 256 MiB 可用磁碟 | 1 vCPU / 256 MiB / 1 GiB |
| `neca-web` + helper | 1 vCPU / 256 MiB / 512 MiB 可用磁碟 | 2 vCPU / 512 MiB / 2 GiB |

實測參考：CLI 在 16 MiB 容器限制下可執行 `version`，常駐約 2.8 MiB；Web/helper 常駐合計約 15.5 MiB，healthcheck 為 healthy；兩個映像分別約 126.5 MiB 與 135.7 MiB。主機 Docker、OpenSSL 與瀏覽器前置依安裝頁執行；未單獨列出的主機細節，以安裝頁驗證通過、可正常運作為準。

## 🖥️ Web 面板

> **維護狀態（2026-12-04）**：由於人力與物力限制，自下一次穩定版起 Web 面板進入功能凍結／維護暫停；現有 Web 面板仍隨版本建置，保留安全修復與必要相容性修復，不再新增 Web 功能，也不再將 Web 人工功能驗收作為 TUI／核心發布門檻。開發重點轉為 necat TUI 與 neca 核心；待 TUI／核心功能完備後再評估 Web 面板恢復。
>
> **維護邊界**：Web 面板、Web root helper 與 broker（necap）在目前階段不新增功能、不做常規維護，也不納入 TUI／核心發布門檻；相關已知限制與問題記錄在本節和 [SECURITY_zh-TW.md](SECURITY_zh-TW.md)。安全回報仍依 SECURITY 的私下流程提交，是否修復依支援範圍評估，不承諾時限。

預設唯讀；需要寫入操作時，明確啟動 root helper 並關閉唯讀：

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web up -d web
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web --profile web-write up -d web web-helper
neca web readonly off
~~~

部署設定位於 <code>/opt/ipsec/config/neca.json</code>；Web 透過設定目錄掛載感知 SIGHUP 熱重載。Web 預設只監聽回送位址，建議先連上 VPN，再從 VPN 內經穩定網域名稱存取面板；公網或一般內網存取屬於受支援但非建議的部署方式，必須由部署者於同一主機以 TLS 反向代理轉送到回送連接埠，並自行承擔 TLS、存取控制、限流與稽核責任。應用程式本身始終只綁定回送位址，不允許直接監聽 <code>0.0.0.0</code>。

> **v2.2.1 fail-closed**：Web 寫入操作在 root Web 稽核或 reload broker 無法使用時直接回傳 503，不執行簽發／修改；`/healthz` 以 `auditOK`／`brokerOK` 揭露相依狀態。

> **v2.0.0 變更**：Web 預設啟用且預設唯讀（`readOnly=true`）；Web 不再提供寫入模式開關，寫入模式僅由 CLI `neca web readonly on|off` 管理，全域寫入鎖保留。RBAC 改為主群組 `read` / `executor` / `administrator`：executor 依使用者勾選 `download` / `issue` / `revoke` / `unrevoke` / `delete`（`download` 僅限使用者憑證）；administrator 自動擁有全部 executor/read 權限及 `edit-user` / `admin`；`write` 是衍生群組，不儲存、不可指派。schema 升至 v4。`cert-issue` 群組只簽發使用者憑證（含 VPN 用戶端憑證），Web TLS／VPN 伺服器／CA 憑證僅限 administrator/root。v2.0.0-rc 只保留簽章 tag／原始碼，不建立 Release、不推送 Docker。v1.7 已於 v2.0.0 正式發布後停止安全維護；安全問題透過儲存庫 Security Advisory 記錄。

## 📚 說明文件

| 入口 | 內容 |
|---|---|
| 🌐 [首頁](https://neca.nekobiglazyer.work) | 專案介紹與快速入口 |
| 🇨🇳 [簡體中文說明](https://neca.nekobiglazyer.work/zh/) | 安裝、憑證、Web、API、安全、FAQ |
| ⌨️ [常用指令速查](https://neca.nekobiglazyer.work/zh-TW/#/cheatsheet) | 複製即可使用的常用指令 |
| ⌨️ [子指令參考](https://neca.nekobiglazyer.work/zh-TW/#/commands) | 全域旗標、全部子指令、參數、確認與結束代碼 |
| 🇬🇧 [English](https://neca.nekobiglazyer.work/en/) | English core pages |
| 🧪 [Web API](https://neca.nekobiglazyer.work/zh-TW/#/api) | 實驗性介面說明 |
| 🐳 [安裝、升級與復原](https://neca.nekobiglazyer.work/zh-TW/#/install) | Docker／二進位安裝、升級、復原 |
| 🔏 [GPG 驗證](https://neca.nekobiglazyer.work/zh-TW/#/gpg) | Release checksums、指紋與 Git tag 驗證 |
| 🛠️ [開發、授權條款與回饋](https://neca.nekobiglazyer.work/zh-TW/#/development) | 本機建置、架構、發布流程、貢獻 |
| 🤖 [AI 揭露](AI-DISCLOSURE.md) | AI 參與範圍與驗收邊界 |

## 🛠️ 開發

~~~bash
docker compose run -T --rm dev make all      # 格式 + vet + 文件 + 測試 + 交叉編譯
docker compose run -T --rm dev make shadow   # 新舊實作影子比對
docker compose run -T --rm dev make test     # go test -race ./...
~~~

常用檢查：<code>make check-docs</code>、<code>make check-locales</code>、<code>make check-ascii</code>。詳細目標與架構說明見 [說明網站開發頁](https://neca.nekobiglazyer.work/zh-TW/#/development)。

## 📌 狀態

- **目前穩定版**：v2.2.1
- **下一版本**：v2.3（待規劃；範圍確認後另行發布）
- **分支**：main 為 v2 主線；release/2.x 僅用於發布準備
- **邊界**：v2.2.0 新增主機 necat TUI 與簽章更新套件；v2.2.1 將 Web 寫入操作改為相依不可用即拒絕（fail-closed）；v2.0 引入多使用者／RBAC；v1.7 為單一管理員且已停止安全維護；Web API 仍標記為實驗性介面，升級前請備份並閱讀 v2 文件
- **安全視窗**：v1.7 已停止接收修復；v2.2.x 接受安全修復；不設公開安全承諾
- **開發重點（2026-12-04）**：necat TUI 與 neca 核心；Web 面板自下一次穩定版起維護暫停（安全／相容修復除外）
- **未來方向（未排期）**：單機多協定憑證管理（OpenVPN / WireGuard / strongSwan IKEv2）；在核心抽象與 TUI 功能穩定後評估

## ⚖️ 授權條款與致謝

**AGPL-3.0-only**：允許商業使用，但散布或網路服務須依 AGPL 公開對應原始碼；必須保留原作者、儲存庫連結與授權條款。詳見 [LICENSE](LICENSE)、[NOTICE](NOTICE) 與 [二次開發政策](docs/SECONDARY-DEVELOPMENT.md)。

本專案建立在大量上游工作之上，特別感謝：

- **Go** 標準函式庫與工具鏈（[golang/go](https://github.com/golang/go)），以及 `golang.org/x/crypto`（[golang/crypto](https://github.com/golang/crypto)）與 `golang.org/x/text`（[golang/text](https://github.com/golang/text)）；
- **strongSwan** 與 IKEv2 社群（[strongswan/strongswan](https://github.com/strongswan/strongswan)），為憑證、CRL 與 VPN 設定提供實務基礎；
- **OpenSSL**（[openssl/openssl](https://github.com/openssl/openssl)），承擔憑證、金鑰與 PKCS#12 的核心操作；
- **Bubble Tea v2 / Charmbracelet**（[charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea)），為主機 necat TUI 提供終端機 UI 基礎；
- **go-webauthn**（[go-webauthn/webauthn](https://github.com/go-webauthn/webauthn)）、**fxamacker/cbor**（[fxamacker/cbor](https://github.com/fxamacker/cbor)）、**rsc.io/qr**（[rsc/qr](https://github.com/rsc/qr)）與 **modernc.org/sqlite**（[pkg.go.dev](https://pkg.go.dev/modernc.org/sqlite)），用於 necap 的 WebAuthn、序列化、TOTP 二維碼與本機儲存；
- **Docker Engine / Buildx / QEMU**（[moby/moby](https://github.com/moby/moby)、[docker/buildx](https://github.com/docker/buildx)、[qemu/qemu](https://github.com/qemu/qemu)），支援多架構映像與可重現的開發環境；
- **GitHub Actions**（[actions/runner](https://github.com/actions/runner)），提供 CI、簽章發布與映像管線；
- **Docsify**（[docsifyjs/docsify](https://github.com/docsifyjs/docsify)）與說明網站相關工具，以及所有提交 Issue、測試與建議的使用者；
- **DeepSeek Harness**（[deepseek-ai/deepseek-harness](https://github.com/deepseek-ai/deepseek-harness)），作為本專案的主要 AI 程式設計與發布協作工具。

上游專案的授權條款與著作權歸其各自作者所有；本專案僅保留必要的引用與授權聲明。如果你發現第三方依賴、授權條款或致謝資訊遺漏，請使用 [「依賴與致謝」Issue 表單](https://github.com/hyhdsl/neca/issues/new?template=dependency_acknowledgement.yml)；維護者核驗後會更新本節。

[![](https://img.shields.io/badge/powered_by-dsh-4D6BFE?style=flat-square&logo=deepseek&logoColor=white)](https://github.com/deepseek-ai/deepseek-harness)
