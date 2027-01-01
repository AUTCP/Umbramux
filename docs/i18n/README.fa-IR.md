<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

<div dir="rtl">

# Umbramux (`v1.0.0` · `20270101`)

> **مستندات اصلی**: [English (نصب سریع)](../../README.md) · [**English (راهنمای کامل)**](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**نمایشگر UI و SSH**](../SHOWCASE.md)  
> **صفحات چندزبانه**: [**简体中文**](README.zh-CN.md) · [**繁體中文**](README.zh-TW.md) · [Русский](README.ru-RU.md) · **فارسی** · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)  
> *توجه: راهنمای فنی کامل تنها به زبان‌های انگلیسی و چینی ساده‌شده ارائه می‌شود. این صفحه نسخه خلاصه بر اساس `README.md` است؛ برای مطالعه مستندات کامل به فارسی، از قابلیت ترجمه داخلی مرورگر در [`docs/GUIDE.md`](../GUIDE.md) استفاده کنید.*

> [!IMPORTANT]
> **پیش از نصب بخوانید — وضعیت توسعه و اطلاعیه‌ها:** Umbramux همچنان در حال تکامل فعال است. لطفاً پیش از نصب، [**اطلاعیه‌های رسمی (`notices/announcement.md`)**](../../notices/announcement.md) و [**وضعیت فعلی توسعه (`notices/dev-status.md`)**](../../notices/dev-status.md) را بررسی کنید تا از آخرین تغییرات و محدودیت‌های شناخته‌شده آگاه شوید.

**Umbramux** یک مسیریاب ماژولار پورت L4 در سطح میزبان، ارکستراتور چند‌هسته‌ای پروکسی، مرکز اپلیکیشن و محیط اجرا و پنل کنترل وب مونوکروم است — کاملاً ساخته‌شده با **کتابخانه استاندارد Go** (صفر وابستگی خارجی Go در زمان اجرا).

</div>

<p align="center">
  <a href="../SHOWCASE.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/overview-en-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="../assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI Overview" src="../assets/screenshots/overview-en-dark.jpg" width="100%">
    </picture>
  </a>
</p>

<div dir="rtl">

> *ترجیح می‌دهید مستقیم ظاهر نهایی را ببینید؟* [**گالری کامل Web UI و کنسول ۹ دسته‌ای SSH (EN)**](../SHOWCASE.md) · [**简体中文图览**](../SHOWCASE.zh-CN.md) · [**繁體中文圖覽**](../SHOWCASE.zh-TW.md)

## نصب سریع (Linux VPS)

در نشست SSH کاربر `root` روی Ubuntu، Debian، CentOS، Rocky یا Alpine Linux اجرا کنید. نصب‌کننده به‌طور خودکار Docker Engine + Compose v2 را بررسی، بسته‌های سازگار با معماری را دریافت (یا از سورس کامپایل)، SHA-256 را راستی‌آزمایی، `umbramux-portd` + `umbramux-core` را اجرا و کارت ورود را چاپ می‌کند.

**آخرین نسخه استاندارد (پیشنهادی — هر ۳ مؤلفه):**

</div>

```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

<div dir="rtl">

**نصب نسخه مشخص، انتخاب بسته یا حذف:**

</div>

```bash
# Install a pinned release tag (e.g. v1.0.0)
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Pure MPL-2.0 install (umbramux-ui + umbramux-core only, skip optional GPL-3.0 toolkit)
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Preselect installer & UI language (fa-IR)
UMBRAMUX_LANG=fa-IR bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Uninstall services (preserves /opt/umbramux configs, certs, and container data)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

<div dir="rtl">

**دستورهای روزمره:** `um-ui` (کنسول تعاملی SSH) · `umbramux info` (کارت ورود) · `umbramux verify` (بررسی SHA-256) · `umbramux rescue` (نجات اضطراری بدون وابستگی).

## معماری و مسیرهای کلیدی

Umbramux از سه بلوک مستقل تشکیل شده که از طریق `pkg/contract` روی Unix Socket IPC احراز هویت‌شده همکاری می‌کنند:

| بلوک | مسیر در مخزن | مجوز |
|---|---|---|
| **`umbramux-ui`** | ریشه `/` (`webui/`, `locales/`, `cli/`, `cmd/`) | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/` (`portd`, Docker, TLS, API) | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/` (BBR و عیب‌یابی اختیاری) | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/` (SemVer، IPC و الگوی i18n مشترک) | **MPL-2.0** |

**مسیرهای نصب در VPS**: `/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

## وابستگی‌های بالادستی و منابع هسته‌ها

خود Umbramux با **صفر وابستگی خارجی Go** کامپایل می‌شود و کانتینرهای متن‌باز را از طریق **Docker Engine + Compose v2**، **Linux systemd/OpenRC** و **ACME TLS** مدیریت می‌کند.

