# Outer Port Manager, Multi-Level Domain Routing & Shared TLS Guide (`v0.9.7`)

Return to Core Overview: [`../README.md`](../README.md)

`umbramux-core` enforces a strict four-layer decoupled network architecture:

```text
Internet (443 / 80 / Custom Ports)
   │
   ▼
[1] Host-Native Go L4 Outer Router (umbramux-portd — outside Docker)
   ├── L4 SNI Raw Passthrough ──▶ [2A] Proxy Kernel Containers (Xray REALITY / VVT / Sing-box / HY2)
   │                                    └─ VVT decrypted HTTP fallback ──▶ umbramux-mid-nginx:80
   └── L4 SNI Forward         ──▶ [2B] Standalone Mid-Nginx (umbramux-mid-nginx, internal network only)
                                        ├─ Shared TLS Termination (Multi-Domain / SAN / Wildcard)
                                        └─ L7 Reverse Proxy ──▶ [3] WebStacks / Templates / 3rd-Party Apps / Sandboxes / Camouflage / panel.sock
```

This separation guarantees that **deleting any proxy instance, template, third-party app, sandbox, or web stack never disrupts remaining services**, and outer routing never mutates proxy kernel internal configuration files.

---

## 1. Three Physical Port Modes & Independent `default_action`

Each `(port, protocol)` policy selects exactly one physical operating mode:

| Mode | Name | Behavior | Best For |
|---|---|---|---|
| `direct` | Direct Passthrough | Outer router stays out of the data path; a single container binds the host port directly (zero forwarding overhead). | Dedicated single proxy (VVR, Hysteria 2, WireGuard) or standalone service port. |
| `mux` | Rule Multiplexer | `umbramux-portd` binds the host port and routes connections by L4 SNI, HTTP Host, ALPN, or source CIDR under 1-to-1 domain locks, sending unmatched traffic to `default_action`. | Co-hosting multiple proxies, HTTPS web stacks, App Store templates, and third-party apps on shared port 443. |
| `raw` | Expert Raw Override | Injects custom Nginx directives on the port using the `nginx-override` engine, validated with `nginx -t` prior to reload. | Advanced stream/http Nginx directives (custom rate limiting, specialized headers). |

> Legacy mode strings (`bypass`, `full_takeover`, `scoped_domain`, `custom_config`) in older `state.json` files are automatically normalized to `direct`, `mux`, and `raw` on load.

### Independent Unmatched Fallback (`default_action` + `default_target`)
In `mux` and `raw` modes, traffic matching no explicit rule is handled by `default_action`:
- `default_backend`: Raw passthrough to the instance ID or `host:port` specified in `default_target` (e.g. send unmatched 443 connections to Xray REALITY while routing specific domains to websites).
- `mid_nginx`: Forward to standalone `umbramux-mid-nginx` to serve static camouflage pages (TCP only).
- `external_site`: Forward raw bytes to an external `host:port`.
- `internal_http` / `panel_backend` / `unix_socket`: Forward to an internal HTTP service, panel backend, or Unix domain socket.
- `drop`: Silently close the connection without returning a banner.

---

## 2. 1-to-1 Domain Exclusivity & Wildcard Precedence

### 2.1 Exclusivity Invariant
Within a given `(port, protocol)`, each domain or overlapping wildcard scope may lock to **at most one backend target**. One-to-many and many-to-many overlaps are rejected at validation time.

### 2.2 Single-Label `*.` vs. Multi-Label `**.` Semantics
`umbramux-portd` strictly follows RFC 6125 single-label wildcard rules:
- `*.example.com` matches **one label only** (e.g. `a.example.com`) and does **not** swallow deeper subdomains (e.g. `api.v2.example.com`), allowing `*.example.com` and `*.v2.example.com` to coexist cleanly on port 443.
- `**.example.com` is an explicit **multi-level** wildcard supported only in L4 routing rules (forbidden in X.509 certificates and `mid-nginx` vhosts).

