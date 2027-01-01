<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

# Umbramux (`v1.0.0` · `20270101`)

> **Documentación principal**: [English (Instalación rápida)](../../README.md) · [**English (Guía completa)**](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**Galería UI y SSH**](../SHOWCASE.md)  
> **Portadas localizadas**: [**简体中文**](README.zh-CN.md) · [**繁體中文**](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · **Español (LatAm)** · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)  
> *Nota: La guía técnica completa solo se mantiene en inglés y chino simplificado. Esta página es una portada simplificada basada en `README.md`; si necesitas la documentación completa en español, utiliza el traductor integrado de tu navegador en [`docs/GUIDE.md`](../GUIDE.md).*

> [!IMPORTANT]
> **Leer antes de instalar — Estado de desarrollo y anuncios:** Umbramux sigue evolucionando activamente. Revisa [**Anuncios oficiales (`notices/announcement.md`)**](../../notices/announcement.md) y [**Estado actual de desarrollo (`notices/dev-status.md`)**](../../notices/dev-status.md) antes de instalar para conocer el avance y limitaciones conocidas.

**Umbramux** es un enrutador modular de puertos L4 en el host, orquestador proxy multinúcleo, centro de aplicaciones y entornos de ejecución, y panel Web UI monocromático — construido estrictamente sobre la **biblioteca estándar de Go** (cero dependencias externas de Go en tiempo de ejecución).

<p align="center">
  <a href="../SHOWCASE.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/overview-en-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="../assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI Overview" src="../assets/screenshots/overview-en-dark.jpg" width="100%">
    </picture>
  </a>
</p>

> *¿Prefieres ver directamente el producto terminado?* [**Galería completa de Web UI y consola SSH de 9 categorías (EN)**](../SHOWCASE.md) · [**简体中文图览**](../SHOWCASE.zh-CN.md) · [**繁體中文圖覽**](../SHOWCASE.zh-TW.md)

## Instalación rápida (Linux VPS)

Ejecuta en una sesión SSH `root` en Ubuntu, Debian, CentOS, Rocky o Alpine Linux. El instalador verifica Docker Engine + Compose v2, descarga archivos por arquitectura (o compila desde código fuente), valida SHA-256, inicia `umbramux-portd` + `umbramux-core` y muestra la tarjeta de acceso.

**Última versión estándar (Recomendado — los 3 componentes):**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Instalar otra versión, edición o desinstalar:**
```bash
# Instalar una etiqueta específica (ej. v1.0.0)
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Instalación pura MPL-2.0 (solo umbramux-ui + umbramux-core, sin el paquete GPL-3.0 opcional)
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Preseleccionar idioma (ej. es-419)
UMBRAMUX_LANG=es-419 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Desinstalar servicios (conserva configuraciones, certificados y datos en /opt/umbramux)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

**Atajos diarios:** `um-ui` (consola SSH interactiva) · `umbramux info` (tarjeta de acceso) · `umbramux verify` (verificación SHA-256) · `umbramux rescue` (rescate sin dependencias).

## Arquitectura y rutas clave

Umbramux se divide en tres bloques independientes conectados por `pkg/contract` mediante IPC sobre Unix Socket autenticado:

| Bloque | Ruta en el repositorio | Licencia |
|---|---|---|
| **`umbramux-ui`** | Raíz `/` (`webui/`, `locales/`, `cli/`, `cmd/`) | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/` (`portd`, Docker, TLS, API) | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/` (BBR y diagnósticos opcionales) | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/` (SemVer, IPC y esquema i18n compartidos) | **MPL-2.0** |

