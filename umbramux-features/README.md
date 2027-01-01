# `umbramux-features` — Optional Companion Toolkit

Optional companion component for [Umbramux](../README.md) providing 6-dimension exposure risk scoring & hardening (inspired by RPRX & the XTLS community), TCP BBR tuning, Config Doctor, and VPS Network Diagnostics (`[80]`).

## 1. Architecture & Isolation Boundary

- **Standalone Binary**: Built as `umbramux-features` (`./umbramux-features/cmd/umbramux-features`) and installed to `/opt/umbramux/components/umbramux-features/`.
- **Process-Isolated IPC**: `umbramux-core` and `umbramux-ui` (`um-ui` / `umbramux`) communicate with `umbramux-features` exclusively over authenticated child-process JSON-RPC (`--rpc`) or standalone CLI subcommands (`wall-check`, `local-probe`).
- **Optional Runtime**: `umbramux-core` and `umbramux-ui` operate 100% independently when `umbramux-features` is not installed.

## 2. Included Capabilities

- `security/`: 6-dimension exposure risk scorer & hardening (`EvaluateRPRX`, panel localhost/HTTPS hardening, CN/private outbound blocking, REALITY SNI prober), host environment scan, TCP BBR tuning, and Config Doctor (`DiagnoseConfig` / `RepairConfig`).
- `probe/`: IP quality & BGP evaluation (RDAP / RIPE / risk providers with 24h cache), streaming & AI unlock checks, Globalping / Check-Host external probes, Cloudflare / Ookla / iperf3 speedtests, NextTrace return route checks, and local direct `wall-check` / `local-probe` bridge.
- `router/`: Child-process JSON-RPC dispatcher (`HandleRPC`) and in-process router (`InProcessRouter`) implementing the `pkg/contract` & `umbramux-core/api.FeatureRouter` contract.

## 3. License (GPL-3.0)

- `umbramux-features/` is the **only GPL-3.0 component** in the Umbramux monorepo, licensed under the **GNU General Public License v3.0** ([`LICENSE`](LICENSE)).
- The rest of the repository (`umbramux-ui` root, `umbramux-core/`, and `pkg/contract/`) is licensed under **MPL-2.0** (without Exhibit B) and MUST NEVER import packages from `umbramux-features/` (enforced automatically by `TestZeroForbiddenImports`).
- Combined all-in-one builds (`cmd/umbramux-aio`) that statically link `umbramux-features/` are distributed under **GPL-3.0** per MPL-2.0 §3.3, accompanied by both `LICENSE` (GPL-3.0) and `LICENSE-umbramux.MPL-2.0`.
