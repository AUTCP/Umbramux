# Umbramux (`v0.6.4` · `20261229`)

> **Bahasa**: [English](../../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · **Bahasa Melayu** · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)
>
> **Nota penyelenggaraan**: Dokumen ini disegerakkan pada versi `v0.6.4` (`20261229`). Sumber rujukan berwibawa ialah [`README.md`](../../README.md) dalam bahasa Inggeris; panduan terjemahan dikemas kini semasa keluaran utama (major release).

**Umbramux** ialah platform modular yang dibina sepenuhnya menggunakan pustaka piawai Go (tanpa kebergantungan runtime pihak ketiga), menggabungkan penghala port L4 peringkat hos, pengorkestra proksi Docker, penyusun web stack dan dek kawalan monokrom.

---

## 1. Seni Bina Tiga Blok (Three-Block Architecture)

| Komponen | Laluan | Lesen | Tanggungjawab Utama |
|---|---|---|---|
| **`umbramux-ui`** | Akar `/` (`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`) | **MPL-2.0** | Dek Web UI monokrom dwi-tema, konsol SSH interaktif 9 kategori (`um-ui`), alat pemulihan tanpa kebergantungan, CLI bersepadu (`umbramux`) dan skrip pemasangan satu baris (`install.sh`). |
| **`umbramux-core`** | `umbramux-core/` | **MPL-2.0** | Penghala port L4 hos `umbramux-portd` (`direct`/`mux`/`raw`, kunci domain 1-ke-1) dan daemon teras `umbramux-core`: 31 modul (**Standard 13 / Full 18**), Gedung Aplikasi & pengimbas keselamatan statik CasaOS Compose, Linux sandbox kosong tanpa `sshd` dengan konsol PTY Go tulen, pembina proksi PassWall, pusat sijil TLS/ACME kongsi, 2FA TOTP, pengurusan Multi-VPS dan enjin spesifikasi pengisytiharan `core/v1`. |
| **`umbramux-features`** | `umbramux-features/` | **GPL-3.0** *(Pilihan)* | Kit alat tambahan pilihan (penilai risiko RPRX 6 dimensi & pengukuhan, penalaan TCP BBR, Config Doctor, Diagnostik VPS `[80]`). `umbramux-core` beroperasi 100% secara kendiri tanpanya. |
| **`pkg/contract`** | `pkg/contract/` | **MPL-2.0** | Lapisan kontrak kongsi: SemVer, pengesahan SHA-256 (`manifest.json`), protokol IPC dan enjin berbilang bahasa terasing 5 tahap. |

---

## 2. Sistem Berbilang Bahasa Terasing Kerosakan 5 Tahap

- **18 bahasa piawai awam**: Bahasa `en-US` dan `zh-TW` terbina dalam binari, manakala 16 pek bahasa JSON luaran (`locales/*.json`) boleh dimuat turun atas permintaan terus dari Web UI atau CLI.
- **Kawalan anti-hanyutan (`scope_versions` + `src_hash`)**: Menjejaki 18 skop `scope_versions` bersama cincangan FNV-1a `src_hash` bagi setiap kunci sumber — kunci lapuk atau tidak padan akan berundur secara selamat ke bahasa sandaran tanpa merosakkan antara muka.
- **Pustaka Bahasa Tersuai Tahap 2**: Menyokong sehingga **99 pek bahasa tersuai** mengikut turutan A–Z, lengkap dengan templat rujukan `custom.json` dan imbasan semula folder secara langsung.
- **Pemasangan luar talian**: Pelayan tanpa akses internet boleh memuatkan himpunan pek bahasa menerusi pemboleh ubah persekitaran `UMBRAMUX_LOCALE_BUNDLE`.

---

## 3. Pemasangan Satu Baris pada Linux VPS

Jalankan sebagai `root` pada Ubuntu, Debian, CentOS, Rocky atau Alpine Linux (menyemak Docker Engine + Compose v2 dan hasil tambah semak SHA-256 secara automatik):

**Repositori Awam (Public):**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Repositori Peribadi (Private dengan `GITHUB_TOKEN`):**
```bash
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN
```

**Pemasangan Pek Bahasa Luar Talian (`UMBRAMUX_LOCALE_BUNDLE`):**
```bash
UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz \
  bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

> Tetapkan `UMBRAMUX_INSTALL_FEATURES=0` jika anda ingin melangkau pemasangan komponen pilihan `umbramux-features`.

---

## 4. Rujukan Pantas CLI Teras & Indeks Dokumentasi Rasmi (Inggeris)

```bash
um-ui                        # Buka konsol SSH TUI interaktif 9 kategori
umbramux info                # Papar kad log masuk ringkas Web UI (URL / User / 2FA)
umbramux version             # Papar jadual versi & manifest v0.6.4 (20261229)
umbramux verify              # Sahkan manifest.json dan cincangan SHA-256 ketiga-tiga blok
umbramux app ls              # Senaraikan kontena, aplikasi & Linux sandbox tanpa sshd
umbramux site catalog        # Lihat katalog 31 modul & pembantu tambahan kernel
umbramux port matrix         # Papar matriks port L4 (direct/mux/raw) & peraturan SNI
umbramux node kernels        # Senaraikan kernel proksi & pembina PassWall
umbramux cert list           # Senaraikan sijil dalam gedung TLS/ACME kongsi
umbramux config export       # Eksport spesifikasi pengisytiharan core/v1
umbramux diag score          # Nilai skor risiko RPRX (jika umbramux-features dipasang)
umbramux rescue              # Peta laluan fail cakera & panduan pemulihan manual
```

### Indeks Dokumentasi Rasmi Bahasa Inggeris
- **Panduan Utama & Gambaran Keseluruhan**: [`README.md`](../../README.md)
- **Peta Repositori & Modul**: [`REPO_MAP.md`](../../REPO_MAP.md)
- **Panduan Teras `umbramux-core`**: [`umbramux-core/README.md`](../../umbramux-core/README.md)
- **Manual Operasi & Penyelenggaraan Pengeluaran**: [`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- **Tadbir Urus & Dasar Versi**: [`GOVERNANCE.md`](../../GOVERNANCE.md)
- **Sejarah Keluaran**: [`CHANGELOG.md`](../../CHANGELOG.md)
