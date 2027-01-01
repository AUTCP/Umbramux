<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="assets/brand/umbramux-readme-dark.svg" width="460">
  </picture>
</p>

# Umbramux 简体中文完整技术与运维指南（`v0.9.7` · `20270101`）

> **核心文档**：[English 快速安装封面](../README.md) · [English 完整技术指南](GUIDE.md) · **简体中文（完整技术指南）** · [**成品图览与 SSH 预览**](SHOWCASE.zh-CN.md)  
> **多语言精简封面**：[简体中文封面](i18n/README.zh-CN.md) · [繁體中文](i18n/README.zh-TW.md) · [其他语言列表](../README.md)  
> *说明：完整技术指南仅提供英文与简体中文版本；其余语言页面均基于精简封面版制作，如需以其他语言阅读完整技术文档，请直接使用浏览器自带的网页翻译功能。*

> [!IMPORTANT]
> **安装前必读 — 开发阶段与公告入口：** 本项目仍处于持续打磨阶段，尚未达到最终完成态。安装或部署前，请务必先查看 [**官方公告（`notices/announcement.md`）**](../notices/announcement.md) 与 [**当前开发状态与进度（`notices/dev-status.md`）**](../notices/dev-status.md)，了解最新动态、已知限制与注意事项。

**Umbramux** 是一款完全基于 **Go 标准库**打造（零第三方 Go 运行期依赖）的模块化宿主机 L4 端口路由、多核心代理编排、应用与运行环境中心及纯黑白 Web UI 控制面板。项目通过 **`pkg/contract`** 契约层，以鉴权 Unix Socket IPC、子进程 JSON RPC 与 SHA-256 校验清单严格拆分为三大独立组件：**`umbramux-ui`**、**`umbramux-core/`** 与 **`umbramux-features/`**。

## 1. 一键快速安装（Linux VPS）

请在 Ubuntu、Debian、CentOS、Rocky 或 Alpine Linux 的 `root` SSH 会话中执行。安装脚本会自动检测 Docker Engine 与 Compose v2、下载匹配系统架构的组件压缩包（或自动回退源码编译）、按需拉取语言包、校验 SHA-256、启动 `umbramux-portd.service` 与 `umbramux-core.service`，并输出精简登录卡片。

**安装最新正式版（推荐，包含全部三大组件）：**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**安装不同版本、组件组合或卸载：**
```bash
# 安装指定发行版本标签（例如 v0.9.7）
UMBRAMUX_VERSION=v0.9.7 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# 仅安装纯 MPL-2.0 组件（umbramux-ui + umbramux-core，跳过可选 GPL-3.0 诊断工具包）
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# 预选安装与界面语言（例如简体中文 zh-CN / 繁體中文 zh-TW / 日语 ja-JP）
UMBRAMUX_LANG=zh-CN bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# 离线服务器安装全部 18 个官方语言包
UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# 卸载服务（保留 /opt/umbramux 下的配置、TLS 证书、自定义语言与容器数据）
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

**进阶安装环境变量：**
- `UMBRAMUX_REPO=owner/repo`：安装或源码编译时指定来源 GitHub 仓库标识。
- `UMBRAMUX_ROLE=standalone|master|agent` 与 `UMBRAMUX_MASTER_ENDPOINT=https://...`：预先配置多 VPS 集群角色与主控端地址。
- `UMBRAMUX_SPEC_FILE=/path/to/core.json`：安装完成后自动套用 `core/v1` 声明式配置文件。

## 2. 三区块架构与目录布局

