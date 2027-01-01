# `umbramux-core` — System Core Guide & Package Reference (`v0.9.7`)

`umbramux-core` is the standalone, pure Go standard-library (zero third-party runtime dependencies) system core of the **Umbramux** modular platform (`v0.9.7` · `20270101`). It operates headlessly without `umbramux-ui` or `umbramux-features`, providing a host-native L4 port multiplexer, Docker orchestrator, Core Studio multi-core proxy builder, App & Runtime Center backend, TLS certificate store, SSRF-safe external locale downloader, local theme & wallpaper persistence, and authenticated control API daemon.

> **Documentation Policy**: Source files inside `umbramux-core/` intentionally contain zero narrative comments (only compiler/build directives). All architectural references, package boundaries, and operational procedures live in this guide, [`OPERATIONS.md`](OPERATIONS.md), and [`docs/`](docs/).

---

## 1. Core Binaries & Responsibilities

Installed under `/opt/umbramux/components/umbramux-core/` (or built directly from `./umbramux-core/cmd/...`):

| Binary | Systemd Unit | Responsibility |
|---|---|---|
| `umbramux-portd` | `umbramux-portd.service` | Host-native Go L4 outer port router sitting outside Docker directly on host network interfaces. Handles TCP TLS ClientHello SNI and HTTP Host passthrough, UDP forwarding, active probe logging, 1-to-1 domain exclusivity locks, and live hot-reload over `run/portd.sock`. |
| `umbramux-core` | `umbramux-core.service` | Core control-plane daemon and declarative spec engine. Orchestrates Docker containers on `umbramux-net`, standalone `umbramux-mid-nginx`, shared TLS certificates, Core Studio schema-driven multi-core proxy builds (5 Standard primary kernels + independent Proxy Full unlock), single-protocol quick templates, puzzle web stacks, App Store templates & static Compose scanning, blank zero-`sshd` Linux sandboxes + pure-Go `/dev/ptmx` PTY sessions, per-identity monthly traffic quotas, Escape Hatch snapshots, `core/v1` declarative specs, SSRF-safe locale pack downloads, and the REST/SSE API. |

The two daemons authenticate local Unix-socket IPC via `run/.ipc_secret` (`0600`) and never persist a plaintext Root API Key on disk.

---

## 2. Package Architecture Map (`umbramux-core/`)

Every package under `umbramux-core/` owns a single domain boundary:

