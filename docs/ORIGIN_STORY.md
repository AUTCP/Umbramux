# Umbramux — Origin Story & Pre-1.0 Evolution

> **Scope**: A condensed engineering summary of why Umbramux was built, the architectural turning points behind its design, and how the platform evolved from `v0.1` through `v0.9.8` into the clean `v1.0.0` baseline.

---

## 1. Why This Project Started

Umbramux began out of frustration with traditional server and proxy control panels. Even in an era where automation and AI assistants can generate boilerplate in seconds, most self-hosted infrastructure panels still force operators through endless parameter forms. Setting up a single modern transport protocol often means manually matching a dozen ports, TLS fields, SNI targets, and container volumes. Running proxies alongside conventional websites, language runtimes, and Docker services usually degrades into fragile glue scripts stitched together across incompatible tools.

From day one, the project pursued three straightforward objectives:

1. **Eliminate Repetitive Form-Filling**: Common deployments should work with sensible defaults and minimal required input—press a button, supply the essential parameters, and let the system assemble a verified topology automatically.
2. **Simple Does Not Mean Stripped-Down**: Simplicity must never trap experienced operators inside a black box. Fallbacks, static camouflage websites, multi-service port sharing on `443`, and direct raw configuration editing must remain first-class capabilities.
3. **Unify Fragmented Stacks Under Safe Boundaries**: Proxy engines (`Xray-core`, `Sing-box`, `Hysteria 2`, `NaiveProxy`, `WireGuard`), reverse proxies (`Nginx`, `Caddy`), runtimes, databases, and general Docker containers should coexist on one host without port collisions—while allowing AI tools to inspect or configure the system through deterministic guardrails rather than fragile shell improvisation.

---

## 2. The Turning Point: From Visual Blocks to Opinionated Defaults + Escape Hatch

Early prototypes explored several visual paradigms: node-and-wire flow graphs, interlocking configuration blocks, semantic pipeline fill-ins, and scenario recipe cards. Building and testing those prototypes surfaced two decisive lessons that reshaped the entire architecture.

### Lesson 1: Re-Skinning Complexity Is Not Abstraction

Wrapping twenty low-level protocol parameters and socket bindings inside drag-and-drop blocks or colorful graph nodes does not actually reduce cognitive load. Infrastructure tooling obeys a practical conservation of complexity: unless the platform itself absorbs routine architectural decisions into tested, opinionated rules, the complexity simply changes shape rather than disappearing.

### Lesson 2: Never Embed Live LLM APIs Inside an Infrastructure Core

An early question was whether the panel should embed live language-model API calls directly inside the server daemon to "auto-configure" services. Testing that idea made the trade-offs immediately clear: embedding external LLM APIs into a control plane introduces credential exposure, ongoing API cost, model version drift, network dependency, and non-deterministic configuration hallucinations. A server control plane must be **100% deterministic, zero-dependency, and fully functional offline**.

### The Resulting Core Principles

After stripping away visual gimmicks and embedded AI dependencies, three principles locked into place:

- **Opinionated Defaults**: The system absorbs roughly 90% of routine architectural decisions—host `80/443` multiplexing, shared TLS certificate management, isolated container networking, fallback routing, and baseline security hardening—keeping noisy low-level switches out of everyday workflows.
- **One-Way Escape Hatch**: Instead of maintaining brittle bidirectional parsing between a GUI and arbitrary hand-edited config files, Umbramux adopts a strict one-way manual takeover model. Normally, instances stay schema-managed; when an operator needs custom directives, they open the Escape Hatch to edit native files directly, backed by syntax preflight checks, diff snapshots, and one-step rollback—plus a zero-dependency CLI rescue path (`umbramux rescue`) if everything else fails.
- **Zero External Go Runtime Dependencies**: The entire control plane compiles strictly against the **Go standard library** (`go.mod` carries zero external `require` entries), eliminating third-party supply-chain bloat and keeping binaries small, auditable, and portable across Linux architectures.

---

## 3. Pre-1.0 Evolution (`v0.1` → `v0.9.8`)

Rather than preserving hundreds of fragmented pre-release logs inside the public repository, the engineering progression leading into `v1.0.0` is summarized across four developmental stages:

