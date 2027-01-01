<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

# Umbramux (`v1.0.0` · `20270101`)

> **Ana Belgeler**: [English (Hızlı Kurulum)](../../README.md) · [**English (Tam Kılavuz)**](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**UI & SSH Vitrini**](../SHOWCASE.md)  
> **Yerelleştirilmiş Kapaklar**: [**简体中文**](README.zh-CN.md) · [**繁體中文**](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · **Türkçe** · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)  
> *Not: Tam Teknik Kılavuz yalnızca İngilizce ve Basitleştirilmiş Çince olarak sunulur. Bu sayfa `README.md` tabanlı özet kapaktır; tam teknik belgeleri Türkçe okumak için tarayıcınızın yerleşik sayfa çevirisiyle [`docs/GUIDE.md`](../GUIDE.md) sayfasını açın.*

> [!IMPORTANT]
> **Kurulumdan Önce Okuyun — Geliştirme Durumu ve Duyurular:** Umbramux aktif olarak geliştirilmektedir. Kurulumdan önce güncel notları ve bilinen sınırlamaları görmek için lütfen [**Resmi Duyurular (`notices/announcement.md`)**](../../notices/announcement.md) ve [**Güncel Geliştirme Durumu (`notices/dev-status.md`)**](../../notices/dev-status.md) dosyalarını inceleyin.

**Umbramux**, tamamen **Go standart kütüphanesi** üzerine kurulu (sıfır harici Go çalışma zamanı bağımlılığı) modüler bir ana makine L4 port yönlendiricisi, çok çekirdekli proxy orkestratörü, uygulama & çalışma zamanı merkezi ve monokrom Web UI kontrol panelidir.

<p align="center">
  <a href="../SHOWCASE.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/overview-en-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="../assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI Overview" src="../assets/screenshots/overview-en-dark.jpg" width="100%">
    </picture>
  </a>
</p>

> *Metinden canlandırmakta zorlanıyorsanız doğrudan bitmiş ürüne göz atın:* [**Tam Web UI ve 9 Kategorili SSH Konsol Vitrini (EN)**](../SHOWCASE.md) · [**简体中文图览**](../SHOWCASE.zh-CN.md) · [**繁體中文圖覽**](../SHOWCASE.zh-TW.md)

## Hızlı Kurulum (Linux VPS)

Ubuntu, Debian, CentOS, Rocky veya Alpine Linux üzerinde `root` SSH oturumunda çalıştırın. Kurulum betiği Docker Engine + Compose v2 doğrulamasını, mimariye uygun paket indirmeyi (veya kaynaktan derlemeyi), SHA-256 kontrolünü, `umbramux-portd` + `umbramux-core` başlatmayı ve giriş kartını otomatik halleder.

**Standart Son Sürüm (Önerilen — Tüm 3 Bileşen):**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Belirli Sürüm, Paket Seçimi veya Kaldırma:**
```bash
# Belirli bir sürüm etiketini kur (örn. v1.0.0)
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Saf MPL-2.0 kurulumu (yalnızca umbramux-ui + umbramux-core, isteğe bağlı GPL-3.0 hariç)
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Kurulum ve arayüz dilini önceden seç (örn. tr-TR)
UMBRAMUX_LANG=tr-TR bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Hizmetleri kaldır (/opt/umbramux içindeki ayar, sertifika ve konteyner verilerini korur)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

**Günlük Kısayollar:** `um-ui` (9 kategorili etkileşimli SSH konsolu) · `umbramux info` (giriş kartı) · `umbramux verify` (SHA-256 doğrulama) · `umbramux rescue` (bağımlılıksız kurtarma).

## Mimari ve Temel Yollar

Umbramux, kimlik doğrulamalı Unix Socket IPC üzerinden `pkg/contract` ile bağlanan üç bağımsız bloğa ayrılır:

| Blok | Depo Yolu | Lisans |
|---|---|---|
| **`umbramux-ui`** | Kök `/` (`webui/`, `locales/`, `cli/`, `cmd/`) | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/` (`portd`, Docker, TLS, API) | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/` (isteğe bağlı BBR & tanılama) | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/` (ortak SemVer, IPC, i18n şeması) | **MPL-2.0** |

