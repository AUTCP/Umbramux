# Umbramux (`v0.6.4` · `20261229`)

> **Diller**: [English](../../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · **Türkçe** · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)
>
> **Bakım Notu**: Bu kılavuz `v0.6.4` (`20261229`) sürümü ile eşitlenmiştir. Tek yetkili ana kaynak İngilizce [`README.md`](../../README.md) dosyasıdır; çeviriler büyük sürümlerde güncellenir.

**Umbramux**, yalnızca saf Go standart kütüphanesiyle geliştirilmiş (sıfır üçüncü taraf çalışma zamanı bağımlılığı) modüler bir ana makine L4 port yönlendirici, proxy orkestratörü, web yığını oluşturucu ve tek renkli kontrol panelidir.

---

## 1. Üç Bloklu Mimari

| Bileşen | Depo Yolu | Lisans | Temel Sorumluluklar |
|---|---|---|---|
| **`umbramux-ui`** | Kök `/` (`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`) | **MPL-2.0** | Tek renkli çift temalı Web UI, 5 katmanlı hata yalıtımlı harici `locales/*.json` sistemi, 9 kategorili etkileşimli SSH konsolu (`um-ui`), birleşik CLI (`umbramux`), bağımlılıksız kurtarma aracı ve kurulum betiği (`install.sh`). |
| **`umbramux-core`** | `umbramux-core/` | **MPL-2.0** | Ana makine yerel Go L4 yönlendiricisi `umbramux-portd` (`direct`/`mux`/`raw`, 1'e 1 alan adı kilitleri, NAT port atlama) ve `umbramux-core` servisi: 31 modül (Standard 13 / Full 18), Uygulama Mağazası ve CasaOS statik güvenlik tarayıcısı, `sshd`'siz Linux korumalı alanları ve saf Go PTY konsolu, PassWall tarzı proxy oluşturucu (VLESS REALITY/Vision, Hysteria 2, WireGuard), paylaşımlı TLS/ACME merkezi, TOTP 2FA, Multi-VPS ve `core/v1` bildirimsel belirtimi. |
| **`umbramux-features`** | `umbramux-features/` | **GPL-3.0** | İsteğe bağlı yardımcı araç paketi: 6 boyutlu RPRX maruziyet puanlaması ve sertleştirme, TCP BBR ince ayarı, Config Doctor ve VPS Tanılama `[80]`. `umbramux-core` bu bileşen olmadan %100 bağımsız çalışır. |

---

## 2. 5 Katmanlı Hata Yalıtımlı Çok Dilli Sistem

- **18 Standart Genel Dil**: Yerleşik `en-US` ve `zh-TW` doğrudan ikili dosyada bulunur; diğer 16 dil isteğe bağlı olarak harici JSON paketlerinden indirilir.
- **Sürüm ve Kayma Koruması**: 18 ayrı `scope_versions` kapsamı ve FNV-1a `src_hash` denetimi 5 katmanlı hata yalıtımı sağlar; eski veya bozuk bir anahtar diğer arayüz bölümlerini etkilemeden `en-US` yedeğine döner.
- **Seviye-2 Özel Dil Kitaplığı**: `custom.json` dahil en fazla 99 yerel A–Z dil paketi desteklenir ve Web UI üzerinden anında yeniden yüklenebilir.
- **Çevrimdışı Kurulum**: İnternete kapalı sunucular için `UMBRAMUX_LOCALE_BUNDLE` ile toplu yerel paket kurulumu yapılabilir.

---

## 3. Tek Satırda Linux VPS Kurulumu

**Açık Depo:**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Özel Depo (`Contents: Read` yetkili GitHub PAT ile):**
```bash
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN
```

**Çevrimdışı Dil Paketi ile Kurulum:**
```bash
export UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

---

## 4. Temel CLI Hızlı Başvuru ve Resmi İngilizce Belgeler

```bash
um-ui                        # 9 kategorili etkileşimli SSH konsolunu aç
umbramux info                # Web UI giriş özet kartını yazdır (URL / kullanıcı / 2FA)
umbramux version             # Birleşik v0.6.4 (20261229) bildirim tablosunu göster
umbramux verify              # manifest.json ve 3 bloğun SHA-256 doğrulamasını yap
umbramux port matrix         # Dış port matrisini listele (direct/mux/raw)
umbramux node build --kernel xray --protocol vless-reality --port 443 --start
umbramux cert list           # Paylaşımlı TLS/ACME sertifika deposunu listele
umbramux config export       # Bildirimsel core/v1 yapılandırmasını dışa aktar
umbramux rescue              # Disk dosya yolu haritası ve bağımlılıksız kurtarma
```

- Ana İngilizce Belge: [`README.md`](../../README.md)
- Depo ve Modül Haritası: [`REPO_MAP.md`](../../REPO_MAP.md)
- `umbramux-core` Kılavuzu: [`umbramux-core/README.md`](../../umbramux-core/README.md)
- Üretim İşletim El Kitabı: [`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- Yönetişim ve Sürümleme: [`GOVERNANCE.md`](../../GOVERNANCE.md)
- Sürüm Değişiklik Günlüğü: [`CHANGELOG.md`](../../CHANGELOG.md)
