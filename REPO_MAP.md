# Umbramux Repository Map (`v1.0.0`)

Concise architectural navigation map for contributors and automation. Keep under 150 lines; update only when top-level modules, boundaries, or invariants change.

---

## 1. Hard Architectural & License Boundaries

- **Zero external Go dependencies**: `go.mod` MUST have zero external `require` entries (pure Go stdlib only).
- **MPL-2.0 boundary isolation**: `umbramux-ui` (root), `umbramux-core/`, and `pkg/contract/` are MPL-2.0; `umbramux-core/` and `pkg/contract/` MUST NEVER import `umbramux-features/`, `webui/`, `locales/`, `i18n/`, `cli/`, `cmd/`, or `internal/`.
- **Standalone core**: `umbramux-core` MUST run 100% independently when `umbramux-features` is absent.
- **Dual-track localization & binary-size policy**: Core Go packages (`umbramux-core/`, `umbramux-features/`) and root/core Markdown docs stay English-only. `locales/embed.go` embeds Track 1 (`en-US.json`, `zh-CN.json`, `zh-TW.json` — tri-language synced on feature updates, with `zh-CN` prioritized as primary Chinese fallback `zh-TW -> zh-CN -> en-US`); the 15 external standard packs, unlisted `hbo.json`, and all `docs/i18n/README.*.md` guides (Track 2) stay frozen across normal releases until explicitly synced by the maintainer, protected automatically by 18 `scope_versions` and FNV-1a `src_hash`.
- **Version policy**: Pure 3-part SemVer `Master` + separate 8-digit `BuildDate` in `pkg/contract/version.go`.

---

## 2. Directory & File Map

### Shared Contract & Locales
- `pkg/contract/` (MPL-2.0): `version.go` (manifest/SemVer), `paths.go` (`/opt/umbramux` layout), `locales.go` (5-level fault-isolated locale engine, 18 `ActiveScopeVersions`, FNV-1a `SourceTextHash`, dual-format `LocaleEntry`, `AnnotatedLocales` / `FormatExternalStatusTag`, `ValidateLocalePackBytes`, `ScanCustomLocales`), `loader.go`, `manifest.go`, `rpc.go`.
- `locales/` (MPL-2.0): Single source of truth for CLI + UI dictionaries — see [`locales/README.md`](locales/README.md) for the **A + B separated architecture** (~30 KB source shards under `locales/src/<lang>/` for all 18 translated packs, 6.3 KB root `en-US.json`, Track-1-only incremental diff pipeline, and the **20 KB AI soft-redline reporting rule**). `embed.go` embeds Track 1 (`en-US.json` + `zh-CN.json` + `zh-TW.json`); 15 external standard packs are packaged by `scripts/package.sh` into `umbramux-locale-<code>.json` and `umbramux-locales-all.tar.gz`; unlisted `hbo.json` stays on-demand only.
- `i18n/` (MPL-2.0): CLI locale resolver (`i18n.go`) loading embedded `locales/` + `/opt/umbramux/locales/` with 5-level surface/scope/key/drift isolation.

