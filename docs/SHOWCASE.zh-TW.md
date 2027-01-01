<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="assets/brand/umbramux-readme-dark.svg" width="380">
  </picture>
</p>

# Umbramux — 成品圖覽與 SSH 控制台預覽

> **預覽語言**：[English](SHOWCASE.md) · [**简体中文**](SHOWCASE.zh-CN.md) · **繁體中文**  
> **相關文件**：[繁體中文快速安裝封面](i18n/README.zh-TW.md) · [English 完整技術指南](GUIDE.md) · [简体中文完整技术指南](GUIDE.zh-CN.md)

> [!IMPORTANT]
> **安裝前必讀 — 開發階段與公告入口：** 本專案仍處於持續打磨階段，尚未達到最終完成態。安裝或部署前，請務必先查看 [**官方公告（`notices/announcement.md`）**](../notices/announcement.md) 與 [**目前開發狀態與進度（`notices/dev-status.md`）**](../notices/dev-status.md)，掌握最新動態、已知限制與注意事項。

*如果看不懂文字介紹，不如直接看看成品樣子。*

> 說明：截圖中的公網 IP、管理埠號與 SNI 網域均已脫敏處理；下方 SSH 終端輸出範例皆標註為 **開發版**。

---

## 一、Web UI 控制面板實拍

### 01 · 系統總覽（深色 / 淺色與多語系介面）

即時顯示 CPU、記憶體、磁碟、公網吞吐、代理節點與身份配額、**表層埠口管理器 v3** 狀態、靈感源自 RPRX 與 XTLS 社群的 **6 維度曝險風險評分**，以及三大獨立組件的運作狀態。

**英文 — 深色主題：**

<img alt="Umbramux 系統總覽 英文 深色主題" src="assets/screenshots/overview-en-dark.jpg" width="100%">

**英文 — 暖米白淺色主題：**

<img alt="Umbramux 系統總覽 英文 暖米白淺色主題" src="assets/screenshots/overview-en-light.jpg" width="100%">

**中文 — 深色主題（多語系介面預覽）：**

<img alt="Umbramux 系統總覽 中文 深色主題" src="assets/screenshots/overview-zh-dark.jpg" width="100%">

---

### 語言與外觀中心（9 大預設 · 七彩色譜 · 自訂桌布）

內建 **跟隨系統**、**純黑 OLED**、**炭灰單色**、**淺色日光**、**暖米白**、**雙 GPU 虛空玻璃**、**七彩色譜**、**自訂純色/漸層** 與 **自訂桌布**，支援色溫微調，並於底部提供 SSH 崩潰救援指令（`um-ui [39] [5]` / `umbramux sys setting theme reset`），避免主題異常造成白屏。

<img alt="Umbramux 語言與外觀中心" src="assets/screenshots/appearance-theme-studio.jpg" width="100%">

---

### 02 · 代理管理（Core Studio 核心工作台與範本）

分區工作台涵蓋 **活躍實例與節點**、**代理配置器**、**內核安裝/卸載管理** 與 **代理 TLS 偽裝**。內建 5 大現代主力內核（**Hysteria 2**、**NaiveProxy**、**Sing-box**、**WireGuard**、**Xray-core 後量子版**），可依需求展開 8 個二級／相容內核，並提供一鍵單協議範本與 **3x-ui / x-ui / v2ray** 舊版遷移工具。

<img alt="Umbramux 代理管理與核心工作台" src="assets/screenshots/proxy-manager-core-studio.jpg" width="100%">

---

### 03 · 應用與執行中心

整合精選零冗餘官方範本（**OpenSpeedTest**、**FileBrowser**、**Uptime Kuma**、**vlmcsd**、**Halo CMS**）、附帶安全免責與 Compose 靜態掃描的第三方應用商店、自訂應用堆疊編排器（可按需補強資料庫與執行環境）及映像鏡像來源設定。

<img alt="Umbramux 應用與執行中心" src="assets/screenshots/app-runtime-center.jpg" width="100%">

---

### 04 · 埠口與 TLS — 第一層總覽與第二層連線心智圖

**第一層 · 活躍埠口總覽：** 監控宿主機原生 Go L4 表層路由器（`umbramux-portd`）健康狀態，集中管理活躍 TCP/UDP 埠口、共享 TLS 憑證、`mid-nginx` 站點、NAT 埠口跳躍與主動探測紀錄。

<img alt="Umbramux 埠口與 TLS 第一層總覽" src="assets/screenshots/ports-tls-topology.jpg" width="100%">

