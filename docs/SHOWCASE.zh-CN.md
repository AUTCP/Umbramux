<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="assets/brand/umbramux-readme-dark.svg" width="380">
  </picture>
</p>

# Umbramux — 成品图览与 SSH 控制台预览

> **预览语言**：[English](SHOWCASE.md) · **简体中文** · [**繁體中文**](SHOWCASE.zh-TW.md)  
> **相关文档**：[简体中文快速安装封面](i18n/README.zh-CN.md) · [简体中文完整技术指南](GUIDE.zh-CN.md) · [English 首页](../README.md)

> [!IMPORTANT]
> **安装前必读 — 开发阶段与公告入口：** 本项目仍处于持续打磨阶段，尚未达到最终完成态。安装或部署前，请务必先查看 [**官方公告（`notices/announcement.md`）**](../notices/announcement.md) 与 [**当前开发状态与进度（`notices/dev-status.md`）**](../notices/dev-status.md)，了解最新动态、已知限制与注意事项。

*如果看不懂文字介绍，不如直接看看成品样子。*

> 说明：截图中的公网 IP、管理端口与 SNI 域名已做脱敏处理；下方 SSH 终端输出示例均标注为 **开发版**。

---

## 一、Web UI 控制面板实拍

### 01 · 系统总览（深色 / 浅色与中英双语界面）

实时展示 CPU、内存、磁盘、公网吞吐、代理节点与身份配额、**表层端口管理器 v3** 状态、灵感源自 RPRX 与 XTLS 社区的 **6 维度暴露风险评分**，以及三大独立组件的运行状态。

**简体中文 — 深色主题：**

<img alt="Umbramux 系统总览 简体中文 深色主题" src="assets/screenshots/overview-zh-dark.jpg" width="100%">

**英文 — 深色主题：**

<img alt="Umbramux 系统总览 英文 深色主题" src="assets/screenshots/overview-en-dark.jpg" width="100%">

**英文 — 暖米白浅色主题：**

<img alt="Umbramux 系统总览 英文 暖米白浅色主题" src="assets/screenshots/overview-en-light.jpg" width="100%">

---

### 语言与外观中心（9 大预设 · 七彩色谱 · 自定义壁纸）

内置 **跟随系统**、**纯黑 OLED**、**炭灰单色**、**浅色日光**、**暖米白**、**双 GPU 虚空玻璃**、**七彩色谱**、**自定义纯色/渐变** 与 **自定义壁纸**，支持色温微调，并在底部附带 SSH 崩溃救援指令（`um-ui [39] [5]` / `umbramux sys setting theme reset`），避免主题配置出错导致白屏。

<img alt="Umbramux 语言与外观中心" src="assets/screenshots/appearance-theme-studio.jpg" width="100%">

---

### 02 · 代理管理（Core Studio 核心工作台与模板）

拆分式工作区涵盖 **活跃实例与节点**、**代理配置器**、**内核安装/卸载管理** 与 **代理 TLS 伪装**。内置 5 大现代主力内核（**Hysteria 2**、**NaiveProxy**、**Sing-box**、**WireGuard**、**Xray-core 后量子版**），可按需展开 8 个二级/兼容内核，并提供一键单协议模板与 **3x-ui / x-ui / v2ray** 旧版迁移工具。

<img alt="Umbramux 代理管理与核心工作台" src="assets/screenshots/proxy-manager-core-studio.jpg" width="100%">

---

### 03 · 应用与执行中心

整合精选无冗余官方模板（**OpenSpeedTest**、**FileBrowser**、**Uptime Kuma**、**vlmcsd**、**Halo CMS**）、带安全免责与 Compose 静态扫描的第三方应用商店、自定义应用栈编排器（支持按需补充数据库/运行环境）以及镜像源设置。

<img alt="Umbramux 应用与执行中心" src="assets/screenshots/app-runtime-center.jpg" width="100%">

---

### 04 · 端口与 TLS — 第一层总览与第二层连线心智图

**第一层 · 活跃端口总览：** 宿主机原生 Go L4 表层路由器（`umbramux-portd`）健康监控，集中管理活跃 TCP/UDP 端口、共享 TLS 证书、`mid-nginx` 站点、NAT 端口跳跃与主动探测统计。

<img alt="Umbramux 端口与 TLS 第一层总览" src="assets/screenshots/ports-tls-topology.jpg" width="100%">