TCP rules are evaluated strictly from most specific to least specific (breaking ties by ascending `priority`):
1. Global IP deny rules (`drop` rules with no domain restriction always execute first).
2. Exact domain match (`api.v2.example.com`).
3. Deeper single-label wildcard (`*.v2.example.com`).
4. Shallower single-label wildcard (`*.example.com`).
5. Multi-level wildcard (`**.v2.example.com` -> `**.example.com`).
6. Domain-less catch-all rules (ordered by `priority`).
7. Unmatched fallback (`default_action`).

---

## 3. Conflict Debugger & One-Click Promotion

Running `umbramux port debug` (or `GET /ports/debug`) inspects **all modes (including `direct`)** for five conflict classes:
1. `bypass_multi_owner`: Multiple enabled containers attempt to bind the same host port under `direct` mode.
2. `host_port_collision`: A container still binds a host port managed by `mux` mode.
3. `domain_lock_duplicate`: Overlapping or duplicate domain locks exist on the same port.
4. `orphan_target`: A rule or `default_target` references a deleted instance.
5. `listener_bind_error` / `portd_unreachable`: `umbramux-portd` failed to bind a listener or local IPC is unreachable.

To resolve multi-owner `direct` collisions automatically:

```bash
umbramux port promote 443 tcp
```

Promotion pre-checks all owning containers (refusing manually `unlocked` or custom Compose stacks with an explicit explanation), reassigns them to internal `127.0.0.1:<loopback_port>`, creates 1-to-1 SNI rules from each node's actual SNI, and switches the port to `mux`.

---

## 4. Standalone `umbramux-mid-nginx` & Multi-Domain Sites

`umbramux-mid-nginx` attaches strictly to internal `umbramux-net` and `127.0.0.1` loopback and never binds public host 443 or 80:
- **Internal `:80` Fallback**: Serves decrypted HTTP fallback requests from VVT (`VLESS + Vision + TLS`) with static camouflage pages. Only when `panel_mode` is `port_443_sync` and a local VVT shares `panel_tls_domain` are `<panel_path>` and `<sub_path>` proxied internally to `panel.sock`.
- **Internal `:443` Multi-Domain HTTPS Vhosts**: Adding a `mid-nginx` route (for WebStacks, built-in App Store templates, multi-service CasaOS apps, or blank Linux sandboxes) automatically creates a matching 443/TCP SNI lock in `umbramux-portd`, resolves the matching certificate from the shared TLS store, and enables WebSocket/gRPC upgrades and SSE streaming (`proxy_buffering off`).

---

## 5. Shared TLS Certificate Store & SAN/Wildcard Resolution

All certificates are stored at `/opt/umbramux/certs/<domain>/{fullchain.pem, privkey.pem}` and mounted read-only into containers at `/etc/umbramux/certs`:

- **ACME Multi-SAN & Wildcard Issuance**:
  ```bash
  umbramux cert acme example.com --alt '*.example.com,*.v2.example.com' --challenge dns --dns dns_cf --env CF_Token=xxx
  ```
  Wildcard entries (`*`) require DNS-01 validation. Parsed `SANs` and `is_wildcard` metadata are recorded directly from the issued X.509 certificate.
- **Custom Domain or IP Certificate Upload**:
  ```bash
  umbramux cert upload 198.51.100.10 ./fullchain.pem ./privkey.pem
  ```
  Issuance and upload automatically re-render `mid-nginx`, reload all proxy instances matching any covered domain/SAN/wildcard, and refresh the panel's dynamic TLS loader.
- **Live Resolution Test**:
  ```bash
  umbramux cert resolve api.v2.example.com
  ```
  Resolution precedence: **CA exact match -> CA SAN exact match -> CA single-label wildcard match -> self-signed fallback**.
- **REALITY vs. TLS**: REALITY uses raw X25519 keys with no server X.509 certificate; VVT, Hysteria 2, TUIC, `mid-nginx`, and the Web panel can all share the same CA certificate cleanly.