| 组件 ID | 仓库路径 | VPS 安装路径 | 开源协议 | 核心程序与职责 |
|---|---|---|---|---|
| **`umbramux-ui`** | 根目录 `/`（`webui/`、`locales/`、`cli/`、`i18n/`、`cmd/`） | `/opt/umbramux/components/umbramux-ui` + `/opt/umbramux/bin/umbramux` | **MPL-2.0**（[`LICENSE`](../LICENSE)） | 模块化 Web UI 面板（按分页拆分静态资源、5 级容错与 `src_hash` 防漂移多语言引擎、9 套主题与双 GPU Aether 背景、`?safe_ui=1` 安全模式）、9 大类交互式 SSH 控制台（`um-ui`）、零依赖灾难救援、统一核心启动器（`umbramux`）及一键安装脚本（`install.sh`）。 |
| **`umbramux-core`** | `umbramux-core/`（[`README.md`](../umbramux-core/README.md)、[`OPERATIONS.md`](../umbramux-core/OPERATIONS.md)） | `/opt/umbramux/components/umbramux-core` | **MPL-2.0**（[`umbramux-core/LICENSE`](../umbramux-core/LICENSE)） | 宿主机原生 Go L4 表层端口路由器 `umbramux-portd`（`direct`/`mux`/`raw`、1 对 1 域名锁、`*.`/`**.` 通配符匹配）＋核心控制守护进程 `umbramux-core`：纯 Docker 编排、31 个模块（代理与运行环境独立区分标准版／全内核版）、内核按需补齐与镜像源引擎、`umbramux-app/v1` 应用商店模板与 Compose 静态安全扫描器、免 `sshd` 空白 Linux 沙盒与纯 Go `/dev/ptmx` 网页终端、Core Studio 五大标准主力代理内核构建器、独立 `umbramux-mid-nginx`、共享 SAN／通配符 TLS 证书中心、RFC 6238 TOTP 双因素认证、多 VPS 纳管及 `core/v1` 声明式配置引擎。 |
| **`umbramux-features`** | `umbramux-features/` | `/opt/umbramux/components/umbramux-features` | **GPL-3.0**（[`umbramux-features/LICENSE`](../umbramux-features/LICENSE)） | 可选增强工具套件（受 RPRX 与 XTLS 社区启发的六维暴露风险评分与加固、TCP BBR 调优、Config Doctor、VPS 网络体检 `[80]`）。未安装本组件时，`umbramux-core` 仍可 100% 独立运行。 |
| **共享契约层** | `pkg/contract/` | `/opt/umbramux/manifest.json` | **MPL-2.0**（[`pkg/contract/LICENSE`](../pkg/contract/LICENSE)） | 纯三段式语义化版本（`0.9.7`）、独立 8 位编译日期（`20270101`）、标准目录规范、5 级容错语言引擎（18 个模块作用域＋FNV-1a `src_hash`）、两层 18 语言＋99 槽位自定义语言库、SHA-256 校验、IPC 与组件加载器。 |

## 3. 五级容错多语言系统

为了保持编译产物体积精简，程序仅在二进制内嵌 **Track 1 三语（`en-US`、`zh-CN`、`zh-TW`）**，其余 Track 2 外置 JSON 语言包存放于 `/opt/umbramux/locales/`（升级时不会覆盖用户 `custom/` 目录），同时在 GitHub Releases 单独发布单语言包与离线整合包。

- **18 种标准语言**：`en-US`、`zh-CN`（`-> en-US`）、`zh-TW`（`-> zh-CN -> en-US`）、`ru-RU`、`fa-IR`（RTL）、`ar-SA`（RTL）、`tr-TR`、`ja-JP`、`ko-KR`、`vi-VN`、`th-TH`、`id-ID`、`ms-MY`（`-> id-ID -> en-US`）、`hi-IN`、`es-419`、`pt-BR`、`de-DE`、`fr-FR`，支持 `ui_language` 与 `cli_language` 独立切换，并对 IP、端口、网址、UUID 与终端命令启用 `.ltr-tech` 排版隔离。
- **五级容错防线**：
  1. **文件级保护**：2 MiB 体积上限与 JSON 根结构校验，异常自动回退。
  2. **界面级隔离**：`cli` 与 `webui` 独立解析，任一侧损坏不影响另一侧。
  3. **18 个独立模块作用域（`scope_versions`）**：单个子模块升级时仅该模块回退英文，其余 17 个模块维持译文。
  4. **单键与单正则保护**：缺失键值、占位符不匹配或正则损坏时仅跳过该条，不拖垮全局。
  5. **防语义漂移 `src_hash`**：通过 FNV-1a 32 位哈希比对英文原文，原文语义变更时自动屏蔽过时译文。
- **二级自定义语言库（槽位 `20`，最多 99 个 A–Z 语言包）**：槽位 `01` 提供 `/opt/umbramux/locales/custom.json` 标准参考模板；槽位 `02`–`99` 自动扫描 `/opt/umbramux/locales/custom/*.json`。

## 4. 双模块命令行手册（`umbramux` + `um-ui`）

