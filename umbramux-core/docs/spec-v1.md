# Declarative `core/v1` Configuration Spec & Transactional Apply Guide (`v1.0.0`)

Return to Core Overview: [`../README.md`](../README.md)

`umbramux-core` provides a declarative configuration engine (`schema_version: "core/v1"`) that captures host port policies, multi-domain sites, Kernel NAT hopping rules, panel exposure settings, split interface locales, and container workloads in a single version-controllable, secret-free JSON document.

---

## 1. Top-Level Document Structure

```json
{
  "schema_version": "core/v1",
  "cluster": {
    "role": "standalone",
    "node_id": "node-edge-01",
    "region": "Region-A",
    "master_endpoint": "",
    "labels": { "tier": "edge" }
  },
  "panel": {
    "mode": "random_high_port",
    "listen_addr": "0.0.0.0:20530",
    "tls_tier": "self_signed",
    "tls_domain": "",
    "panel_path": "/p-9f8e7d6c",
    "sub_path": "/s-1a2b3c4d",
    "decoy_mode": "html",
    "allowed_hosts": [],
    "edition": "standard",
    "language": "en",
    "ui_language": "en-US",
    "cli_language": "en-US"
  },
  "gateway": {
    "mode": "managed",
    "global_stream_snippet": "",
    "global_http_snippet": "",
    "raw_config": ""
  },
  "tls": {
    "auto_renew_days": 30,
    "bindings": [
      { "domain": "example.com", "alt_domains": ["*.example.com"], "provider": "acme", "auto_renew": true }
    ]
  },
  "ports": [],
  "domains": [],
  "port_hopping": [],
  "workloads": [],
  "identities": []
}
```

### Secret-Free Export Guarantee
`umbramux-core export` / `GET /spec/export` **never exports**:
- Administrator password hashes or plaintext
- Root API Key hashes or plaintext
- Subscription tokens (`sub_token`)
- TOTP secrets or recovery-code hashes
- TLS private key PEM contents or external probe API keys

Exported specs are safe to store in Git or replicate across servers.

---

## 2. Offline Validation (`check`) & Strict Mode (`--strict`)

Running `umbramux-core check -c <file> [--strict]` or `POST /spec/validate?strict=true` validates:
1. **Schema Version**: Must be `core/v1` (legacy alpha versions produce warnings, upgraded to errors under `--strict`).
2. **Cluster Role (`cluster.role`)**: Allowed values are `standalone`, `master`, `agent`; `agent` without `master_endpoint` produces a warning.
3. **Panel, Stealth Paths & Locales**: Validates `panel.mode`, `tls_tier`, `decoy_mode` (`html`/`404`), requires `panel_path != sub_path`, rejects Easter-egg code `aether`, and rejects path-traversal `custom:*` slugs.
4. **Port Policies & Injection Guards**:
   - `ports[].mode` accepts `direct`, `mux`, or `raw` (legacy aliases emit migration warnings).
   - `ports[].rules` enforces runtime injection rules (rejecting `;`, `{`, `}`, newlines, invalid CIDRs, and invalid `target_type`).
   - Enforces strict 1-to-1 domain exclusivity per `(port, protocol)`.
5. **Domains & TLS Bindings**: Rejects invalid hostnames and forbids `**.` in X.509 bindings or `mid-nginx` domains (`**.` is valid only in L4 routing rules).
6. **NAT Port Hopping**: Checks `1 <= start_port <= end_port <= 65535`, valid `target_port`, `tcp`/`udp` protocol, interface name characters, and range overlaps.
7. **Workloads & Quotas**: Verifies unique instance IDs, `quota_gb >= 0`, and `reset_day` in `1..28`.

> `tls.bindings` and `identities` act as declarative inventory metadata; actual certificate issuance runs via `/certs/acme` or `/certs/upload`, and identity creation runs via `/identities`.

---

## 3. Transactional Apply (`apply`) & Atomic Rollback (`rollback`)

### 3.1 Apply Flags

| CLI Flag / API Field | Behavior |
|---|---|
| `--dry-run` / `dry_run` | Validates and computes diff without creating snapshots or writing files. |
| `--strict` / `strict` | Treats warnings as fatal validation errors. |
| `--prune-ports` / `prune_ports` | Removes existing port policies not listed in the spec (pruned before additions to avoid lock conflicts). |
| `--prune-domains` / `prune_domains` | Removes existing `mid-nginx` domain routes not listed in the spec. |
| `--prune-hopping` / `prune_hopping` | Removes existing NAT hopping rules not listed in the spec. |
| `--reconcile-workloads` / `reconcile_workloads` | Provisions missing instances and reconciles tags, ports, and run states; cleans up newly created workspaces on failure. |
| `reload` (default `true`) | Syncs `umbramux-portd`, reloads `mid-nginx`, and applies Kernel NAT hopping rules after commit. |

### 3.2 Snapshots & Automatic Rollback
1. Prior to every non-`dry_run` apply, `config.json` and `state.json` are atomically snapshotted to `<dataDir>/spec-snapshots/<snapshot-id>.json` (up to 30 snapshots retained).
2. If any step fails mid-apply, `config.json`, `state.json`, newly created workloads, and `umbramux-portd` state are restored automatically.
3. Manual rollback to any historical snapshot:

```bash
umbramux-core --data-dir /opt/umbramux history
umbramux-core --data-dir /opt/umbramux rollback <snapshot-id>
```

### 3.3 `SIGHUP` Hot Reload (Linux / macOS)
When running `umbramux-core serve -c /path/to/core.json`, sending `SIGHUP` validates and transactionally applies changes while preserving unlisted resources. Invalid syntax is logged and rejected without interrupting active traffic. Changes to `panel.mode`, `listen_addr`, or `tls_tier` set `restart_required: true` in the response.

---

## 4. Node Roles (`standalone` / `master` / `agent`)

Set `cluster.role` via spec, CLI (`umbramux sys setting role`), or environment variables:

| Environment Variable | Spec Field | Description |
|---|---|---|
| `UMBRAMUX_ROLE` | `cluster.role` | `standalone` (default), `master`, or `agent` |
| `UMBRAMUX_NODE_ID` | `cluster.node_id` | Unique node identifier (auto-generated if blank) |
| `UMBRAMUX_REGION` | `cluster.region` | Region label (e.g. `Region-A`) |
| `UMBRAMUX_MASTER_ENDPOINT` | `cluster.master_endpoint` | Base URL of controller master (without stealth panel path) |

---

## 5. Zero-Fingerprint Standard Templates (`templates/standard/`)

Installed to `/opt/umbramux/templates/standard/` (pure English, zero brand strings or narrative comments):

- `core-spec-single-domain.json`: Single-domain 443 multiplexing baseline (`core/v1`)
- `core-spec-multi-domain.json`: Multi-domain and nested wildcard multiplexing spec (`core/v1`)
- `core-spec-full-v1.json`: Complete spec covering `cluster`, `panel`, `ports`, `domains`, `port_hopping`, and `workloads`
- `core-spec-agent-v1.json`: Managed `agent` node baseline with internal management binding
- `port-direct.json` / `port-mux-default.json` / `port-mux-whitelist.json` / `panel-stealth.json` / `decoy-index.html` / `service-compose.yml`: Single-module reference snippets
