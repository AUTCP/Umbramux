# Umbramux (`v0.6.4` · `20261229`)

> **ภาษา**: [English](../../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · **ภาษาไทย** · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)
>
> **หมายเหตุการบำรุงรักษา**: เอกสารนี้ซิงก์ที่เวอร์ชัน `v0.6.4` (`20261229`) เอกสารอ้างอิงหลักอย่างเป็นทางการคือ [`README.md`](../../README.md) ภาษาอังกฤษ โดยเอกสารแปลภาษาจะได้รับการอัปเดตตามรอบการออกรุ่นใหญ่ (major release)

**Umbramux** เป็นแพลตฟอร์มแบบโมดูลาร์ที่พัฒนาด้วย Go standard library ล้วน (ไร้การพึ่งพาภายนอกขณะรันไทม์) รวมเราเตอร์พอร์ต L4 ระดับโฮสต์ ตัวจัดการพร็อกซี Docker ตัวจัดชุดเว็บสแต็ก และแผงควบคุมธีมขาวดำไว้ในระบบเดียว

---

## 1. สถาปัตยกรรมแบบ 3 บล็อก (Three-Block Architecture)

| ส่วนประกอบ | เส้นทาง | สัญญาอนุญาต | ความรับผิดชอบหลัก |
|---|---|---|---|
| **`umbramux-ui`** | ราก `/` (`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`) | **MPL-2.0** | แผง Web UI ขาวดำสองธีม, คอนโซล SSH โต้ตอบ 9 หมวดหมู่ (`um-ui`), เครื่องมือกู้คืนไร้ส่วนพึ่งพา, CLI รวมศูนย์ (`umbramux`) และสคริปต์ติดตั้งบรรทัดเดียว (`install.sh`) |
| **`umbramux-core`** | `umbramux-core/` | **MPL-2.0** | เราเตอร์พอร์ต L4 ระดับโฮสต์ `umbramux-portd` (`direct`/`mux`/`raw`, ล็อกโดเมน 1-ต่อ-1) และดีมอนหลัก `umbramux-core`: 31 โมดูล (**Standard 13 / Full 18**), คลังแอปและตัวสแกนความปลอดภัยสถิต CasaOS Compose, Linux sandbox เปล่าไร้ `sshd` พร้อมคอนโซล PTY ภาษา Go ล้วน, ตัวสร้างพร็อกซี PassWall, ศูนย์ใบรับรอง TLS/ACME ส่วนกลาง, 2FA TOTP, จัดการ Multi-VPS และข้อกำหนดเชิงประกาศ `core/v1` |
| **`umbramux-features`** | `umbramux-features/` | **GPL-3.0** *(ทางเลือก)* | ชุดเครื่องมือเสริม (ประเมินความเสี่ยง RPRX 6 มิติและเสริมความแกร่ง, ปรับแต่ง TCP BBR, Config Doctor, วินิจฉัย VPS `[80]`) โดย `umbramux-core` ทำงานอิสระได้ 100% แม้ไม่ติดตั้งบล็อกนี้ |
| **`pkg/contract`** | `pkg/contract/` | **MPL-2.0** | ชั้นสัญญาร่วม: เวอร์ชัน SemVer, ตรวจสอบ SHA-256 (`manifest.json`), การสื่อสาร IPC และเอนจินหลายภาษาแบบแยกความผิดพลาด 5 ระดับ |

---

## 2. ระบบหลายภาษาแบบแยกความผิดพลาด 5 ระดับ

