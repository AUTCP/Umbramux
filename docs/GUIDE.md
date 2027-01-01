<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="assets/brand/umbramux-readme-dark.svg" width="460">
  </picture>
</p>

# Umbramux — Full Technical & Operations Guide (`v0.9.7` · `20270101`)

> **Primary Docs**: [English (Quick Install)](../README.md) · **English (Full Guide)** · [**简体中文（完整技术指南）**](GUIDE.zh-CN.md) · [**UI & SSH Showcase**](SHOWCASE.md)  
> **Localized Covers**: [简体中文](i18n/README.zh-CN.md) · [繁體中文](i18n/README.zh-TW.md) · [Other Languages](../README.md)  
> *Note: Only English and Simplified Chinese provide the Full Technical Guide. All other language pages follow the simplified cover layout; please use your browser's built-in translation if you need this guide in another language.*

> [!IMPORTANT]
> **Read Before Installing — Active Development Notice:** Umbramux is still actively evolving and not yet a finalized 1.0 release. Please check [**Official Announcements (`notices/announcement.md`)**](../notices/announcement.md) and [**Current Development Status (`notices/dev-status.md`)**](../notices/dev-status.md) before deploying to review active progress, known limitations, and release notices.

Umbramux is a modular host L4 port router, multi-core proxy orchestrator, app & runtime center, and monochrome control deck built strictly on the **Go standard library** (zero third-party Go runtime dependencies). It is decomposed into three independent component blocks — **`umbramux-ui`**, **`umbramux-core/`**, and **`umbramux-features/`** — bound by **`pkg/contract`** over authenticated Unix Socket IPC, child-process JSON RPC, and SHA-256 release manifests.

## 1. Quick Installation (Linux VPS)

Run inside a root SSH session on Ubuntu, Debian, CentOS, Rocky, or Alpine Linux. The installer verifies Docker Engine + Compose v2, downloads architecture-matched component archives (or falls back to building from source), fetches the selected external locale pack on demand (or loads `UMBRAMUX_LOCALE_BUNDLE` offline), verifies SHA-256 checksums, starts `umbramux-portd.service` + `umbramux-core.service`, launches the interactive setup wizard, and prints a compact login card.

**Standard Latest Release (Recommended — All 3 Components):**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Install Different Versions, Editions, or Uninstall:**
```bash
# Install a specific release version tag (e.g. v0.9.7)
UMBRAMUX_VERSION=v0.9.7 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Pure MPL-2.0 install (umbramux-ui + umbramux-core only, skip optional GPL-3.0 umbramux-features)
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Preselect installer & UI language (e.g. zh-CN / zh-TW / ja-JP)
UMBRAMUX_LANG=zh-CN bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Offline air-gapped install with bundled locale archive
UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Uninstall services (preserves /opt/umbramux configs, certificates, locales, and container data)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

**Additional Installer Environment Variables:**
- `UMBRAMUX_REPO=owner/repo`: Bind a custom GitHub repository slug during install or source build.
- `UMBRAMUX_ROLE=standalone|master|agent` and `UMBRAMUX_MASTER_ENDPOINT=https://...`: Preconfigure Multi-VPS cluster role.
- `UMBRAMUX_SPEC_FILE=/path/to/core.json`: Automatically apply a `core/v1` declarative spec after installation.

## 2. Three-Block Architecture & Repository Layout