**Estructura en VPS**: `/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

## Dependencias upstream y fuentes de núcleos

Umbramux compila con **cero dependencias externas de Go** y orquesta contenedores open source mediante **Docker Engine + Compose v2**, **Linux systemd/OpenRC** y **ACME TLS**.

**Núcleos proxy — Edición Standard (5 núcleos principales):**
- **Xray-core** (`ghcr.io/xtls/xray-core`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- **Sing-box** (`ghcr.io/sagernet/sing-box`) — [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- **Hysteria 2** (`tobyxdd/hysteria`) — [github.com/apernet/hysteria](https://github.com/apernet/hysteria)
- **NaiveProxy** (`tinyserve/naiveproxy`) — [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)
- **WireGuard** (`lscr.io/linuxserver/wireguard`) — [wireguard.com](https://www.wireguard.com/)

**Núcleos proxy y heredados — Edición Full:**
- **Mihomo / Clash Meta** (`metacubex/mihomo`) — [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- **TUIC v5** (`itsusinn/tuic-server`) — [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic)
- **Shadowsocks-Rust** (`ghcr.io/shadowsocks/ssserver-rust`) — [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust)
- **OpenVPN Server** (`hwdsl2/openvpn-server`) — [openvpn.net](https://openvpn.net/)
- **V2Ray-core v4 / v5** (`v2fly/v2fly-core`) — [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core)
- **Ramas heredadas Xray-core** (`ghcr.io/xtls/xray-core:26.3.27`, `teddysun/xray:1.8.24`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)

**Web, runtimes, bases de datos y App Store integrado:**
- **Standard**: [Nginx](https://nginx.org/), [Caddy](https://caddyserver.com/), [Python](https://www.python.org/), [Go](https://go.dev/), [Node.js](https://nodejs.org/), [GNU Bash](https://www.gnu.org/software/bash/), [Redis](https://redis.io/), además de plantillas de [OpenSpeedTest](https://openspeedtest.com), [FileBrowser](https://filebrowser.org), [Uptime Kuma](https://uptime.kuma.pet), [vlmcsd](https://github.com/Wind4/vlmcsd) y [Halo CMS](https://www.halo.run).
- **Full**: [HAProxy](https://www.haproxy.org/), [Apache HTTP Server](https://httpd.apache.org/), [GCC / C++](https://gcc.gnu.org/), [PHP](https://www.php.net/), [Rust](https://www.rust-lang.org/), [MySQL](https://www.mysql.com/), [MariaDB](https://mariadb.org/), [PostgreSQL](https://www.postgresql.org/), [WordPress](https://wordpress.org/) y [Alpine Linux](https://www.alpinelinux.org/).

## Donaciones y compromiso Open Source

Todos los proyectos de **Project AU** permanecerán **gratuitos y de código abierto**, sin planes de pago ni funciones bloqueadas.

Siendo honestos, mantener servidores de prueba y costos de tokens de IA requiere recursos reales para un desarrollador independiente. Aun así, gestionar donaciones ahora genera más fricción que beneficio, por lo que **no abriremos canales de donación hasta que este repositorio alcance al menos 1.000 estrellas**.

Si Umbramux te resulta útil, considera donar directamente a los proyectos open source upstream listados arriba — o regálate una buena suscripción de IA.

## Licencia

- **`umbramux-ui` (raíz), `umbramux-core/`, `pkg/contract/`**: [**MPL-2.0**](../../LICENSE) (compatible con Larger Works bajo GPL-3.0 según MPL-2.0 §3.3).
- **`umbramux-features/` y `umbramux-aio`**: [**GPL-3.0**](../../umbramux-features/LICENSE). Sin `umbramux-features`, `umbramux-core` funciona de manera 100 % independiente.

## Documentación avanzada y referencias

[English Full Guide](../GUIDE.md) · [简体中文完整技术指南](../GUIDE.zh-CN.md) · [UI & SSH Showcase](../SHOWCASE.md) · [Origin Story](../ORIGIN_STORY.md) · [Dev Logs](../dev-logs/README.md) · [Core Package Map](../../umbramux-core/README.md) · [Production Operations](../../umbramux-core/OPERATIONS.md) · [Ports & TLS](../../umbramux-core/docs/ports-and-tls.md) · [Security & IPC](../../umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [Repository Map](../../REPO_MAP.md) · [Governance](../../GOVERNANCE.md) · [Changelog](../../CHANGELOG.md)
