# `umbramux-core` — Production Operations & Maintenance Manual (`v1.0.0`)

Return to Core Overview: [`README.md`](README.md)

This manual covers day-2 deployment, routing maintenance, certificate rotation, container operations, external locale pack management, backup/restore, zero-dependency disaster recovery, and incident troubleshooting for `umbramux-core` and `umbramux-portd`.

---

## 1. Dual-Daemon Systemd Lifecycle

Production Linux hosts run two cooperating systemd services:

1. **`umbramux-portd.service`** — Starts first. Binds host ports configured in `mux` mode (e.g. `443/tcp`, `80/tcp`, `443/udp`) and opens `/opt/umbramux/run/portd.sock`.
2. **`umbramux-core.service`** — Starts after `docker.service` and `umbramux-portd.service` with `--no-embedded-router`, delegating all host-level L4 routing to `umbramux-portd` over IPC.

### Routine Service Operations

```bash
systemctl status umbramux-portd umbramux-core
journalctl -u umbramux-portd -f
journalctl -u umbramux-core -f
systemctl reload umbramux-core
systemctl restart umbramux-portd umbramux-core
umbramux portd status
umbramux portd sync
```

### Component Integrity Check

Verify `manifest.json` and SHA-256 hashes of all installed components (`umbramux-ui`, `umbramux-core`, `umbramux-features`):

```bash
umbramux verify
umbramux version
```

---

## 2. Four-Layer Port 443 Coexistence Topology

All external traffic on shared ports flows through four decoupled layers:

```text
Internet (TCP/UDP 443, TCP 80, Custom Ports)
   │
   ▼
[Layer 1] umbramux-portd (Host Go L4 Outer Router)
   ├── SNI -> instance  ──▶ [Layer 2A] Proxy Kernel Containers (Xray / Sing-box / HY2 / TUIC)
   │                                    └─ VVT HTTP fallback -> umbramux-mid-nginx:80
   └── SNI -> mid_nginx ──▶ [Layer 2B] Standalone umbramux-mid-nginx (umbramux-net only)
                                        ├─ Shared TLS Termination (ACME / SAN / Wildcard)
                                        └─ L7 Reverse Proxy -> [Layer 3] WebStacks / Templates / 3rd-Party Apps / Sandboxes / panel.sock
```

### Operational Invariants
- **1-to-1 Domain Exclusivity**: Within any `(port, protocol)`, each exact domain or wildcard scope maps to exactly one backend target.
- **Standalone `umbramux-mid-nginx` Protection**: Deleting a proxy container, template, third-party app, sandbox, or web stack never removes `umbramux-mid-nginx` while other L7 sites depend on it (`DELETE /instances/mid-nginx` returns HTTP `409 Conflict` unless `?force=true` is passed).
- **Zero Kernel Config Mutation on Promotion**: Running `umbramux port promote 443 tcp` moves direct-bound containers onto internal `127.0.0.1:<loopback_port>` bindings and installs L4 SNI rules without mutating proxy kernel JSON/YAML configs.

---

## 3. Workload Operations

### 3.1 Core Studio Multi-Core Proxy Builder & Quick Templates

```bash
umbramux node kernels
umbramux node kernels --all
umbramux node build --kernel xray --protocol vless-reality --network xhttp --port 443 --sni www.microsoft.com --start
umbramux node build --kernel naiveproxy --protocol naive-https --domain edge.example.com --port 443 --start
umbramux node deploy hy2-hop --domain edge.example.com --hop-start 20000 --hop-end 50000 --start
umbramux node deploy vvr --port 443 --sni www.microsoft.com --overwrite-port --start
umbramux node deploy vvr --port 443 --sni www.microsoft.com --overwrite-docker --overwrite-port --start
umbramux node list
umbramux node qr
```

### 3.2 App & Runtime Center, Kernel Supplement & Compose Audit

```bash
umbramux site catalog
umbramux site supplement --domain runtime
umbramux site supplement --domain runtime --pull mariadb,postgres
umbramux site supplement --domain proxy --upgrade-full
umbramux site preview --name portal --ingress nginx --runtimes python,golang --addons redis --domain app.example.com --bind-443
umbramux site build --name portal --ingress nginx --runtimes python,golang --addons redis --domain app.example.com --bind-443 --start
umbramux site list
umbramux site delete portal --purge
umbramux app templates
umbramux app scan ./docker-compose.yml
```

### 3.3 Blank Linux Sandboxes & Zero-`sshd` Shell

Blank sandboxes run minimal Debian, Ubuntu, or Alpine bases with persistent `./data:/workspace` and `./root:/root` mounts, zero exposed host ports, and zero `sshd`:

```bash
umbramux app sandboxes
umbramux app sandbox --name ops-box --distro debian --port 8080 --packages curl,ca-certificates,jq --start
umbramux app shell ops-box
```

### 3.4 Escape Hatch & Configuration Snapshots

