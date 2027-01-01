<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

# Umbramux (`v1.0.0` · `20270101`)

> **Dokumen Utama**: [English (Pemasangan Pantas)](../../README.md) · [**English (Panduan Penuh)**](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**Galeri UI & SSH**](../SHOWCASE.md)  
> **Halaman Pelbagai Bahasa**: [**简体中文**](README.zh-CN.md) · [**繁體中文**](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · **Bahasa Melayu** · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)  
> *Nota: Panduan Teknikal Penuh hanya disediakan dalam bahasa Inggeris dan Cina Ringkas. Halaman ini ialah ringkasan berdasarkan `README.md`; untuk membaca dokumentasi penuh dalam Bahasa Melayu, sila gunakan ciri terjemahan pelayar anda pada [`docs/GUIDE.md`](../GUIDE.md).*

> [!IMPORTANT]
> **Baca Sebelum Memasang — Status Pembangunan & Pengumuman:** Umbramux masih aktif dipertingkatkan. Sila semak [**Pengumuman Rasmi (`notices/announcement.md`)**](../../notices/announcement.md) dan [**Status Pembangunan Semasa (`notices/dev-status.md`)**](../../notices/dev-status.md) sebelum pemasangan untuk menyemak perkembangan serta had yang diketahui.

**Umbramux** ialah penghala port L4 hos modular, pengorkestra proksi berbilang teras, pusat aplikasi & masa jalan, serta papan pemuka Web UI monokrom — dibina sepenuhnya menggunakan **pustaka piawai Go** (sifar kebergantungan masa jalan Go pihak ketiga).

<p align="center">
  <a href="../SHOWCASE.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/overview-en-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="../assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI Overview" src="../assets/screenshots/overview-en-dark.jpg" width="100%">
    </picture>
  </a>
</p>

> *Lebih senang lihat terus hasil sebenar?* [**Galeri Penuh Web UI & Konsol SSH 9 Kategori (EN)**](../SHOWCASE.md) · [**简体中文图览**](../SHOWCASE.zh-CN.md) · [**繁體中文圖覽**](../SHOWCASE.zh-TW.md)

## Pemasangan Pantas (Linux VPS)

Jalankan dalam sesi SSH `root` pada Ubuntu, Debian, CentOS, Rocky atau Alpine Linux. Pemasang akan mengesahkan Docker Engine + Compose v2, memuat turun arkib mengikut seni bina (atau menyusun daripada sumber), mengesahkan SHA-256, memulakan `umbramux-portd` + `umbramux-core` dan memaparkan kad log masuk.

**Keluaran Piawai Terkini (Disyorkan — Semua 3 Komponen):**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Pasang Versi Tertentu, Edisi atau Nyahpasang:**
```bash
# Pasang tag keluaran tertentu (cth. v1.0.0)
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Pemasangan MPL-2.0 tulen (hanya umbramux-ui + umbramux-core, langkau pakej GPL-3.0 pilihan)
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Prapilih bahasa pemasang & UI (cth. ms-MY)
UMBRAMUX_LANG=ms-MY bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Nyahpasang perkhidmatan (mengekalkan konfigurasi, sijil dan data kontena di /opt/umbramux)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

**Pintasan Harian:** `um-ui` (konsol SSH interaktif) · `umbramux info` (kad log masuk) · `umbramux verify` (semakan SHA-256) · `umbramux rescue` (pemulihan tanpa kebergantungan).

## Seni Bina & Laluan Utama

Umbramux dibahagikan kepada tiga blok bebas yang dihubungkan oleh `pkg/contract` melalui Unix Socket IPC yang disahkan:

| Blok | Laluan Repositori | Lesen |
|---|---|---|
| **`umbramux-ui`** | Akar `/` (`webui/`, `locales/`, `cli/`, `cmd/`) | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/` (`portd`, Docker, TLS, API) | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/` (BBR & diagnostik pilihan) | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/` (SemVer, IPC, skema i18n dikongsi) | **MPL-2.0** |

