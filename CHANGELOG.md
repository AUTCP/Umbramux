# Changelog

Release history for **Umbramux**, starting from the clean **`v1.0.0`** baseline.

---

## [v1.0.0] - 2027-01-01

### Baseline Release — Modular 3-Component Platform, Deterministic Control Plane & Public Launch
- **Modular 3-Block Architecture (`umbramux-ui`, `umbramux-core`, `umbramux-features`)**:
  - Pure Go 1.22 standard-library implementation with zero external `require` entries in `go.mod`, MPL-2.0 core/UI licensing, and optional GPL-3.0 `umbramux-features` companion pack (`umbramux-core` runs 100% independently when absent).
  - Unified CLI launcher (`umbramux`), 9-category interactive SSH console (`um-ui`), zero-dependency rescue CLI (`umbramux rescue`), 4-tier Control Console (`readonly` / `standard` / `container_exec` / `host_root`), and optional local Stdio MCP server (`umbramux mcp`).
- **Core Studio, L4/L7 Multiplexing & Sandbox Isolation**:
  - Dual-mode multi-core proxy orchestration (5 modern primary cores + 8 on-demand legacy/standalone cores), host-native Go L4 outer port router (`umbramux-portd`) + `umbramux-mid-nginx`, shared TLS/ACME certificate manager (including Let's Encrypt `shortlived` IP certs), anti-fingerprint decoy + Strict SNI, zero-`sshd` Docker Linux sandboxes with pure Go browser PTY, App Store Compose static scanner, and multi-VPS fleet topology.
- **A+B Sharded Localization & Appearance Studio**:
  - Root `locales/en-US.json` + sharded non-English packs under `locales/src/<lang>/*.json` with lossless round-trip bundling, Track 1 built-in tri-language (`en-US`, `zh-CN`, `zh-TW`), frozen Track 2 packs protected by 5-level fault isolation (`scope_versions` + FNV-1a `src_hash`), and Appearance & Theme Studio (9 presets, custom gradients/wallpapers, SSH theme rescue).
- **Dual-Layer Encrypted Notices & Dual-Repository Source Decoupling**:
  - Opt-in official announcements (default OFF) with 3–4h jitter, AES-256-GCM local vault, strict `repo_slug` allowlisting, and build-time (`-ldflags`) + runtime (`UMBRAMUX_REPO` / `config.json`) repository decoupling defaulting to `AUTCP/Umbramux`.
- **Documentation & Visual Showcase**:
  - Quick-install cover (`README.md`), full technical guides (`docs/GUIDE.md`, `docs/GUIDE.zh-CN.md`), tri-language UI & SSH console showcase (`docs/SHOWCASE*.md`), and prominent pre-install notice links (`notices/announcement.md`, `notices/dev-status.md`).

---

> **Pre-1.0 Development History & Active Logs**: For a condensed summary of how Umbramux evolved from `v0.1` through `v0.9.8` into `v1.0.0`, see [**Origin Story & Pre-1.0 Evolution (`docs/ORIGIN_STORY.md`)**](docs/ORIGIN_STORY.md). Ongoing `v1.0.x` engineering logs are tracked in [`docs/dev-logs/v1.0/`](docs/dev-logs/v1.0/).
