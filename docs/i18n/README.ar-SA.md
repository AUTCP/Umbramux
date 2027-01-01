<div dir="rtl">

# Umbramux (`v0.6.4`)

> **اللغات**: [English](../../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · **العربية** · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)
>
> **ملاحظة الصيانة**: تمّت مزامنة هذا الدليل مع الإصدار `v0.6.4`. المرجع الرسمي والمعتمد والأحدث للمشروع هو ملف [`README.md`](../../README.md) بالإنجليزية، ويتم تحديث الترجمات عند الإصدارات الرئيسية (Major).

**Umbramux** منصة معيارية مبنية بالكامل على المكتبة القياسية للغة Go (بلا أي تبعيات خارجية وقت التشغيل)، تجمع موجه منافذ L4 أصلياً على المضيف، ومنسّق أنوية البروكسي وحاويات Docker، ومنشئ حزم الويب، ولوحة تحكم أحادية اللون ضمن ثلاث وحدات مستقلة.

---

## ١. البنية ثلاثية الوحدات وهيكل المستودع

| معرّف الوحدة | مسار المستودع | مسار التثبيت على VPS | الترخيص | الثنائيات والمسؤوليات |
|---|---|---|---|---|
| **`umbramux-ui`** | الجذر `/` (`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`) | `/opt/umbramux/components/umbramux-ui` + `/opt/umbramux/bin/umbramux` | **MPL-2.0** | لوحة Web UI أحادية اللون بثيم مزدوج ودعم RTL كامل، حزم لغات خارجية `locales/*.json` محمية بحارس خماسي المستويات و`src_hash`، وحدة تحكم SSH تفاعلية من ٩ فئات (`um-ui`)، أداة إنقاذ بلا تبعيات (`umbramux rescue`)، ومثبّت السطر الواحد (`install.sh`). |
| **`umbramux-core`** | `umbramux-core/` | `/opt/umbramux/components/umbramux-core` | **MPL-2.0** | موجه المنافذ الخارجي L4 الأصلي `umbramux-portd` (`direct`/`mux`/`raw`، قفل نطاق ١-إلى-١، نطاقات شاملة `*.`/`**.`) وخدمة النواة `umbramux-core` (تنظيم Docker، ٣١ وحدة [Standard 13 / Full 18]، استكمال النواة ومرآة الصور، متجر `umbramux-app/v1` مع فاحص أمان CasaOS Compose، طرفية PTY بلغة Go الخالصة، منشئ بروكسي PassWall، ٥ قوالب سريعة، بيئات Linux معزولة بلا `sshd`، `mid-nginx`، مركز شهادات TLS/ACME، حصص شهرية، مواصفات `core/v1` التصريحية وAPI). |
| **`umbramux-features`** | `umbramux-features/` | `/opt/umbramux/components/umbramux-features` | **GPL-3.0** | حزمة أدوات اختيارية (تقييم تعرض RPRX سداسي الأبعاد والتحصين، ضبط TCP BBR، فاحص Config Doctor، وتشخيصات شبكة VPS `[80]`). تعمل `umbramux-core` باستقلالية ١٠٠٪ بدونها. |
| **العقد المشترك (`pkg/contract`)** | `pkg/contract/` | `/opt/umbramux/manifest.json` | **MPL-2.0** | إصدار SemVer ثلاثي الأجزاء (`0.6.4`)، تخطيط المسارات المعياري، محرك لغات خماسي المستويات معزل للأعطال، التحقق بـ SHA-256، اتصال Unix Socket IPC ومحمّل الوحدات. |

---

## ٢. النظام متعدد اللغات المعزول للأعطال (٥ مستويات + دعم RTL)