| Component ID | Repo Path | VPS Install Path | License | Binaries & Responsibilities |
|---|---|---|---|---|
| **`umbramux-ui`** | Root `/` (`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`) | `/opt/umbramux/components/umbramux-ui` + `/opt/umbramux/bin/umbramux` | **MPL-2.0** ([`LICENSE`](../LICENSE)) | Modular Web UI deck (per-tab assets, 5-level fault-isolated localization engine with `src_hash` drift protection, Appearance & Theme Studio with 9 presets, dual-GPU Aether backdrop, custom gradient/wallpaper modes, and `?safe_ui=1`), interactive 9-category SSH console (`um-ui`), zero-dependency disaster rescue, unified CLI launcher (`umbramux`), and one-line installer (`install.sh`). |
| **`umbramux-core`** | `umbramux-core/` ([`README.md`](../umbramux-core/README.md), [`OPERATIONS.md`](../umbramux-core/OPERATIONS.md)) | `/opt/umbramux/components/umbramux-core` | **MPL-2.0** ([`umbramux-core/LICENSE`](../umbramux-core/LICENSE)) | Host-native Go L4 outer port router `umbramux-portd` (`direct`/`mux`/`raw`, 1-to-1 domain locks, `*.`/`**.` wildcards) + control-plane daemon `umbramux-core` (Docker orchestration, 31 modules with independent Proxy vs. App/Runtime Standard/Full editions, kernel supplement & image mirror engine, `umbramux-app/v1` app store templates/fetcher/static Compose scanner, pure-Go Linux `/dev/ptmx` live PTY console, Core Studio schema-driven multi-core proxy builder across 5 Standard primary kernels, 5 single-protocol quick templates, puzzle web stacks, blank zero-`sshd` Linux sandboxes, standalone `umbramux-mid-nginx`, shared SAN/wildcard TLS center, RFC 6238 TOTP 2FA, per-identity monthly quotas, SSRF-safe on-demand locale downloader, `core/v1` declarative spec engine, and core API). |
| **`umbramux-features`** | `umbramux-features/` | `/opt/umbramux/components/umbramux-features` | **GPL-3.0** ([`umbramux-features/LICENSE`](../umbramux-features/LICENSE)) | Optional companion toolkit `umbramux-features` (6-dimension exposure risk scorer & hardening inspired by RPRX & the XTLS community, TCP BBR tuning, Config Doctor, VPS Network Diagnostics `[80]`). `umbramux-core` runs 100% independently when this block is absent. |
| **Shared Contract** | `pkg/contract/` | `/opt/umbramux/manifest.json` | **MPL-2.0** ([`pkg/contract/LICENSE`](../pkg/contract/LICENSE)) | Pure 3-part SemVer (`0.9.7`), separate 8-digit display build date (`20270101`), canonical path layout, 5-level fault-isolated locale engine (`18` scope versions + FNV-1a `src_hash`), two-tier 18-language + Level-2 99-slot custom library contract, SHA-256 verification, IPC, and component loader. |

## 3. Five-Level Fault-Isolated Multilingual System

Umbramux keeps compiled binaries lean by embedding Track 1 (**`en-US`**, **`zh-CN`**, and **`zh-TW`**) inside the binary while bundling Track 2 external JSON packs inside `umbramux-ui/locales/` (installed safely to `/opt/umbramux/locales/` without overwriting user `custom/` packs) and publishing standalone `umbramux-locale-<code>.json` + `umbramux-locales-all.tar.gz` release assets.

- **18 Standard Languages**: `en-US`, `zh-CN` (`-> en-US`), `zh-TW` (`-> zh-CN -> en-US`), `ru-RU`, `fa-IR` (RTL), `ar-SA` (RTL), `tr-TR`, `ja-JP`, `ko-KR`, `vi-VN`, `th-TH`, `id-ID`, `ms-MY` (`-> id-ID -> en-US`), `hi-IN`, `es-419`, `pt-BR`, `de-DE`, and `fr-FR`, with independent `ui_language` and `cli_language` selection plus full RTL layout and `.ltr-tech` isolation.
- **5-Level Fault Isolation**:
  1. **File Guard**: 2 MiB ceiling and root JSON validation with safe fallback chain.
  2. **Surface Guard**: Independent `cli` vs. `webui` parsing so a broken surface never impacts the other.
  3. **18 Independent Module Scopes (`scope_versions`)**: Upgrading a single subsystem trips only that module back to `en-US`, keeping the other 17 scopes translated.
  4. **Per-Key & Per-Regex Guard**: Missing keys, empty strings, placeholder mismatches, or broken regexes skip only that single item.
  5. **Anti-Semantic-Drift `src_hash`**: Synchronous FNV-1a 32-bit digest of the English source text blocks stale translations per-key whenever an English label changes meaning.
