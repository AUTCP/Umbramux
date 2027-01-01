# Umbramux Governance, Versioning & Modular Boundaries (`v0.9.7`)

Umbramux separates its architecture into **three independent component packages** within a unified monorepo for atomic integration testing and coordinated releases.

---

## 1. Three-Block Repository & Installation Layout

### 1.1 Monorepo Structure

| Repo Location | Component ID | Role | Scope |
|---|---|---|---|
| **Root (`/`)** | **`umbramux-ui`** | UI Product Shell & Installer | Monochrome Web UI deck, 5-level fault-isolated localization (`locales/`, `i18n/`), interactive SSH console (`um-ui`), zero-dependency rescue CLI, unified launcher (`umbramux`), and `install.sh`. |
| **`umbramux-core/`** | **`umbramux-core`** | System Core | Host Go L4 outer router (`umbramux-portd`), 1-to-1 domain locks, conflict debugger, standalone `umbramux-mid-nginx`, Kernel NAT hopping, Docker orchestration, 31 modules with independent Proxy vs. App/Runtime Standard/Full editions, domain-scoped kernel supplement & mirror engine, `umbramux-app/v1` templates & Compose security scanner, Core Studio schema-driven multi-core proxy builder (5 Standard primary cores incl. NaiveProxy), 5 quick proxy templates, puzzle web stacks, blank Linux sandboxes + pure-Go PTY sessions, shared TLS store, identity monthly quotas, Escape Hatch, `core/v1` declarative specs, SSRF-safe locale downloader, and core API. |
| **`umbramux-features/`** | **`umbramux-features`** | Optional Companion Pack | 6-dimension exposure risk scorer & hardening (inspired by RPRX & the XTLS community), TCP BBR tuning, Config Doctor, and VPS Network Diagnostics `[80]`. |

### 1.2 VPS Disk Layout (`/opt/umbramux/`)

```text
/opt/umbramux/
├── manifest.json                         # Unified release manifest (SemVer + 8-digit date + SHA-256)
├── bin/umbramux                          # Unified launcher (symlinked to /usr/local/bin/umbramux)
├── bin/um-ui                             # UI console entrypoint (symlinked to /usr/local/bin/um-ui)
├── components/
│   ├── umbramux-ui/                      # Static Web UI assets/ (Track 1 en-US/zh-CN/zh-TW bundled) + um-ui binary + component.json
│   ├── umbramux-core/                    # umbramux-core + umbramux-portd + component.json
│   └── umbramux-features/                # Optional umbramux-features binary + component.json
├── locales/                              # On-demand external packs (<lang>.json), custom.json reference template, custom/*.json (A-Z, cap 99)
├── run/                                  # Local Unix domain sockets & 0600 .ipc_secret
├── certs/ | stacks/ | webroot/ | logs/ | spec-snapshots/ | templates/standard/
```

---

## 2. Version & Build Date Policy

Authoritative definitions live in `pkg/contract/version.go`:

1. **Operational SemVer (`MAJOR.MINOR.PATCH`, zero date suffix)**:
   - Git tags and GitHub releases strictly use `vX.Y.Z` (or pre-release `vX.Y.Z-pre.N`, never date-suffixed; e.g. `v0.9.7`).
   - Programmatic identifiers (`contract.Master`, `config.Version`, `component.json`, `manifest.json`, Doctor schema checks) strictly use `X.Y.Z`.
2. **Display Build Date (`YYYYMMDD`, 8 digits, no separators)**:
   - Stored separately in `contract.BuildDate` / `build_date` (e.g. `20270101`).
   - Used strictly for human-readable display tables and manifest metadata; never embedded in tags, filenames, or version comparisons.

---

## 3. Code Cleanliness, Localization & OPSEC Policy

1. **Zero In-Code Narrative Comments**: Source code files (`.go`, `.js`, `.css`, `.html`, `.sh`, `.ps1`) contain **zero** narrative/explanatory comments; only compiler/runtime directives (`//go:build`, `//go:embed`, `#!/usr/bin/env bash`) are permitted. All architectural and operational documentation lives exclusively in Markdown manuals (including [`locales/README.md`](locales/README.md) for the A + B localization split, Track-1-only incremental updates, and the 20 KB AI soft-redline rule).
2. **Neutral Go Module Path**: `go.mod` uses `github.com/umbramux/umbramux` (zero external `require` entries) so compiled binaries embed zero personal repository usernames or local host paths.
3. **Dual-Track Localization & Lean Binary Policy**: Core Go packages (`umbramux-core/`, `umbramux-features/`) and root/core Markdown manuals remain 100% pure English (`en-US`). Compiled binaries embed Track 1 (`en-US.json`, `zh-CN.json`, `zh-TW.json`) via `locales/embed.go`, with Simplified Chinese (`zh-CN`) prioritized as the primary Chinese fallback (`zh-TW -> zh-CN -> en-US`).
   - **Track 1 (Built-In Active Tri-Language Track)**: `locales/en-US.json`, `locales/zh-CN.json`, and `locales/zh-TW.json` synchronize on every feature release (using `scripts/i18n-patch -sync-zh-cn -stamp-track1`) so built-in tri-language testing stays immediately up to date without duplicating strings into Go/JS code.
   - **Track 2 (Frozen External & Doc Track)**: The 15 external regular JSON packs, unlisted `hbo.json`, and all `docs/i18n/README.*.md` files remain frozen across routine and integer feature releases — guarded automatically by the 5-level engine (`18` `scope_versions` + FNV-1a `src_hash`) — and are updated strictly on explicit maintainer sync milestones.
4. **Critical Bilingual Guardrails**: Pre-language prompts (installer/wizard language picker, empty custom library), locale guides, and emergency states (missing/tripped external pack, reset-to-default escape hatch, Easter egg notice, 429 lockout, RootKey warning, corrupt config rescue) use a stacked two-line layout — top line fixed English, bottom line dynamically rendered in the active user language (defaulting to Simplified Chinese `zh-CN` when unset).
5. **RFC 5737 Test & Documentation IPs**: Examples and tests strictly use RFC 5737 documentation blocks (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`) — never live VPS addresses.

---

## 4. Architectural Invariants & Layered Licensing

| Scope | License | Files | Boundary Rules |
|---|---|---|---|
| **`umbramux-ui`** (root) + **`umbramux-core/`** + **`pkg/contract/`** | **MPL-2.0** | Root `LICENSE`, `umbramux-core/LICENSE`, `pkg/contract/LICENSE` | No Exhibit B (compatible with GPL-3.0 Larger Works under MPL-2.0 §3.3). **Never import or copy GPL/AGPL code** into MPL-2.0 packages (`TestZeroForbiddenImports` enforces the core boundary). |
| **`umbramux-features/`** + `umbramux-aio` | **GPL-3.0** | `umbramux-features/LICENSE` | Optional companion toolkit and combined AIO bundle linking it; every packaged archive ships its corresponding `LICENSE`. |

Core operational invariants:
- `umbramux-core` must run cleanly when `umbramux-features` is absent.
- `umbramux-portd` never mutates proxy kernel config files and strictly enforces 1-to-1 domain locks per `(port, protocol)`.
- Built-in proxy instances (`proxy_gui`) remain cleanly isolated from WebStacks/App Store stacks (Tab 03) and external/sandbox Docker containers (`docker_raw`, Tab 05).