- **`um-ui`**：UI 产品控制台，用于打开 9 大类交互式 SSH TUI（`um-ui`）、查看登录卡片（`um-ui info`）或管理面板配置。
- **`umbramux`**：统一核心命令行，执行容器应用、网站堆叠、宿主机 443 端口路由、代理节点、证书、声明式配置、网络诊断与零依赖救援。

```bash
# 日常快捷指令与组件完整性校验
um-ui                        # 打开 9 大类交互式 SSH 终端菜单
umbramux info                # 打印 Web UI 登录信息卡片（入口地址 / 账号 / 2FA / RootKey 掩码）
umbramux version             # 查看 v0.9.7 (20270101) 三组件版本清单
umbramux verify              # 校验 manifest.json 与三大组件 SHA-256 哈希

# 1. umbramux app — 容器实例、空白 Linux 沙盒、免 sshd 终端、应用商店与 Compose 安全扫描
umbramux app ls
umbramux app sandboxes
umbramux app sandbox --name ops-box --distro debian --port 8080 --start
umbramux app shell ops-box
umbramux app add-image ghcr.io/org/app:latest --name my-app --internal-port 8080
umbramux app add-compose my-blog ./docker-compose.yml --internal-port 2368
umbramux app templates
umbramux app scan ./docker-compose.yml

# 2. umbramux site — 应用与运行环境中心、拼装网站栈与按需补齐内核
umbramux site catalog
umbramux site supplement
umbramux site supplement --pull mariadb,postgres
umbramux site preview --name portal --ingress nginx --runtimes python --addons redis --domain app.example.com --bind-443
umbramux site build --name portal --ingress nginx --runtimes python --addons redis --domain app.example.com --bind-443 --start
umbramux site list
umbramux site delete portal --purge

# 3. umbramux port — 宿主机 L4 外层端口路由（直连/复用/原始转发、域名锁、排错与端口跳跃）
umbramux port matrix
umbramux port debug
umbramux port promote 443 tcp
umbramux port apply --arbitrate --reload

# 4. umbramux node — Core Studio 多核心代理构建器（五大标准核心）、快速模板与客户端导出
umbramux node kernels
umbramux node build --kernel xray --protocol vless-reality --port 443 --sni www.microsoft.com --start
umbramux node deploy hy2-hop --hop-start 20000 --hop-end 50000 --start
umbramux node list
umbramux node qr

# 5. umbramux cert — 共享 TLS 证书库（ACME 多域名/泛域名签发、手动上传与实时解析测试）
umbramux cert list
umbramux cert acme example.com --alt '*.example.com' --challenge dns --dns dns_cf --env CF_Token=xxx
umbramux cert resolve api.example.com

# 6. umbramux config — 声明式 core/v1 配置引擎（导出、校验、差异对比、预演、历史回滚）
umbramux config export > core.json
umbramux config check core.json --strict
umbramux config diff core.json
umbramux config apply core.json --dry-run
umbramux config history
umbramux config rollback <snapshot-id>

# 7. umbramux diag — 可选 umbramux-features（六维风险评分、安全加固、BBR 调优、网络连通体检）
umbramux diag score
umbramux diag harden ban-cn
umbramux diag bbr enable
umbramux diag wall-check 198.51.100.10 --port 443

# 8. umbramux sys / rescue / raw — 凭据管理、2FA、隐身路径、仓库源切换、备份与零依赖急救
umbramux sys setting show
umbramux sys setting repo show
umbramux sys setting repo AUTCP/Umbramux
umbramux sys setting repo reset
umbramux sys setting lang zh-CN
umbramux sys setting theme reset
umbramux sys setting username [new-user]
umbramux sys setting password [new-pass]
umbramux sys setting token
umbramux sys setting 2fa status|enable|disable|recovery
umbramux sys setting unlock-login
umbramux sys setting panel-path /p-custom
umbramux sys setting role agent https://master.example.com:56034
umbramux sys backup export ./umbramux-backup.tar.gz
umbramux rescue
umbramux raw edit config
```

## 5. 双仓库构建注入与自动化发布

Umbramux 采用单一源码树，公开默认仓库标识为 `AUTCP/Umbramux`，并支持在不修改源码的情况下完成构建期绑定与运行期切换：