**هسته‌های پروکسی — نسخه Standard (۵ هسته اصلی):**
- **Xray-core** (`ghcr.io/xtls/xray-core`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- **Sing-box** (`ghcr.io/sagernet/sing-box`) — [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- **Hysteria 2** (`tobyxdd/hysteria`) — [github.com/apernet/hysteria](https://github.com/apernet/hysteria)
- **NaiveProxy** (`tinyserve/naiveproxy`) — [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)
- **WireGuard** (`lscr.io/linuxserver/wireguard`) — [wireguard.com](https://www.wireguard.com/)

**هسته‌های پروکسی و سازگار — افزونه‌های نسخه Full:**
- **Mihomo / Clash Meta** (`metacubex/mihomo`) — [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- **TUIC v5** (`itsusinn/tuic-server`) — [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic)
- **Shadowsocks-Rust** (`ghcr.io/shadowsocks/ssserver-rust`) — [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust)
- **OpenVPN Server** (`hwdsl2/openvpn-server`) — [openvpn.net](https://openvpn.net/)
- **V2Ray-core v4 / v5** (`v2fly/v2fly-core`) — [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core)
- **نسخه‌های قدیمی‌تر Xray-core** (`ghcr.io/xtls/xray-core:26.3.27`, `teddysun/xray:1.8.24`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)

**وب، محیط‌های اجرا، پایگاه داده و فروشگاه اپلیکیشن داخلی:**
- **Standard**: [Nginx](https://nginx.org/), [Caddy](https://caddyserver.com/), [Python](https://www.python.org/), [Go](https://go.dev/), [Node.js](https://nodejs.org/), [GNU Bash](https://www.gnu.org/software/bash/), [Redis](https://redis.io/) و قالب‌های [OpenSpeedTest](https://openspeedtest.com), [FileBrowser](https://filebrowser.org), [Uptime Kuma](https://uptime.kuma.pet), [vlmcsd](https://github.com/Wind4/vlmcsd), [Halo CMS](https://www.halo.run).
- **Full**: [HAProxy](https://www.haproxy.org/), [Apache HTTP Server](https://httpd.apache.org/), [GCC / C++](https://gcc.gnu.org/), [PHP](https://www.php.net/), [Rust](https://www.rust-lang.org/), [MySQL](https://www.mysql.com/), [MariaDB](https://mariadb.org/), [PostgreSQL](https://www.postgresql.org/), [WordPress](https://wordpress.org/), [Alpine Linux](https://www.alpinelinux.org/).

## حمایت مالی و تعهد متن‌باز

تمام پروژه‌های زیرمجموعه **Project AU** همیشه **رایگان و متن‌باز** خواهند ماند و هیچ نسخه پولی یا محدودیت پرداختی ندارند.

صادقانه بگوییم، نگهداری سرورهای تست و هزینه توکن‌های هوش مصنوعی برای یک توسعه‌دهنده مستقل هزینه واقعی دارد؛ با این حال مدیریت کانال حمایت مالی در حال حاضر دردسر بیشتری دارد، بنابراین **حداقل تا رسیدن این مخزن به ۱٬۰۰۰ ستاره هیچ کانال حمایت مالی باز نخواهد شد**.

اگر Umbramux برایتان مفید بود، لطفاً مستقیماً از پروژه‌های متن‌باز بالادستی بالا حمایت کنید — یا یک اشتراک خوب هوش مصنوعی برای خودتان تهیه کنید.

## مجوز

- **`umbramux-ui` (ریشه)، `umbramux-core/`، `pkg/contract/`**: مجوز [**MPL-2.0**](../../LICENSE) (سازگار با آثار ترکیبی GPL-3.0 طبق بند MPL-2.0 §3.3).
- **`umbramux-features/` و `umbramux-aio`**: مجوز [**GPL-3.0**](../../umbramux-features/LICENSE). بدون `umbramux-features`، هسته `umbramux-core` به‌صورت ۱۰۰٪ مستقل اجرا می‌شود.

## مستندات عمیق و مراجع پیشرفته

</div>

[English Full Guide](../GUIDE.md) · [简体中文完整技术指南](../GUIDE.zh-CN.md) · [UI & SSH Showcase](../SHOWCASE.md) · [Origin Story](../ORIGIN_STORY.md) · [Dev Logs](../dev-logs/README.md) · [Core Package Map](../../umbramux-core/README.md) · [Production Operations](../../umbramux-core/OPERATIONS.md) · [Ports & TLS](../../umbramux-core/docs/ports-and-tls.md) · [Security & IPC](../../umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [Repository Map](../../REPO_MAP.md) · [Governance](../../GOVERNANCE.md) · [Changelog](../../CHANGELOG.md)
