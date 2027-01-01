# Umbramux (`v0.6.4` · `20261229`)

> **Sprachen**: [English](../../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · **Deutsch** · [Français](README.fr-FR.md)
>
> **Wartungshinweis**: Dieser Überblick entspricht Version `v0.6.4` (`20261229`). Die maßgebliche Referenz ist die englische [`README.md`](../../README.md); Übersetzungen werden bei Hauptversionen synchronisiert.

**Umbramux** ist eine modulare Plattform auf Basis der reinen Go-Standardbibliothek (null externe Laufzeitabhängigkeiten) für Host-L4-Port-Routing, Proxy-Orchestrierung, Web-Stack-Komposition und ein monochromes Kontrollpanel.

---

## 1. Drei-Block-Architektur

| Komponente | Repo-Pfad | Lizenz | Kernaufgaben |
|---|---|---|---|
| **`umbramux-ui`** | Wurzel `/` (`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`) | **MPL-2.0** | Monochromes Dual-Theme-Web-UI, ausgelagerte `locales/*.json` mit 5-stufiger Fehlerisolation, interaktive 9-Kategorien-SSH-Konsole (`um-ui`), einheitliche CLI (`umbramux`), abhängigkeitsfreie Rettung und Einzeilen-Installer (`install.sh`). |
| **`umbramux-core`** | `umbramux-core/` | **MPL-2.0** | Host-nativer Go-L4-Router `umbramux-portd` (`direct`/`mux`/`raw`, 1-zu-1-Domain-Sperren, NAT-Port-Hopping) und `umbramux-core`-Daemon: 31 Module (Standard 13 / Full 18), App-Store und statischer CasaOS-Sicherheitsscanner, Linux-Sandboxes ohne `sshd` mit reinem Go-PTY-Terminal, PassWall-Proxy-Baukasten (VLESS REALITY/Vision, Hysteria 2, WireGuard), gemeinsames TLS/ACME-Zentrum, TOTP-2FA, Multi-VPS und deklarative `core/v1`-Spezifikation. |
| **`umbramux-features`** | `umbramux-features/` | **GPL-3.0** | Optionales Zusatzpaket: 6-dimensionale RPRX-Risikobewertung & Härtung, TCP-BBR-Optimierung, Config Doctor und VPS-Diagnose `[80]`. `umbramux-core` läuft zu 100 % unabhängig davon. |

---

## 2. 5-stufiges fehlerisoliertes Mehrsprachigkeitssystem

- **18 öffentliche Standardsprachen**: `en-US` und `zh-TW` sind direkt integriert; die übrigen 16 Sprachen werden bei Bedarf als externe JSON-Pakete nachgeladen, ohne die Binärdateien aufzublähen.
- **Anti-Drift-Schutz**: 18 separate `scope_versions` und FNV-1a-`src_hash`-Prüfsummen erzwingen eine 5-stufige Fehlerisolation — veraltete oder fehlerhafte Einträge fallen sicher auf `en-US` zurück, ohne andere Bereiche zu beeinträchtigen.
- **Eigene Sprachbibliothek (Stufe 2)**: bis zu 99 lokale A–Z-Pakete (einschließlich `custom.json`) mit direktem Neuladen.
- **Offline-Bereitstellung**: für isolierte Server lassen sich externe Pakete offline per `UMBRAMUX_LOCALE_BUNDLE` einspielen.

---

## 3. Einzeilen-Installation (Linux VPS)

**Öffentliches Repository:**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Privates Repository (mit GitHub-PAT `Contents: Read`):**
```bash
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN
```

**Offline-Installation mit Sprachpaket-Archiv:**
```bash
export UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

---

## 4. CLI-Kurzreferenz & Offizielle Englische Dokumentation

```bash
um-ui                        # Interaktive 9-Kategorien-SSH-Konsole öffnen
umbramux info                # Kompakte Web-UI-Anmeldekarte anzeigen (URL / Benutzer / 2FA)
umbramux version             # Einheitliches Manifest v0.6.4 (20261229) anzeigen
umbramux verify              # manifest.json und SHA-256-Prüfsummen aller 3 Blöcke prüfen
umbramux port matrix         # Matrix externer Ports anzeigen (direct/mux/raw)
umbramux node build --kernel xray --protocol vless-reality --port 443 --start
umbramux cert list           # Gemeinsamen TLS/ACME-Zertifikatsspeicher auflisten
umbramux config export       # Deklarative core/v1-Spezifikation exportieren
umbramux rescue              # Dateipfad-Übersicht & abhängigkeitsfreie Rettung
```

- Hauptdokumentation (EN): [`README.md`](../../README.md)
- Repository- & Modulkarte: [`REPO_MAP.md`](../../REPO_MAP.md)
- Handbuch zu `umbramux-core`: [`umbramux-core/README.md`](../../umbramux-core/README.md)
- Produktions-Betriebshandbuch: [`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- Governance & Versionierung: [`GOVERNANCE.md`](../../GOVERNANCE.md)
- Versionshistorie: [`CHANGELOG.md`](../../CHANGELOG.md)