- **รองรับ 18 ภาษามาตรฐานสาธารณะ**: มีภาษา `en-US` และ `zh-TW` ในตัว พร้อมชุดภาษา JSON ภายนอก (`locales/*.json`) อีก 16 ภาษาที่ดาวน์โหลดได้ตามต้องการจาก Web UI หรือ CLI
- **ระบบป้องกันข้อความคลาดเคลื่อน (`scope_versions` + `src_hash`)**: ตรวจสอบแยกตาม 18 ขอบเขต `scope_versions` ร่วมกับแฮช FNV-1a `src_hash` เพื่อคืนค่าภาษาสำรองเฉพาะคีย์ที่ล้าสมัยโดยไม่ทำให้หน้าจอเสียหาย
- **คลังภาษาแบบกำหนดเองระดับ 2**: รองรับชุดภาษาผู้ใช้สูงสุด **99 ชุด** (เรียงตาม A–Z) พร้อมดาวน์โหลดเทมเพลต `custom.json` และสแกนโฟลเดอร์ซ้ำได้ทันที
- **รองรับการติดตั้งแบบออฟไลน์**: นำเข้าชุดภาษาทั้งหมดสำหรับเครื่องที่ไม่มีอินเทอร์เน็ตผ่านตัวแปรสภาพแวดล้อม `UMBRAMUX_LOCALE_BUNDLE`

---

## 3. การติดตั้งบรรทัดเดียวบน Linux VPS

รันด้วยสิทธิ์ `root` บน Ubuntu, Debian, CentOS, Rocky หรือ Alpine Linux (ตรวจสอบ Docker Engine + Compose v2 และ SHA-256 โดยอัตโนมัติ):

**รีโพซิทอรีสาธารณะ (Public):**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**รีโพซิทอรีส่วนตัว (Private ด้วย `GITHUB_TOKEN`):**
```bash
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN
```

**ติดตั้งชุดภาษาแบบออฟไลน์ (`UMBRAMUX_LOCALE_BUNDLE`):**
```bash
UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz \
  bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

> สามารถตั้งค่า `UMBRAMUX_INSTALL_FEATURES=0` เพื่อข้ามการติดตั้งส่วนเสริม `umbramux-features` ได้

---

## 4. คู่มือคำสั่ง CLI ย่อและดัชนีเอกสารภาษาอังกฤษอย่างเป็นทางการ

```bash
um-ui                        # เปิดคอนโซล SSH โต้ตอบ 9 หมวดหมู่
umbramux info                # แสดงการ์ดเข้าสู่ระบบ Web UI แบบย่อ (URL / User / 2FA)
umbramux version             # แสดงตารางเวอร์ชันและ manifest v0.6.4 (20261229)
umbramux verify              # ตรวจสอบ manifest.json และแฮช SHA-256 ทั้ง 3 บล็อก
umbramux app ls              # แสดงรายการคอนเทนเนอร์ แอป และ Linux sandbox ไร้ sshd
umbramux site catalog        # ดูแคตตาล็อก 31 โมดูลและส่วนเสริมเคอร์เนล
umbramux port matrix         # ดูเมทริกซ์พอร์ต L4 (direct/mux/raw) และกฎ SNI
umbramux node kernels        # แสดงเคอร์เนลพร็อกซีและตัวสร้าง PassWall
umbramux cert list           # แสดงรายการใบรับรองในคลัง TLS/ACME ส่วนกลาง
umbramux config export       # ส่งออกข้อกำหนดเชิงประกาศ core/v1
umbramux diag score          # ประเมินคะแนนความเสี่ยง RPRX (เมื่อติดตั้ง umbramux-features)
umbramux rescue              # แผนผังเส้นทางไฟล์บนดิสก์และคู่มือกู้คืนด้วยตนเอง
```

### ดัชนีเอกสารภาษาอังกฤษอย่างเป็นทางการ
- **เอกสารหลักและคู่มือเริ่มต้น**: [`README.md`](../../README.md)
- **แผนผังรีโพซิทอรีและโมดูล**: [`REPO_MAP.md`](../../REPO_MAP.md)
- **คู่มือแกนหลัก `umbramux-core`**: [`umbramux-core/README.md`](../../umbramux-core/README.md)
- **คู่มือปฏิบัติการและการบำรุงรักษา**: [`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- **ธรรมาภิบาลและนโยบายเวอร์ชัน**: [`GOVERNANCE.md`](../../GOVERNANCE.md)
- **ประวัติการเปลี่ยนแปลง**: [`CHANGELOG.md`](../../CHANGELOG.md)
