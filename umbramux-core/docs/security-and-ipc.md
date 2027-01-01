# Security Isolation, Stealth Paths, SSRF Guards & Local IPC Guide (`v1.0.0`)

Return to Core Overview: [`../README.md`](../README.md)

`umbramux-core` enforces strict credential isolation, low-fingerprint HTTP surfaces, outbound SSRF guards, Compose static permission auditing, and authenticated local Unix-socket IPC so compromise of a single token cannot escalate across panel administration, machine APIs, or remote VPS hosts.

---

## 1. Three-Way Credential Isolation

| Credential | Purpose | On-Disk Storage | Boundary & Rules |
|---|---|---|---|
| **Admin Username / Password + Session Cookie (`sid`)** | Human Web UI sign-in | Salted hash in `config.json` | Issued via `<panel_path>/api/auth/login` as a random 32-byte `HttpOnly; SameSite=Strict` cookie (`Secure` over HTTPS). Bound to active `panel_path` and `password_hash`; changing either invalidates all other sessions. |
| **Root API Key** | CLI automation & Multi-VPS forwarding (`X-Umbramux-Server`) | Salted SHA-256 hash (`api_key_hash`) + masked fingerprint (`api_key_mask`); **never stored in plaintext** | Accepted via `Authorization: Bearer <key>` only. Shown once on initial setup or explicit rotation. Rotating via Web UI requires confirming the current administrator password (returns `403` on mismatch). |
| **Subscription Token (`sub_token`)** | Client subscription feeds (`v2rayn`, `clash`, `sing-box`, `shadowrocket`) | Stored independently; rotatable without side effects | Restricted strictly to `GET`/`HEAD` on `<sub_path>/<sub_token>/<fmt>` for **local nodes only**; cannot trigger Multi-VPS proxying or access any admin API. |

---

## 2. Stealth Paths & Anti-Leak Controls

### 2.1 URL Layout
- **Panel Entry**: `/<panel_path>/` (randomly generated on install, e.g. `/p-a1b2c3d4`), with SPA routes `/<panel_path>/{dashboard,proxy,sites,ports,docker,settings}`, popup PTY console `/<panel_path>/console.html`, and four isolated API namespaces:
  - `/<panel_path>/api/auth/*` (login, 2FA verify, logout, session info)
  - `/<panel_path>/api/core/*` (instances, ports, certs, `mid-nginx`, nodes, templates, webstacks, App Store, sandboxes, PTY console, `core/v1` spec)
  - `/<panel_path>/api/features/*` (delegated to optional `umbramux-features`)
  - `/<panel_path>/api/admin/*` (panel config, languages & on-demand pack download, Multi-VPS registry, security policy, identities, backups, rescue)
- **Subscription Entry**: `/<sub_path>/<sub_token>/<format>` (e.g. `/s-9f8e7d6c/<token>/clash`), required to be distinct from `panel_path`.
- **Machine API**: `/api/v1/*` and `/sys/v1/*` require a valid Root API Key; unauthenticated requests receive a decoy `404` rather than leaking a `401 Unauthorized` fingerprint.
- **Health Endpoint**: `/healthz` returns minimal `{"status":"ok"}` with zero product, version, or easter-egg metadata.

### 2.2 Anti-Scan, SSRF & Hardening Rules
1. **Decoy Mode (`decoy_mode`)**:
   - `html` (default): `/` serves a zero-fingerprint static English page; unknown paths return `404`.
   - `404`: `/` and all unknown paths return plain `404`.
