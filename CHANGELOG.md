# Changelog

Clean baseline release history for **Umbramux**, starting from **`v0.9.7`**.

---

## [v0.9.7] - 2027-01-01

### Baseline Release — Modular 3-Component Architecture, A+B Sharded Localization & Dual-Layer Encrypted Notices
- **Modular 3-Component Control Plane (`umbramux-ui`, `umbramux-core`, `umbramux-features`)**:
  - Pure Go 1.22 standard-library implementation with zero external `require` entries in `go.mod`, MPL-2.0 core/UI licensing, and optional GPL-3.0 `umbramux-features` companion pack.
  - Unified CLI launcher (`umbramux`), 9-section interactive SSH console (`um-ui`), zero-dependency rescue CLI (`umbramux rescue`), tiered Control Console (`readonly` / `standard` / `container_exec` / `host_root`), and optional local stdio MCP server (`umbramux mcp`).
  - Dual-mode multi-core proxy orchestration, L4/L7 port multiplexing (`umbramux-portd` + `umbramux-mid-nginx`), shared TLS/ACME certificate manager (including Let's Encrypt `shortlived` IP certs), anti-fingerprint decoy + Strict SNI, zero-sshd Docker Linux sandboxes with browser PTY, App Store Compose scanner, and multi-VPS fleet topology.
- **A+B Sharded Localization Architecture (`locales/src/`, `locales/README.md`, `scripts/i18n-patch/`)**:
  - Kept `locales/en-US.json` intact (`6.3 KB`, `Root Language`) while splitting all 18 non-English locale packs into `<= 30 KB` shards under `locales/src/<lang>/*.json` with lossless round-trip bundling (`i18n-patch -bundle-all`).
  - Built-in Track 1 (`en-US`, `zh-CN`, `zh-TW` — `Plugin Follow · Latest`) with deterministic `zh-TW -> zh-CN` derivation (`-sync-zh-cn`) and frozen Track 2 (`Stagnate · compatible`) protected by 5-level fault isolation (`scope_versions` + FNV-1a `src_hash`).
- **Dual-Layer Encrypted Notices & Anti-Ad Hardening (`notices/`, `umbramux-core/api/notices_*.go`, `cli/menu_notices.go`)**:
  - Opt-in official announcements (default OFF) with 3–4h randomized jitter, two-line bracket tag policy (`[mode:1~4]`, `[tier:general|security]`, optional version-conditional override), max-3 unread queue in `cache/announcement.vault` (`AES-256-GCM`), 32 KiB cap, strict `repo_slug` link allowlisting, and ANSI/control-character sanitization.
- **Multi-Repository & Clean Upgrade Baseline**:
  - Unified default public repository slug to `AUTCP/Umbramux` with build-time (`-ldflags`) and runtime (`UMBRAMUX_REPO` / `config.json`) override support across `install.sh`, `scripts/package.sh`, `scripts/build.ps1`, API endpoints, CLI, and Web UI.
