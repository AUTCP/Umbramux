# Umbramux (`v0.6.4` · `20261229`)

> **語言導覽**：[English](../../README.md) · [简体中文](README.zh-CN.md) · **繁體中文** · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)
>
> **維護說明**：本文件於 `v0.6.4`（`20261229`）同步。英文主文件 [`README.md`](../../README.md) 為唯一權威基準，多語言概覽導讀僅於大版本發布時統一同步更新。

**Umbramux** 是一款完全基於 Go 標準函式庫打造（零第三方執行期依賴）的模組化宿主機 L4 端口路由、代理編排、網站堆疊組合與純黑白控制面板平台，透過 `pkg/contract` 契約層嚴格切分為三大獨立組件運作。

---

## 1. 三區塊架構

| 組件 | 程式庫路徑 | 授權條款 | 核心職責 |
|---|---|---|---|
| **`umbramux-ui`** | 根目錄 `/`（`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`） | **MPL-2.0** | 純黑白雙主題 Web UI 控制面板（外置 `locales/*.json` 共享語言包）、9 大類互動式 SSH 控制台（`um-ui`）、零依賴災難救援、統一 CLI 啟動器（`umbramux`）及一鍵安裝腳本（`install.sh`）。 |
| **`umbramux-core`** | `umbramux-core/` | **MPL-2.0** | 宿主機原生 Go L4 表層端口路由器 `umbramux-portd`（`direct`/`mux`/`raw`、一對一域名鎖與 `*.`/`**.` 萬用字元比對）與核心控制守護進程 `umbramux-core`：包含純 Docker 編排、31 個模組（標準版 13 / 完整版 18）、App Store 與 CasaOS Compose 靜態安全掃描器、免 `sshd` 空白 Linux 沙盒與純 Go PTY 網頁終端、PassWall 風格主力代理建構器與 5 項單一協議範本、共享 TLS 憑證中心（ACME/SAN/萬用字元/IP 憑證）、RFC 6238 TOTP 2FA、多 VPS 納管及 `core/v1` 宣告式設定引擎。 |
| **`umbramux-features`** | `umbramux-features/` | **GPL-3.0** | 選配增強工具套件（RPRX 六維防封風險評估與加固、TCP BBR 調優、Config Doctor、VPS 網路體檢 `[80]`）。未安裝本組件時，`umbramux-core` 仍可 100% 獨立運作。 |

---

## 2. 五級故障隔離多語言系統

- **18 種標準公開語言**：Web UI 與 SSH 終端共用同一套結構化 JSON 語言包；二進位檔內建 `en-US` 與 `zh-TW` 作為零網路備援基線，其餘 16 種標準語言支援按需線上拉取外置 JSON 包。
- **反漂移防護機制**：透過 18 個獨立模組作用域的 `scope_versions` 版本號與 FNV-1a `src_hash` 原文雜湊比對，任何語句遺漏、版本過期或格式損毀皆按詞條或作用域自動回退至基準語系，確保面板與 CLI 絕不崩潰。
- **二級自訂語言庫**：支援於 `/opt/umbramux/locales/custom/` 目錄存放最多 **99** 份依 A–Z 排序的自訂語言包（可匯出 `custom.json` 英文參考範本並於介面即時熱重載）。
- **離線部署支援**：針對氣隙或受限網路環境，安裝時可設定 `UMBRAMUX_LOCALE_BUNDLE` 一次匯入離線完整語言包封存。

---

## 3. 一鍵 Linux VPS 安裝

於 Ubuntu、Debian、CentOS、Rocky 或 Alpine Linux VPS 上以 root 執行安裝（自動檢查 Docker Engine 與 Compose v2、校驗 SHA-256 並啟動服務）：

**公開程式庫安裝：**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**私有程式庫安裝（需具備 `Contents: Read` 權限之 GitHub PAT）：**
```bash
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN
```

**離線語言包安裝（選用環境變數）：**
```bash
export UMBRAMUX_LOCALE_BUNDLE="/path/to/umbramux-locales-all.tar.gz"
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

---

## 4. 核心 CLI 速查與官方英文文件索引

```bash
um-ui                            # 開啟 9 大類互動式 SSH 控制台
umbramux info                    # 顯示 Web UI 快捷登入卡
umbramux verify                  # 驗證 manifest.json 與三組件 SHA-256 雜湊
umbramux rescue                  # 零依賴磁碟路徑地圖與手動救援指南
umbramux app ls                  # 管理容器實例、空白 Linux 沙盒、範本與安全掃描
umbramux site catalog            # 應用與執行中心、堆疊建置及按需補全內核
umbramux port matrix             # 檢視與管理 L4 表層端口矩陣 (direct/mux/raw)
umbramux node kernels            # PassWall 代理建構器、快速範本與節點匯出
umbramux cert list               # 共享 TLS 憑證中心 (ACME / SAN / 萬用字元)
umbramux config export           # 匯出、校驗、比對或回滾 core/v1 宣告式組態
```

- **英文權威主文件**：[`README.md`](../../README.md)
- **程式庫與模組導覽地圖**：[`REPO_MAP.md`](../../REPO_MAP.md)
- **核心架構說明**：[`umbramux-core/README.md`](../../umbramux-core/README.md)
- **正式環境維運手冊**：[`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- **治理與版本規範**：[`GOVERNANCE.md`](../../GOVERNANCE.md)
- **版本變更日誌**：[`CHANGELOG.md`](../../CHANGELOG.md)
