<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="docs/assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

# Umbramux (`v1.0.0` · `20270101`)

> **Primary Docs**: **English (Quick Install)** · [**English (Full Guide)**](docs/GUIDE.md) · [**简体中文（完整技术指南）**](docs/GUIDE.zh-CN.md) · [**UI & SSH Showcase**](docs/SHOWCASE.md)  
> **Localized Covers**: [**简体中文**](docs/i18n/README.zh-CN.md) · [**繁體中文**](docs/i18n/README.zh-TW.md) · [Русский](docs/i18n/README.ru-RU.md) · [فارسی](docs/i18n/README.fa-IR.md) · [العربية](docs/i18n/README.ar-SA.md) · [Türkçe](docs/i18n/README.tr-TR.md) · [日本語](docs/i18n/README.ja-JP.md) · [한국어](docs/i18n/README.ko-KR.md) · [Tiếng Việt](docs/i18n/README.vi-VN.md) · [ภาษาไทย](docs/i18n/README.th-TH.md) · [Bahasa Indonesia](docs/i18n/README.id-ID.md) · [Bahasa Melayu](docs/i18n/README.ms-MY.md) · [हिन्दी](docs/i18n/README.hi-IN.md) · [Español (LatAm)](docs/i18n/README.es-419.md) · [Português (BR)](docs/i18n/README.pt-BR.md) · [Deutsch](docs/i18n/README.de-DE.md) · [Français](docs/i18n/README.fr-FR.md)  
> *Note: Only English and Simplified Chinese provide the Full Technical Guide. All other language pages are simplified covers based on this page; if you need the full technical documentation in another language, please use your browser's built-in page translation on [`docs/GUIDE.md`](docs/GUIDE.md).*

> [!IMPORTANT]
> **Read Before Installing — Active Development Notice:** Umbramux is still actively evolving and not yet a finalized 1.0 release. Please check [**Official Announcements (`notices/announcement.md`)**](notices/announcement.md) and [**Current Development Status (`notices/dev-status.md`)**](notices/dev-status.md) before installing to review active progress, known limitations, and release notices.

**Umbramux** is a modular host L4 port router, multi-core proxy orchestrator, app & runtime center, and monochrome Web UI control deck — built strictly on the **Go standard library** (zero third-party Go runtime dependencies).

<p align="center">
  <a href="docs/SHOWCASE.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/screenshots/overview-en-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="docs/assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI Overview" src="docs/assets/screenshots/overview-en-dark.jpg" width="100%">
    </picture>
  </a>
</p>

> *Not sure how it all fits together from text? Take a direct look at the finished product:* [**Full Web UI & 9-Category SSH Console Showcase (EN)**](docs/SHOWCASE.md) · [**简体中文图览**](docs/SHOWCASE.zh-CN.md) · [**繁體中文圖覽**](docs/SHOWCASE.zh-TW.md)

## Quick Installation (Linux VPS)

Run in a root SSH session on Ubuntu, Debian, CentOS, Rocky, or Alpine Linux. The installer verifies Docker Engine + Compose v2, downloads architecture-matched component archives (or builds from source), checks SHA-256 manifests, starts `umbramux-portd` + `umbramux-core`, and prints a compact login card.

**Standard Latest Release (Recommended — All 3 Components):**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Install Different Versions, Editions, or Uninstall:**
```bash
# Install a pinned release tag (e.g. v1.0.0)
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Pure MPL-2.0 install (umbramux-ui + umbramux-core only, skip optional GPL-3.0 toolkit)
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Preselect installer & UI language (e.g. zh-CN / zh-TW / ja-JP)
UMBRAMUX_LANG=zh-CN bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Uninstall services (preserves /opt/umbramux configs, certs, and container data)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

**Daily Shortcuts:** `um-ui` (interactive 9-category SSH console) · `umbramux info` (login card) · `umbramux verify` (SHA-256 check) · `umbramux rescue` (zero-dependency recovery).

## Architecture & Key Paths

Umbramux splits into three independent blocks bound by `pkg/contract` over authenticated Unix Socket IPC:

| Block | Repo Path | License |
|---|---|---|
| **`umbramux-ui`** | Root `/` (`webui/`, `locales/`, `cli/`, `cmd/`) | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/` (`portd`, Docker, TLS, API) | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/` (optional BBR & diagnostics) | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/` (shared SemVer, IPC, i18n schema) | **MPL-2.0** |