### Web UI Deck (`webui/` — MPL-2.0)
- `webui/webui.go`: `//go:embed all:assets`, strictly whitelists embedded `en-US.json` / `zh-CN.json` / `zh-TW.json` under `/locales/`, supports external asset hot-swap via `StaticDirHandler`.
- `webui/assets/index.html`, `console.html` & `control-console.html`: Shell pages loading ordered non-module scripts under `window.UMX` / `window.UMXViewsCore` / `window.UMXViewsOps` (preserves dynamic `/p-xxxxxxxx/` base-path rewriting and CSP; `control-console.html` hosts the standalone pop-out Control Console).
- CSS: `styles.css` (tokens, themes, shell, RTL `.ltr-tech`, `th-TH`/`hi-IN` typography, shared controls), `styles-views.css` (tab widgets), `styles-themes.css` (9 appearance presets, 50/50 top-left utility bar, glass/wallpaper/color-temp layers), `styles-console.css` (popup PTY console).
- JS Core: `i18n.js` (5-level guard engine + synchronous FNV-1a `sourceTextHash`), `app-core.js` (API client, auth/2FA, modal, toast, tab router + `data-i18n-scope`), `theme-engine.js` (appearance studio, dual-GPU Aether backdrop, spectrum/color-temp, mutually exclusive solid/gradient vs wallpaper engine, `?safe_ui=1`), `app-vps-topology.js` (interactive multi-layer VPS topology, per-peer vertical policies, unified fleet subscriptions, TLS cert distribution & batch apply), `app-vps-console.js` (Human/AI shared standardized command console w/ risk badges & JSON envelope toggle, `Ctrl+K`), `app.js` (Identity/Escape drawers + bootstrap), `console.js` (live PTY/oneshot popup console).
- JS Tabs: `tab-overview.js` (01), `tab-proxy.js` + `tab-proxy-studio.js` (02), `tab-apps.js` + `tab-apps-store.js` + `tab-apps-composer.js` (03), `tab-ports.js` + `tab-ports-actions.js` (04), `tab-docker.js` (05), `tab-settings.js` + `tab-settings-locale.js` + `tab-diagnostics.js` (06).

### CLI & Entrypoints (`cli/`, `cmd/` — MPL-2.0; `cmd/umbramux-aio` links GPL-3.0 `umbramux-features/`)
- `cmd/umbramux/`: Unified core CLI launcher (`umbramux`).
- `cmd/um-ui/`: Interactive 9-category SSH console (`um-ui`).
- `cmd/umbramux-aio/`: All-in-one bundle combining UI, core, and features.
- `cli/`: `menu.go`, `menu_wizard.go`, `menu_workloads.go`, `menu_network.go` (9-category TUI incl. `33` privilege tier lock); `commands.go`, `commands_workloads.go`, `commands_ops.go`, `commands_ai.go`, `commands_fleet.go`, `console_tier.go` (non-interactive CLI + `--json` envelope + `ai`/`token`/`fleet`/`console tier`); `mcp_server.go` (optional pure-Go stdio JSON-RPC 2.0 `umbramux mcp`); `rescue.go` (zero-dep recovery).

### System Core (`umbramux-core/` — MPL-2.0)
- `api/`: `server.go` (HTTP/HTTPS router, stealth 404/401 barriers), `rbac.go` (least-privilege Scoped Token `readonly`/`spec-only`/`full` & vertical peer reverse-control enforcement), `console_exec.go`, `console_extended.go` & `console_ai_kickoff.go` (Human/AI shared standardized command executor, 4-tier privilege lock, `container exec`/`host exec`, 3-level redaction & `GET /api/core/ai/kickoff` prompt builder), `admin_security_handlers.go` (auth/2FA/credentials/scoped tokens), `system_handlers.go` (status/spec/ai-bundle/ai-guide/console/languages/identities/servers), `fleet_handlers.go` (interactive topology, disclosure filter, unified fleet subscriptions, transactional batch apply w/ rollback, TLS cert distribution), `locale_download.go` (SSRF-safe `POST /languages/download`), `theme_handlers.go` (local-only `/theme` & magic-byte guarded `/theme/wallpaper`), `workload_handlers.go` (instances/proxy/webstacks/runtime/legacy), `port_handlers.go` (ports/mid-nginx/webroot/certs), `docker_handlers.go` (docker/sandbox/PTY/nodes/sub), `instance_stream_handlers.go` (instance CRUD & SSE streams), `appstore_handlers.go` (templates/third-party guarded deploy), `security.go`, `multivps.go`, `features_bridge.go`, `tls_dynamic.go`.
- `appstore/`: `schema.go` (`umbramux-app/v1`), `templates.go` (5 official templates), `scanner.go` (Compose security scanner), `parser.go` (CasaOS/Compose parser), `fetcher.go` (SSRF-safe bounded catalog fetcher).
- `portmgr/` & `portd/`: `manager.go` (policy/domain lock), `manager_nginx.go` (Nginx rendering), `manager_apply.go` (conflict arbitration/apply), `debug.go`, `topology.go`, `midnginx.go`, `hopping.go`, `probe_watch.go`, `router.go` (L4 SNI/HTTP peeking).
- `recipes/`: `proxy_adapter.go` (Core Studio `ProxyKernelAdapter` registry, schema fields, dry-run preview), `proxy_builder.go` (preflight/conflict resolver/build), `proxy_configs_xray.go`, `proxy_configs_singbox.go`, `proxy_preview.go`, `proxy_configs_cores.go` (Hysteria 2, WireGuard, NaiveProxy, Proxy Full standalone cores), `recipes.go` (5 templates), `webstack.go` (puzzle stacks).
- `docker/`: `orchestrator.go`, `custom.go` (multi-service `umbramux-net` bridge), `supplement.go` (31-module domain-scoped proxy/runtime cache & mirror), `sandbox.go`, `pty_session.go`, `pty_linux.go`, `pty_other.go`.
- Other core packages: `config/`, `store/`, `registry/`, `certs/`, `traffic/`, `totp/`, `spec/`, `escapehatch/`, `exporter/`, `ingress/`, `legacy/`, `backup/`, `monitor/`, `runtime/`, `qrcode/`, `netutil/`, `model/`, `engine/`.