**VPS Kurulum Düzeni**: `/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

## Yukarı Akış Bağımlılıkları ve Çekirdek Kaynakları

Umbramux **sıfır harici Go bağımlılığıyla** derlenir ve açık kaynaklı konteynerleri **Docker Engine + Compose v2**, **Linux systemd/OpenRC** ve **ACME TLS** üzerinden yönetir.

**Proxy Çekirdekleri — Standard Sürüm (5 Ana Çekirdek):**
- **Xray-core** (`ghcr.io/xtls/xray-core`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- **Sing-box** (`ghcr.io/sagernet/sing-box`) — [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- **Hysteria 2** (`tobyxdd/hysteria`) — [github.com/apernet/hysteria](https://github.com/apernet/hysteria)
- **NaiveProxy** (`tinyserve/naiveproxy`) — [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)
- **WireGuard** (`lscr.io/linuxserver/wireguard`) — [wireguard.com](https://www.wireguard.com/)

**Proxy ve Eski Çekirdekler — Full Sürüm Eklemeleri:**
- **Mihomo / Clash Meta** (`metacubex/mihomo`) — [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- **TUIC v5** (`itsusinn/tuic-server`) — [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic)
- **Shadowsocks-Rust** (`ghcr.io/shadowsocks/ssserver-rust`) — [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust)
- **OpenVPN Server** (`hwdsl2/openvpn-server`) — [openvpn.net](https://openvpn.net/)
- **V2Ray-core v4 / v5** (`v2fly/v2fly-core`) — [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core)
- **Xray-core Eski Sürümler** (`ghcr.io/xtls/xray-core:26.3.27`, `teddysun/xray:1.8.24`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)

**Web, Çalışma Zamanları, Veritabanları ve Yerleşik App Store:**
- **Standard**: [Nginx](https://nginx.org/), [Caddy](https://caddyserver.com/), [Python](https://www.python.org/), [Go](https://go.dev/), [Node.js](https://nodejs.org/), [GNU Bash](https://www.gnu.org/software/bash/), [Redis](https://redis.io/), ayrıca [OpenSpeedTest](https://openspeedtest.com), [FileBrowser](https://filebrowser.org), [Uptime Kuma](https://uptime.kuma.pet), [vlmcsd](https://github.com/Wind4/vlmcsd) ve [Halo CMS](https://www.halo.run) şablonları.
- **Full**: [HAProxy](https://www.haproxy.org/), [Apache HTTP Server](https://httpd.apache.org/), [GCC / C++](https://gcc.gnu.org/), [PHP](https://www.php.net/), [Rust](https://www.rust-lang.org/), [MySQL](https://www.mysql.com/), [MariaDB](https://mariadb.org/), [PostgreSQL](https://www.postgresql.org/), [WordPress](https://wordpress.org/) ve [Alpine Linux](https://www.alpinelinux.org/).

## Bağış ve Açık Kaynak Taahhüdü

**Project AU** altındaki her proje, ücretli katman veya ödeme duvarı olmadan **ücretsiz ve açık kaynaklı** kalacaktır.

Açık konuşmak gerekirse bağımsız bir geliştirici olarak test sunucuları ve yapay zeka token maliyetleri gerçek kaynak gerektiriyor. Yine de şu aşamada bağış yönetimi zahmetli olduğundan **bu depo en az 1.000 yıldıza ulaşana kadar herhangi bir bağış kanalı açmayacağız**.

Umbramux işinize yaradıysa lütfen yukarıdaki açık kaynak projelere doğrudan bağış yapın — ya da kendinize iyi bir yapay zeka aboneliği alın.

## Lisans

- **`umbramux-ui` (kök), `umbramux-core/`, `pkg/contract/`**: [**MPL-2.0**](../../LICENSE) (MPL-2.0 §3.3 uyarınca GPL-3.0 Larger Works ile uyumlu).
- **`umbramux-features/` ve `umbramux-aio`**: [**GPL-3.0**](../../umbramux-features/LICENSE). `umbramux-features` kurulu değilken `umbramux-core` %100 bağımsız çalışır.

## Derinlemesine Belgeler ve Referanslar

[English Full Guide](../GUIDE.md) · [简体中文完整技术指南](../GUIDE.zh-CN.md) · [UI & SSH Showcase](../SHOWCASE.md) · [Origin Story](../ORIGIN_STORY.md) · [Dev Logs](../dev-logs/README.md) · [Core Package Map](../../umbramux-core/README.md) · [Production Operations](../../umbramux-core/OPERATIONS.md) · [Ports & TLS](../../umbramux-core/docs/ports-and-tls.md) · [Security & IPC](../../umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [Repository Map](../../REPO_MAP.md) · [Governance](../../GOVERNANCE.md) · [Changelog](../../CHANGELOG.md)
