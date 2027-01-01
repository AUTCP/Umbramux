<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

<div dir="rtl">

# Umbramux (`v1.0.0` · `20270101`)

> **المستندات الرئيسية**: [English (التثبيت السريع)](../../README.md) · [**English (الدليل الكامل)**](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**معرض الواجهة و SSH**](../SHOWCASE.md)  
> **الأغلفة متعددة اللغات**: [**简体中文**](README.zh-CN.md) · [**繁體中文**](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · **العربية** · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)  
> *ملاحظة: يتوفر الدليل التقني الكامل باللغتين الإنجليزية والصينية المبسطة فقط. هذه الصفحة نسخة مختصرة مبنية على `README.md`؛ لقراءة الدليل الكامل بالعربية، يُرجى استخدام ميزة الترجمة المدمجة في المتصفح لصفحة [`docs/GUIDE.md`](../GUIDE.md).*

> [!IMPORTANT]
> **اقرأ قبل التثبيت — حالة التطوير والإعلانات:** لا يزال Umbramux قيد التطوير المستمر. يُرجى مراجعة [**الإعلانات الرسمية (`notices/announcement.md`)**](../../notices/announcement.md) و [**حالة التطوير الحالية (`notices/dev-status.md`)**](../../notices/dev-status.md) قبل التثبيت للاطلاع على التحديثات والقيود المعروفة.

**Umbramux** هو موجّه منافذ L4 معياري على مستوى الخادم، ومنسّق بروكسي متعدد النوى، ومركز تطبيقات وبيئات تشغيل، ولوحة تحكم ويب أحادية اللون — مبني بالكامل على **المكتبة القياسية للغة Go** (صفر تبعيات Go خارجية في وقت التشغيل).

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

> *تفضل رؤية المنتج النهائي مباشرة؟* [**المعرض الكامل لواجهة الويب ووحدة تحكم SSH ذات 9 فئات (EN)**](../SHOWCASE.md) · [**简体中文图览**](../SHOWCASE.zh-CN.md) · [**繁體中文圖覽**](../SHOWCASE.zh-TW.md)

## التثبيت السريع (Linux VPS)

شغّل الأمر داخل جلسة SSH بصلاحية `root` على Ubuntu أو Debian أو CentOS أو Rocky أو Alpine Linux. يتحقق المثبّت تلقائيًا من Docker Engine + Compose v2، وينزّل الحزم المطابقة للمعمارية (أو يبنيها من المصدر)، ويتحقق من SHA-256، ويشغّل `umbramux-portd` + `umbramux-core` ويعرض بطاقة الدخول.

**أحدث إصدار قياسي (موصى به — جميع المكونات الثلاثة):**

</div>

```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

<div dir="rtl">

**تثبيت إصدار محدد، اختيار المكونات، أو إلغاء التثبيت:**

</div>

```bash
# Install a pinned release tag (e.g. v1.0.0)
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Pure MPL-2.0 install (umbramux-ui + umbramux-core only, skip optional GPL-3.0 toolkit)
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Preselect installer & UI language (ar-SA)
UMBRAMUX_LANG=ar-SA bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Uninstall services (preserves /opt/umbramux configs, certs, and container data)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

<div dir="rtl">

**اختصارات يومية:** `um-ui` (وحدة تحكم SSH تفاعلية) · `umbramux info` (بطاقة الدخول) · `umbramux verify` (التحقق من SHA-256) · `umbramux rescue` (إنقاذ طارئ دون تبعيات).

## البنية والمسارات الرئيسية

ينقسم Umbramux إلى ثلاث كتل مستقلة مرتبطة عبر `pkg/contract` فوق Unix Socket IPC موثّق:

| الكتلة | المسار في المستودع | الترخيص |
|---|---|---|
| **`umbramux-ui`** | الجذر `/` (`webui/`, `locales/`, `cli/`, `cmd/`) | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/` (`portd`, Docker, TLS, API) | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/` (BBR والتشخيص الاختياري) | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/` (SemVer و IPC ومخطط i18n المشترك) | **MPL-2.0** |

**مسارات التثبيت على VPS**: `/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

## التبعيات ومصادر النوى

يُبنى Umbramux نفسه **بصفر تبعيات Go خارجية**، وينسّق حاويات مفتوحة المصدر عبر **Docker Engine + Compose v2** و **Linux systemd/OpenRC** و **ACME TLS**.