**Susun Atur VPS**: `/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

## Kebergantungan Hulu & Sumber Kernel

Umbramux disusun dengan **sifar kebergantungan Go luaran** dan mengurus kontena sumber terbuka melalui **Docker Engine + Compose v2**, **Linux systemd/OpenRC** dan **ACME TLS**.

**Kernel Proksi — Edisi Standard (5 Teras Utama):**
- **Xray-core** (`ghcr.io/xtls/xray-core`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- **Sing-box** (`ghcr.io/sagernet/sing-box`) — [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- **Hysteria 2** (`tobyxdd/hysteria`) — [github.com/apernet/hysteria](https://github.com/apernet/hysteria)
- **NaiveProxy** (`tinyserve/naiveproxy`) — [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)
- **WireGuard** (`lscr.io/linuxserver/wireguard`) — [wireguard.com](https://www.wireguard.com/)

**Kernel Proksi & Legasi — Tambahan Edisi Full:**
- **Mihomo / Clash Meta** (`metacubex/mihomo`) — [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- **TUIC v5** (`itsusinn/tuic-server`) — [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic)
- **Shadowsocks-Rust** (`ghcr.io/shadowsocks/ssserver-rust`) — [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust)
- **OpenVPN Server** (`hwdsl2/openvpn-server`) — [openvpn.net](https://openvpn.net/)
- **V2Ray-core v4 / v5** (`v2fly/v2fly-core`) — [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core)
- **Cabang Legasi Xray-core** (`ghcr.io/xtls/xray-core:26.3.27`, `teddysun/xray:1.8.24`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)

**Web, Masa Jalan, Pangkalan Data & App Store Terbina Dalam:**
- **Standard**: [Nginx](https://nginx.org/), [Caddy](https://caddyserver.com/), [Python](https://www.python.org/), [Go](https://go.dev/), [Node.js](https://nodejs.org/), [GNU Bash](https://www.gnu.org/software/bash/), [Redis](https://redis.io/), serta templat [OpenSpeedTest](https://openspeedtest.com), [FileBrowser](https://filebrowser.org), [Uptime Kuma](https://uptime.kuma.pet), [vlmcsd](https://github.com/Wind4/vlmcsd) dan [Halo CMS](https://www.halo.run).
- **Full**: [HAProxy](https://www.haproxy.org/), [Apache HTTP Server](https://httpd.apache.org/), [GCC / C++](https://gcc.gnu.org/), [PHP](https://www.php.net/), [Rust](https://www.rust-lang.org/), [MySQL](https://www.mysql.com/), [MariaDB](https://mariadb.org/), [PostgreSQL](https://www.postgresql.org/), [WordPress](https://wordpress.org/) dan [Alpine Linux](https://www.alpinelinux.org/).

## Derma & Komitmen Sumber Terbuka

Setiap projek di bawah **Project AU** akan kekal **percuma dan sumber terbuka**, tanpa pelan berbayar atau sekatan bayaran.

Secara jujurnya, mengekalkan pelayan ujian dan kos token AI memerlukan sumber sebenar bagi pembangun bebas. Namun mengurus saluran derma buat masa ini lebih menyusahkan, jadi **kami tidak akan membuka sebarang saluran derma sekurang-kurangnya sehingga repositori ini mencapai 1,000 bintang**.

Jika Umbramux membantu anda, sila pertimbangkan untuk menderma terus kepada projek sumber terbuka hulu di atas — atau langgan perkhidmatan AI yang baik untuk diri sendiri.

## Lesen

- **`umbramux-ui` (akar), `umbramux-core/`, `pkg/contract/`**: [**MPL-2.0**](../../LICENSE) (serasi dengan GPL-3.0 Larger Works di bawah MPL-2.0 §3.3).
- **`umbramux-features/` & `umbramux-aio`**: [**GPL-3.0**](../../umbramux-features/LICENSE). Tanpa `umbramux-features`, `umbramux-core` tetap beroperasi 100% secara berasingan.

## Dokumentasi Lanjutan & Rujukan

[English Full Guide](../GUIDE.md) · [简体中文完整技术指南](../GUIDE.zh-CN.md) · [UI & SSH Showcase](../SHOWCASE.md) · [Origin Story](../ORIGIN_STORY.md) · [Dev Logs](../dev-logs/README.md) · [Core Package Map](../../umbramux-core/README.md) · [Production Operations](../../umbramux-core/OPERATIONS.md) · [Ports & TLS](../../umbramux-core/docs/ports-and-tls.md) · [Security & IPC](../../umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [Repository Map](../../REPO_MAP.md) · [Governance](../../GOVERNANCE.md) · [Changelog](../../CHANGELOG.md)
