# Umbramux (`v0.6.4` · `20261229`)

> **Bahasa**: [English](../../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · **Bahasa Indonesia** · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)
>
> **Catatan pemeliharaan**: Panduan ini disinkronkan pada versi `v0.6.4` (`20261229`). Sumber otoritatif utama adalah [`README.md`](../../README.md) berbahasa Inggris; terjemahan diperbarui secara berkala pada rilis besar (major).

**Umbramux** adalah platform modular yang dibangun sepenuhnya dengan pustaka standar Go (tanpa dependensi runtime pihak ketiga), memadukan router port L4 tingkat host, orkestrator proxy Docker, penyusun web stack, dan dek kontrol monokrom.

---

## 1. Arsitektur Tiga Blok (Three-Block Architecture)

| Komponen | Lokasi | Lisensi | Tanggung Jawab Utama |
|---|---|---|---|
| **`umbramux-ui`** | Root `/` (`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`) | **MPL-2.0** | Dek Web UI monokrom dua tema, konsol SSH interaktif 9 kategori (`um-ui`), alat pemulihan tanpa dependensi, CLI terpadu (`umbramux`), dan skrip instalasi satu baris (`install.sh`). |
| **`umbramux-core`** | `umbramux-core/` | **MPL-2.0** | Router port L4 host `umbramux-portd` (`direct`/`mux`/`raw`, penguncian domain 1-ke-1) dan daemon inti `umbramux-core`: 31 modul (**Standard 13 / Full 18**), Toko Aplikasi & pemindai keamanan statis CasaOS Compose, Linux sandbox kosong tanpa `sshd` dengan konsol PTY Go murni, pembangun proxy PassWall, pusat sertifikat TLS/ACME bersama, 2FA TOTP, manajemen Multi-VPS, serta mesin spesifikasi deklaratif `core/v1`. |
| **`umbramux-features`** | `umbramux-features/` | **GPL-3.0** *(Opsional)* | Perangkat pendamping opsional (penilai risiko RPRX 6 dimensi & penguatan, penyetelan TCP BBR, Config Doctor, Diagnostik VPS `[80]`). `umbramux-core` berjalan 100% mandiri tanpanya. |
| **`pkg/contract`** | `pkg/contract/` | **MPL-2.0** | Lapisan kontrak bersama: SemVer, verifikasi SHA-256 (`manifest.json`), protokol IPC, dan mesin multibahasa terisolasi 5 tingkat. |

---

## 2. Sistem Multibahasa Terisolasi Kesalahan 5 Tingkat

- **18 bahasa standar publik**: Bahasa `en-US` dan `zh-TW` tertanam langsung di biner, sementara 16 paket JSON eksternal (`locales/*.json`) dapat diunduh sesuai kebutuhan dari Web UI maupun CLI.
- **Pelindung anti-drift (`scope_versions` + `src_hash`)**: Memantau 18 cakupan `scope_versions` dan hash FNV-1a `src_hash` per kunci sumber — bila ada kunci usang atau tidak cocok, sistem otomatis jatuh kembali (fallback) secara aman tanpa merusak antarmuka.
- **Pustaka Bahasa Kustom Tingkat 2**: Mendukung hingga **99 paket bahasa kustom** berurutan A–Z, lengkap dengan ekspor templat referensi `custom.json` dan pemindaian ulang folder secara langsung.
- **Instalasi paket offline**: Lingkungan air-gapped dapat memasang seluruh paket bahasa melalui variabel lingkungan `UMBRAMUX_LOCALE_BUNDLE`.

---

## 3. Instalasi Satu Baris di Linux VPS

Jalankan sebagai `root` pada Ubuntu, Debian, CentOS, Rocky, atau Alpine Linux (memeriksa Docker Engine + Compose v2 dan checksum SHA-256 secara otomatis):

**Repositori Publik:**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Repositori Privat (dengan `GITHUB_TOKEN`):**
```bash
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN
```

**Instalasi Paket Bahasa Offline (`UMBRAMUX_LOCALE_BUNDLE`):**
```bash
UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz \
  bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

> Tambahkan `UMBRAMUX_INSTALL_FEATURES=0` jika ingin melewati instalasi komponen opsional `umbramux-features`.

---

## 4. Referensi Cepat CLI Inti & Indeks Dokumentasi Resmi (Inggris)

```bash
um-ui                        # Buka konsol SSH TUI interaktif 9 kategori
umbramux info                # Tampilkan kartu login ringkas Web UI (URL / User / 2FA)
umbramux version             # Lihat tabel versi & manifest v0.6.4 (20261229)
umbramux verify              # Verifikasi manifest.json dan hash SHA-256 ketiga blok
umbramux app ls              # Daftar kontainer, aplikasi & Linux sandbox tanpa sshd
umbramux site catalog        # Lihat katalog 31 modul & asisten suplemen kernel
umbramux port matrix         # Tampilkan matriks port L4 (direct/mux/raw) & aturan SNI
umbramux node kernels        # Daftar kernel proxy & pembangun PassWall
umbramux cert list           # Daftar sertifikat di penyimpanan TLS/ACME bersama
umbramux config export       # Ekspor spesifikasi deklaratif core/v1
umbramux diag score          # Evaluasi skor risiko RPRX (jika umbramux-features terpasang)
umbramux rescue              # Peta jalur berkas disk & panduan pemulihan manual
```

### Indeks Dokumentasi Resmi Bahasa Inggris
- **Panduan Utama & Ringkasan**: [`README.md`](../../README.md)
- **Peta Repositori & Modul**: [`REPO_MAP.md`](../../REPO_MAP.md)
- **Panduan Inti `umbramux-core`**: [`umbramux-core/README.md`](../../umbramux-core/README.md)
- **Manual Operasi & Pemeliharaan Produksi**: [`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- **Tata Kelola & Kebijakan Versi**: [`GOVERNANCE.md`](../../GOVERNANCE.md)
- **Riwayat Perubahan**: [`CHANGELOG.md`](../../CHANGELOG.md)