**第二層 · 埠口連線心智圖（`443 / TCP`）：** 點擊任意埠口卡片即可展開由左至右的完整流量拓樸——入口埠口 → Direct / SNI 規則 → TLS / REALITY 透傳 → 後端容器實例 → 未匹配流量回落策略，點擊任意節點即可直接調整。

<img alt="Umbramux 埠口與 TLS 第二層連線心智圖" src="assets/screenshots/ports-tls-mindmap.jpg" width="100%">

---

### 05 · Docker 與沙盒管理器

與內建代理嚴格隔離：一鍵建立免 `sshd` 的空白 **Debian / Ubuntu / Alpine** Linux 沙盒（可透過 `umbramux app shell` 或網頁 PTY 終端直連），集中檢視宿主機全部容器的即時 CPU / 記憶體 / 網路 I/O 與本地映像清理。

<img alt="Umbramux Docker 與沙盒管理器" src="assets/screenshots/docker-sandbox-manager.jpg" width="100%">

---

## 二、九大類互動式 SSH 控制台（`um-ui`）

Web UI 的核心功能皆同步映射於純終端互動控制台 `um-ui`，採 `[1x]`–`[9x]` 九大功能分區，並保留 `c` / `p` / `e` 專家與救援快捷鍵。

```text
==================================================================
  Umbramux 開發版 [zh-TW] | 標準版 | Docker: ONLINE
  面板: random_high_port/ip_cert   | 實例: 1/1 | 節點: 1
==================================================================
  -- [1x] 系統總覽、配置體檢與初始化精靈 ------------------------
  10. 系統狀態總覽與宿主機殘留路徑掃描
  11. 配置健康診斷與跨版本升級自動修復 (Config Doctor)
  12. 重新執行初始化精靈 (版本規模 / 面板模式 / 節點)
  13. 切換介面語言與外置語系包狀態 (en-US / zh-TW / 自訂包)
  14. 官方公告與本版本開發狀態（主動查詢）

  -- [2x] 內核應用商店與 Docker 管理器 v2 -----------------------
  20. 瀏覽並安裝內核模組 (標準版 / 完整版按需拉取)
  21. 內核版本管理 (即時查詢 / 鎖定最新或舊版 Tag)
  22. 管理、啟停或移除已安裝內核實例
  23. Docker 管理器 v2 (空白沙盒 / 免 sshd 終端 / 第三方應用)
  24. 內核管理（安裝 / 卸載與二級 8 內核子選單）
  25. 應用商店範本與 Compose 安全掃描

  -- [3x] 面板安全模式、TLS 憑證中心與認證配置 ------------------
  30. 面板模式、語言與 HTTPS 憑證層級 (高埠口/443/本地/CLI)
  31. 帳密、2FA (TOTP)、Root API Key 與登入鎖定管理
  32. 共享 TLS 憑證中心 (線上 ACME / 上傳與 IP 憑證 / 自簽 / 續簽)
  33. 控制台權限分級鎖定（解鎖 / 鎖定 Docker 與宿主機最高權限）

  -- [4x] 宿主機表層埠口管理器 v3 (direct/mux/raw/跳躍/探測) ----
  40. 表層埠口總覽矩陣 (TCP/UDP 模式、網域鎖與衝突檢查)
  41. 新增/刪除埠口或配置 3 種物理模式 (direct / mux / raw)
  42. 分流規則、優先級、mid-nginx 站點與專家配置套用
  43. 主動探測評估工具 (443/80 探測強度與來源 IP 分析)
  44. 靜態偽裝站範本庫與 Webroot 目錄管理
  45. Linux 內核 NAT 埠口跳躍 (UDP 區段如 20000-50000 -> 443)

  -- [5x] 代理建構器、快速範本、節點匯出與舊版遷移 --------------
  50. 代理建構器與 7 項單一協議範本 (VVR/VVT/H2/跳躍/WG/Naive/AnyTLS)
  51. 清理或移除已部署之代理節點與實例
  52. 匯出分享連結、終端 QR Code 與多用戶端訂閱
  53. 舊版遷移中心 (3x-ui SQLite 匯入 / 跨內核轉換)
  54. 雙模式代理建置器（快速預設 / 全自訂與乾跑預覽）
  55. 代理原生 TLS 與內建偽裝站 (/srv/webroot)

  -- [6x] 專家逃生艙與程式語言執行環境工作區 --------------------
  60. 專家逃生艙 (鎖定解鎖 / .env / Diff 快照與回滾)
  61. 程式語言專案建置與 Cron 定時任務

  -- [7x] 容器即時日誌、系統監控與備份還原 ----------------------
  70. 容器即時日誌與系統監控詳情
  71. 匯出與還原可攜式備份封存 (.tar.gz)

  -- [8x] VPS 網路體檢、防封評估加固與 BBR 調優 -----------------
  80. VPS 網路體檢中心 (IP 品質/解鎖/全球延遲/測速 [免費輔助])
  81. 6 維度曝險風險評分評估
  82. 曝險風險一鍵加固工具箱與 REALITY SNI 探測
  83. Linux 內核網路調優與 TCP BBR 狀態/啟用

  -- [9x] 服務快捷重啟與電源控制 --------------------------------
  90. 快捷重啟全部或單一 Docker 容器
  91. 重啟 Umbramux 雙核心守護進程 (umbramux-portd + umbramux-core)

  -- [專家與底層快捷鍵 (不佔用兩位數選單槽位)] ------------------
  c.  CLI 指令速查表 (顯示 10 大類 umbramux / um-ui 指令)
  p.  磁碟檔案路徑地圖與手動救援指南 (umbramux rescue)
  e.  專家原始模式 (用 nano/vi 編輯或直呼 docker compose)
  --------------------------------------------------------------
  00. 退出控制台 (輸入 00 / 0 / q)
  快捷指令：um-ui / umbramux | umbramux info | umbramux qr | umbramux rescue
==================================================================
請輸入選項 [10-91 / c,p,e / 00]:
```

