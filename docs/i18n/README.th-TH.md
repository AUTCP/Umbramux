<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

# Umbramux (`v1.0.0` · `20270101`)

> **เอกสารหลัก**: [English (ติดตั้งด่วน)](../../README.md) · [**English (คู่มือฉบับเต็ม)**](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**ตัวอย่างหน้าจอ UI & SSH**](../SHOWCASE.md)  
> **หน้าปกหลายภาษา**: [**简体中文**](README.zh-CN.md) · [**繁體中文**](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · **ภาษาไทย** · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)  
> *หมายเหตุ: คู่มือทางเทคนิคฉบับเต็มมีเฉพาะภาษาอังกฤษและภาษาจีนตัวย่อ หน้านี้เป็นฉบับย่ออ้างอิงจาก `README.md` หากต้องการอ่านคู่มือฉบับเต็มเป็นภาษาไทย โปรดใช้ฟีเจอร์แปลหน้าเว็บของเบราว์เซอร์ที่ [`docs/GUIDE.md`](../GUIDE.md)*

> [!IMPORTANT]
> **โปรดอ่านก่อนติดตั้ง — สถานะการพัฒนาและประกาศ:** Umbramux อยู่ระหว่างการพัฒนาอย่างต่อเนื่อง โปรดตรวจสอบ [**ประกาศอย่างเป็นทางการ (`notices/announcement.md`)**](../../notices/announcement.md) และ [**สถานะการพัฒนาปัจจุบัน (`notices/dev-status.md`)**](../../notices/dev-status.md) ก่อนติดตั้งเพื่อดูข้อจำกัดและข่าวสารล่าสุด

**Umbramux** คือเราเตอร์พอร์ต L4 ระดับโฮสต์แบบโมดูลาร์ ตัวจัดการพร็อกซีหลายเคอร์เนล ศูนย์รวมแอปและรันไทม์ พร้อมแผงควบคุม Web UI โทนขาวดำ — พัฒนาด้วย **Go Standard Library ล้วน** (ไม่มีการพึ่งพาไลบรารี Go ภายนอก)

<p align="center">
  <a href="../SHOWCASE.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/overview-en-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="../assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI Overview" src="../assets/screenshots/overview-en-dark.jpg" width="100%">
    </picture>
  </a>
</p>

> *อ่านตัวหนังสือแล้วยังนึกภาพไม่ออก? ดูหน้าตาจริงของระบบได้เลย:* [**ชมภาพรวม Web UI และคอนโซล SSH 9 หมวดหมู่ (EN)**](../SHOWCASE.md) · [**简体中文图览**](../SHOWCASE.zh-CN.md) · [**繁體中文圖覽**](../SHOWCASE.zh-TW.md)

## ติดตั้งด่วน (Linux VPS)

รันในเซสชัน SSH แบบ `root` บน Ubuntu, Debian, CentOS, Rocky หรือ Alpine Linux สคริปต์จะตรวจสอบ Docker Engine + Compose v2 ดาวน์โหลดแพ็กเกจให้ตรงสถาปัตยกรรม (หรือคอมไพล์จากซอร์ส) ตรวจ SHA-256 เริ่มทำงาน `umbramux-portd` + `umbramux-core` และแสดงการ์ดเข้าสู่ระบบ

**รุ่นมาตรฐานล่าสุด (แนะนำ — ครบทั้ง 3 คอมโพเนนต์):**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**ติดตั้งเวอร์ชันเฉพาะ เลือกชุดคอมโพเนนต์ หรือถอนการติดตั้ง:**
```bash
# ติดตั้งแท็กเวอร์ชันที่ระบุ (เช่น v1.0.0)
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# ติดตั้งเฉพาะ MPL-2.0 ล้วน (umbramux-ui + umbramux-core ไม่รวมชุด GPL-3.0 เสริม)
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# กำหนดภาษาตัวติดตั้งและหน้าจอล่วงหน้า (เช่น th-TH)
UMBRAMUX_LANG=th-TH bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# ถอนการติดตั้งบริการ (ยังคงเก็บไฟล์ตั้งค่า ใบรับรอง และข้อมูลคอนเทนเนอร์ใน /opt/umbramux)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

**คำสั่งลัดประจำวัน:** `um-ui` (คอนโซล SSH แบบโต้ตอบ) · `umbramux info` (การ์ดเข้าสู่ระบบ) · `umbramux verify` (ตรวจ SHA-256) · `umbramux rescue` (กู้คืนฉุกเฉินแบบไม่พึ่งพาภายนอก)

## สถาปัตยกรรมและพาธสำคัญ

Umbramux แบ่งเป็น 3 บล็อกอิสระ เชื่อมต่อกันผ่าน `pkg/contract` บน Unix Socket IPC ที่มีการยืนยันตัวตน:

| บล็อก | พาธในรีโพ | สัญญาอนุญาต |
|---|---|---|
| **`umbramux-ui`** | รูท `/` (`webui/`, `locales/`, `cli/`, `cmd/`) | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/` (`portd`, Docker, TLS, API) | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/` (BBR และการตรวจวินิจฉัยเสริม) | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/` (SemVer, IPC, สคีมา i18n ร่วม) | **MPL-2.0** |