**نوى البروكسي — الإصدار Standard (5 نوى أساسية):**
- **Xray-core** (`ghcr.io/xtls/xray-core`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- **Sing-box** (`ghcr.io/sagernet/sing-box`) — [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- **Hysteria 2** (`tobyxdd/hysteria`) — [github.com/apernet/hysteria](https://github.com/apernet/hysteria)
- **NaiveProxy** (`tinyserve/naiveproxy`) — [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)
- **WireGuard** (`lscr.io/linuxserver/wireguard`) — [wireguard.com](https://www.wireguard.com/)

**نوى البروكسي والتوافق — إضافات الإصدار Full:**
- **Mihomo / Clash Meta** (`metacubex/mihomo`) — [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- **TUIC v5** (`itsusinn/tuic-server`) — [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic)
- **Shadowsocks-Rust** (`ghcr.io/shadowsocks/ssserver-rust`) — [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust)
- **OpenVPN Server** (`hwdsl2/openvpn-server`) — [openvpn.net](https://openvpn.net/)
- **V2Ray-core v4 / v5** (`v2fly/v2fly-core`) — [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core)
- **فروع Xray-core السابقة** (`ghcr.io/xtls/xray-core:26.3.27`, `teddysun/xray:1.8.24`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)

**الويب وبيئات التشغيل وقواعد البيانات ومتجر التطبيقات المدمج:**
- **Standard**: [Nginx](https://nginx.org/), [Caddy](https://caddyserver.com/), [Python](https://www.python.org/), [Go](https://go.dev/), [Node.js](https://nodejs.org/), [GNU Bash](https://www.gnu.org/software/bash/), [Redis](https://redis.io/)، بالإضافة إلى قوالب [OpenSpeedTest](https://openspeedtest.com), [FileBrowser](https://filebrowser.org), [Uptime Kuma](https://uptime.kuma.pet), [vlmcsd](https://github.com/Wind4/vlmcsd), [Halo CMS](https://www.halo.run).
- **Full**: [HAProxy](https://www.haproxy.org/), [Apache HTTP Server](https://httpd.apache.org/), [GCC / C++](https://gcc.gnu.org/), [PHP](https://www.php.net/), [Rust](https://www.rust-lang.org/), [MySQL](https://www.mysql.com/), [MariaDB](https://mariadb.org/), [PostgreSQL](https://www.postgresql.org/), [WordPress](https://wordpress.org/), [Alpine Linux](https://www.alpinelinux.org/).

## التبرعات والالتزام بالمصدر المفتوح

ستبقى جميع مشاريع **Project AU** **مجانية ومفتوحة المصدر** دون خطط مدفوعة أو قيود دفع.

بكل صراحة، يتطلب الحفاظ على خوادم الاختبار وتكاليف رموز الذكاء الاصطناعي موارد حقيقية لمطور مستقل. ومع ذلك، فإن إدارة قنوات التبرع حاليًا مرهقة أكثر مما تستحق، لذا **لن نفتح أي قنوات تبرع قبل وصول هذا المستودع إلى 1,000 نجمة على الأقل**.

إذا وجدت Umbramux مفيدًا، يُرجى التبرع مباشرة لمشاريع المصدر المفتوح المذكورة أعلاه — أو اشترك لنفسك في خدمة ذكاء اصطناعي جيدة.

## الترخيص

- **`umbramux-ui` (الجذر)، `umbramux-core/`، `pkg/contract/`**: مرخّصة تحت [**MPL-2.0**](../../LICENSE) (متوافقة مع أعمال GPL-3.0 المدمجة وفق MPL-2.0 §3.3).
- **`umbramux-features/` و `umbramux-aio`**: مرخّصة تحت [**GPL-3.0**](../../umbramux-features/LICENSE). يعمل `umbramux-core` باستقلالية 100% عند عدم تثبيت `umbramux-features`.

## التوثيق المتعمق والمراجع المتقدمة

</div>

[English Full Guide](../GUIDE.md) · [简体中文完整技术指南](../GUIDE.zh-CN.md) · [UI & SSH Showcase](../SHOWCASE.md) · [Origin Story](../ORIGIN_STORY.md) · [Dev Logs](../dev-logs/README.md) · [Core Package Map](../../umbramux-core/README.md) · [Production Operations](../../umbramux-core/OPERATIONS.md) · [Ports & TLS](../../umbramux-core/docs/ports-and-tls.md) · [Security & IPC](../../umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [Repository Map](../../REPO_MAP.md) · [Governance](../../GOVERNANCE.md) · [Changelog](../../CHANGELOG.md)