- **حارس اللغة خماسي المستويات (`5-Level Locale Guard`)**: يخضع كل مفتاح ترجمة للتحقق عبر بصمة FNV-1a (`src_hash`)، ومطابقة حاملة المتغيرات `%s`/`%d`/`{var}`/`$1`، وجدول إصدارات النطاقات `scope_versions` (١٨ نطاقاً) بحيث يرتد أي مفتاح أو نطاق تالف أو قديم بأمان إلى `en-US` دون تعطيل الواجهة أو CLI.
- **دعم RTL مع عزل تقني LTR**: في اللغات من اليمين إلى اليسار (`ar-SA`، `fa-IR`) تُعرض القوائم والتدفق البصري باتجاه RTL كامل بينما تبقى المسارات وأوامر الطرفية وعناوين IP وSNI وملفات JSON ومصطلحات البروتوكولات (`VLESS`، `REALITY`، `Hysteria 2`، `WireGuard`، `mid-nginx`، `core/v1`) معزولة باتجاه LTR، وتعتمد قوائم SSH خطوطاً مفتوحة دون إطارات يمنى مغلقة لضمان وضوح العرض.
- **مكتبة اللغات المخصصة من المستوى الثاني (`Custom Language Library [Level 2]`)**: يمكنك من القائمة `[20]` أو إعدادات الويب توليد قالب المرجع `en-US` في `custom.json` أو إضافة ملفات ترجمة مخصصة في `custom/*.json` لإعادة تحميلها مباشرةً تحت حماية كاملة دون تعديل ملفات النظام.

---

## ٣. التثبيت السريع بسطر واحد (Linux VPS)

نفّذ الأمر التالي داخل جلسة SSH بصلاحية `root` على Ubuntu أو Debian أو CentOS أو Rocky أو Alpine Linux:

</div>

```bash
# المستودع العام (Public Repository)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# المستودع الخاص باستخدام رمز GitHub (GITHUB_TOKEN)
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN

# تثبيت حزم اللغات دون اتصال عبر UMBRAMUX_LOCALE_BUNDLE
export UMBRAMUX_LOCALE_BUNDLE="/path/to/umbramux-locales-all.tar.gz"
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

<div dir="rtl">

متغيرات البيئة الشائعة أثناء التثبيت:
- `UMBRAMUX_INSTALL_FEATURES=0`: تخطي الحزمة الاختيارية `umbramux-features` (تثبيت `umbramux-ui` و`umbramux-core` فقط).
- `UMBRAMUX_ROLE=standalone|master|agent` و`UMBRAMUX_MASTER_ENDPOINT=https://...`: تهيئة دور Multi-VPS مسبقاً.
- `UMBRAMUX_SPEC_FILE=/path/to/core.json`: تطبيق مواصفات `core/v1` التصريحية تلقائياً بعد التثبيت.
- `UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz`: تثبيت حزم اللغات الخارجية محلياً للخوادم المعزولة.

---

## ٤. مرجع CLI السريع وفهرس الوثائق الرسمية بالإنجليزية

</div>

```bash
um-ui                        # Open interactive 9-category SSH TUI console
umbramux info                # Print Web UI login card (URL / user / 2FA / RootKey mask)
umbramux version             # Show unified v0.6.4 component manifest table
umbramux verify              # Verify manifest.json and SHA-256 checksums of all 3 blocks
umbramux port matrix         # Inspect outer L4 port router v3 (direct / mux / raw)
umbramux node kernels        # List proxy kernels & PassWall builder targets
umbramux cert list           # Inspect shared TLS / ACME certificate store
umbramux config export       # Export declarative core/v1 specification
umbramux diag score          # Run RPRX 6-dimension exposure assessment
umbramux rescue              # Zero-dependency disk path map and manual recovery guide
```

<div dir="rtl">

### فهرس الوثائق الرسمية (الإنجليزية)
- الوثيقة الرئيسية للمشروع: [`README.md`](../../README.md)
- خريطة المستودع والوحدات: [`REPO_MAP.md`](../../REPO_MAP.md)
- دليل النواة والحزم: [`umbramux-core/README.md`](../../umbramux-core/README.md)
- دليل التشغيل والصيانة الإنتاجية: [`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- الحوكمة ونظام الإصدارات: [`GOVERNANCE.md`](../../GOVERNANCE.md)
- سجل التغييرات: [`CHANGELOG.md`](../../CHANGELOG.md)

</div>
