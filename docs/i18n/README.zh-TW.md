<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="460">
  </picture>
</p>

# Umbramux 繁體中文封面（`v1.0.0` · `20270101`）

> **核心文件**：[English 快速安裝封面](../../README.md) · [English 完整技術指南](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**成品圖覽與 SSH 預覽**](../SHOWCASE.zh-TW.md)  
> **多語言精簡封面**：[**简体中文**](README.zh-CN.md) · **繁體中文** · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)  
> *說明：完整技術指南僅提供英文與簡體中文版本；其餘語言頁面皆基於精簡封面版製作，如需以其他語言閱讀完整技術文件，請使用瀏覽器內建網頁翻譯功能。*

> [!IMPORTANT]
> **安裝前必讀 — 開發階段與公告入口：** 本專案仍處於持續打磨階段，尚未達到最終完成態。安裝或部署前，請務必先查看 [**官方公告（`notices/announcement.md`）**](../../notices/announcement.md) 與 [**目前開發狀態與進度（`notices/dev-status.md`）**](../../notices/dev-status.md)，掌握最新動態、已知限制與注意事項。

**Umbramux** 是一款完全基於 **Go 標準函式庫**打造（零第三方 Go 執行期依賴）的模組化宿主機 L4 埠口路由、多核心代理編排、應用與執行環境中心及純黑白 Web UI 控制面板，透過 **`pkg/contract`** 契約層以驗證 Unix Socket IPC、子進程 JSON RPC 與 SHA-256 校驗清單嚴格切分為三大獨立組件運作。

<p align="center">
  <a href="../SHOWCASE.zh-TW.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/overview-en-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="../assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI 系統總覽" src="../assets/screenshots/overview-en-dark.jpg" width="100%">
    </picture>
  </a>
</p>

> *如果看不懂文字介紹，不如直接看看成品樣子：* [**檢視完整 Web UI 成品圖覽與 9 大類 SSH 控制台（繁體中文）**](../SHOWCASE.zh-TW.md) · [**English Showcase**](../SHOWCASE.md) · [**简体中文图览**](../SHOWCASE.zh-CN.md)

## 1. 一鍵快速安裝（Linux VPS）

請於 Ubuntu、Debian、CentOS、Rocky 或 Alpine Linux 的 `root` SSH 階段執行。安裝腳本會自動檢查 Docker Engine 與 Compose v2、下載對應架構的組件壓縮包（或自動回退源碼編譯）、驗證 SHA-256、啟動 `umbramux-portd.service` 與 `umbramux-core.service`，並印出精簡登入卡片。

**安裝最新正式版（推薦，包含全部三大組件）：**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**安裝不同版本、組件組合或移除：**
```bash
# 安裝指定發行版本標籤（例如 v1.0.0）
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# 僅安裝純 MPL-2.0 組件（umbramux-ui + umbramux-core，跳過選配 GPL-3.0 診斷工具包）
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# 預選安裝與介面語系（例如繁體中文 zh-TW）
UMBRAMUX_LANG=zh-TW bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# 移除服務（保留 /opt/umbramux 設定檔、TLS 憑證與容器資料）
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

## 2. 三區塊架構與檔案位址

| 組件 ID | 程式碼路徑 | VPS 安裝路徑 | 授權條款 | 核心職責 |
|---|---|---|---|---|
| **`umbramux-ui`** | 根目錄 `/`（`webui/`、`locales/`、`cli/`、`i18n/`、`cmd/`） | `/opt/umbramux/components/umbramux-ui` + `/opt/umbramux/bin/umbramux` | **MPL-2.0**（[`LICENSE`](../../LICENSE)） | 模組化 Web UI 面板（分頁靜態資產、5 級容錯與 `src_hash` 防漂移多語系引擎、9 套主題與雙 GPU Aether 背景、`?safe_ui=1` 安全模式）、9 大類互動式 SSH 控制台（`um-ui`）、零依賴災難救援、統一核心啟動器（`umbramux`）及一鍵安裝腳本（`install.sh`）。 |
| **`umbramux-core`** | `umbramux-core/`（[`README.md`](../../umbramux-core/README.md)、[`OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)） | `/opt/umbramux/components/umbramux-core` | **MPL-2.0**（[`umbramux-core/LICENSE`](../../umbramux-core/LICENSE)） | 宿主機原生 Go L4 表層埠口路由器 `umbramux-portd`（`direct`/`mux`/`raw`、1 對 1 網域鎖、`*.`/`**.` 萬用字元比對）＋核心守護進程 `umbramux-core`：純 Docker 編排、31 個標準／完整雙版本模組、內核按需補強與映像鏡像引擎、`umbramux-app/v1` App Store 範本與 Compose 靜態安全掃描器、免 `sshd` 空白 Linux 沙盒與純 Go `/dev/ptmx` 網頁終端、Core Studio 五大標準主力代理建構器、獨立 `umbramux-mid-nginx`、共享 SAN／萬用字元 TLS 中心、RFC 6238 TOTP 2FA、多 VPS 納管及 `core/v1` 宣告式引擎。 |
| **`umbramux-features`** | `umbramux-features/` | `/opt/umbramux/components/umbramux-features` | **GPL-3.0**（[`umbramux-features/LICENSE`](../../umbramux-features/LICENSE)） | 選配增強工具包（受 RPRX 與 XTLS 社群啟發之六維曝險評分與加固、TCP BBR 調優、Config Doctor、VPS 網路體檢 `[80]`）。未安裝此組件時，`umbramux-core` 仍可 100% 獨立運作。 |
| **共享契約層** | `pkg/contract/` | `/opt/umbramux/manifest.json` | **MPL-2.0**（[`pkg/contract/LICENSE`](../../pkg/contract/LICENSE)） | 純三段式 SemVer（`1.0.0`）、獨立 8 位編譯日期（`20270101`）、標準路徑規範、5 級容錯語系契約（18 個模組作用域＋FNV-1a `src_hash`）、SHA-256 驗證、IPC 與組件載入器。 |

