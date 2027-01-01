# Umbramux (`v0.6.4` · `20261229`)

> **भाषाएं**: [English](../../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · **हिन्दी** · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)
>
> **रखरखाव सूचना**: यह मार्गदर्शिका `v0.6.4` (`20261229`) पर सिंक की गई है। आधिकारिक और प्रामाणिक स्रोत अंग्रेज़ी [`README.md`](../../README.md) है; अनुवादित मार्गदर्शिकाएं मुख्य (major) रिलीज़ पर सिंक की जाती हैं।

**Umbramux** पूरी तरह Go मानक लाइब्रेरी पर निर्मित (शून्य तृतीय-पक्ष रनटाइम निर्भरता वाला) एक मॉड्यूलर प्लेटफ़ॉर्म है, जो होस्ट-स्तरीय L4 Port राउटर, Docker Proxy ऑर्केस्ट्रेटर, Web Stack कंपोज़र और मोनोक्रोम नियंत्रण डेक को एक साथ जोड़ता है।

---

## 1. त्रि-ब्लॉक आर्किटेक्चर (Three-Block Architecture)

| घटक | पथ | लाइसेंस | मुख्य जिम्मेदारियां |
|---|---|---|---|
| **`umbramux-ui`** | रूट `/` (`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`) | **MPL-2.0** | मोनोक्रोम दो-थीम Web UI डेक, 9-श्रेणी इंटरैक्टिव SSH कंसोल (`um-ui`), शून्य-निर्भरता रिकवरी टूल, एकीकृत CLI (`umbramux`) और एक-पंक्ति इंस्टॉलर (`install.sh`)। |
| **`umbramux-core`** | `umbramux-core/` | **MPL-2.0** | होस्ट-नेटिव Go L4 राउटर `umbramux-portd` (`direct`/`mux`/`raw`, 1-से-1 डोमेन लॉक) और कोर डेमॉन `umbramux-core`: 31 मॉड्यूल (**Standard 13 / Full 18**), ऐप स्टोर व CasaOS स्टैटिक सुरक्षा स्कैनर, बिना `sshd` वाले खाली Linux Sandbox व प्योर-Go PTY कंसोल, PassWall Proxy बिल्डर, साझा TLS/ACME प्रमाणपत्र केंद्र, 2FA TOTP, मल्टी-VPS प्रबंधन और घोषणात्मक `core/v1` स्पेक इंजन। |
| **`umbramux-features`** | `umbramux-features/` | **GPL-3.0** *(वैकल्पिक)* | वैकल्पिक सहायक टूलकिट (RPRX 6-आयामी जोखिम स्कोरर व सुदृढ़ीकरण, TCP BBR ट्यूनिंग, Config Doctor, VPS डायग्नोस्टिक्स `[80]`)। इसके बिना भी `umbramux-core` 100% स्वतंत्र रूप से चलता है। |
| **`pkg/contract`** | `pkg/contract/` | **MPL-2.0** | साझा कॉन्ट्रैक्ट परत: SemVer संस्करण, SHA-256 सत्यापन (`manifest.json`), IPC प्रोटोकॉल और 5-स्तरीय त्रुटि-पृथक बहुभाषी इंजन। |

---

## 2. 5-स्तरीय त्रुटि-पृथक बहुभाषी प्रणाली

- **18 मानक सार्वजनिक भाषाएं**: बाइनरी में `en-US` और `zh-TW` अंतर्निहित हैं, जबकि 16 बाहरी JSON भाषा पैक (`locales/*.json`) Web UI या CLI से आवश्यकतानुसार डाउनलोड किए जा सकते हैं।
- **एंटी-ड्रिफ्ट सुरक्षा (`scope_versions` + `src_hash`)**: 18 स्वतंत्र `scope_versions` स्कोप और प्रति-कुंजी FNV-1a `src_hash` जांच सुनिश्चित करती है कि पुरानी या असंगत कुंजियां UI को तोड़े बिना सुरक्षित फ़ॉलबैक पर लौट आएं।
- **स्तर-2 कस्टम भाषा लाइब्रेरी**: A–Z क्रम में **99 तक कस्टम भाषा पैक** समर्थित हैं, जिनमें `custom.json` संदर्भ टेम्प्लेट निर्यात और लाइव फ़ोल्डर रीस्कैन शामिल हैं।
- **ऑफ़लाइन परिनियोजन**: इंटरनेट-रहित (air-gapped) सर्वर पर `UMBRAMUX_LOCALE_BUNDLE` वेरिएबल द्वारा सभी भाषा पैक ऑफ़लाइन इंस्टॉल किए जा सकते हैं।

---

## 3. Linux VPS पर एक-पंक्ति इंस्टॉलेशन

Ubuntu, Debian, CentOS, Rocky या Alpine Linux पर `root` SSH सत्र में चलाएं (Docker Engine + Compose v2 और SHA-256 चेकसम स्वतः सत्यापित होते हैं):

**सार्वजनिक रिपॉज़िटरी (Public):**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**निजी रिपॉज़िटरी (`GITHUB_TOKEN` के साथ):**
```bash
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN
```

**ऑफ़लाइन भाषा पैक इंस्टॉलेशन (`UMBRAMUX_LOCALE_BUNDLE`):**
```bash
UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz \
  bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

> वैकल्पिक `umbramux-features` घटक को छोड़ने के लिए `UMBRAMUX_INSTALL_FEATURES=0` सेट किया जा सकता है।

---

## 4. कोर CLI त्वरित संदर्भ और आधिकारिक अंग्रेज़ी दस्तावेज़ सूची

```bash
um-ui                        # 9-श्रेणी इंटरैक्टिव SSH TUI कंसोल खोलें
umbramux info                # संक्षिप्त Web UI लॉगिन कार्ड प्रिंट करें (URL / User / 2FA)
umbramux version             # एकीकृत v0.6.4 (20261229) manifest तालिका देखें
umbramux verify              # तीनों ब्लॉक के manifest.json व SHA-256 हैश सत्यापित करें
umbramux app ls              # Container, ऐप्स और बिना sshd वाले Linux Sandbox सूचीबद्ध करें
umbramux site catalog        # 31 मॉड्यूल कैटलॉग और Kernel पूरक टूल देखें
umbramux port matrix         # L4 Port मैट्रिक्स (direct/mux/raw) व SNI नियम देखें
umbramux node kernels        # Proxy Kernel और PassWall बिल्डर विकल्प देखें
umbramux cert list           # साझा TLS/ACME प्रमाणपत्र स्टोर की सूची देखें
umbramux config export       # घोषणात्मक core/v1 स्पेक एक्सपोर्ट करें
umbramux diag score          # RPRX जोखिम स्कोर जांचें (यदि umbramux-features इंस्टॉल हो)
umbramux rescue              # डिस्क फ़ाइल पथ मानचित्र और मैनुअल रिकवरी गाइड
```

### आधिकारिक अंग्रेज़ी दस्तावेज़ सूची
- **मुख्य दस्तावेज़ और ओवरव्यू**: [`README.md`](../../README.md)
- **रिपॉज़िटरी और मॉड्यूल मानचित्र**: [`REPO_MAP.md`](../../REPO_MAP.md)
- **कोर मार्गदर्शिका `umbramux-core`**: [`umbramux-core/README.md`](../../umbramux-core/README.md)
- **प्रोडक्शन संचालन और रखरखाव मैनुअल**: [`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- **गवर्नेंस और वर्ज़निंग नीति**: [`GOVERNANCE.md`](../../GOVERNANCE.md)
- **रिलीज़ इतिहास**: [`CHANGELOG.md`](../../CHANGELOG.md)
