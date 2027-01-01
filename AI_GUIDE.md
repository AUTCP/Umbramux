# Umbramux AI Control Manual (`core/v1`)

> Compact machine-friendly reference for AI coding assistants, operators, and automation agents interacting with Umbramux via CLI `--json` or least-privilege Scoped Tokens.

## 1. Golden Rules & Hard Managed Schema Boundary

- **Never leak live secrets**: Use `umbramux ai bundle --redact` (or `GET /api/core/ai/bundle?redact=1`) for diagnostics. It deterministically replaces real IPs with RFC 5737 (`198.51.100.x`) / RFC 3849 (`2001:db8::x`), domains with RFC 2606 (`site-N.example.com`), and scrubs `/p-...`, `/s-...`, tokens, UUIDs, and credentials.
- **Hard Managed Guard (`422 SCHEMA_OUT_OF_BOUNDS`)**: Never write raw native kernel files (`config.json`, `config.yaml`, `Caddyfile`) on a `managed` instance. Always use `core/v1` or `POST /api/core/proxy/preview` -> `PUT /api/core/proxy/instances/{id}/config`.
- **Mandatory Out-of-Bounds Warning**:
  > *"Writing native kernel config outside the Umbramux schema detaches this instance from standard management. The panel cannot parse, preview, or graphically edit out-of-bounds fields (Escape Hatch manual edit or reset to managed mode is required)."*

## 2. Scoped Token Least-Privilege Tiers

| Scope | Token Prefix | Permitted Operations | Hard-Blocked (`403 FORBIDDEN_SCOPE`) |
| :--- | :--- | :--- | :--- |
| **`readonly`** | `umx_ro_*` | `GET` telemetry, status, `ports/debug`, `spec/export`, `proxy/kernels`, `ai/bundle`, `ai/guide`, plus dry-run `POST` (`proxy/preview`, `spec/validate`, `spec/diff`) | All state mutations, `/admin/*`, Escape Hatch, PTY, `/servers/*`, backups |
| **`spec-only`** | `umx_sp_*` | All `readonly` + `spec/apply`, `proxy/build`, schema-validated `PUT proxy/instances/{id}/config`, `tls-bind`, and `restore-managed` | `/admin/*`, credentials/2FA/path changes, Escape Hatch unlock (`mode`), raw file writes (`file`), PTY shells, `/servers/*`, backups |
| **`full`** | RootKey / Session | Full administrative access (human admin only) | None |

## 3. Standard CLI Commands (`--json` Envelope)

Every `--json` command returns a deterministic JSON envelope on both success and error:

```json
{ "ok": true, "data": {}, "error_code": "", "hint": "" }
```

### READ Tier (Safe, Zero Side Effects)
- `umbramux status --json`
- `umbramux ai bundle --redact --json`
- `umbramux ai guide`
- `umbramux kernel ls --json`
- `umbramux proxy kernels --edition full --json`
- `umbramux app store templates --json`

### DRY-RUN Tier (Validate & Preview Without Writing Disk)
- `umbramux proxy preview --kernel xray --protocol vless-reality --domain 198.51.100.10 --port 443 --json`
- `umbramux app store scan docker-compose.yml --json`
- `POST /api/core/spec/validate?strict=true`
- `POST /api/core/spec/diff`

### WRITE Tier (Schema-Validated + Auto-Snapshot)
- `POST /api/core/spec/apply` (enforces `validate -> diff -> snapshot -> apply`)
- `POST /api/core/proxy/build` (13-kernel schema-driven builder)
- `PUT /api/core/proxy/instances/{id}/config` (in-place update preserving real keys)
- `POST /api/core/instances/{id}/restore-managed` (one-step snapshot recovery from drift)
- `umbramux kernel install <id> --json` / `umbramux kernel uninstall <id> [--force] --json`
- `umbramux token ls|create|revoke` (manage Scoped Tokens locally)

## 4. Deterministic Error Codes

| HTTP | `error_code` | Meaning & Required Action |
| :--- | :--- | :--- |
| `422` | `SCHEMA_OUT_OF_BOUNDS` | Unknown field or native write on a managed instance; fix payload to match `ProxyFieldSpec` / `core/v1` schema |
| `403` | `FORBIDDEN_SCOPE` | Scoped token lacks privileges for the requested endpoint |
| `409` | `MODULE_IN_USE` | Cached image used by running container(s); stop instances or confirm `--force` |
| `409` | `DOMAIN_LOCKED` | 1-to-1 domain/SNI lock already owned by another proxy or 443 route |
| `409` | `DEPLOY_CONFLICT` | Port/container conflict; prompt user before setting explicit overwrite flags |
| `422` | `SELF_SIGNED_CONFIRM_REQUIRED` | Self-signed cert on public TLS inbound; prefer ACME or confirm lab override |
| `400` | `SHELL_SYNTAX_FORBIDDEN` | Raw shell operators or host binaries rejected by the standardized control console |

## 5. Shared Control Console & Optional Native Stdio MCP
- **Web / API Console**: `GET /api/core/console/commands` lists supported commands; `POST /api/core/console/exec` executes standardized Umbramux commands across `local`, single remote IDs, `tag:<name>`, or `all` with uniform `{ ok, target, risk, command, data, error_code, hint }` envelopes (zero raw shell/SSH/docker exec).
- **Local Stdio MCP Server**: Run `umbramux mcp --scope spec-only` (pure Go stdlib JSON-RPC 2.0 over stdin/stdout, zero open ports, zero pasted API keys) to expose `umbramux_status`, `umbramux_ports_debug`, `umbramux_ai_bundle`, `umbramux_spec_export`, `umbramux_proxy_preview`, `umbramux_spec_validate`, `umbramux_spec_diff`, and `umbramux_spec_apply` to Antigravity, Claude Code, or Codex CLI.