**第二层 · 端口连线心智图（`443 / TCP`）：** 点击任意端口卡片即可展开从左到右的完整流量拓扑——入口端口 → Direct / SNI 规则 → TLS / REALITY 透传 → 后端容器实例 → 未匹配流量回落策略，点击任意节点即可直接编辑。

<img alt="Umbramux 端口与 TLS 第二层连线心智图" src="assets/screenshots/ports-tls-mindmap.jpg" width="100%">

---

### 05 · Docker 与沙盒管理器

与内置代理严格隔离：支持一键拉起免 `sshd` 的空白 **Debian / Ubuntu / Alpine** Linux 沙盒（可通过 `umbramux app shell` 或网页 PTY 终端直连），集中查看宿主机全部容器的实时 CPU / 内存 / 网络 I/O 与本地镜像清理。

<img alt="Umbramux Docker 与沙盒管理器" src="assets/screenshots/docker-sandbox-manager.jpg" width="100%">

---

## 二、九大类交互式 SSH 控制台（`um-ui`）

Web UI 的核心能力全部同步映射到纯终端交互控制台 `um-ui`，采用 `[1x]`–`[9x]` 九大功能分区，并保留 `c` / `p` / `e` 专家与救援快捷键。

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

---

## 三、19 种语言引擎与 Web UI / SSH 独立语系切换（`um-ui` → `[13]`）

内置 5 级防崩溃退格与 `src_hash` 原文哈希校验，覆盖 **19 种语言**（含阿拉伯语、波斯语、古希伯来语等 RTL 排版），支持 **Web UI 与 SSH 终端分别指定语言（`U`）** 以及最多 99 个自定义外置语言包（`20`）。

```text
  Switch Interface Language [Level 1] (CLI: en-US | Web UI: en-US)
------------------------------------------------------------------
  [Locale Engine / 多语言运行机制]
  1) Missing-Pack Fallback / 无语言缺包退格: missing or corrupt packs fall back safely without crashing.
  2) 5-Level Guard / 5 级防崩溃退格: file -> surface -> 18 scopes -> per-key -> FNV-1a src_hash drift isolation.
  3) Chinese Fallback / 中文专属退格链: zh-TW -> zh-CN (Built-in) -> en-US (ms-MY -> id-ID -> en-US).
  4) Version Tags / 版本标签体系: Root Language (en-US); Plugin Follow · Latest (zh-CN/zh-TW); Stagnate · compatible (Track 2).
------------------------------------------------------------------
1. English (United States) (开发版 · Root Language)  [✓]
2. 简体中文（中国） (开发版 · Plugin Follow · Latest)
3. 繁體中文（台灣） (开发版 · Plugin Follow · Latest)
4. Русский (Россия) (开发版 · Stagnate · compatible)
5. فارسی (ایران) [RTL] (开发版 · Stagnate · compatible)
6. العربية (السعودية) [RTL] (开发版 · Stagnate · compatible)
7. Türkçe (Türkiye) (开发版 · Stagnate · compatible)
8. 日本語（日本） (开发版 · Stagnate · compatible)
9. 한국어（대한민국） (开发版 · Stagnate · compatible)
10. Tiếng Việt (Việt Nam) (开发版 · Stagnate · compatible)
11. ภาษาไทย (ประเทศไทย) (开发版 · Stagnate · compatible)
12. Bahasa Indonesia (Indonesia) (开发版 · Stagnate · compatible)
13. Bahasa Melayu (Malaysia) (开发版 · Stagnate · compatible)
14. हिन्दी (भारत) (开发版 · Stagnate · compatible)
15. Español (Latinoamérica) (开发版 · Stagnate · compatible)
16. Português (Brasil) (开发版 · Stagnate · compatible)
17. Deutsch (Deutschland) (开发版 · Stagnate · compatible)
18. Français (France) (开发版 · Stagnate · compatible)
19. עברית מקראית (Biblical Hebrew) [RTL] (开发版 · Stagnate · compatible)
20. Custom Language Library (custom.json / custom/*.json) (files=0/98)
   U. Set Web UI & SSH CLI Languages Separately (Web UI: en-US | SSH CLI: en-US)
0. Back to Main Menu
Select [1-19 Languages / 20 Custom Library / U Split / 0 Back]:
```

<details>
<summary>展开查看英文版 SSH 控制台菜单（<code>en-US</code>）</summary>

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