**โครงสร้างบน VPS**: `/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

## ซอฟต์แวร์ต้นน้ำและแหล่งเคอร์เนล

ตัว Umbramux คอมไพล์โดย**ไม่มี Go dependency ภายนอก** และจัดการคอนเทนเนอร์โอเพนซอร์สผ่าน **Docker Engine + Compose v2**, **Linux systemd/OpenRC** และ **ACME TLS**

**เคอร์เนลพร็อกซี — รุ่น Standard (5 เคอร์เนลหลัก):**
- **Xray-core** (`ghcr.io/xtls/xray-core`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- **Sing-box** (`ghcr.io/sagernet/sing-box`) — [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- **Hysteria 2** (`tobyxdd/hysteria`) — [github.com/apernet/hysteria](https://github.com/apernet/hysteria)
- **NaiveProxy** (`tinyserve/naiveproxy`) — [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)
- **WireGuard** (`lscr.io/linuxserver/wireguard`) — [wireguard.com](https://www.wireguard.com/)

**เคอร์เนลพร็อกซีและรุ่นเดิม — รุ่น Full เพิ่มเติม:**
- **Mihomo / Clash Meta** (`metacubex/mihomo`) — [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- **TUIC v5** (`itsusinn/tuic-server`) — [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic)
- **Shadowsocks-Rust** (`ghcr.io/shadowsocks/ssserver-rust`) — [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust)
- **OpenVPN Server** (`hwdsl2/openvpn-server`) — [openvpn.net](https://openvpn.net/)
- **V2Ray-core v4 / v5** (`v2fly/v2fly-core`) — [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core)
- **Xray-core รุ่นเดิม** (`ghcr.io/xtls/xray-core:26.3.27`, `teddysun/xray:1.8.24`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)

**เว็บ รันไทม์ ฐานข้อมูล และ App Store ในตัว:**
- **Standard**: [Nginx](https://nginx.org/), [Caddy](https://caddyserver.com/), [Python](https://www.python.org/), [Go](https://go.dev/), [Node.js](https://nodejs.org/), [GNU Bash](https://www.gnu.org/software/bash/), [Redis](https://redis.io/), พร้อมเทมเพลต [OpenSpeedTest](https://openspeedtest.com), [FileBrowser](https://filebrowser.org), [Uptime Kuma](https://uptime.kuma.pet), [vlmcsd](https://github.com/Wind4/vlmcsd) และ [Halo CMS](https://www.halo.run)
- **Full**: [HAProxy](https://www.haproxy.org/), [Apache HTTP Server](https://httpd.apache.org/), [GCC / C++](https://gcc.gnu.org/), [PHP](https://www.php.net/), [Rust](https://www.rust-lang.org/), [MySQL](https://www.mysql.com/), [MariaDB](https://mariadb.org/), [PostgreSQL](https://www.postgresql.org/), [WordPress](https://wordpress.org/) และ [Alpine Linux](https://www.alpinelinux.org/)

## การบริจาคและคำมั่นสัญญาโอเพนซอร์ส

ทุกโปรเจกต์ภายใต้ **Project AU** จะยังคงเป็น **โอเพนซอร์สฟรี** ไม่มีแพ็กเกจเสียเงินหรือฟีเจอร์ล็อก

พูดตามตรง การดูแลเซิร์ฟเวอร์ทดสอบและค่าโทเคน AI มีต้นทุนจริงสำหรับนักพัฒนาอิสระ อย่างไรก็ตาม การเปิดรับบริจาคในตอนนี้ยุ่งยากเกินคุ้ม ดังนั้น **เราจะยังไม่เปิดช่องทางรับบริจาคใด ๆ จนกว่ารีโพนี้จะถึงอย่างน้อย 1,000 Stars**

หาก Umbramux ช่วยงานคุณได้ โปรดสนับสนุนโปรเจกต์โอเพนซอร์สต้นน้ำด้านบนโดยตรง — หรือสมัครบริการ AI ดี ๆ ให้ตัวเองสักตัว

## สัญญาอนุญาต

- **`umbramux-ui` (รูท), `umbramux-core/`, `pkg/contract/`**: [**MPL-2.0**](../../LICENSE) (เข้ากันได้กับ GPL-3.0 Larger Works ตาม MPL-2.0 §3.3)
- **`umbramux-features/` และ `umbramux-aio`**: [**GPL-3.0**](../../umbramux-features/LICENSE) หากไม่ติดตั้ง `umbramux-features` ตัว `umbramux-core` ยังคงทำงานอิสระได้ 100%

## เอกสารเจาะลึกและอ้างอิง

[English Full Guide](../GUIDE.md) · [简体中文完整技术指南](../GUIDE.zh-CN.md) · [UI & SSH Showcase](../SHOWCASE.md) · [Origin Story](../ORIGIN_STORY.md) · [Dev Logs](../dev-logs/README.md) · [Core Package Map](../../umbramux-core/README.md) · [Production Operations](../../umbramux-core/OPERATIONS.md) · [Ports & TLS](../../umbramux-core/docs/ports-and-tls.md) · [Security & IPC](../../umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [Repository Map](../../REPO_MAP.md) · [Governance](../../GOVERNANCE.md) · [Changelog](../../CHANGELOG.md)
