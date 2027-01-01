# Umbramux (`v0.6.4` · `20261229`)

> **Idiomas**: [English](../../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · **Español (LatAm)** · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)
>
> **Aviso de mantenimiento**: esta guía está sincronizada con `v0.6.4` (`20261229`). La fuente oficial y definitiva es [`README.md`](../../README.md) en inglés; las traducciones se sincronizan en lanzamientos principales.

**Umbramux** es una plataforma modular construida estrictamente con la biblioteca estándar de Go (cero dependencias externas en tiempo de ejecución) que integra un enrutador de puertos L4 nativo, orquestador de proxies, compositor de pilas web y un panel de control monocromático.

---

## 1. Arquitectura de Tres Bloques

| Componente | Ruta en el repositorio | Licencia | Responsabilidades principales |
|---|---|---|---|
| **`umbramux-ui`** | Raíz `/` (`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`) | **MPL-2.0** | Panel Web UI monocromático con doble tema, sistema de idiomas `locales/*.json` con aislamiento de fallos en 5 niveles, consola SSH interactiva de 9 categorías (`um-ui`), CLI unificada (`umbramux`), rescate sin dependencias e instalador (`install.sh`). |
| **`umbramux-core`** | `umbramux-core/` | **MPL-2.0** | Enrutador externo L4 nativo en Go `umbramux-portd` (`direct`/`mux`/`raw`, bloqueos 1 a 1 de dominio, salto NAT) y servicio `umbramux-core`: 31 módulos (Standard 13 / Full 18), Tienda de Apps y escáner estático de seguridad CasaOS, sandboxes Linux sin `sshd` con consola PTY en Go puro, constructor PassWall (VLESS REALITY/Vision, Hysteria 2, WireGuard), centro TLS/ACME compartido, 2FA TOTP, Multi-VPS y especificación declarativa `core/v1`. |
| **`umbramux-features`** | `umbramux-features/` | **GPL-3.0** | Kit complementario opcional: puntuación de exposición RPRX en 6 dimensiones y endurecimiento, ajuste TCP BBR, Config Doctor y diagnóstico VPS `[80]`. `umbramux-core` funciona al 100% sin este componente. |

---

## 2. Sistema Multilingüe con Aislamiento de Fallos de 5 Niveles

- **18 idiomas estándar públicos**: `en-US` y `zh-TW` vienen integrados de fábrica; los otros 16 idiomas se descargan bajo demanda como paquetes JSON externos para mantener ligeros los binarios.
- **Protección contra desincronización**: 18 ámbitos `scope_versions` y verificación FNV-1a `src_hash` aplican aislamiento en 5 niveles; cualquier cadena desactualizada o inválida revierte de forma segura a `en-US` sin afectar el resto del panel.
- **Biblioteca de idiomas personalizados (Nivel 2)**: admite hasta 99 paquetes locales A–Z (incluido `custom.json`) con recarga en caliente.
- **Despliegue sin conexión**: para entornos aislados se puede precargar todo el conjunto mediante `UMBRAMUX_LOCALE_BUNDLE`.

---

## 3. Instalación en Una Línea (Linux VPS)

**Repositorio público:**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Repositorio privado (con GitHub PAT `Contents: Read`):**
```bash
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN
```

**Instalación sin conexión con paquetes de idioma:**
```bash
export UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

---

## 4. Referencia Rápida de CLI e Índice de Documentación Oficial (EN)

```bash
um-ui                        # Abrir la consola SSH interactiva de 9 categorías
umbramux info                # Mostrar tarjeta compacta de acceso Web UI (URL / usuario / 2FA)
umbramux version             # Ver manifiesto unificado v0.6.4 (20261229)
umbramux verify              # Verificar manifest.json y SHA-256 de los 3 bloques
umbramux port matrix         # Consultar matriz de puertos externos (direct/mux/raw)
umbramux node build --kernel xray --protocol vless-reality --port 443 --start
umbramux cert list           # Listar certificados TLS/ACME compartidos
umbramux config export       # Exportar especificación declarativa core/v1
umbramux rescue              # Mapa de rutas en disco y recuperación sin dependencias
```

- Documentación principal (EN): [`README.md`](../../README.md)
- Mapa del repositorio y módulos: [`REPO_MAP.md`](../../REPO_MAP.md)
- Guía del núcleo `umbramux-core`: [`umbramux-core/README.md`](../../umbramux-core/README.md)
- Manual de operaciones en producción: [`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- Gobernanza y versionado: [`GOVERNANCE.md`](../../GOVERNANCE.md)
- Historial de cambios: [`CHANGELOG.md`](../../CHANGELOG.md)