| Package | Responsibility |
|---|---|
| `cmd/umbramux-core/` | Core daemon entrypoint (`serve`, `schema`, `export`, `check`, `diff`, `apply`, `history`, `rollback`) and platform `SIGHUP` hot-reload hooks (`reload_unix.go`, `reload_windows.go`). |
| `cmd/umbramux-portd/` | Host L4 outer router daemon entrypoint (`serve`, `status`, `sync`). |
| `api/` | Modular HTTP/HTTPS control server (`server.go`, `rbac.go`, `console_exec.go`, `admin_security_handlers.go`, `system_handlers.go`, `fleet_handlers.go`, `locale_download.go`, `theme_handlers.go`, `workload_handlers.go`, `port_handlers.go`, `docker_handlers.go`, `instance_stream_handlers.go`, `appstore_handlers.go`), stealth path routing & rate-limited auth (`security.go`), vertical bidirectional Multi-VPS proxy via `X-Umbramux-Server` (`multivps.go`), dynamic TLS cert reloading (`tls_dynamic.go`), optional companion RPC bridge (`features_bridge.go`), and 443/decoy rendering (`aether.go`). |
| `appstore/` | Unified `umbramux-app/v1` manifest & disclaimer contract (`schema.go`), 5 official-image minimal built-in templates (`templates.go`), pure-Go Docker Compose static security & permission scanner (`scanner.go`), CasaOS `x-casaos` & standard Compose parser (`parser.go`), and SSRF-guarded HTTP fetcher with 5-minute TTL cache (`fetcher.go`). |
| `backup/` | Full `.tar.gz` backup export/import and zero-dependency disk layout inspection (`ScanDiskLayout`) covering `config.json`, `state.json`, `certs/`, `stacks/`, `webroot/`, and `locales/`. |
| `certs/` | Shared X.509 certificate store (`/opt/umbramux/certs/<domain>/`): ACME HTTP/DNS-01 issuance, SAN/wildcard parsing, custom/IP cert upload, RFC 6125 resolution, and renewal hooks. |
| `config/` | Thread-safe `config.json` persistence, credential hashing (password, salted SHA-256 Root API Key, revocable least-privilege Scoped Tokens in `scoped_tokens.go`, `sub_token`, TOTP recovery codes), stealth paths, split `ui_language`/`cli_language`, atomic `ui_theme.json` & magic-byte guarded wallpaper storage (`theme.go`), `UMBRAMUX_*` env overrides, and panel mode resolution. |
| `docker/` | Docker Engine & Compose v2 orchestrator (`orchestrator.go`), custom image & multi-service Compose import with `umbramux-net` bridging (`custom.go`), kernel supplement & image mirror resolver (`supplement.go`), blank zero-`sshd` Linux sandboxes (`sandbox.go`), and pure-Go Linux `/dev/ptmx` live PTY console session manager (`pty_linux.go`, `pty_other.go`, `pty_session.go`). |
| `engine/` | Container lifecycle orchestration, compose rendering, and module reconciliation. |
| `escapehatch/` | Direct file listing/editing, `.env` management, automatic pre-edit diff snapshots, managed/unlocked lock state, and atomic rollback for any container stack. |
| `exporter/` | Client URI generators (`vless://` incl. XHTTP, `vmess://`, `trojan://`, `hy2://`, `tuic://`, `anytls://`, `naive+https://`, `naive+quic://`, `ss://`, WireGuard configs) and multi-client subscription rendering (`v2rayn`, `clash`, `sing-box`, `shadowrocket`, `raw`). |
| `ingress/` | Static camouflage webroot templates (`/srv/webroot`), standalone `umbramux-mid-nginx` L7 configuration generation, and terminal Essay No. 1887 renderer (`aether.go`). |
| `legacy/` | Cross-kernel JSON converter (`v2ray-v4` <-> `xray` <-> `sing-box`) and `3x-ui`/`x-ui` SQLite database importer. |
| `model/` | Shared domain structs for instances, proxy nodes, port policies/rules, NAT hopping, certificates, mid-nginx routes, identities, snapshots, web stacks, and sandboxes. |
| `monitor/` | Host CPU, memory, disk (`disk_unix.go`, `disk_windows.go`), network throughput, port occupancy, and container status telemetry. |
| `netutil/` | Public IP detection and local loopback port allocation helpers. |
| `portd/` | Host-native L4 TCP/UDP server, TLS ClientHello SNI & HTTP Host peekers, 1-to-1 wildcard matcher (`*.`/`**.`), active probe logger, and authenticated Unix socket IPC client/server. |
| `portmgr/` | Port policy & domain-lock manager (`manager.go`), Nginx stream/HTTP/TLS compiler (`manager_nginx.go`), conflict arbitration & apply engine (`manager_apply.go`), conflict debugger & direct-to-mux promoter (`debug.go`), two-layer topology & mind-map builder (`topology.go`), standalone `mid-nginx` coordinator (`midnginx.go`), Kernel NAT `nftables`/`iptables` hopping (`hopping.go`), active probe scoring widget (`probe_watch.go`), and expert Nginx compiler (`nginx.go`). |
| `qrcode/` | Pure-Go QR code matrix, terminal ASCII renderer, and inline SVG renderer. |
| `recipes/` | Core Studio schema-driven multi-core proxy adapter registry, live dry-run preview & dual conflict preflight (`proxy_adapter.go`, `proxy_builder.go`, `proxy_configs_xray.go`, `proxy_configs_singbox.go`, `proxy_configs_cores.go`), 5 minimal single-protocol quick templates (`recipes.go`), and puzzle-piece web/runtime Docker stack composer (`webstack.go`). |
| `registry/` | Built-in 31-module catalog (13 `Standard` lean baseline modules <= 240 MB including Caddy + 18 `Full` extensions including GCC C++, Rust, PHP, MariaDB, PostgreSQL, MySQL, WordPress, and legacy cores) with pinned tags and edition filters. |
| `runtime/` | Containerized language runtime build triggers (`go`, `python`, `cpp`, `rust`, `nodejs`, `php`, `bash`) and cron job runners. |
| `spec/` | Declarative `core/v1` JSON schema, strict validator, diff engine, snapshot history, transactional `apply`, atomic `rollback`, and deterministic redacted AI diagnostic bundle & control guide (`ai_bundle.go`). |
| `store/` | Concurrency-safe `state.json` persistence with cross-process reload tracking and deep-cloned reads/writes. |
| `totp/` | Pure-Go RFC 6238 TOTP (160-bit Base32, HMAC-SHA1, 6 digits, 30s period, replay guard, `otpauth://` URI, single-use recovery codes). |
| `traffic/` | Built-in proxy identity lifecycle, Xray Stats API sampling, container NetIO fallback accounting, monthly reset scheduler, and over-quota auto-cutoff. |

---

## 3. Quick Start (Standalone Core)

### 3.1 Dual-Daemon Production Startup