## 3. 五級容錯多語系系統

編譯產物僅內嵌 **Track 1 三語（`en-US`、`zh-CN`、`zh-TW`）**以維持精簡體積，Track 2 外部語系包置於 `/opt/umbramux/locales/`（不覆蓋使用者 `custom/` 語系），並支援依需求由 GitHub 下載單獨語系包或離線完整包。

- **18 種標準語言**：`en-US`、`zh-CN`（`-> en-US`）、`zh-TW`（`-> zh-CN -> en-US`）、`ru-RU`、`fa-IR`（RTL）、`ar-SA`（RTL）、`tr-TR`、`ja-JP`、`ko-KR`、`vi-VN`、`th-TH`、`id-ID`、`ms-MY`（`-> id-ID -> en-US`）、`hi-IN`、`es-419`、`pt-BR`、`de-DE`、`fr-FR`，支援 `ui_language` 與 `cli_language` 獨立設定，並對 IP、埠號、網址、指令套用 `.ltr-tech` 排版隔離。
- **五級容錯防線**：① 檔案 2 MiB 上限與 JSON 根驗證 → ② `cli`／`webui` 獨立解析互不影響 → ③ 18 個獨立模組作用域（`scope_versions`）單點回退 → ④ 單鍵／單條正則保護 → ⑤ FNV-1a `src_hash` 防語意漂移，英文原文變動時自動阻斷過時譯文。
- **第二層自訂語系庫（槽位 `20`，最多 99 個 A–Z 語系包）**：槽位 `01` 提供 `/opt/umbramux/locales/custom.json` 結構參考範本；槽位 `02`–`99` 自動掃描 `/opt/umbramux/locales/custom/*.json`。

## 4. 雙模組 CLI 指令與雙倉庫來源切換

- **`um-ui`**：UI 產品互動控制台（9 大類 SSH TUI、快速登入卡 `um-ui info`、面板設定）。
- **`umbramux`**：統一核心 CLI（應用、網站堆疊、443 埠路由、代理節點、憑證、宣告式設定、體檢、備份與零依賴救援）。

```bash
# 快速進入與組件驗證
um-ui                        # 開啟 9 大類互動式 SSH TUI 控制台
umbramux info                # 印出 Web UI 登入卡片（網址 / 帳號 / 2FA / RootKey 遮罩）
umbramux version             # 顯示 v1.0.0 (20270101) 三組件清單
umbramux verify              # 驗證 manifest.json 與三組件 SHA-256

# 常用運維指令
umbramux app ls              # 列出容器與沙盒
umbramux site catalog        # 檢視應用與執行環境目錄
umbramux port matrix         # 檢視宿主機 L4 埠口矩陣
umbramux node kernels        # 檢視代理內核與協議支援
umbramux cert list           # 檢視共享 TLS 憑證庫
umbramux diag score          # 執行六維曝險評分（需安裝 umbramux-features）

# 系統設定、執行期倉庫來源切換與災難救援
umbramux sys setting show
umbramux sys setting repo show
umbramux sys setting repo AUTCP/Umbramux
umbramux sys setting repo reset
umbramux sys setting lang zh-TW
umbramux sys setting 2fa status|enable|disable|recovery
umbramux sys backup export ./umbramux-backup.tar.gz
umbramux rescue
```

