<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="docs/assets/brand/umbramux-readme-dark.svg" width="460">
  </picture>
</p>

# Umbramux (`v0.9.7` · `20270101`)

> **Languages**: **English** · [简体中文](docs/i18n/README.zh-CN.md) · [繁體中文](docs/i18n/README.zh-TW.md) · [Русский](docs/i18n/README.ru-RU.md) · [فارسی](docs/i18n/README.fa-IR.md) · [العربية](docs/i18n/README.ar-SA.md) · [Türkçe](docs/i18n/README.tr-TR.md) · [日本語](docs/i18n/README.ja-JP.md) · [한국어](docs/i18n/README.ko-KR.md) · [Tiếng Việt](docs/i18n/README.vi-VN.md) · [ภาษาไทย](docs/i18n/README.th-TH.md) · [Bahasa Indonesia](docs/i18n/README.id-ID.md) · [Bahasa Melayu](docs/i18n/README.ms-MY.md) · [हिन्दी](docs/i18n/README.hi-IN.md) · [Español (LatAm)](docs/i18n/README.es-419.md) · [Português (BR)](docs/i18n/README.pt-BR.md) · [Deutsch](docs/i18n/README.de-DE.md) · [Français](docs/i18n/README.fr-FR.md)
>
> **Modular Host L4 Port Router, Proxy Orchestrator, App & Runtime Center, and Monochrome Control Deck**  
> Built strictly on the Go standard library (zero third-party runtime dependencies) and decomposed into three independent component blocks — **`umbramux-ui`** (root), **`umbramux-core/`** (system core), and **`umbramux-features/`** (optional companion toolkit) — bound by the shared **`pkg/contract`** layer over authenticated Unix Socket IPC, child-process JSON RPC, and SHA-256 release manifests.

---

## 1. Three-Block Architecture & Repository Layout

| Component ID | Repo Path | VPS Install Path | License | Binaries & Responsibilities |
|---|---|---|---|---|
| **`umbramux-ui`** | Root `/` (`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`) | `/opt/umbramux/components/umbramux-ui` + `/opt/umbramux/bin/umbramux` | **MPL-2.0** ([`LICENSE`](LICENSE)) | Modular Web UI deck (per-tab assets, 5-level fault-isolated localization engine with `src_hash` drift protection, and Appearance & Theme Studio with 9 presets, dual-GPU Aether backdrop, mutually exclusive custom gradient/wallpaper modes, and `?safe_ui=1`), interactive 9-category SSH console (`um-ui`), zero-dependency disaster rescue, unified core CLI launcher (`umbramux`), and one-line installer (`install.sh`). |
| **`umbramux-core`** | `umbramux-core/` ([`README.md`](umbramux-core/README.md), [`OPERATIONS.md`](umbramux-core/OPERATIONS.md)) | `/opt/umbramux/components/umbramux-core` | **MPL-2.0** ([`umbramux-core/LICENSE`](umbramux-core/LICENSE)) | Host-native Go L4 outer port router `umbramux-portd` (`direct`/`mux`/`raw`, 1-to-1 domain locks, `*.`/`**.` wildcards) + control-plane daemon `umbramux-core` (Docker orchestration, 31 modules with independent Proxy vs. App/Runtime Standard/Full editions, domain-scoped kernel supplement & image mirror engine, `umbramux-app/v1` app store templates/fetcher/static Compose scanner, pure-Go Linux `/dev/ptmx` live PTY console, Core Studio schema-driven multi-core proxy builder across 5 Standard primary kernels [Xray, Sing-box, Hysteria 2, WireGuard, NaiveProxy], 5 single-protocol quick templates, puzzle web stacks, blank zero-`sshd` Linux sandboxes, standalone `umbramux-mid-nginx`, shared SAN/wildcard TLS center, RFC 6238 TOTP 2FA, per-identity monthly quotas, SSRF-safe on-demand locale downloader, `core/v1` declarative spec engine, and core API). |
| **`umbramux-features`** | `umbramux-features/` | `/opt/umbramux/components/umbramux-features` | **GPL-3.0** ([`umbramux-features/LICENSE`](umbramux-features/LICENSE)) | Optional companion toolkit `umbramux-features` (6-dimension exposure risk scorer & hardening inspired by RPRX & the XTLS community, TCP BBR tuning, Config Doctor, VPS Network Diagnostics `[80]`). `umbramux-core` runs 100% independently when this block is absent. |
| **Shared Contract** | `pkg/contract/` | `/opt/umbramux/manifest.json` | **MPL-2.0** ([`pkg/contract/LICENSE`](pkg/contract/LICENSE)) | Pure 3-part SemVer (`0.9.7`), separate 8-digit display build date (`20270101`), canonical path layout, 5-level fault-isolated locale engine (`18` scope versions + FNV-1a `src_hash`), two-tier 18-language + Level-2 99-slot custom library contract, SHA-256 verification, IPC, and component loader. |

> **Layered Licensing**: `umbramux-ui` (root), `umbramux-core/`, and `pkg/contract/` are licensed under **MPL-2.0** (without Exhibit B, compatible with GPL-3.0 Larger Works under MPL-2.0 §3.3). The optional companion toolkit `umbramux-features/` (and combined bundles that link it, such as `umbramux-aio`) remain licensed under **GPL-3.0**.

---

## 2. Five-Level Fault-Isolated Multilingual System (`18` Official + Level-2 Custom Library)