### Companion Features (`umbramux-features/` — GPL-3.0)
- `security/` (6-dimension exposure risk scorer & hardening inspired by RPRX & the XTLS community, BBR, Config Doctor), `probe/` (IP quality, unlocks, Globalping, speedtest, NextTrace, wall-check), `router/` (child-process JSON RPC).

### Documentation & Developer Tools
- `.cursorignore` (cold-path exclusions), `README.md` (authoritative English entry), `CHANGELOG.md` (clean `v1.0.0+` release log), `docs/ORIGIN_STORY.md` (condensed pre-1.0 origin & evolution), `docs/dev-logs/` (active `v1.0+` technical dev logs), `AI_GUIDE.md` (concise pure-English AI control manual), `notices/` (maintainer-owned `dev-status.md` & `announcement.md` + `embed.go`), `docs/assets/brand/` (Umbra Cutout SVG/PNG/ICO brand kit), `docs/i18n/` (17 public non-English overviews + unlisted `README.hbo.md`), `umbramux-core/README.md`, `umbramux-core/OPERATIONS.md`, `umbramux-core/docs/{ports-and-tls,security-and-ipc,spec-v1}.md`, `GOVERNANCE.md`.
- `install.sh`, `scripts/package.sh`, `scripts/i18n-patch/` (pure-Go JSON patcher, `zh-TW -> zh-CN` glossary/character converter, + FNV-1a `src_hash` stamper), `scripts/bump-version/` (pure-Go release version synchronizer), `.github/workflows/release.yml`.

---

## 3. Cross-Module Change Checklist

| If you change... | Also check / update... |
|---|---|
| `pkg/contract/version.go` (`Master`/`BuildDate`) | Run `go run ./scripts/bump-version <semver> <YYYYMMDD>` (syncs `version.go`, `contract_test.go`, `index.html`, `app.js`, `install.sh`, Track 1 `locales/`), then update `README.md`, `GOVERNANCE.md`, `REPO_MAP.md`. |
| `locales/*.json` | Run `go run ./scripts/i18n-patch -lang zh-TW -patch <file>` then `-sync-zh-cn -stamp-track1` to sync `zh-CN` and re-stamp FNV-1a `src_hash` & `scope_versions`, then run `go test ./pkg/contract ./webui ./internal`. |
| `webui/assets/` file list (add/rename/remove) | `index.html` / `console.html`, `webui/webui_test.go`, `internal/*_test.go` asset assertions. |
| `umbramux-core/api/` routes | `mapLevel2APIRoute` (`server.go`), `multivps.go` proxy rules, `webui/assets/app-core.js` `mapDomainAPIPath`. |
| Port 443 / `mid-nginx` / container deletion | Run `TestMilestoneFiveWorkload443CoexistenceSecurityAndI18nAudit` to verify zero orphan routes. |
