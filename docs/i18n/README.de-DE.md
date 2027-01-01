<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

# Umbramux (`v1.0.0` · `20270101`)

> **Hauptdokumentation**: [English (Schnellinstallation)](../../README.md) · [**English (Vollständiges Handbuch)**](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**UI- & SSH-Showcase**](../SHOWCASE.md)  
> **Lokalisierte Übersichten**: [**简体中文**](README.zh-CN.md) · [**繁體中文**](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · **Deutsch** · [Français](README.fr-FR.md)  
> *Hinweis: Das vollständige technische Handbuch wird nur auf Englisch und vereinfachtem Chinesisch gepflegt. Diese Seite ist eine kompakte Übersicht auf Basis von `README.md`; nutzen Sie für die vollständige Dokumentation bitte die integrierte Browser-Übersetzung auf [`docs/GUIDE.md`](../GUIDE.md).*

> [!IMPORTANT]
> **Vor der Installation lesen — Entwicklungsstatus & Ankündigungen:** Umbramux befindet sich in aktiver Weiterentwicklung. Bitte prüfen Sie vor dem Deployment [**Offizielle Ankündigungen (`notices/announcement.md`)**](../../notices/announcement.md) und [**Aktueller Entwicklungsstatus (`notices/dev-status.md`)**](../../notices/dev-status.md) für aktuelle Hinweise und bekannte Einschränkungen.

**Umbramux** ist ein modularer Host-L4-Port-Router, Multi-Core-Proxy-Orchestrator, App- & Runtime-Center und eine monochrome Web-UI-Steuerkonsole — strikt auf der **Go-Standardbibliothek** aufgebaut (null externe Go-Laufzeitabhängigkeiten).

<p align="center">
  <a href="../SHOWCASE.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/overview-en-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="../assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI Overview" src="../assets/screenshots/overview-en-dark.jpg" width="100%">
    </picture>
  </a>
</p>

> *Lieber direkt das fertige Produkt sehen?* [**Vollständiges Web-UI- & 9-Kategorien-SSH-Showcase (EN)**](../SHOWCASE.md) · [**简体中文图览**](../SHOWCASE.zh-CN.md) · [**繁體中文圖覽**](../SHOWCASE.zh-TW.md)

## Schnellinstallation (Linux VPS)

In einer `root`-SSH-Sitzung unter Ubuntu, Debian, CentOS, Rocky oder Alpine Linux ausführen. Der Installer prüft Docker Engine + Compose v2, lädt passende Architektur-Archive (oder baut aus dem Quellcode), verifiziert SHA-256, startet `umbramux-portd` + `umbramux-core` und gibt die Login-Karte aus.

**Standard-Release (Empfohlen — alle 3 Komponenten):**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Bestimmte Version, Edition oder Deinstallation:**
```bash
# Bestimmten Release-Tag installieren (z. B. v1.0.0)
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Reine MPL-2.0-Installation (nur umbramux-ui + umbramux-core, ohne optionales GPL-3.0-Paket)
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Sprache vorwählen (z. B. de-DE)
UMBRAMUX_LANG=de-DE bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Dienste deinstallieren (behält Konfigurationen, Zertifikate und Containerdaten in /opt/umbramux)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

**Tägliche Kurzbefehle:** `um-ui` (interaktive SSH-Konsole) · `umbramux info` (Login-Karte) · `umbramux verify` (SHA-256-Prüfung) · `umbramux rescue` (Notfallrettung ohne Abhängigkeiten).

## Architektur & Kernpfade

Umbramux gliedert sich in drei unabhängige Blöcke, verbunden über `pkg/contract` via authentifiziertem Unix-Socket-IPC:

| Block | Repo-Pfad | Lizenz |
|---|---|---|
| **`umbramux-ui`** | Root `/` (`webui/`, `locales/`, `cli/`, `cmd/`) | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/` (`portd`, Docker, TLS, API) | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/` (optionales BBR & Diagnose) | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/` (SemVer, IPC, i18n-Schema) | **MPL-2.0** |

**VPS-Installationspfade**: `/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

## Upstream-Abhängigkeiten & Kernel-Quellen

Umbramux selbst kompiliert mit **null externen Go-Abhängigkeiten** und orchestriert Open-Source-Container über **Docker Engine + Compose v2**, **Linux systemd/OpenRC** und **ACME TLS**.

**Proxy-Kerne — Standard-Edition (5 Primärkerne):**
- **Xray-core** (`ghcr.io/xtls/xray-core`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- **Sing-box** (`ghcr.io/sagernet/sing-box`) — [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- **Hysteria 2** (`tobyxdd/hysteria`) — [github.com/apernet/hysteria](https://github.com/apernet/hysteria)
- **NaiveProxy** (`tinyserve/naiveproxy`) — [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)
- **WireGuard** (`lscr.io/linuxserver/wireguard`) — [wireguard.com](https://www.wireguard.com/)

**Proxy- & Legacy-Kerne — Full-Edition:**
- **Mihomo / Clash Meta** (`metacubex/mihomo`) — [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- **TUIC v5** (`itsusinn/tuic-server`) — [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic)
- **Shadowsocks-Rust** (`ghcr.io/shadowsocks/ssserver-rust`) — [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust)
- **OpenVPN Server** (`hwdsl2/openvpn-server`) — [openvpn.net](https://openvpn.net/)
- **V2Ray-core v4 / v5** (`v2fly/v2fly-core`) — [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core)
- **Xray-core Legacy** (`ghcr.io/xtls/xray-core:26.3.27`, `teddysun/xray:1.8.24`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)

**Web, Runtimes, Datenbanken & App Store:**
- **Standard**: [Nginx](https://nginx.org/), [Caddy](https://caddyserver.com/), [Python](https://www.python.org/), [Go](https://go.dev/), [Node.js](https://nodejs.org/), [GNU Bash](https://www.gnu.org/software/bash/), [Redis](https://redis.io/), sowie Vorlagen für [OpenSpeedTest](https://openspeedtest.com), [FileBrowser](https://filebrowser.org), [Uptime Kuma](https://uptime.kuma.pet), [vlmcsd](https://github.com/Wind4/vlmcsd) und [Halo CMS](https://www.halo.run).
- **Full**: [HAProxy](https://www.haproxy.org/), [Apache HTTP Server](https://httpd.apache.org/), [GCC / C++](https://gcc.gnu.org/), [PHP](https://www.php.net/), [Rust](https://www.rust-lang.org/), [MySQL](https://www.mysql.com/), [MariaDB](https://mariadb.org/), [PostgreSQL](https://www.postgresql.org/), [WordPress](https://wordpress.org/) und [Alpine Linux](https://www.alpinelinux.org/).

## Spenden & Open-Source-Versprechen

Alle Projekte von **Project AU** bleiben **kostenlos und Open Source**, ohne kostenpflichtige Stufen oder Paywalls.

Ganz offen gesagt kostet unabhängige Entwicklung reale Ressourcen (Testserver, AI-Token). Dennoch ist der Verwaltungsaufwand für Spenden derzeit unverhältnismäßig, daher **öffnen wir keine Spendenkanäle, bevor dieses Repository mindestens 1.000 Sterne erreicht**.

Wenn Ihnen Umbramux hilft, spenden Sie gerne direkt an die oben genannten Upstream-Open-Source-Projekte — oder gönnen Sie sich ein eigenes AI-Abonnement.

## Lizenz

- **`umbramux-ui` (Root), `umbramux-core/`, `pkg/contract/`**: [**MPL-2.0**](../../LICENSE) (kompatibel mit GPL-3.0 Larger Works gemäß MPL-2.0 §3.3).
- **`umbramux-features/` & `umbramux-aio`**: [**GPL-3.0**](../../umbramux-features/LICENSE). Ohne `umbramux-features` läuft `umbramux-core` zu 100 % eigenständig.

## Vertiefende Dokumentation & Referenzen

[English Full Guide](../GUIDE.md) · [简体中文完整技术指南](../GUIDE.zh-CN.md) · [UI & SSH Showcase](../SHOWCASE.md) · [Origin Story](../ORIGIN_STORY.md) · [Dev Logs](../dev-logs/README.md) · [Core Package Map](../../umbramux-core/README.md) · [Production Operations](../../umbramux-core/OPERATIONS.md) · [Ports & TLS](../../umbramux-core/docs/ports-and-tls.md) · [Security & IPC](../../umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [Repository Map](../../REPO_MAP.md) · [Governance](../../GOVERNANCE.md) · [Changelog](../../CHANGELOG.md)