---

## 三、19 種語言引擎與 Web UI / SSH 獨立語系切換（`um-ui` → `[13]`）

內建 5 級防崩潰退格與 `src_hash` 原文雜湊校驗，涵蓋 **19 種語言**（包含阿拉伯語、波斯語、古希伯來語等 RTL 排版），支援 **Web UI 與 SSH 終端分別指定語系（`U`）** 與最多 99 個自訂外置語系包（`20`）。

```text
  Switch Interface Language [Level 1] (CLI: en-US | Web UI: en-US)
------------------------------------------------------------------
  [Locale Engine / 多語系運作機制]
  1) Missing-Pack Fallback / 缺包安全退格: missing or corrupt packs fall back safely without crashing.
  2) 5-Level Guard / 5 級防崩潰退格: file -> surface -> 18 scopes -> per-key -> FNV-1a src_hash drift isolation.
  3) Chinese Fallback / 中文專屬退格鏈: zh-TW -> zh-CN (Built-in) -> en-US (ms-MY -> id-ID -> en-US).
  4) Version Tags / 版本標籤體系: Root Language (en-US); Plugin Follow · Latest (zh-CN/zh-TW); Stagnate · compatible (Track 2).
------------------------------------------------------------------
1. English (United States) (開發版 · Root Language)  [✓]
2. 简体中文（中国） (開發版 · Plugin Follow · Latest)
3. 繁體中文（台灣） (開發版 · Plugin Follow · Latest)
4. Русский (Россия) (開發版 · Stagnate · compatible)
5. فارسی (ایران) [RTL] (開發版 · Stagnate · compatible)
6. العربية (السعودية) [RTL] (開發版 · Stagnate · compatible)
7. Türkçe (Türkiye) (開發版 · Stagnate · compatible)
8. 日本語（日本） (開發版 · Stagnate · compatible)
9. 한국어（대한민국） (開發版 · Stagnate · compatible)
10. Tiếng Việt (Việt Nam) (開發版 · Stagnate · compatible)
11. ภาษาไทย (ประเทศไทย) (開發版 · Stagnate · compatible)
12. Bahasa Indonesia (Indonesia) (開發版 · Stagnate · compatible)
13. Bahasa Melayu (Malaysia) (開發版 · Stagnate · compatible)
14. हिन्दी (भारत) (開發版 · Stagnate · compatible)
15. Español (Latinoamérica) (開發版 · Stagnate · compatible)
16. Português (Brasil) (開發版 · Stagnate · compatible)
17. Deutsch (Deutschland) (開發版 · Stagnate · compatible)
18. Français (France) (開發版 · Stagnate · compatible)
19. עברית מקראית (Biblical Hebrew) [RTL] (開發版 · Stagnate · compatible)
20. Custom Language Library (custom.json / custom/*.json) (files=0/98)
   U. Set Web UI & SSH CLI Languages Separately (Web UI: en-US | SSH CLI: en-US)
0. Back to Main Menu
Select [1-19 Languages / 20 Custom Library / U Split / 0 Back]:
```