### Stage 1 (`v0.1` – `v0.4`): Deterministic Foundation
- Established the pure Go standard-library codebase and zero-dependency build discipline.
- Built the initial Docker orchestration layer, monochrome Web UI shell, stealth panel paths, RFC 6238 TOTP 2FA, Escape Hatch snapshot/rollback mechanics, and the first declarative `core/v1` configuration schema.

### Stage 2 (`v0.5` – `v0.6`): Decoupled Routing, 3-Block Split & Fault-Isolated i18n
- Moved outer Layer-4 port routing out of Docker into a dedicated host-native Go daemon (`umbramux-portd`) supporting `direct`, `mux`, and `raw` physical modes alongside 1-to-1 domain locks and wildcard matching.
- Decoupled web stacks (`umbramux-mid-nginx`) from proxy cores so websites, apps, and multiple proxy protocols cleanly share TCP/UDP `443`.
- Added zero-`sshd` blank Linux sandboxes (`Debian`, `Ubuntu`, `Alpine`) with a pure Go `/dev/ptmx` browser PTY terminal and a static Compose security scanner for third-party App Store templates.
- Split the codebase into three cleanly bounded blocks (`umbramux-ui`, `umbramux-core`, `umbramux-features`) bound by `pkg/contract` over authenticated Unix Socket IPC, and introduced the 5-level fault-isolated localization engine (`scope_versions` + FNV-1a `src_hash` drift guards).

### Stage 3 (`v0.7` – `v0.8`): Core Studio Depth & Deterministic AI Integration
- Rebuilt proxy orchestration around **Core Studio** and dual-mode configurators (preset templates + full custom preview), covering 5 modern primary cores plus 8 on-demand legacy/standalone cores, proxy-native TLS, built-in static camouflage, and `3x-ui` / `v2ray` migration tools.
- Modernized the interactive 9-category SSH console (`um-ui`, `[1x]`–`[9x]`) so every Web UI operation has an equivalent terminal workflow.
- Re-introduced AI collaboration on deterministic terms—never inside the core daemon, but through strict external boundaries: uniform `--json` CLI envelopes, `422 SCHEMA_OUT_OF_BOUNDS` enforcement on managed instances, least-privilege Scoped Tokens (`readonly` / `spec-only`), multi-VPS fleet topology, a human-and-AI shared Control Console, and a pure-stdlib local Stdio MCP server (`umbramux mcp`).

### Stage 4 (`v0.9` – `v0.9.8`): Hardening, Licensing Split & Release Polish
- Completed deep security, SSRF, path-traversal, and concurrency audits, alongside a 4-tier Control Console privilege lock and deterministic 3-tier redaction (`umbramux ai bundle --redact`).
- Finalized the open-source license split (**MPL-2.0** for `umbramux-ui`, `umbramux-core`, and `pkg/contract`; optional **GPL-3.0** for `umbramux-features`, with 100% standalone core operation when absent).
- Added Let's Encrypt `shortlived` IP certificates, anti-fingerprint decoy responses with Strict SNI, Appearance & Theme Studio (9 presets, custom gradients/wallpapers, SSH theme rescue), A+B sharded localization across 19 languages, dual-layer encrypted opt-in notices (`notices/`), dual-repository build/runtime slug decoupling (`AUTCP/Umbramux`), and complete visual documentation (`GUIDE` & `SHOWCASE`).

---

## 4. Closing the Loop at `v1.0.0`

Starting from a simple refusal to fill out repetitive server forms—and resisting the temptation to hide complexity behind fragile visual wrappers or embedded cloud AI—Umbramux reached its `v1.0.0` architecture through subtraction and strict boundaries:

- **Everyday operations stay minimal** through opinionated defaults and unified 443 routing.
- **Advanced operators retain full raw control** through the Escape Hatch and zero-dependency rescue CLI.
- **AI assistants operate safely** through deterministic schemas, scoped tokens, redacted diagnostic bundles, and local Stdio MCP.

From `v1.0.0` onward, all active technical development logs and minor-cycle archives are maintained transparently inside [`docs/dev-logs/`](dev-logs/README.md).
