<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

# Umbramux（`v1.0.0` · `20270101`）

> **核心文档**：[English 快速安装封面](../../README.md) · [English 完整技术指南](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**成品图览与 SSH 预览**](../SHOWCASE.zh-CN.md)  
> **多语言精简封面**：**简体中文** · [**繁體中文**](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)  
> *说明：本页为与英文首页一致的精简快速安装封面；如需查阅完整架构、全部 CLI 命令与镜像对照表，请直接进入 [**简体中文完整技术指南（`docs/GUIDE.zh-CN.md`）**](../GUIDE.zh-CN.md)。其他非中英语言不单独维护完整版，建议使用浏览器自带网页翻译功能阅读。*

> [!IMPORTANT]
> **安装前必读 — 开发阶段与公告入口：** 本项目仍处于持续打磨阶段，尚未达到最终完成态。安装或部署前，请务必先查看 [**官方公告（`notices/announcement.md`）**](../../notices/announcement.md) 与 [**当前开发状态与进度（`notices/dev-status.md`）**](../../notices/dev-status.md)，了解最新动态、已知限制与注意事项。

**Umbramux** 是一款完全基于 **Go 标准库**打造（零第三方 Go 运行期依赖）的模块化宿主机 L4 端口路由、多核心代理编排、应用与运行环境中心及纯黑白 Web UI 控制面板。

<p align="center">
  <a href="../SHOWCASE.zh-CN.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/overview-zh-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="../assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI 系统总览" src="../assets/screenshots/overview-zh-dark.jpg" width="100%">
    </picture>
  </a>
</p>

> *如果看不懂文字介绍，不如直接看看成品样子：* [**查看完整 Web UI 成品图览与 9 大类 SSH 控制台（简体中文）**](../SHOWCASE.zh-CN.md) · [**English Showcase**](../SHOWCASE.md) · [**繁體中文圖覽**](../SHOWCASE.zh-TW.md)

## 一键快速安装（Linux VPS）

请在 Ubuntu、Debian、CentOS、Rocky 或 Alpine Linux 的 `root` SSH 会话中执行。脚本会自动校验 Docker Engine + Compose v2、下载对应架构的组件包（或回退源码编译）、核对 SHA-256、启动 `umbramux-portd` 与 `umbramux-core`，并打印登录卡片。

**安装最新正式版（推荐，包含全部三大组件）：**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**安装不同版本、组件组合或卸载：**
```bash
# 安装指定版本标签（例如 v1.0.0）
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# 仅安装纯 MPL-2.0 组件（umbramux-ui + umbramux-core，跳过可选 GPL-3.0 诊断工具包）
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# 预选安装与界面语言（例如简体中文 zh-CN）
UMBRAMUX_LANG=zh-CN bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# 卸载服务（保留 /opt/umbramux 配置、证书与容器数据）
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

**日常快捷命令**：`um-ui`（9 大类交互式 SSH 菜单） · `umbramux info`（查看面板登录卡片） · `umbramux verify`（校验组件 SHA-256） · `umbramux rescue`（零依赖故障急救）。

## 架构与核心路径速览

Umbramux 划分为三大独立组件，通过 `pkg/contract` 鉴权 Unix Socket IPC 协作：

| 组件 | 仓库路径 | 开源协议 |
|---|---|---|
| **`umbramux-ui`** | 根目录 `/`（`webui/`、`locales/`、`cli/`、`cmd/`） | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/`（`portd`、Docker、TLS、核心 API） | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/`（可选 BBR 调优与网络体检） | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/`（共享版本号、IPC、多语言契约） | **MPL-2.0** |