Umbramux keeps compiled binaries lean by embedding Track 1 (**`en-US`**, **`zh-CN`**, and **`zh-TW`**) inside the binary while bundling Track 2 external JSON packs inside `umbramux-ui/locales/` (installed safely to `/opt/umbramux/locales/` without overwriting user `custom/` packs) and publishing standalone `umbramux-locale-<code>.json` + `umbramux-locales-all.tar.gz` release assets. Selectors annotate every language with compact English version tags (e.g. `(Renew : v0.9.7 · Root Language)`, `(Renew : v0.9.7 · Plugin Follow · Latest)`, vs. `(Renew : v0.9.6 · Stagnate · compatible)`):

- **18 Standard Languages**: `en-US`, `zh-CN` (`-> en-US`), `zh-TW` (`-> zh-CN -> en-US`), `ru-RU`, `fa-IR` (RTL), `ar-SA` (RTL), `tr-TR`, `ja-JP`, `ko-KR`, `vi-VN`, `th-TH`, `id-ID`, `ms-MY` (`-> id-ID -> en-US`), `hi-IN`, `es-419`, `pt-BR`, `de-DE`, and `fr-FR`, with independent `ui_language` and `cli_language` selection plus full RTL layout and `.ltr-tech` isolation for IPs, ports, URLs, paths, UUIDs, and shell commands.
- **5-Level Fault Isolation**:
  1. **File Guard**: 2 MiB ceiling and root JSON validation with safe fallback chain.
  2. **Surface Guard**: Independent `cli` vs. `webui` parsing so a broken surface never impacts the other.
  3. **18 Independent Module Scopes (`scope_versions`)**: Upgrading a single subsystem (e.g. `tab_proxy` or `cli_5x`) trips only that module back to `en-US`, keeping the other 17 scopes translated.
  4. **Per-Key & Per-Regex Guard**: Missing keys, empty strings, placeholder mismatches, or broken regexes skip only that single item.
  5. **Anti-Semantic-Drift `src_hash`**: Synchronous FNV-1a 32-bit digest of the English source text blocks stale translations per-key whenever an English label changes meaning in a later release.
- **Level-2 Custom Language Library (Slot `20`, up to 99 A–Z packs)**: Slot `01` ships an `en-US` structural reference template at `/opt/umbramux/locales/custom.json`; Slots `02`–`99` automatically scan `/opt/umbramux/locales/custom/*.json` sorted A–Z with overflow warnings and an emergency reset back to `en-US`.

---

## 3. One-Line Linux VPS Installation

Run inside a root SSH session on Ubuntu, Debian, CentOS, Rocky, or Alpine Linux. The installer verifies Docker Engine + Compose v2, downloads architecture-matched component archives (or falls back to building from source), fetches the selected external locale pack on demand (or loads `UMBRAMUX_LOCALE_BUNDLE` offline), verifies SHA-256 checksums, starts `umbramux-portd.service` + `umbramux-core.service`, launches the interactive setup wizard, and prints a compact login card:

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

Common installation environment variables:
- `UMBRAMUX_LANG=ja-JP` (or any of the 18 standard locale codes): Preselect installation language and download its external JSON pack on demand.
- `UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz`: Install all 18 official locale packs offline on air-gapped servers.
- `UMBRAMUX_INSTALL_FEATURES=0`: Skip optional `umbramux-features` (install `umbramux-ui` + `umbramux-core` only).
- `UMBRAMUX_ROLE=standalone|master|agent` and `UMBRAMUX_MASTER_ENDPOINT=https://...`: Preconfigure cluster role.
- `UMBRAMUX_SPEC_FILE=/path/to/core.json`: Automatically apply a `core/v1` declarative spec after installation.

Uninstall (preserves `/opt/umbramux` configs, certificates, locales, and container data):
```bash
bash install.sh uninstall
```

---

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

# 8. umbramux sys / rescue / raw — Credentials, 2FA, stealth paths, locales, backups & zero-dep recovery
umbramux sys setting show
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

---

## 5. Documentation Index & Automated Releases

- **Repository Navigation & Changelog**: [`REPO_MAP.md`](REPO_MAP.md) · [`CHANGELOG.md`](CHANGELOG.md)
- **Multilingual Overview Guides** *(all 17 public non-English languages, refreshed on major releases)*: [`docs/i18n/`](docs/i18n/)
- **Core Guide & Package Map**: [`umbramux-core/README.md`](umbramux-core/README.md)
- **Production Operations & Maintenance Manual**: [`umbramux-core/OPERATIONS.md`](umbramux-core/OPERATIONS.md)
- **Core Technical Deep-Dives**: [`umbramux-core/docs/ports-and-tls.md`](umbramux-core/docs/ports-and-tls.md) · [`umbramux-core/docs/security-and-ipc.md`](umbramux-core/docs/security-and-ipc.md) · [`umbramux-core/docs/spec-v1.md`](umbramux-core/docs/spec-v1.md)
- **Governance & Versioning**: [`GOVERNANCE.md`](GOVERNANCE.md)

Pushing a pure 3-part SemVer tag (e.g. `v0.9.7`, never date-suffixed) triggers `.github/workflows/release.yml`, which runs `go vet ./...`, `go test -race ./...`, and `scripts/package.sh` to publish stripped component archives (`umbramux-launcher`, `umbramux-ui`, `umbramux-core`, `umbramux-features`, `umbramux-aio`), standalone `umbramux-locale-<code>.json` packs, the offline `umbramux-locales-all.tar.gz` bundle, and `checksums.txt` across `linux/amd64`, `linux/arm64`, `linux/armv7`, `darwin/arm64`, and `windows/amd64`.