```bash
umbramux-portd --data-dir /opt/umbramux serve
umbramux-core --data-dir /opt/umbramux --no-embedded-router serve
```

### 3.2 Declarative `core/v1` Boot & `SIGHUP` Reload

```bash
umbramux-core check -c /opt/umbramux/templates/standard/core-spec-single-domain.json --strict
umbramux-core --data-dir /opt/umbramux diff -c ./my-core.json
umbramux-core --data-dir /opt/umbramux apply -c ./my-core.json --reload
umbramux-core --data-dir /opt/umbramux --no-embedded-router serve -c ./my-core.json
kill -HUP $(pidof umbramux-core)
```

### 3.3 Core Binary CLI Reference

```bash
umbramux-core schema
umbramux-core --data-dir /opt/umbramux export
umbramux-core check -c ./spec.json [--strict]
umbramux-core --data-dir /opt/umbramux diff -c ./spec.json
umbramux-core --data-dir /opt/umbramux apply -c ./spec.json [--dry-run] [--strict] [--prune-ports] [--prune-domains] [--prune-hopping] [--reconcile-workloads]
umbramux-core --data-dir /opt/umbramux history
umbramux-core --data-dir /opt/umbramux rollback <snapshot-id>
umbramux-core --data-dir /opt/umbramux serve [--listen 127.0.0.1:20530] [--no-tls] [--no-embedded-router] [-c ./spec.json]
umbramux-portd --data-dir /opt/umbramux status
umbramux-portd --data-dir /opt/umbramux sync
```

When the unified launcher is installed, the same commands are exposed via `umbramux core ...`, `umbramux portd ...`, and `umbramux config ...`.

---

## 4. Data Directory Layout (Default `/opt/umbramux/`)

```text
/opt/umbramux/
├── config.json             # Panel mode, stealth paths, node role, split languages, hashed credentials
├── state.json              # Instances, port policies, mid-nginx routes, cert index, nodes, identities
├── certs/<domain>/         # Shared TLS store (fullchain.pem / privkey.pem)
├── stacks/<id>/            # Isolated Docker Compose & config directories (joined to umbramux-net)
├── webroot/                # Static camouflage site & ACME webroot files
├── locales/                # On-demand external packs (<lang>.json), custom.json reference template, custom/*.json (A-Z, cap 99)
├── logs/                   # Outer router probe logs (port-gateway-stream.log)
├── spec-snapshots/         # Automatic core/v1 rollback snapshots (up to 30 retained)
├── templates/standard/     # Zero-fingerprint English core/v1 and baseline templates
└── run/
    ├── .ipc_secret         # 0600 local IPC shared secret (umbramux-core <-> umbramux-portd)
    ├── portd.sock          # umbramux-portd control socket
    ├── core.sock           # umbramux-core local control socket
    └── panel.sock          # Internal panel bridge socket for port_443_sync mode
```

---

## 5. Deep-Dive Guides

| Document | Scope |
|---|---|
| [`OPERATIONS.md`](OPERATIONS.md) | Production operations manual: systemd lifecycle, 443 coexistence topology, proxy/webstack/sandbox day-2 operations, locale pack management, backups, disaster recovery, and troubleshooting playbook. |
| [`docs/spec-v1.md`](docs/spec-v1.md) | `core/v1` declarative configuration schema, strict validation, transactional apply/rollback, cluster roles (`standalone`/`master`/`agent`), and standard templates. |
| [`docs/ports-and-tls.md`](docs/ports-and-tls.md) | Host L4 port modes (`direct`/`mux`/`raw`), fallback targets, 1-to-1 domain locks, `*.`/`**.` wildcards, conflict debugger, standalone `umbramux-mid-nginx`, and SAN/wildcard TLS resolution. |
| [`docs/security-and-ipc.md`](docs/security-and-ipc.md) | Three-way credential isolation, stealth paths, anti-leak policy, RFC 6238 TOTP 2FA, login rate limiting, SSRF guards, Multi-VPS boundaries, and local Unix socket IPC. |

---

## 6. License (MPL-2.0)

- `umbramux-core/` and its shared contract layer [`../pkg/contract/`](../pkg/contract/LICENSE) are licensed under the **Mozilla Public License 2.0 (MPL-2.0)** ([`LICENSE`](LICENSE)).
- Exhibit B (Incompatible With Secondary Licenses) is not attached, enabling seamless inclusion in GPL-3.0 Larger Works (such as `umbramux-aio` when linked with `umbramux-features`) per MPL-2.0 Section 3.3, or standalone reuse alongside MPL-2.0 `umbramux-ui`.
- Architectural invariant: `umbramux-core/` and `pkg/contract/` must never import GPL/AGPL packages (`TestZeroForbiddenImports` enforces this automatically).