2. **Host Whitelist (`allowed_hosts`)**: When configured, only listed `Host` headers may reach panel routes (local non-TLS loopback calls without forwarding headers remain exempt); mismatched hosts receive `404`.
3. **Brute-Force Rate Limiting & Instant Unlock**: Tracks failed sign-ins by real source IP (`RemoteAddr` on direct HTTPS; reverse-proxy headers are trusted strictly over the `panel.sock` Unix bridge). Five consecutive failures trigger a 5-minute `429` lockout with `Retry-After` and bounded memory tracking. Modifying credentials via SSH automatically clears lockouts on reload, or run `umbramux sys setting unlock-login` over `run/core.sock`.
4. **Optional Two-Factor Authentication (RFC 6238 TOTP)**:
   - Implemented in pure Go stdlib (`umbramux-core/totp/`): 160-bit Base32 secret, HMAC-SHA1, 6-digit code, 30s period, ±1 step skew window, and replay prevention.
   - Two-stage Web login: `POST /<panel_path>/api/auth/login` returns a 3-minute `challenge_token` bound to `(IP, panel_path, password_hash)` without setting a cookie; `POST /<panel_path>/api/auth/verify-2fa` validates the 6-digit code or a single-use recovery code atomically before issuing `sid`.
   - Eight single-use recovery codes are stored only as salted SHA-256 hashes and are excluded from `core/v1` `spec.Export`.
   - Emergency SSH root disable: `umbramux sys setting 2fa disable`.
5. **Outbound SSRF & Third-Party App Store Gates**:
   - External catalog fetches, remote Compose URL fetches, and on-demand locale downloads (`POST /api/v1/languages/download`) enforce HTTPS-only URLs, DNS + redirect IP validation blocking loopback/private/link-local/metadata ranges (`appstore.ValidateSourceURL` + `appstore.NewSafeHTTPClient`), and strict 2 MiB response caps.
   - Third-party app sources cannot be enabled, fetched, or deployed until the disclaimer is explicitly accepted; `High`/`Critical` static Compose scan findings require explicit `ack_risks` (and `override_strict_scan` under Strict Mode), while `docker.sock` and `/opt/umbramux` environment injections are blocked.
6. **Security Response Headers**: Panel endpoints enforce `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `X-Robots-Tag: noindex, nofollow`, and strict `Content-Security-Policy`.
7. **Multi-VPS Forwarding Guardrails**: Requests carrying `X-Umbramux-Server` never forward `admin`, `admin/*`, `servers`, `servers/*`, `auth/*`, or `languages/*` routes to remote nodes (`backup/export` supports an explicit `?server=` target when invoked by an authenticated administrator).

---

## 3. Panel Exposure Modes & Dynamic TLS

| `panel_mode` | Effective Bind | TLS Behavior | Notes |
|---|---|---|---|
| `random_high_port` | `0.0.0.0:<port>` | Enforced HTTPS (ACME, IP cert, or brand-free ECDSA self-signed cert) | Recommended standalone remote access mode |
| `port_443_sync` | `127.0.0.1:<port>` + `run/panel.sock` | Shared HTTPS behind outer 443 / `mid-nginx` | Requires `panel_tls_domain` |
| `localhost_only` | `127.0.0.1:<port>` | External TLS disabled (SSH tunnel / loopback only) | Zero public panel port exposure |
| `headless_cli` | No TCP listener | Panel disabled | Proxies, schedulers, and `umbramux-portd` continue normally |

`DynamicCertLoader` watches PEM file `mtime` and reloads renewed or uploaded certificates on the next TLS handshake without restarting `umbramux-core` or performing network calls inside handshake callbacks.

---

## 4. Local Unix Socket IPC & Diagnostics

### 4.1 IPC Authentication
- `umbramux-portd` and `umbramux-core` share `<dataDir>/run/.ipc_secret` (`0600`, atomically created).
- Calls over `run/portd.sock` (`/healthz`, `/status`, `/sync`, `/reload`) and local CLI calls over `run/core.sock` authenticate via `Authorization: Bearer <.ipc_secret>`.
- If `umbramux-portd` starts slightly after `umbramux-core`, `umbramux-core` retries and attaches automatically in the background.

### 4.2 Troubleshooting Commands

```bash
systemctl status umbramux-portd umbramux-core
journalctl -u umbramux-portd -n 50 --no-pager
journalctl -u umbramux-core -n 50 --no-pager

umbramux-portd --data-dir /opt/umbramux status
umbramux-portd --data-dir /opt/umbramux sync

umbramux info
umbramux sys setting show
umbramux sys setting username [NewAdmin]
umbramux sys setting password [NewPass]
umbramux sys setting token
umbramux sys setting 2fa status|enable|disable|recovery
umbramux sys setting unlock-login
umbramux sys setting panel-path /p-new
```
