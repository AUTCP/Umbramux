<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

# Umbramux (`v1.0.0` · `20270101`)

> **Dokumen Utama**: [English (Instalasi Cepat)](../../README.md) · [**English (Panduan Lengkap)**](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**Galeri UI & SSH**](../SHOWCASE.md)  
> **Sampul Multibahasa**: [**简体中文**](README.zh-CN.md) · [**繁體中文**](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · **Bahasa Indonesia** · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)  
> *Catatan: Panduan Teknis Lengkap hanya tersedia dalam bahasa Inggris dan Mandarin Sederhana. Halaman ini adalah ringkasan berdasarkan `README.md`; untuk membaca panduan lengkap dalam Bahasa Indonesia, gunakan fitur terjemahan bawaan browser pada [`docs/GUIDE.md`](../GUIDE.md).*

> [!IMPORTANT]
> **Baca Sebelum Memasang — Status Pengembangan & Pengumuman:** Umbramux masih terus disempurnakan secara aktif. Harap periksa [**Pengumuman Resmi (`notices/announcement.md`)**](../../notices/announcement.md) dan [**Status Pengembangan Saat Ini (`notices/dev-status.md`)**](../../notices/dev-status.md) sebelum memasang untuk mengetahui pembaruan dan batasan yang ada.

**Umbramux** adalah router port L4 host modular, orkestrator proxy multi-inti, pusat aplikasi & runtime, serta panel kontrol Web UI monokrom — dibangun sepenuhnya menggunakan **pustaka standar Go** (nol dependensi runtime Go pihak ketiga).

<p align="center">
  <a href="../SHOWCASE.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/overview-en-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="../assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI Overview" src="../assets/screenshots/overview-en-dark.jpg" width="100%">
    </picture>
  </a>
</p>

> *Lebih mudah melihat langsung hasil jadinya?* [**Galeri Lengkap Web UI & Konsol SSH 9 Kategori (EN)**](../SHOWCASE.md) · [**简体中文图览**](../SHOWCASE.zh-CN.md) · [**繁體中文圖覽**](../SHOWCASE.zh-TW.md)

## Instalasi Cepat (Linux VPS)

Jalankan di sesi SSH `root` pada Ubuntu, Debian, CentOS, Rocky, atau Alpine Linux. Skrip akan memeriksa Docker Engine + Compose v2, mengunduh arsip sesuai arsitektur (atau kompilasi dari sumber), memverifikasi SHA-256, menjalankan `umbramux-portd` + `umbramux-core`, dan menampilkan kartu login.

**Rilis Terbaru Standar (Direkomendasikan — Semua 3 Komponen):**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Pasang Versi Tertentu, Edisi, atau Copot Pemasangan:**
```bash
# Pasang tag rilis tertentu (mis. v1.0.0)
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Instalasi MPL-2.0 murni (hanya umbramux-ui + umbramux-core, tanpa paket GPL-3.0 opsional)
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Pilih bahasa terlebih dahulu (mis. id-ID)
UMBRAMUX_LANG=id-ID bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Copot layanan (mempertahankan konfigurasi, sertifikat, dan data kontainer di /opt/umbramux)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

**Pintasan Harian:** `um-ui` (konsol SSH interaktif) · `umbramux info` (kartu login) · `umbramux verify` (verifikasi SHA-256) · `umbramux rescue` (pemulihan darurat tanpa dependensi).

## Arsitektur & Jalur Utama

Umbramux dibagi menjadi tiga blok independen yang dihubungkan oleh `pkg/contract` melalui Unix Socket IPC terautentikasi:

| Blok | Jalur Repositori | Lisensi |
|---|---|---|
| **`umbramux-ui`** | Root `/` (`webui/`, `locales/`, `cli/`, `cmd/`) | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/` (`portd`, Docker, TLS, API) | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/` (BBR & diagnostik opsional) | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/` (SemVer, IPC, skema i18n bersama) | **MPL-2.0** |