> 完整指令旗標、雙倉庫 `-ldflags` 建置期注入與進階開發文件請見英文完整版 [**`docs/GUIDE.md`**](../GUIDE.md)、[**`umbramux-core/OPERATIONS.md`**](../../umbramux-core/OPERATIONS.md) 及 [**`umbramux-core/docs/`**](../../umbramux-core/docs/)。

## 5. 上游軟體依賴與標準／全內核版軟體來源

### 基礎環境與系統依賴

| 依賴項目 | 用途 | 上游官方位址 |
|---|---|---|
| **Go 標準函式庫（`go 1.22`）** | `go.mod` 零第三方 Go 依賴，純標準庫編譯 | [go.dev](https://go.dev/) |
| **Docker Engine & Compose v2** | 容器隔離與生命週期編排 | [docker.com](https://www.docker.com/) |
| **Linux `systemd` / `OpenRC` 與 `/dev/ptmx`** | 系統服務託管與純 Go 沙盒終端 | [systemd.io](https://systemd.io/) |
| **ACME / `acme.sh`** | SAN 與萬用字元 TLS 自動簽發 | [github.com/acmesh-official/acme.sh](https://github.com/acmesh-official/acme.sh) |

### 代理與相容內核（標準版 vs. 全內核版）

| 模組 ID | 版本分級 | 預設容器映像 | 上游專案位址 |
|---|---|---|---|
| `xray` | **標準版（Standard）** | `ghcr.io/xtls/xray-core:latest` | [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core) |
| `sing-box` | **標準版（Standard）** | `ghcr.io/sagernet/sing-box:v1.10.7` | [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box) |
| `hysteria2` | **標準版（Standard）** | `tobyxdd/hysteria:v2` | [github.com/apernet/hysteria](https://github.com/apernet/hysteria) |
| `naiveproxy` | **標準版（Standard）** | `tinyserve/naiveproxy:latest` | [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy) |
| `wireguard` | **標準版（Standard）** | `lscr.io/linuxserver/wireguard:latest` | [wireguard.com](https://www.wireguard.com/) |
| `mihomo` | **全內核版（Full）** | `metacubex/mihomo:latest` | [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo) |
| `tuic` | **全內核版（Full）** | `itsusinn/tuic-server:latest` | [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic) |
| `shadowsocks-rust` | **全內核版（Full）** | `ghcr.io/shadowsocks/ssserver-rust:latest` | [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust) |
| `openvpn` | **全內核版（Full）** | `hwdsl2/openvpn-server:latest` | [openvpn.net](https://openvpn.net/) |
| `xray-prepqc` | **全內核版（Full）** | `ghcr.io/xtls/xray-core:26.3.27` | [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core) |
| `xray-1x` | **全內核版（Full）** | `teddysun/xray:1.8.24` | [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core) |
| `v2ray-v4` / `v2ray-v5` | **全內核版（Full）** | `v2fly/v2fly-core:v4.45.0` / `:latest` | [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core) |

### 網站入口、執行環境、資料庫與內建 App Store

| 模組／範本 | 版本分級 | 預設容器映像 | 上游專案位址 |
|---|---|---|---|
| `nginx` / `camouflage-static` | **標準版（Standard）** | `nginx:1.27-alpine` | [nginx.org](https://nginx.org/) |
| `caddy` | **標準版（Standard）** | `caddy:2.9-alpine` | [caddyserver.com](https://caddyserver.com/) |
| `python` | **標準版（Standard）** | `python:3.12-slim` | [python.org](https://www.python.org/) |
| `golang` | **標準版（Standard）** | `golang:1.23-alpine` | [go.dev](https://go.dev/) |
| `nodejs` | **標準版（Standard）** | `node:22-alpine` | [nodejs.org](https://nodejs.org/) |
| `bash` | **標準版（Standard）** | `bash:5.2-alpine3.20` | [gnu.org/software/bash](https://www.gnu.org/software/bash/) |
| `redis` | **標準版（Standard）** | `redis:7.4-alpine` | [redis.io](https://redis.io/) |
| `openspeedtest` | **標準版（Standard）** | `openspeedtest/latest:latest` | [openspeedtest.com](https://openspeedtest.com) |
| `filebrowser` | **標準版（Standard）** | `filebrowser/filebrowser:v2.31.2` | [filebrowser.org](https://filebrowser.org) |
| `uptime-kuma` | **標準版（Standard）** | `louislam/uptime-kuma:1` | [uptime.kuma.pet](https://uptime.kuma.pet) |
| `vlmcsd-kms` | **標準版（Standard）** | `mikolatero/vlmcsd:latest` | [github.com/Wind4/vlmcsd](https://github.com/Wind4/vlmcsd) |
| `halo-cms` | **標準版（Standard）** | `halohub/halo:2.20` | [halo.run](https://www.halo.run) |
| `haproxy` | **全內核版（Full）** | `haproxy:3.0-alpine` | [haproxy.org](https://www.haproxy.org/) |
| `apache` | **全內核版（Full）** | `httpd:2.4-alpine` | [httpd.apache.org](https://httpd.apache.org/) |
| `cpp` | **全內核版（Full）** | `gcc:14-bookworm` | [gcc.gnu.org](https://gcc.gnu.org/) |
| `php` | **全內核版（Full）** | `php:8.3-apache` | [php.net](https://www.php.net/) |
| `rust` | **全內核版（Full）** | `rust:1.83-slim` | [rust-lang.org](https://www.rust-lang.org/) |
| `mysql` | **全內核版（Full）** | `mysql:8.4` | [mysql.com](https://www.mysql.com/) |
| `mariadb` | **全內核版（Full）** | `mariadb:11.4` | [mariadb.org](https://mariadb.org/) |
| `postgres` | **全內核版（Full）** | `postgres:17-alpine` | [postgresql.org](https://www.postgresql.org/) |
| `wordpress` | **全內核版（Full）** | `wordpress:6.7-php8.3-apache` | [wordpress.org](https://wordpress.org/) |
| `alert-webhook` / `api-bridge` | **全內核版（Full）** | `alpine:3.21` | [alpinelinux.org](https://www.alpinelinux.org/) |

## 6. 關於贊助（Donation）與開源承諾

**Project AU** 旗下所有專案都將維持**免費開源、無付費版、無商業付費牆**。

說實話，並不是不缺錢——作為資源有限的獨立開發者，維持開發熱情、測試環境與 AI Token 開銷都需要真實成本，而自願贊助大概也是這類開源專案唯一合理的支持管道，我們也不打算裝高大上。不過現階段即便開放贊助，收款與管理也相對麻煩，因此在專案達到 **1,000 Stars 之前，我們不會開放任何個人或團隊贊助通道**。

如果你覺得 Umbramux 對你有幫助，不妨直接把這份支持贊助給上方列表中的上游開源核心與相依專案作者——或者，乾脆幫自己開一個好用的 AI 會員。

## 7. 授權條款

- **`umbramux-ui`（根目錄）、`umbramux-core/`、`pkg/contract/`**：採用 [**MPL-2.0**](../../LICENSE) 授權（與 GPL-3.0 Larger Works 相容，見 MPL-2.0 §3.3）。
- **`umbramux-features/` 與 `umbramux-aio`**：採用 [**GPL-3.0**](../../umbramux-features/LICENSE) 授權；未安裝 `umbramux-features` 時，`umbramux-core` 仍可 100% 獨立運作。

## 8. 深層指令與進階文件導覽

[English 完整技術指南](../GUIDE.md) · [简体中文完整技术指南](../GUIDE.zh-CN.md) · [成品圖覽與 SSH 預覽](../SHOWCASE.zh-TW.md) · [專案緣起與演進](../ORIGIN_STORY.md) · [開發日誌](../dev-logs/README.md) · [核心模組套件結構](../../umbramux-core/README.md) · [生產運維手冊](../../umbramux-core/OPERATIONS.md) · [443 埠口複用與 TLS 詳解](../../umbramux-core/docs/ports-and-tls.md) · [安全模型與 IPC 隔離](../../umbramux-core/docs/security-and-ipc.md) · [宣告式規範 (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [倉庫索引](../../REPO_MAP.md) · [治理規範](../../GOVERNANCE.md) · [更新日誌](../../CHANGELOG.md)