- **Level-2 Custom Language Library (Slot `20`, up to 99 A–Z packs)**: Slot `01` ships an `en-US` structural reference template at `/opt/umbramux/locales/custom.json`; Slots `02`–`99` automatically scan `/opt/umbramux/locales/custom/*.json` sorted A–Z with overflow warnings and emergency reset to `en-US`.

## 4. Two-Block CLI Reference (`umbramux` + `um-ui`)

- **`um-ui`**: UI product console — launches the interactive 9-category SSH TUI (`um-ui`), prints the quick login card (`um-ui info`), or manages panel settings (`um-ui panel ...`).
- **`umbramux`**: Unified core CLI — runs all operational commands, direct component subcommands (`umbramux core ...`, `umbramux portd ...`, `umbramux features ...`), and zero-dependency rescue tools.

```bash
# Quick shortcuts & component verification
um-ui                        # Open interactive 9-category SSH TUI console
umbramux info                # Print compact Web UI login card (URL / user / 2FA / RootKey mask)
umbramux version             # Show unified v0.9.7 (20270101) 3-block manifest table
umbramux verify              # Verify manifest.json and SHA-256 hashes of all 3 blocks

# 1. umbramux app — Instances, blank Linux sandboxes, zero-sshd shell, App Store templates & Compose scan
umbramux app ls
umbramux app sandboxes
umbramux app sandbox --name ops-box --distro debian --port 8080 --start
umbramux app shell ops-box
umbramux app add-image ghcr.io/org/app:latest --name my-app --internal-port 8080
umbramux app add-compose my-blog ./docker-compose.yml --internal-port 2368
umbramux app templates
umbramux app scan ./docker-compose.yml

# 2. umbramux site — App & Runtime Center, puzzle stacks & on-demand kernel supplement
umbramux site catalog
umbramux site supplement
umbramux site supplement --pull mariadb,postgres
umbramux site preview --name portal --ingress nginx --runtimes python --addons redis --domain app.example.com --bind-443
umbramux site build --name portal --ingress nginx --runtimes python --addons redis --domain app.example.com --bind-443 --start
umbramux site list
umbramux site delete portal --purge

# 3. umbramux port — Host outer L4 router v3 (direct/mux/raw + 1-to-1 locks + debugger + NAT hopping)
umbramux port matrix
umbramux port debug
umbramux port promote 443 tcp
umbramux port apply --arbitrate --reload

# 4. umbramux node — Core Studio multi-core proxy builder (5 Standard primary cores), 5 quick templates & client exports
umbramux node kernels
umbramux node build --kernel xray --protocol vless-reality --port 443 --sni www.microsoft.com --start
umbramux node deploy hy2-hop --hop-start 20000 --hop-end 50000 --start
umbramux node list
umbramux node qr

# 5. umbramux cert — Shared TLS store (ACME SAN/wildcard, custom/IP upload, live resolution)
umbramux cert list
umbramux cert acme example.com --alt '*.example.com' --challenge dns --dns dns_cf --env CF_Token=xxx
umbramux cert resolve api.example.com

# 6. umbramux config — Declarative core/v1 spec engine
umbramux config export > core.json
umbramux config check core.json --strict
umbramux config diff core.json
umbramux config apply core.json --dry-run
umbramux config history
umbramux config rollback <snapshot-id>

# 7. umbramux diag — Optional umbramux-features (exposure risk scorer inspired by RPRX/XTLS, BBR, diagnostics)
umbramux diag score
umbramux diag harden ban-cn
umbramux diag bbr enable
umbramux diag wall-check 198.51.100.10 --port 443

# 8. umbramux sys / rescue / raw — Credentials, 2FA, stealth paths, repo source, locales, backups & recovery
umbramux sys setting show
umbramux sys setting repo show
umbramux sys setting repo AUTCP/Umbramux
umbramux sys setting repo reset
umbramux sys setting lang en-US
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

## 5. Dual-Repo Build Injection & Automated Releases

Umbramux maintains a single source tree whose public default `DefaultRepoSlug` is `AUTCP/Umbramux`, while supporting build-time binding and runtime switching without editing source files:

- **Build-Time Injection (`-ldflags`)**: `.github/workflows/release.yml`, `scripts/package.sh`, `scripts/build.ps1`, and `install.sh` automatically inject `${GITHUB_REPOSITORY}` or `UMBRAMUX_REPO` into `umbramux-core/config.DefaultRepoSlug`, compiled with `-trimpath -buildvcs=false -ldflags="-s -w"`.
- **Runtime Switching (CLI + Web UI)**: Administrators can inspect or switch the active GitHub `owner/repo` slug via `umbramux sys setting repo <owner/repo|reset>` or Web UI **Settings → Panel Configuration** (`PUT /api/admin/panel-config`). Strict `owner/repo` validation and GitHub host pinning (`github.com` / `raw.githubusercontent.com`) remain enforced across announcements, locale downloads, and AI kickoff helpers.
- **Automated Releases**: Pushing a pure 3-part SemVer tag (e.g. `v0.9.7`) triggers `.github/workflows/release.yml`, which runs `go vet ./...`, `go test -race ./...`, and `scripts/package.sh` to publish stripped archives across `linux/amd64`, `linux/arm64`, `linux/armv7`, `darwin/arm64`, and `windows/amd64`, along with standalone locale packs and `checksums.txt`.

## 6. Upstream Dependencies & Kernel Sources

### Base Runtime & Host Dependencies

| Dependency | Role | Upstream Source |
|---|---|---|
| **Go Standard Library (`go 1.22`)** | Zero third-party Go `require` dependencies in `go.mod` | [go.dev](https://go.dev/) |
| **Docker Engine & Compose v2** | Container isolation & lifecycle orchestration | [docker.com](https://www.docker.com/) |
| **Linux `systemd` / `OpenRC` & `/dev/ptmx`** | Host service supervision & pure-Go sandbox PTY | [systemd.io](https://systemd.io/) |
| **ACME / `acme.sh` DNS & HTTP Challenges** | Automated SAN & wildcard TLS issuance | [github.com/acmesh-official/acme.sh](https://github.com/acmesh-official/acme.sh) |

### Proxy & Legacy Cores (Standard vs. Full Edition)

| Module ID | Edition | Default Container Image | Upstream Project |
|---|---|---|---|
| `xray` | **Standard** | `ghcr.io/xtls/xray-core:latest` | [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core) |
| `sing-box` | **Standard** | `ghcr.io/sagernet/sing-box:v1.10.7` | [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box) |
| `hysteria2` | **Standard** | `tobyxdd/hysteria:v2` | [github.com/apernet/hysteria](https://github.com/apernet/hysteria) |
| `naiveproxy` | **Standard** | `tinyserve/naiveproxy:latest` | [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy) |
| `wireguard` | **Standard** | `lscr.io/linuxserver/wireguard:latest` | [wireguard.com](https://www.wireguard.com/) |
| `mihomo` | **Full** | `metacubex/mihomo:latest` | [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo) |
| `tuic` | **Full** | `itsusinn/tuic-server:latest` | [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic) |
| `shadowsocks-rust` | **Full** | `ghcr.io/shadowsocks/ssserver-rust:latest` | [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust) |
| `openvpn` | **Full** | `hwdsl2/openvpn-server:latest` | [openvpn.net](https://openvpn.net/) |
| `xray-prepqc` | **Full** | `ghcr.io/xtls/xray-core:26.3.27` | [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core) |
| `xray-1x` | **Full** | `teddysun/xray:1.8.24` | [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core) |
| `v2ray-v4` / `v2ray-v5` | **Full** | `v2fly/v2fly-core:v4.45.0` / `:latest` | [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core) |

### Web Ingress, Runtimes, Databases & Built-in App Store

| Module / Template | Edition | Default Container Image | Upstream Project |
|---|---|---|---|
| `nginx` / `camouflage-static` | **Standard** | `nginx:1.27-alpine` | [nginx.org](https://nginx.org/) |
| `caddy` | **Standard** | `caddy:2.9-alpine` | [caddyserver.com](https://caddyserver.com/) |
| `python` | **Standard** | `python:3.12-slim` | [python.org](https://www.python.org/) |
| `golang` | **Standard** | `golang:1.23-alpine` | [go.dev](https://go.dev/) |
| `nodejs` | **Standard** | `node:22-alpine` | [nodejs.org](https://nodejs.org/) |
| `bash` | **Standard** | `bash:5.2-alpine3.20` | [gnu.org/software/bash](https://www.gnu.org/software/bash/) |
| `redis` | **Standard** | `redis:7.4-alpine` | [redis.io](https://redis.io/) |
| `openspeedtest` | **Standard** | `openspeedtest/latest:latest` | [openspeedtest.com](https://openspeedtest.com) |
| `filebrowser` | **Standard** | `filebrowser/filebrowser:v2.31.2` | [filebrowser.org](https://filebrowser.org) |
| `uptime-kuma` | **Standard** | `louislam/uptime-kuma:1` | [uptime.kuma.pet](https://uptime.kuma.pet) |
| `vlmcsd-kms` | **Standard** | `mikolatero/vlmcsd:latest` | [github.com/Wind4/vlmcsd](https://github.com/Wind4/vlmcsd) |
| `halo-cms` | **Standard** | `halohub/halo:2.20` | [halo.run](https://www.halo.run) |
| `haproxy` | **Full** | `haproxy:3.0-alpine` | [haproxy.org](https://www.haproxy.org/) |
| `apache` | **Full** | `httpd:2.4-alpine` | [httpd.apache.org](https://httpd.apache.org/) |
| `cpp` | **Full** | `gcc:14-bookworm` | [gcc.gnu.org](https://gcc.gnu.org/) |
| `php` | **Full** | `php:8.3-apache` | [php.net](https://www.php.net/) |
| `rust` | **Full** | `rust:1.83-slim` | [rust-lang.org](https://www.rust-lang.org/) |
| `mysql` | **Full** | `mysql:8.4` | [mysql.com](https://www.mysql.com/) |
| `mariadb` | **Full** | `mariadb:11.4` | [mariadb.org](https://mariadb.org/) |
| `postgres` | **Full** | `postgres:17-alpine` | [postgresql.org](https://www.postgresql.org/) |
| `wordpress` | **Full** | `wordpress:6.7-php8.3-apache` | [wordpress.org](https://wordpress.org/) |
| `alert-webhook` / `api-bridge` | **Full** | `alpine:3.21` | [alpinelinux.org](https://www.alpinelinux.org/) |

## 7. Donations & Open-Source Commitment

Every project under **Project AU** will remain **free and open source**, with no paid tiers or paywalled features.

To be completely candid, it is not that funding is never needed — as an independent developer on a tight budget, keeping momentum going (including test servers and AI token costs) takes real resources, and voluntary donations would be the only natural way to sustain an open-source project like this. Even so, setting up and managing donations right now is more hassle than it is worth, so **we will not open any donation channels at least until this repository reaches 1,000 stars**.

If you find Umbramux useful and want to give back, please consider donating directly to the upstream core and dependency projects listed above — or simply treat yourself to an AI subscription.

## 8. Layered Licensing & Deep-Dive Documentation

- **`umbramux-ui` (root), `umbramux-core/`, `pkg/contract/`**: Licensed under [**MPL-2.0**](../LICENSE) (without Exhibit B, compatible with GPL-3.0 Larger Works under MPL-2.0 §3.3).
- **`umbramux-features/` & `umbramux-aio`**: Licensed under [**GPL-3.0**](../umbramux-features/LICENSE). `umbramux-core` runs 100% independently when `umbramux-features` is absent.

[Core Package Map](../umbramux-core/README.md) · [Production Operations](../umbramux-core/OPERATIONS.md) · [Ports & TLS](../umbramux-core/docs/ports-and-tls.md) · [Security & IPC](../umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](../umbramux-core/docs/spec-v1.md) · [Repository Map](../REPO_MAP.md) · [Governance](../GOVERNANCE.md) · [Changelog](../CHANGELOG.md)