**VPS Install Layout**: `/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

## Upstream Dependencies & Kernel Sources

Umbramux itself compiles with **zero external Go dependencies** (`go.mod` uses the Go standard library only) and orchestrates upstream open-source containers via **Docker Engine + Compose v2**, **Linux systemd/OpenRC**, and **ACME TLS**.

**Proxy Cores — Standard Edition (5 Primary Cores):**
- **Xray-core** (`ghcr.io/xtls/xray-core`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- **Sing-box** (`ghcr.io/sagernet/sing-box`) — [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- **Hysteria 2** (`tobyxdd/hysteria`) — [github.com/apernet/hysteria](https://github.com/apernet/hysteria)
- **NaiveProxy** (`tinyserve/naiveproxy`) — [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)
- **WireGuard** (`lscr.io/linuxserver/wireguard`) — [wireguard.com](https://www.wireguard.com/)

**Proxy & Legacy Cores — Full Edition Additions:**
- **Mihomo / Clash Meta** (`metacubex/mihomo`) — [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- **TUIC v5** (`itsusinn/tuic-server`) — [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic)
- **Shadowsocks-Rust** (`ghcr.io/shadowsocks/ssserver-rust`) — [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust)
- **OpenVPN Server** (`hwdsl2/openvpn-server`) — [openvpn.net](https://openvpn.net/)
- **V2Ray-core v4 / v5** (`v2fly/v2fly-core`) — [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core)
- **Xray-core Legacy Tracks** (`ghcr.io/xtls/xray-core:26.3.27`, `teddysun/xray:1.8.24`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)

**Web, Runtimes, Databases & Built-in App Store:**
- **Standard**: [Nginx](https://nginx.org/), [Caddy](https://caddyserver.com/), [Python](https://www.python.org/), [Go](https://go.dev/), [Node.js](https://nodejs.org/), [GNU Bash](https://www.gnu.org/software/bash/), [Redis](https://redis.io/), plus built-in templates for [OpenSpeedTest](https://openspeedtest.com), [FileBrowser](https://filebrowser.org), [Uptime Kuma](https://uptime.kuma.pet), [vlmcsd](https://github.com/Wind4/vlmcsd), and [Halo CMS](https://www.halo.run).
- **Full Additions**: [HAProxy](https://www.haproxy.org/), [Apache HTTP Server](https://httpd.apache.org/), [GCC / C++](https://gcc.gnu.org/), [PHP](https://www.php.net/), [Rust](https://www.rust-lang.org/), [MySQL](https://www.mysql.com/), [MariaDB](https://mariadb.org/), [PostgreSQL](https://www.postgresql.org/), [WordPress](https://wordpress.org/), and [Alpine Linux](https://www.alpinelinux.org/).

## Donations & Open-Source Commitment

Every project under **Project AU** will remain **free and open source**, with no paid tiers or paywalled features.

To be completely candid, it is not that funding is never needed — as an independent developer on a tight budget, keeping momentum going (including test servers and AI token costs) takes real resources, and voluntary donations would be the only natural way to sustain an open-source project like this. Even so, setting up and managing donations right now is more hassle than it is worth, so **we will not open any donation channels at least until this repository reaches 1,000 stars**.

If you find Umbramux useful and want to give back, please consider donating directly to the upstream core and dependency projects listed above — or simply treat yourself to an AI subscription.

## License

- **`umbramux-ui` (root), `umbramux-core/`, `pkg/contract/`**: Licensed under [**MPL-2.0**](LICENSE) (compatible with GPL-3.0 Larger Works under MPL-2.0 §3.3).
- **`umbramux-features/` & `umbramux-aio`**: Licensed under [**GPL-3.0**](umbramux-features/LICENSE). `umbramux-core` runs 100% independently when `umbramux-features` is not installed.

## Deep-Dive Docs & Advanced Reference

[Full English Guide](docs/GUIDE.md) · [简体中文完整技术指南](docs/GUIDE.zh-CN.md) · [Core Package Map](umbramux-core/README.md) · [Production Operations](umbramux-core/OPERATIONS.md) · [Ports & TLS](umbramux-core/docs/ports-and-tls.md) · [Security & IPC](umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](umbramux-core/docs/spec-v1.md) · [Repository Map](REPO_MAP.md) · [Governance](GOVERNANCE.md) · [Origin Story](docs/ORIGIN_STORY.md) · [Dev Logs](docs/dev-logs/README.md) · [Changelog](CHANGELOG.md)
