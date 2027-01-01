<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="docs/assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

# Umbramux (`v0.9.7` · `20270101`)

> **Docs**: **English (Cover)** · [**Full English Guide**](docs/GUIDE.md) · [**繁體中文完整版**](docs/i18n/README.zh-TW.md)  
> **Other Languages**: [简体中文](docs/i18n/README.zh-CN.md) · [Русский](docs/i18n/README.ru-RU.md) · [فارسی](docs/i18n/README.fa-IR.md) · [العربية](docs/i18n/README.ar-SA.md) · [Türkçe](docs/i18n/README.tr-TR.md) · [日本語](docs/i18n/README.ja-JP.md) · [한국어](docs/i18n/README.ko-KR.md) · [Tiếng Việt](docs/i18n/README.vi-VN.md) · [ภาษาไทย](docs/i18n/README.th-TH.md) · [Bahasa Indonesia](docs/i18n/README.id-ID.md) · [Bahasa Melayu](docs/i18n/README.ms-MY.md) · [हिन्दी](docs/i18n/README.hi-IN.md) · [Español (LatAm)](docs/i18n/README.es-419.md) · [Português (BR)](docs/i18n/README.pt-BR.md) · [Deutsch](docs/i18n/README.de-DE.md) · [Français](docs/i18n/README.fr-FR.md)

**Umbramux** is a modular host L4 port router, multi-core proxy orchestrator, app & runtime center, and monochrome Web UI control deck — built strictly on the **Go standard library** (zero third-party Go runtime dependencies).

> **Looking for the full reference?** This front page stays concise for GitHub's narrow viewport. See the [**Full English Guide (`docs/GUIDE.md`)**](docs/GUIDE.md) for the complete CLI manual, 5-level localization engine, Multi-VPS fleet setup, dual-repo build injection, and security architecture.

## Quick Installation (Linux VPS)

Run in a root SSH session on Ubuntu, Debian, CentOS, Rocky, or Alpine Linux. The installer verifies Docker Engine + Compose v2, fetches architecture-matched component archives (or builds from source), checks SHA-256 manifests, starts `umbramux-portd` + `umbramux-core`, and prints a compact login card.

**Public Repository:**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Private Repository (with `Contents: Read` GitHub PAT):**
```bash
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN
```

**Common Installer Flags & Daily Shortcuts:**
- `UMBRAMUX_LANG=zh-TW` (or any of the 18 standard locale codes): Preselect installation language.
- `UMBRAMUX_INSTALL_FEATURES=0`: Install `umbramux-ui` + `umbramux-core` only (skip optional GPL-3.0 toolkit).
- `UMBRAMUX_REPO=owner/repo`: Bind a custom GitHub repository slug during install or source build.
- `um-ui` / `umbramux info`: Open the 9-category SSH console or print the Web UI login card.
- `bash install.sh uninstall`: Uninstall services while preserving `/opt/umbramux` configs, certs, and container data.

## Architecture & Key Paths

Umbramux splits into three independent blocks bound by `pkg/contract` over authenticated Unix Socket IPC:

| Block | Repo Path | License |
|---|---|---|
| **`umbramux-ui`** | Root `/` (`webui/`, `locales/`, `cli/`, `cmd/`) | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/` (`portd`, Docker, TLS, API) | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/` (optional BBR & diagnostics) | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/` (shared SemVer, IPC, i18n schema) | **MPL-2.0** |

**VPS Install Layout**: `/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

**Advanced & Developer Docs:**
- [**Full English Guide**](docs/GUIDE.md) — Complete CLI manual, 5-level i18n, Multi-VPS, dual-repo builds, security model
- [**Core Package Map**](umbramux-core/README.md) · [**Production Operations**](umbramux-core/OPERATIONS.md)
- [**Ports & TLS**](umbramux-core/docs/ports-and-tls.md) · [**Security & IPC**](umbramux-core/docs/security-and-ipc.md) · [**Declarative Spec (`core/v1`)**](umbramux-core/docs/spec-v1.md)
- [**Repository Map**](REPO_MAP.md) · [**Governance**](GOVERNANCE.md) · [**Changelog**](CHANGELOG.md)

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

> See [`docs/GUIDE.md`](docs/GUIDE.md#6-upstream-dependencies--kernel-sources) for the full image-tag matrix.

## Donations & Open-Source Commitment

Every project under **Project AU** will remain **free and open source**, with no paid tiers or paywalled features.

To be completely candid, it is not that funding is never needed — as an independent developer on a tight budget, keeping momentum going (including test servers and AI token costs) takes real resources, and voluntary donations would be the only natural way to sustain an open-source project like this. Even so, setting up and managing donations right now is more hassle than it is worth, so **we will not open any donation channels at least until this repository reaches 1,000 stars**.

If you find Umbramux useful and want to give back, please consider donating directly to the upstream core and dependency projects listed above — or simply treat yourself to an AI subscription.

## License

- **`umbramux-ui` (root), `umbramux-core/`, `pkg/contract/`**: Licensed under [**MPL-2.0**](LICENSE) (compatible with GPL-3.0 Larger Works under MPL-2.0 §3.3).
- **`umbramux-features/` & `umbramux-aio`**: Licensed under [**GPL-3.0**](umbramux-features/LICENSE). `umbramux-core` runs 100% independently when `umbramux-features` is not installed.