Every managed container supports pre-edit diff snapshots and manual unlock mode:
- **Managed mode** (default): Umbramux owns compose/config rendering; edits require unlocking first.
- **Unlocked mode**: Manual edits via Web UI Escape Hatch or `umbramux raw` are preserved; every save captures a rollback snapshot in `state.json`.
- Always run config syntax validation (`POST /instances/<id>/validate` or Escape Hatch `Validate`) before restarting production kernels.

---

## 4. TLS Certificate Operations

All certificates live under `/opt/umbramux/certs/<domain>/{fullchain.pem,privkey.pem}` and mount read-only into containers at `/etc/umbramux/certs`:

```bash
umbramux cert acme example.com --alt '*.example.com' --challenge dns --dns dns_cf --env CF_Token=YOUR_TOKEN
umbramux cert upload 203.0.113.10 ./fullchain.pem ./privkey.pem
umbramux cert resolve api.v2.example.com
umbramux cert list
```

After issuance, upload, or renewal:
1. `umbramux-mid-nginx` is automatically re-rendered and reloaded if affected.
2. Proxy instances referencing any matching domain, SAN, or wildcard are automatically reloaded.
3. The panel's `DynamicCertLoader` picks up updated PEM files on the next TLS handshake by file `mtime` without restarting `umbramux-core`.

---

## 5. External Locale Packs & 5-Level Guard Operations

- **Built-In Fallback Packs**: `en-US`, `zh-CN`, and `zh-TW` are embedded in `um-ui` / `umbramux-aio` and stay available offline.
- **On-Demand Download**: Authenticated `POST /api/v1/languages/download` (`{"code":"ja-JP"}`) downloads verified JSON packs into `/opt/umbramux/locales/<code >.json` over the SSRF-guarded HTTP client (2 MiB limit, pre-write 5-level validation, atomic rename).
- **Offline Air-Gapped Pre-Install**: Pass `UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz` to `install.sh`, or extract `*.json` into `/opt/umbramux/locales/`.
- **Level-2 Custom Library**: `/opt/umbramux/locales/custom.json` serves as Slot `01` (`en-US` reference template); drop up to 98 custom `.json` packs (sorted A–Z) into `/opt/umbramux/locales/custom/`.
- **Recovery from Broken Custom Packs**: Run `umbramux sys setting lang en-US` over SSH or click **Reset to Default (en-US)** inside Web UI Settings -> Custom Language Library.

---

## 6. Identity Quotas & Monthly Traffic Accounting

Built-in proxy instances support per-user identities with independent credentials, expiry dates, and monthly data limits:
- Background traffic polling runs every 5 minutes (Xray Stats API first, container NetIO fallback).
- On each identity's configured `reset_day` (1–28), active counters archive to `history[]` and reset to zero.
- Identities exceeding `quota_gb` with `exceed_action: "disable"` are automatically removed from the kernel config until reset or raised.

---

## 7. Backup, Restore & Zero-Dependency Disaster Recovery

```bash
umbramux sys backup export /root/umbramux-backup-$(date +%Y%m%d).tar.gz
umbramux config export > core-spec.json
umbramux config history
umbramux config rollback <snapshot-id>
umbramux rescue
umbramux raw cheatsheet
umbramux raw edit config
umbramux raw edit state
```

---

## 8. Troubleshooting Playbook

| Symptom | Diagnostic Command | Resolution |
|---|---|---|
| Locked out of Web UI (`429 Too Many Requests`) | `umbramux info` | Run `umbramux sys setting unlock-login` over SSH (`run/core.sock`), or reset password via `umbramux sys setting password`. |
| Lost 2FA authenticator device & recovery codes | `umbramux sys setting 2fa status` | Run `umbramux sys setting 2fa disable` as SSH root; lockouts clear automatically on next login. |
| Port 443 bind failure or multi-owner conflict | `umbramux port debug` | Inspect reported conflicts; run `umbramux port promote 443 tcp` or `umbramux port apply --arbitrate --reload`. |
| `portd_unreachable` in port debug output | `systemctl status umbramux-portd` and `umbramux portd status` | Restart `umbramux-portd`; verify `/opt/umbramux/run/.ipc_secret` (`0600`) and `/opt/umbramux/run/portd.sock` ownership. |
| Locale pack shows tripped scope or drift-blocked keys | `GET /api/v1/languages` or Web UI `5-Level Locale Guard` | Download the matching release pack via `POST /api/v1/languages/download` or reset to `en-US` with `umbramux sys setting lang en-US`. |
| Container failed to boot after custom edit | `docker logs umbramux-<id>` | Open Escape Hatch -> Snapshots to roll back to the automatic pre-edit snapshot, or validate config before restart. |
| Forgot admin username, panel path, or Root API Key | `umbramux info` | View live panel URL, username, and 2FA status; rotate Root API Key once via `umbramux sys setting token` or reset path via `umbramux sys setting panel-path /p-new`. |
| Kernel NAT UDP port hopping not forwarding | `nft list table inet umbramux_port_hop` or `iptables -t nat -L UMBRAMUX_PORT_HOP -n` | Re-apply rules via `POST /ports/hopping/apply` or Tab 04 -> NAT Hopping -> Apply to Linux Kernel. |
