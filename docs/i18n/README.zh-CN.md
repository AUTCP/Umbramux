# Umbramux (`v0.6.4` · `20261229`)

> **语言导航**：[English](../../README.md) · **简体中文** · [繁體中文](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)
>
> **维护说明**：本文档基于 `v0.6.4`（`20261229`）同步。英文主文档 [`README.md`](../../README.md) 为唯一权威基准，多语言概览导读将在大版本发布时统一同步更新。

**Umbramux** 是一款完全基于 Go 标准库构建（零第三方运行时依赖）的模块化宿主机 L4 端口路由、代理编排、Web 堆栈组合与极简黑白控制面板平台，通过 `pkg/contract` 契约层拆分为三大独立组件块运行。

---

## 1. 三区块架构

| 组件 | 仓库路径 | 开源协议 | 核心职责 |
|---|---|---|---|
| **`umbramux-ui`** | 根目录 `/`（`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`） | **MPL-2.0** | 极简黑白双主题 Web UI 控制台（外置 `locales/*.json` 共享语言包）、9 大类交互式 SSH 控制台（`um-ui`）、零依赖灾难救援、统一 CLI 启动器（`umbramux`）及一键安装脚本（`install.sh`）。 |
| **`umbramux-core`** | `umbramux-core/` | **MPL-2.0** | 宿主机原生 Go L4 表层端口路由器 `umbramux-portd`（`direct`/`mux`/`raw`、一对一域名锁与 `*.`/`**.` 泛域名匹配）与核心控制守护进程 `umbramux-core`：涵盖纯 Docker 编排、31 个模块（标准版 13 / 完整版 18）、App Store 与 CasaOS Compose 静态安全扫描器、免 `sshd` 空白 Linux 沙盒与纯 Go PTY 网页终端、PassWall 风格主力代理构建器与 5 项单协议模板、共享 TLS 证书中心（ACME/SAN/通配符/IP 证书）、RFC 6238 TOTP 2FA、多 VPS 纳管及 `core/v1` 声明式配置引擎。 |
| **`umbramux-features`** | `umbramux-features/` | **GPL-3.0** | 可选增强工具集（RPRX 六维风险评估与加固、TCP BBR 调优、Config Doctor、VPS 网络体检 `[80]`）。未安装本组件时，`umbramux-core` 仍可 100% 独立运行。 |

---

## 2. 五级故障隔离多语言系统

- **18 种标准公共语言**：Web UI 与 SSH 终端共享同一套结构化 JSON 语言包；二进制内置 `en-US` 与 `zh-TW` 作为零网络兜底基线，其余 16 种标准语言支持按需在线拉取外置 JSON 包。
- **反漂移保护（防崩坏机制）**：通过 18 个独立模块的 `scope_versions` 版本号与 FNV-1a `src_hash` 原文摘要校验，任何翻译缺失、版本不匹配或字段损坏均按词条或作用域自动回退至基准语言，不会导致面板白屏或 CLI 异常。
- **二级自定义语言库**：支持在 `/opt/umbramux/locales/custom/` 目录放入最多 **99** 份按 A–Z 排序的自定义语言包（可直接导出 `custom.json` 英文参考模板进行翻译并热重载）。
- **离线部署支持**：面向内网或受限环境，安装时可通过 `UMBRAMUX_LOCALE_BUNDLE` 一次性导入离线完整语言包归档。

---

## 3. 一键 Linux VPS 安装

在运行 Ubuntu、Debian、CentOS、Rocky 或 Alpine Linux 的 VPS 上，以 root 身份执行安装（自动检测 Docker Engine 与 Compose v2、校验 SHA-256 并启动服务）：

**公开仓库安装：**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**私有仓库安装（需具备 `Contents: Read` 权限的 GitHub PAT）：**
```bash
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN
```

**离线语言包安装（可选环境变量）：**
```bash
export UMBRAMUX_LOCALE_BUNDLE="/path/to/umbramux-locales-all.tar.gz"
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

---

## 4. 核心 CLI 速查与官方文档索引

```bash
um-ui                            # 启动 9 大类交互式 SSH 控制台
umbramux info                    # 打印 Web UI 快捷登录卡片
umbramux verify                  # 校验 manifest.json 与三组件 SHA-256 哈希
umbramux rescue                  # 零依赖磁盘路径地图与手动救援指南
umbramux app ls                  # 管理容器实例、空白 Linux 沙盒、模板与安全扫描
umbramux site catalog            # 应用与运行中心、堆栈构建及内核按需补全
umbramux port matrix             # 查看与管理 L4 表层端口矩阵 (direct/mux/raw)
umbramux node kernels            # PassWall 代理构建器、快捷模板与节点导出
umbramux cert list               # 共享 TLS 证书中心 (ACME / SAN / 通配符)
umbramux config export           # 导出、校验、比对或回滚 core/v1 声明式配置
```

- **英文权威主文档**：[`README.md`](../../README.md)
- **仓库与模块导航图**：[`REPO_MAP.md`](../../REPO_MAP.md)
- **核心架构说明**：[`umbramux-core/README.md`](../../umbramux-core/README.md)
- **生产运维手册**：[`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- **治理与版本规范**：[`GOVERNANCE.md`](../../GOVERNANCE.md)
- **完整更新日志**：[`CHANGELOG.md`](../../CHANGELOG.md)
