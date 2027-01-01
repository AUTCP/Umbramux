<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="assets/brand/umbramux-readme-dark.svg" width="380">
  </picture>
</p>

# Umbramux — Visual & SSH Console Showcase

> **Showcase Languages**: **English** · [**简体中文**](SHOWCASE.zh-CN.md) · [**繁體中文**](SHOWCASE.zh-TW.md)  
> **Documentation**: [Quick Install Cover](../README.md) · [English Full Guide](GUIDE.md) · [简体中文完整技术指南](GUIDE.zh-CN.md)

> [!IMPORTANT]
> **Read Before Installing — Active Development Notice:** Umbramux is still actively evolving and not yet a finalized 1.0 release. Please check [**Official Announcements (`notices/announcement.md`)**](../notices/announcement.md) and [**Current Development Status (`notices/dev-status.md`)**](../notices/dev-status.md) before installing to review active progress, known limitations, and release notices.

*Not sure how it all fits together from text? Take a direct look at the finished Web UI and interactive SSH console below.*

> Note: Sensitive host details (public IP, admin port, SNI domains) are masked in the screenshots, and simulated SSH outputs below are labeled as **Dev** builds.

---

## 1. Web UI Control Deck

### 01 · System Overview (Dark & Warm Cream Light Themes)

Live host telemetry (CPU, memory, disk, throughput), proxy & identity quotas, **Outer Port Manager v3** status, RPRX/XTLS-inspired **6-Dimension Exposure Risk Score**, and one-click 3-block health status.

**English — Dark Theme:**

<img alt="Umbramux Overview English Dark" src="assets/screenshots/overview-en-dark.jpg" width="100%">

**English — Warm Cream Light Theme:**

<img alt="Umbramux Overview English Light" src="assets/screenshots/overview-en-light.jpg" width="100%">

**Simplified Chinese — Dark Theme (Multi-Language UI Preview):**

<img alt="Umbramux Overview Simplified Chinese Dark" src="assets/screenshots/overview-zh-dark.jpg" width="100%">

---

### Appearance & Theme Studio (9 Presets · Spectrum · Custom Wallpaper)

Switch between **System**, **Pure Black (OLED)**, **Charcoal**, **Light**, **Warm Cream**, **Dual-GPU Void Glass**, **7-Color Spectrum**, **Custom Solid / Gradient**, or **Custom Wallpaper** — complete with color-temperature tuning and a built-in SSH rescue command (`um-ui [39] [5]` / `umbramux sys setting theme reset`) in case a custom style ever needs an emergency reset.

<img alt="Umbramux Language and Appearance Studio" src="assets/screenshots/appearance-theme-studio.jpg" width="100%">

---

### 02 · Proxy Manager (Core Studio & Templates)

Dedicated proxy workspace split into **Active Instances & Nodes**, **Proxy Configurator**, **Kernel Manager**, and **Proxy TLS & Camouflage**. Configure the 5 modern primary cores (**Hysteria 2**, **NaiveProxy**, **Sing-box**, **WireGuard**, **Xray-core Post-Quantum**), expand 8 legacy/standalone cores on demand, deploy single-protocol templates, or migrate directly from **3x-ui / x-ui / v2ray**.

<img alt="Umbramux Proxy Manager Core Studio" src="assets/screenshots/proxy-manager-core-studio.jpg" width="100%">

---

### 03 · App & Runtime Center

Unified hub for curated zero-bloat official templates (**OpenSpeedTest**, **FileBrowser**, **Uptime Kuma**, **vlmcsd**, **Halo CMS**), guarded third-party app stores with Compose security scanning, custom stack composer with on-demand runtime/database supplements, and mirror settings.

<img alt="Umbramux App and Runtime Center" src="assets/screenshots/app-runtime-center.jpg" width="100%">

---

### 04 · Ports & TLS — Layer 1 Overview & Layer 2 Connected Mind-Map

**Layer 1 · Active Ports Overview:** Monitor the host-native Go L4 outer router (`umbramux-portd`), inspect listening TCP/UDP ports, TLS certificates, `mid-nginx` sites, NAT port hopping, and active probing telemetry.

<img alt="Umbramux Ports and TLS Layer 1 Overview" src="assets/screenshots/ports-tls-topology.jpg" width="100%">