**VPS 安装路径**：`/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

## 上游软件依赖与内核来源

Umbramux 本体编译**零第三方 Go 依赖**（纯 Go 标准库），通过 **Docker Engine + Compose v2**、**Linux systemd/OpenRC** 与 **ACME TLS** 编排上游开源容器：

**代理内核 — 标准版（5 大主力内核）：**
- **Xray-core**（`ghcr.io/xtls/xray-core`）— [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- **Sing-box**（`ghcr.io/sagernet/sing-box`）— [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- **Hysteria 2**（`tobyxdd/hysteria`）— [github.com/apernet/hysteria](https://github.com/apernet/hysteria)
- **NaiveProxy**（`tinyserve/naiveproxy`）— [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)
- **WireGuard**（`lscr.io/linuxserver/wireguard`）— [wireguard.com](https://www.wireguard.com/)

**代理与兼容内核 — 全内核版扩展：**
- **Mihomo / Clash Meta**（`metacubex/mihomo`）— [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- **TUIC v5**（`itsusinn/tuic-server`）— [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic)
- **Shadowsocks-Rust**（`ghcr.io/shadowsocks/ssserver-rust`）— [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust)
- **OpenVPN Server**（`hwdsl2/openvpn-server`）— [openvpn.net](https://openvpn.net/)
- **V2Ray-core v4 / v5**（`v2fly/v2fly-core`）— [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core)
- **Xray-core 旧版分支**（`ghcr.io/xtls/xray-core:26.3.27`、`teddysun/xray:1.8.24`）— [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)

**网站入口、运行环境、数据库与内置应用商店：**
- **标准版**：[Nginx](https://nginx.org/)、[Caddy](https://caddyserver.com/)、[Python](https://www.python.org/)、[Go](https://go.dev/)、[Node.js](https://nodejs.org/)、[GNU Bash](https://www.gnu.org/software/bash/)、[Redis](https://redis.io/)，以及内置模板 [OpenSpeedTest](https://openspeedtest.com)、[FileBrowser](https://filebrowser.org)、[Uptime Kuma](https://uptime.kuma.pet)、[vlmcsd](https://github.com/Wind4/vlmcsd)、[Halo CMS](https://www.halo.run)。
- **全内核版扩展**：[HAProxy](https://www.haproxy.org/)、[Apache HTTP Server](https://httpd.apache.org/)、[GCC / C++](https://gcc.gnu.org/)、[PHP](https://www.php.net/)、[Rust](https://www.rust-lang.org/)、[MySQL](https://www.mysql.com/)、[MariaDB](https://mariadb.org/)、[PostgreSQL](https://www.postgresql.org/)、[WordPress](https://wordpress.org/)、[Alpine Linux](https://www.alpinelinux.org/)。

## 关于赞助（Donation）与开源承诺

**Project AU** 旗下所有项目都将保持**免费开源、无付费版、无商业付费墙**。

说实话，并不是不缺钱——作为资源有限的独立开发者，维持开发热情、测试环境与 AI Token 开销都需要真实成本，而自愿赞助大概也是这类开源项目唯一合理的支持方式，我们也不搞虚的高大上。不过现阶段即便开放赞助，收款与管理也相对麻烦，因此在项目达到 **1,000 Stars 之前，我们不会开放任何个人或团队赞助通道**。

如果你觉得 Umbramux 对你有帮助，不妨直接把这份支持赞助给上方列表中的上游开源内核与依赖项目作者——或者，干脆给自己开一个好用的 AI 会员。

## 开源协议

- **`umbramux-ui`（根目录）、`umbramux-core/`、`pkg/contract/`**：采用 [**MPL-2.0**](../../LICENSE) 协议（兼容 GPL-3.0 组合作品，见 MPL-2.0 §3.3）。
- **`umbramux-features/` 与 `umbramux-aio`**：采用 [**GPL-3.0**](../../umbramux-features/LICENSE) 协议；未安装 `umbramux-features` 时，`umbramux-core` 仍可 100% 独立运行。

## 深层命令与进阶文档导航

[简体中文完整技术指南](../GUIDE.zh-CN.md) · [English 完整技术指南](../GUIDE.md) · [核心模块包结构](../../umbramux-core/README.md) · [生产运维手册](../../umbramux-core/OPERATIONS.md) · [443 端口复用与 TLS 详解](../../umbramux-core/docs/ports-and-tls.md) · [安全模型与 IPC 隔离](../../umbramux-core/docs/security-and-ipc.md) · [声明式规范 (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [仓库索引](../../REPO_MAP.md) · [治理规范](../../GOVERNANCE.md) · [项目缘起与演进](../ORIGIN_STORY.md) · [开发日志](../dev-logs/README.md) · [更新日志](../../CHANGELOG.md)