**Tata Letak VPS**: `/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

## Dependensi Upstream & Sumber Kernel

Umbramux dikompilasi dengan **nol dependensi Go eksternal** dan mengorkestrasi kontainer open source melalui **Docker Engine + Compose v2**, **Linux systemd/OpenRC**, dan **ACME TLS**.

**Kernel Proxy — Edisi Standard (5 Inti Utama):**
- **Xray-core** (`ghcr.io/xtls/xray-core`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- **Sing-box** (`ghcr.io/sagernet/sing-box`) — [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- **Hysteria 2** (`tobyxdd/hysteria`) — [github.com/apernet/hysteria](https://github.com/apernet/hysteria)
- **NaiveProxy** (`tinyserve/naiveproxy`) — [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)
- **WireGuard** (`lscr.io/linuxserver/wireguard`) — [wireguard.com](https://www.wireguard.com/)

**Kernel Proxy & Legacy — Tambahan Edisi Full:**
- **Mihomo / Clash Meta** (`metacubex/mihomo`) — [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- **TUIC v5** (`itsusinn/tuic-server`) — [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic)
- **Shadowsocks-Rust** (`ghcr.io/shadowsocks/ssserver-rust`) — [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust)
- **OpenVPN Server** (`hwdsl2/openvpn-server`) — [openvpn.net](https://openvpn.net/)
- **V2Ray-core v4 / v5** (`v2fly/v2fly-core`) — [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core)
- **Cabang Lama Xray-core** (`ghcr.io/xtls/xray-core:26.3.27`, `teddysun/xray:1.8.24`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)

**Web, Runtime, Basis Data & App Store Bawaan:**
- **Standard**: [Nginx](https://nginx.org/), [Caddy](https://caddyserver.com/), [Python](https://www.python.org/), [Go](https://go.dev/), [Node.js](https://nodejs.org/), [GNU Bash](https://www.gnu.org/software/bash/), [Redis](https://redis.io/), serta templat [OpenSpeedTest](https://openspeedtest.com), [FileBrowser](https://filebrowser.org), [Uptime Kuma](https://uptime.kuma.pet), [vlmcsd](https://github.com/Wind4/vlmcsd), dan [Halo CMS](https://www.halo.run).
- **Full**: [HAProxy](https://www.haproxy.org/), [Apache HTTP Server](https://httpd.apache.org/), [GCC / C++](https://gcc.gnu.org/), [PHP](https://www.php.net/), [Rust](https://www.rust-lang.org/), [MySQL](https://www.mysql.com/), [MariaDB](https://mariadb.org/), [PostgreSQL](https://www.postgresql.org/), [WordPress](https://wordpress.org/), dan [Alpine Linux](https://www.alpinelinux.org/).

## Donasi & Komitmen Open Source

Setiap proyek di bawah **Project AU** akan tetap **gratis dan sumber terbuka**, tanpa paket berbayar atau paywall.

Secara jujur, menjaga server uji dan biaya token AI memerlukan sumber daya nyata bagi pengembang independen. Namun mengelola donasi saat ini lebih merepotkan daripada manfaatnya, sehingga **kami tidak akan membuka saluran donasi setidaknya sampai repositori ini mencapai 1.000 bintang**.

Jika Umbramux membantu Anda, pertimbangkan untuk berdonasi langsung ke proyek open source upstream di atas — atau manjakan diri Anda dengan langganan AI.

## Lisensi

- **`umbramux-ui` (root), `umbramux-core/`, `pkg/contract/`**: [**MPL-2.0**](../../LICENSE) (kompatibel dengan GPL-3.0 Larger Works berdasarkan MPL-2.0 §3.3).
- **`umbramux-features/` & `umbramux-aio`**: [**GPL-3.0**](../../umbramux-features/LICENSE). Tanpa `umbramux-features`, `umbramux-core` tetap berjalan 100% mandiri.

## Dokumentasi Mendalam & Referensi

[English Full Guide](../GUIDE.md) · [简体中文完整技术指南](../GUIDE.zh-CN.md) · [UI & SSH Showcase](../SHOWCASE.md) · [Origin Story](../ORIGIN_STORY.md) · [Dev Logs](../dev-logs/README.md) · [Core Package Map](../../umbramux-core/README.md) · [Production Operations](../../umbramux-core/OPERATIONS.md) · [Ports & TLS](../../umbramux-core/docs/ports-and-tls.md) · [Security & IPC](../../umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [Repository Map](../../REPO_MAP.md) · [Governance](../../GOVERNANCE.md) · [Changelog](../../CHANGELOG.md)