**Layer 2 · Connected Port Mind-Map (`443 / TCP`):** Click any port card to inspect and edit the entire left-to-right traffic chain — Entry Port → Direct/SNI Rule → TLS / REALITY Passthrough → Backend Container Instance → Unmatched Fallback Policy.

<img alt="Umbramux Ports and TLS Layer 2 Mind-Map" src="assets/screenshots/ports-tls-mindmap.jpg" width="100%">

---

### 05 · Docker & Sandbox Manager

Strictly separated from built-in proxy nodes: spin up zero-`sshd` blank **Debian / Ubuntu / Alpine** Linux sandboxes (attachable via `umbramux app shell` or the Web PTY console), inspect host containers with live CPU/memory/net I/O metrics, and prune local Docker images.

<img alt="Umbramux Docker and Sandbox Manager" src="assets/screenshots/docker-sandbox-manager.jpg" width="100%">

---

## 2. Interactive 9-Category SSH Console (`um-ui`)

Every Web UI capability is mirrored in the interactive SSH console (`um-ui`), organized into 9 numbered domains (`[1x]`–`[9x]`) plus direct expert escape shortcuts (`c`, `p`, `e`).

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

---

## 3. 19-Language Engine & Split UI/CLI Localization (`um-ui` → `[13]`)

Built-in 5-level fault-isolated localization supporting **19 languages** (including RTL layouts and Biblical Hebrew), independent Web UI vs. SSH CLI language selection (`U`), and up to 99 custom external JSON packs (`20`).

```text
  Switch Interface Language [Level 1] (CLI: en-US | Web UI: en-US)
------------------------------------------------------------------
  [Locale Engine / 多语言运行机制]
  1) Missing-Pack Fallback: missing or corrupt packs fall back safely without crashing.
  2) 5-Level Guard: file -> surface -> 18 scopes -> per-key -> FNV-1a src_hash drift isolation.
  3) Chinese Fallback: zh-TW -> zh-CN (Built-in) -> en-US (ms-MY -> id-ID -> en-US).
  4) Version Tags: Root Language (en-US); Plugin Follow · Latest (zh-CN/zh-TW); Stagnate · compatible (Track 2).
------------------------------------------------------------------
1. English (United States) (Dev · Root Language)  [✓]
2. 简体中文（中国） (Dev · Plugin Follow · Latest)
3. 繁體中文（台灣） (Dev · Plugin Follow · Latest)
4. Русский (Россия) (Dev · Stagnate · compatible)
5. فارسی (ایران) [RTL] (Dev · Stagnate · compatible)
6. العربية (السعودية) [RTL] (Dev · Stagnate · compatible)
7. Türkçe (Türkiye) (Dev · Stagnate · compatible)
8. 日本語（日本） (Dev · Stagnate · compatible)
9. 한국어（대한민국） (Dev · Stagnate · compatible)
10. Tiếng Việt (Việt Nam) (Dev · Stagnate · compatible)
11. ภาษาไทย (ประเทศไทย) (Dev · Stagnate · compatible)
12. Bahasa Indonesia (Indonesia) (Dev · Stagnate · compatible)
13. Bahasa Melayu (Malaysia) (Dev · Stagnate · compatible)
14. हिन्दी (भारत) (Dev · Stagnate · compatible)
15. Español (Latinoamérica) (Dev · Stagnate · compatible)
16. Português (Brasil) (Dev · Stagnate · compatible)
17. Deutsch (Deutschland) (Dev · Stagnate · compatible)
18. Français (France) (Dev · Stagnate · compatible)
19. עברית מקראית (Biblical Hebrew) [RTL] (Dev · Stagnate · compatible)
20. Custom Language Library (custom.json / custom/*.json) (files=0/98)
   U. Set Web UI & SSH CLI Languages Separately (Web UI: en-US | SSH CLI: en-US)
0. Back to Main Menu
Select [1-19 Languages / 20 Custom Library / U Split / 0 Back]:
```

<details>
<summary>Preview Chinese SSH Console Menu (<code>zh-CN</code>)</summary>