<details>
<summary>展開檢視英文版 SSH 控制台選單（<code>en-US</code>）</summary>

```text
==================================================================
  Umbramux Dev [en-US] | Standard | Docker: ONLINE
  Panel: random_high_port/ip_cert   | Instances: 1/1 | Nodes: 1
==================================================================
  -- [1x] System Overview, Config Doctor & Setup Wizard --------
  10. System Status Overview & Host Legacy Path Scan
  11. Config Health Doctor & Upgrade Mismatch Repair
  12. Re-run Setup Wizard (Edition / Panel / Bootstrap)
  13. Switch Interface Language (en-US / zh-TW / Custom Pack)
  14. Announcements & Current Release Dev Status (On-Demand)

  -- [2x] Kernel App Store & Docker Manager v2 -----------------
  20. Browse & Install Kernel Modules (Standard / Full Lazy-Pull)
  21. Kernel Versions (Live Fetch / Pin Latest or Legacy Tags)
  22. Manage, Start/Stop or Remove Kernel Instances
  23. Docker Manager v2 (Linux Sandbox / Zero-sshd Shell / Custom Apps)
  24. Kernel Manager (Install / Uninstall & 8-Kernel Level-2 Submenu)
  25. App Store Templates & Compose Security Scanner

  -- [3x] Panel Access Mode, TLS Certs & Credentials -----------
  30. Panel Settings & HTTPS Tier (HighPort/443/Local/CLI)
  31. Granular Credentials, 2FA (TOTP), Root Key & Login Unlock
  32. Certificate Center (Online ACME / Upload & IP Cert / Self-Signed / Renew)
  33. Control Console Privilege Tier (Lock / Unlock Docker & Host Control)

  -- [4x] Host Outer Port Manager v3 (direct/mux/raw/NAT/Probe) -
  40. Outer Port Matrix (TCP/UDP Modes, Conflicts & Live State)
  41. Add/Delete Port or Set 3 Modes (direct / mux / raw)
  42. Manage Rules, Priority, mid-nginx Sites, Expert Config & Apply
  43. Active Probing Assessment Widget (443/80 Probe Intensity & IPs)
  44. Static Camouflage Templates & Webroot Manager
  45. Kernel NAT Port Hopping (UDP Range e.g. 20000-50000 -> 443)

  -- [5x] Proxy Builder, Templates, Node Export & Migration ----
  50. Proxy Builder & 7 Single-Protocol Templates (VVR/VVT/H2/H2-Hop/WG/Naive/AnyTLS)
  51. Clean Up or Remove Provisioned Nodes & Instances
  52. Export Share Links, Terminal QR Code & Subscriptions
  53. Legacy Migration (3x-ui SQLite Import / Cross-Core Convert)
  54. Dual-Mode Proxy Configurator (Preset / Full Custom + Preview)
  55. Proxy-Native TLS & Built-in Camouflage (/srv/webroot)

  -- [6x] Escape Hatch & Language Runtime Workspaces -----------
  60. Escape Hatch (Lock/Unlock / .env / Snapshots / Rollback)
  61. Language Runtime Build & Cron Job Scheduler

  -- [7x] Container Logs, Telemetry & Backup/Restore -----------
  70. Live Container Logs & System Telemetry Details
  71. Backup & Restore Portable Archive (.tar.gz)

  -- [8x] VPS Diagnostics, GFW Risk Score & BBR Tuning ---------
  80. VPS Diagnostics Hub (IP Quality/Unlock/Global Ping/Speedtest [Aux])
  81. 6-Dimension Exposure Risk Score Assessment
  82. Exposure Risk Hardening Toolbox & REALITY SNI Probe
  83. Kernel Network Tuning & TCP BBR Status / Enable

  -- [9x] Quick Restart & Service Power Control ----------------
  90. Quick Restart All or Single Docker Container
  91. Restart Umbramux Core Daemons (systemctl restart umbramux-portd umbramux-core)

  -- [Expert & Low-Level Keys (No 2-Digit Slot Overflow)] ------
  c.  CLI Cheatsheet (Show Streamlined 10-Domain 'umbramux' Commands)
  p.  On-Disk File Path Map & Manual Recovery Guide (umbramux rescue)
  e.  Expert Raw Mode (Edit Files in nano/vi / Native docker compose)
  --------------------------------------------------------------
  00. Exit Console (Enter 00 / 0 / q)
  Quick Cmd: um-ui / umbramux | umbramux info | umbramux qr | umbramux rescue
==================================================================
Enter option [10-91 / c,p,e / 00]:
```

</details>