- **构建期 `-ldflags` 注入**：`.github/workflows/release.yml`、`scripts/package.sh`、`scripts/build.ps1` 与 `install.sh` 会自动将 `${GITHUB_REPOSITORY}` 或 `UMBRAMUX_REPO` 注入 `umbramux-core/config.DefaultRepoSlug`，并统一启用 `-trimpath -buildvcs=false -ldflags="-s -w"`。
- **运行期热切换（CLI + Web UI）**：管理员可通过 `umbramux sys setting repo <owner/repo|reset>` 或 Web UI「设置 → 面板配置」切换生效的 GitHub 仓库标识；公告拉取、按需语言包下载与 AI 辅助提示词均统一受严格的 `owner/repo` 格式与 GitHub 域名白名单保护。
- **自动化发布**：推送纯三段式 SemVer 标签（如 `v0.9.7`）会触发 `.github/workflows/release.yml`，自动执行 `go vet`、`go test -race` 并打包 `linux/amd64`、`linux/arm64`、`linux/armv7`、`darwin/arm64`、`windows/amd64` 五平台组件归档、独立语言包及 `checksums.txt`。

## 6. 上游软件依赖与标准／全内核版软件来源

### 基础运行环境与系统依赖

| 依赖项目 | 作用 | 上游官方地址 |
|---|---|---|
| **Go 标准库（`go 1.22`）** | `go.mod` 零第三方 Go 依赖，纯标准库编译 | [go.dev](https://go.dev/) |
| **Docker Engine & Compose v2** | 容器隔离与生命周期编排 | [docker.com](https://www.docker.com/) |
| **Linux `systemd` / `OpenRC` 与 `/dev/ptmx`** | 系统服务托管与纯 Go 沙盒网页终端 | [systemd.io](https://systemd.io/) |
| **ACME / `acme.sh`** | 多域名与泛域名 TLS 证书自动签发 | [github.com/acmesh-official/acme.sh](https://github.com/acmesh-official/acme.sh) |

### 代理与兼容内核（标准版 vs. 全内核版）

| 模块 ID | 版本分级 | 默认容器镜像 | 上游项目地址 |
|---|---|---|---|
| `xray` | **标准版（Standard）** | `ghcr.io/xtls/xray-core:latest` | [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core) |
| `sing-box` | **标准版（Standard）** | `ghcr.io/sagernet/sing-box:v1.10.7` | [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box) |
| `hysteria2` | **标准版（Standard）** | `tobyxdd/hysteria:v2` | [github.com/apernet/hysteria](https://github.com/apernet/hysteria) |
| `naiveproxy` | **标准版（Standard）** | `tinyserve/naiveproxy:latest` | [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy) |
| `wireguard` | **标准版（Standard）** | `lscr.io/linuxserver/wireguard:latest` | [wireguard.com](https://www.wireguard.com/) |
| `mihomo` | **全内核版（Full）** | `metacubex/mihomo:latest` | [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo) |
| `tuic` | **全内核版（Full）** | `itsusinn/tuic-server:latest` | [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic) |
| `shadowsocks-rust` | **全内核版（Full）** | `ghcr.io/shadowsocks/ssserver-rust:latest` | [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust) |
| `openvpn` | **全内核版（Full）** | `hwdsl2/openvpn-server:latest` | [openvpn.net](https://openvpn.net/) |
| `xray-prepqc` | **全内核版（Full）** | `ghcr.io/xtls/xray-core:26.3.27` | [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core) |
| `xray-1x` | **全内核版（Full）** | `teddysun/xray:1.8.24` | [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core) |
| `v2ray-v4` / `v2ray-v5` | **全内核版（Full）** | `v2fly/v2fly-core:v4.45.0` / `:latest` | [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core) |

### 网站入口、运行环境、数据库与内置应用商店

| 模块／模板 | 版本分级 | 默认容器镜像 | 上游项目地址 |
|---|---|---|---|
| `nginx` / `camouflage-static` | **标准版（Standard）** | `nginx:1.27-alpine` | [nginx.org](https://nginx.org/) |
| `caddy` | **标准版（Standard）** | `caddy:2.9-alpine` | [caddyserver.com](https://caddyserver.com/) |
| `python` | **标准版（Standard）** | `python:3.12-slim` | [python.org](https://www.python.org/) |
| `golang` | **标准版（Standard）** | `golang:1.23-alpine` | [go.dev](https://go.dev/) |
| `nodejs` | **标准版（Standard）** | `node:22-alpine` | [nodejs.org](https://nodejs.org/) |
| `bash` | **标准版（Standard）** | `bash:5.2-alpine3.20` | [gnu.org/software/bash](https://www.gnu.org/software/bash/) |
| `redis` | **标准版（Standard）** | `redis:7.4-alpine` | [redis.io](https://redis.io/) |
| `openspeedtest` | **标准版（Standard）** | `openspeedtest/latest:latest` | [openspeedtest.com](https://openspeedtest.com) |
| `filebrowser` | **标准版（Standard）** | `filebrowser/filebrowser:v2.31.2` | [filebrowser.org](https://filebrowser.org) |
| `uptime-kuma` | **标准版（Standard）** | `louislam/uptime-kuma:1` | [uptime.kuma.pet](https://uptime.kuma.pet) |
| `vlmcsd-kms` | **标准版（Standard）** | `mikolatero/vlmcsd:latest` | [github.com/Wind4/vlmcsd](https://github.com/Wind4/vlmcsd) |
| `halo-cms` | **标准版（Standard）** | `halohub/halo:2.20` | [halo.run](https://www.halo.run) |
| `haproxy` | **全内核版（Full）** | `haproxy:3.0-alpine` | [haproxy.org](https://www.haproxy.org/) |
| `apache` | **全内核版（Full）** | `httpd:2.4-alpine` | [httpd.apache.org](https://httpd.apache.org/) |
| `cpp` | **全内核版（Full）** | `gcc:14-bookworm` | [gcc.gnu.org](https://gcc.gnu.org/) |
| `php` | **全内核版（Full）** | `php:8.3-apache` | [php.net](https://www.php.net/) |
| `rust` | **全内核版（Full）** | `rust:1.83-slim` | [rust-lang.org](https://www.rust-lang.org/) |
| `mysql` | **全内核版（Full）** | `mysql:8.4` | [mysql.com](https://www.mysql.com/) |
| `mariadb` | **全内核版（Full）** | `mariadb:11.4` | [mariadb.org](https://mariadb.org/) |
| `postgres` | **全内核版（Full）** | `postgres:17-alpine` | [postgresql.org](https://www.postgresql.org/) |
| `wordpress` | **全内核版（Full）** | `wordpress:6.7-php8.3-apache` | [wordpress.org](https://wordpress.org/) |
| `alert-webhook` / `api-bridge` | **全内核版（Full）** | `alpine:3.21` | [alpinelinux.org](https://www.alpinelinux.org/) |

## 7. 关于赞助（Donation）与开源承诺

**Project AU** 旗下所有项目都将保持**免费开源、无付费版、无商业付费墙**。

说实话，并不是不缺钱——作为资源有限的独立开发者，维持开发热情、测试环境与 AI Token 开销都需要真实成本，而自愿赞助大概也是这类开源项目唯一合理的支持方式，我们也不搞虚的高大上。不过现阶段即便开放赞助，收款与管理也相对麻烦，因此在项目达到 **1,000 Stars 之前，我们不会开放任何个人或团队赞助通道**。

如果你觉得 Umbramux 对你有帮助，不妨直接把这份支持赞助给上方列表中的上游开源内核与依赖项目作者——或者，干脆给自己开一个好用的 AI 会员。

## 8. 分层开源协议与进阶技术文档

- **`umbramux-ui`（根目录）、`umbramux-core/`、`pkg/contract/`**：采用 [**MPL-2.0**](../LICENSE) 协议（兼容 GPL-3.0 组合作品，见 MPL-2.0 §3.3）。
- **`umbramux-features/` 与 `umbramux-aio`**：采用 [**GPL-3.0**](../umbramux-features/LICENSE) 协议；未安装 `umbramux-features` 时，`umbramux-core` 仍可 100% 独立运行。

**深层开发者文档（英文原版，建议配合浏览器翻译阅读）：**  
[核心模块包结构](../umbramux-core/README.md) · [生产运维手册](../umbramux-core/OPERATIONS.md) · [443 端口复用与 TLS 详解](../umbramux-core/docs/ports-and-tls.md) · [安全模型与 IPC 隔离](../umbramux-core/docs/security-and-ipc.md) · [声明式规范 (`core/v1`)](../umbramux-core/docs/spec-v1.md) · [仓库索引](../REPO_MAP.md) · [治理规范](../GOVERNANCE.md) · [更新日志](../CHANGELOG.md)
