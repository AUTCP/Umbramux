<div dir="rtl">

# Umbramux (`v0.6.4`)

> **زبان‌ها**: [English](../../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru-RU.md) · **فارسی** · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)
>
> **یادداشت نگهداری**: این راهنما با نسخه `v0.6.4` همگام‌سازی شده است. مرجع اصلی، رسمی و به‌روز پروژه فایل انگلیسی [`README.md`](../../README.md) است و ترجمه‌های چندزبانه در نسخه‌های اصلی (Major) به‌روزرسانی می‌شوند.

**Umbramux** یک پلتفرم ماژولار نوشته‌شده صرفاً با کتابخانه استاندارد Go (بدون وابستگی خارجی در زمان اجرا) است که مسیریاب پورت L4 بومی میزبان، هماهنگ‌کننده پروکسی و Docker، سازنده استک وب و پنل کنترل تک‌رنگ را در سه بخش مستقل گرد هم می‌آورد.

---

## ۱. معماری سه‌بخشی و چیدمان مخزن

| شناسه مؤلفه | مسیر مخزن | مسیر نصب VPS | مجوز | مسئولیت‌ها و باینری‌ها |
|---|---|---|---|---|
| **`umbramux-ui`** | ریشه `/` (`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`) | `/opt/umbramux/components/umbramux-ui` + `/opt/umbramux/bin/umbramux` | **MPL-2.0** | پنل Web UI تک‌رنگ با پشتیبانی دوپوسته و RTL، بسته‌های زبان بیرونی `locales/*.json` با محافظ ۵‌سطحی و `src_hash`، کنسول تعاملی ۹‌دسته SSH (`um-ui`)، ابزار بازیابی بدون وابستگی (`umbramux rescue`) و نصب‌کننده تک‌خطی (`install.sh`). |
| **`umbramux-core`** | `umbramux-core/` | `/opt/umbramux/components/umbramux-core` | **MPL-2.0** | مسیریاب پورت L4 بومی `umbramux-portd` (`direct`/`mux`/`raw`، قفل دامنه ۱‌به‌۱، عام `*.`/`**.`) و سرویس هسته `umbramux-core` (مدیریت Docker، ۳۱ ماژول [Standard 13 / Full 18]، تکمیل هسته و آینه ایمیج، فروشگاه `umbramux-app/v1` با اسکنر امنیتی CasaOS Compose، کنسول PTY خالص Go، سازنده پروکسی PassWall، ۵ قالب سریع، سندباکس لینوکس بدون `sshd`، `mid-nginx`، مرکز TLS/ACME، سهمیه ماهانه، مشخصات اعلانی `core/v1` و API). |
| **`umbramux-features`** | `umbramux-features/` | `/opt/umbramux/components/umbramux-features` | **GPL-3.0** | مجموعه ابزار کمکی اختیاری شامل ارزیابی افشای ۶‌بعدی RPRX و سخت‌سازی، تنظیم TCP BBR، پزشک پیکربندی Config Doctor و عیب‌یابی شبکه VPS `[80]`. سرویس `umbramux-core` بدون آن نیز ۱۰۰٪ مستقل کار می‌کند. |
| **قرارداد مشترک (`pkg/contract`)** | `pkg/contract/` | `/opt/umbramux/manifest.json` | **MPL-2.0** | نسخه‌بندی SemVer سه‌بخشی (`0.6.4`)، ساختار مسیر استاندارد، موتور زبان ۵‌سطحی با ایزوله‌سازی خطا، راستی‌آزمایی SHA-256، ارتباط Unix Socket IPC و بارگذار مؤلفه‌ها. |

---

## ۲. سامانه چندزبانه ۵‌سطحی با ایزوله‌سازی خطا (پشتیبانی کامل RTL)

- **ایزوله‌سازی خطای ۵‌سطحی (`5-Level Locale Guard`)**: هر کلید با هش FNV-1a (`src_hash`)، تطابق دقیق نگهدارنده‌های `%s`/`%d`/`{var}`/`$1` و جدول ۱۸‌تایی `scope_versions` پایش می‌شود تا در صورت ناسازگاری یک بسته خارجی یا سفارشی، تنها همان حوزه یا کلید به‌طور امن به `en-US` برگردد و پنل یا CLI هرگز مختل نشود.
- **طراحی RTL با جداسازی عناصر فنی LTR**: در زبان‌های راست‌به‌چپ (`fa-IR`، `ar-SA`)، جریان متن و چیدمان رابط کاربری به‌صورت کامل RTL رندر می‌شود در حالی که کدها، مسیرها، دستورهای خط فرمان، شناسه‌های Docker، دامنه‌ها، IPها، SNI، JSON و عبارت‌های پروتکل (`VLESS`، `REALITY`، `Hysteria 2`، `WireGuard`، `mid-nginx`، `core/v1`) در جهت LTR ایزوله باقی می‌مانند و در کنسول SSH خطوط باز بدون کادر بسته سمت راست نمایش داده می‌شوند.
- **کتابخانه زبان سفارشی سطح ۲ (`Custom Language Library [Level 2]`)**: می‌توانید از منوی `[20]` یا پنل وب قالب مرجع `en-US` را در `custom.json` تولید کنید و فایل‌های ترجمه دلخواه خود را در پوشه `custom/*.json` قرار دهید تا بدون دستکاری هسته و با محافظت کامل در زمان اجرا بارگذاری شوند.

---

## ۳. نصب تک‌خطی روی سرور لینوکس (Linux VPS)

این دستور را در نشست SSH کاربر `root` (روی Ubuntu، Debian، CentOS، Rocky یا Alpine) اجرا کنید:

</div>

```bash
# مخزن عمومی (Public Repository)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# مخزن خصوصی با توکن GitHub (GITHUB_TOKEN)
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN

# نصب آفلاین بسته‌های زبان برای سرورهای محدود یا بدون دسترسی خارجی
export UMBRAMUX_LOCALE_BUNDLE="/path/to/umbramux-locales-all.tar.gz"
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

<div dir="rtl">

متغیرهای پرکاربرد هنگام نصب:
- `UMBRAMUX_INSTALL_FEATURES=0`: حذف بسته اختیاری `umbramux-features` (نصب فقط `umbramux-ui` و `umbramux-core`).
- `UMBRAMUX_ROLE=standalone|master|agent` و `UMBRAMUX_MASTER_ENDPOINT=https://...`: پیش‌پیکربندی نقش Multi-VPS.
- `UMBRAMUX_SPEC_FILE=/path/to/core.json`: اعمال خودکار مشخصات اعلانی `core/v1` بلافاصله پس از نصب.
- `UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz`: استقرار آفلاین بسته‌های زبان خارجی.

---

## ۴. مرجع سریع CLI و فهرست مستندات رسمی انگلیسی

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

### فهرست مستندات رسمی (انگلیسی)
- مستند اصلی پروژه: [`README.md`](../../README.md)
- نقشه مخزن و ماژول‌ها: [`REPO_MAP.md`](../../REPO_MAP.md)
- راهنمای هسته و بسته‌ها: [`umbramux-core/README.md`](../../umbramux-core/README.md)
- دفترچه عملیات و نگهداری سرور: [`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- حاکمیت و نسخه‌بندی: [`GOVERNANCE.md`](../../GOVERNANCE.md)
- تاریخچه تغییرات نسخه‌ها: [`CHANGELOG.md`](../../CHANGELOG.md)

</div>