```text
==================================================================
  Umbramux 开发版 [zh-CN] | 标准版 | Docker: ONLINE
  面板: random_high_port/ip_cert   | 实例: 1/1 | 节点: 1
==================================================================
  -- [1x] 系统总览、配置体检与初始化向导 ------------------------
  10. 系统状态总览与宿主机残留路径扫描
  11. 配置健康诊断与跨版本升级自动修复 (Config Doctor)
  12. 重新执行初始化向导 (版本规模 / 面板模式 / 节点)
  13. 切换界面语言与外置语言包状态 (en-US / zh-TW / 自定义包)
  14. 官方公告与本版本开发状态（主动查询）

  -- [2x] 内核应用商店与 Docker 管理器 v2 -----------------------
  20. 浏览并安装内核模块 (标准版 / 完整版按需拉取)
  21. 内核版本管理 (实时查询 / 锁定最新或旧版 Tag)
  22. 管理、启停或移除已安装内核实例
  23. Docker 管理器 v2 (空白沙盒 / 免 sshd 终端 / 第三方应用)
  24. 内核管理（安装 / 卸载与二级 8 内核子菜单）
  25. 应用商店模板与 Compose 安全扫描

  -- [3x] 面板安全模式、TLS 证书中心与认证配置 ------------------
  30. 面板模式、语言与 HTTPS 证书层级 (高端口/443/本地/CLI)
  31. 帐密、2FA (TOTP)、Root API Key 与登录锁定管理
  32. 共享 TLS 证书中心 (在线 ACME / 上传与 IP 证书 / 自签 / 续签)
  33. 控制台权限分级锁定（解锁 / 锁定 Docker 与宿主机最高权限）

  -- [4x] 宿主机表层端口管理器 v3 (direct/mux/raw/跳跃/探测) ----
  40. 表层端口总览矩阵 (TCP/UDP 模式、域名锁与冲突检查)
  41. 添加/删除端口或配置 3 种物理模式 (direct / mux / raw)
  42. 分流规则、优先级、mid-nginx 站点与专家配置应用
  43. 主动探测评估工具 (443/80 探测强度与来源 IP 分析)
  44. 静态伪装站模板库与 Webroot 目录管理
  45. Linux 内核 NAT 端口跳跃 (UDP 区段如 20000-50000 -> 443)

  -- [5x] 代理建构器、快速模板、节点导出与旧版迁移 --------------
  50. 代理建构器与 7 项单一协议模板 (VVR/VVT/H2/跳跃/WG/Naive/AnyTLS)
  51. 清理或移除已部署的代理节点与实例
  52. 导出分享链接、终端 QR Code 与多客户端订阅
  53. 旧版迁移中心 (3x-ui SQLite 导入 / 跨内核转换)
  54. 双模式代理建置器（快速预设 / 全自定义与干跑预览）
  55. 代理原生 TLS 与内置伪装站 (/srv/webroot)

  -- [6x] 专家逃生舱与编程语言执行环境工作区 --------------------
  60. 专家逃生舱 (锁定解锁 / .env / Diff 快照与回滚)
  61. 编程语言项目构建与 Cron 定时任务

  -- [7x] 容器实时日志、系统监控与备份恢复 ----------------------
  70. 容器实时日志与系统监控详情
  71. 导出与恢复可携式备份封存 (.tar.gz)

  -- [8x] VPS 网络体检、防封评估加固与 BBR 调优 -----------------
  80. VPS 网络体检中心 (IP 品质/解锁/全球延迟/测速 [免费辅助])
  81. 6 维度暴露风险评分评估
  82. 暴露风险一键加固工具箱与 REALITY SNI 探测
  83. Linux 内核网络调优与 TCP BBR 状态/启用

  -- [9x] 服务快捷重启与电源控制 --------------------------------
  90. 快捷重启全部或单一 Docker 容器
  91. 重启 Umbramux 双核心守护进程 (umbramux-portd + umbramux-core)

  -- [专家与底层快捷键 (不占用两位数菜单槽位)] ------------------
  c.  CLI 命令速查表 (显示 10 大类 umbramux / um-ui 命令)
  p.  磁盘文件路径地图与手动救援指南 (umbramux rescue)
  e.  专家原始模式 (用 nano/vi 编辑或直呼 docker compose)
  --------------------------------------------------------------
  00. 退出控制台 (输入 00 / 0 / q)
  快捷指令：um-ui / umbramux | umbramux info | umbramux qr | umbramux rescue
==================================================================
请输入选项 [10-91 / c,p,e / 00]:
```

</details>
