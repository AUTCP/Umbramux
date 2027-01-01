<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

# Umbramux (`v1.0.0` · `20270101`)

> **मुख्य दस्तावेज़**: [English (त्वरित इंस्टॉलेशन)](../../README.md) · [**English (संपूर्ण गाइड)**](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**UI और SSH शोकेस**](../SHOWCASE.md)  
> **बहुभाषी कवर**: [**简体中文**](README.zh-CN.md) · [**繁體中文**](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · **हिन्दी** · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)  
> *नोट: संपूर्ण तकनीकी गाइड केवल अंग्रेज़ी और सरलीकृत चीनी में उपलब्ध है। यह पृष्ठ `README.md` पर आधारित संक्षिप्त कवर है; हिंदी में संपूर्ण तकनीकी दस्तावेज़ पढ़ने के लिए अपने ब्राउज़र के अंतर्निहित अनुवाद फ़ीचर का उपयोग [`docs/GUIDE.md`](../GUIDE.md) पर करें।*

> [!IMPORTANT]
> **इंस्टॉल करने से पहले पढ़ें — विकास स्थिति और घोषणाएँ:** Umbramux निरंतर विकसित हो रहा है। इंस्टॉल करने से पहले कृपया [**आधिकारिक घोषणाएँ (`notices/announcement.md`)**](../../notices/announcement.md) और [**वर्तमान विकास स्थिति (`notices/dev-status.md`)**](../../notices/dev-status.md) अवश्य देखें ताकि नवीनतम अपडेट और ज्ञात सीमाएँ स्पष्ट रहें।

**Umbramux** एक मॉड्यूलर होस्ट L4 पोर्ट राउटर, मल्टी-कोर प्रॉक्सी ऑर्केस्ट्रेटर, ऐप व रनटाइम सेंटर और मोनोक्रोम Web UI कंट्रोल पैनल है — जो पूरी तरह **Go स्टैंडर्ड लाइब्रेरी** पर बना है (शून्य बाहरी Go रनटाइम निर्भरताएँ)।

<p align="center">
  <a href="../SHOWCASE.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/overview-en-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="../assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI Overview" src="../assets/screenshots/overview-en-dark.jpg" width="100%">
    </picture>
  </a>
</p>

> *टेक्स्ट से अंदाज़ा नहीं लग रहा? तैयार उत्पाद सीधे देखें:* [**संपूर्ण Web UI और 9-श्रेणी SSH कंसोल शोकेस (EN)**](../SHOWCASE.md) · [**简体中文图览**](../SHOWCASE.zh-CN.md) · [**繁體中文圖覽**](../SHOWCASE.zh-TW.md)

## त्वरित इंस्टॉलेशन (Linux VPS)

Ubuntu, Debian, CentOS, Rocky या Alpine Linux के `root` SSH सत्र में चलाएँ। इंस्टॉलर Docker Engine + Compose v2 की जाँच, आर्किटेक्चर-मिलान पैकेज डाउनलोड (या सोर्स बिल्ड), SHA-256 सत्यापन, `umbramux-portd` + `umbramux-core` प्रारंभ और लॉगिन कार्ड प्रिंट करना स्वचालित करता है।

**मानक नवीनतम रिलीज़ (अनुशंसित — सभी 3 घटक):**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**विशेष संस्करण, एडिशन या अनइंस्टॉल:**
```bash
# विशिष्ट रिलीज़ टैग इंस्टॉल करें (उदा. v1.0.0)
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# शुद्ध MPL-2.0 इंस्टॉल (केवल umbramux-ui + umbramux-core, वैकल्पिक GPL-3.0 पैक छोड़कर)
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# भाषा पहले से चुनें (उदा. hi-IN)
UMBRAMUX_LANG=hi-IN bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# सेवाएँ हटाएँ (/opt/umbramux में कॉन्फ़िग, प्रमाणपत्र और कंटेनर डेटा सुरक्षित रहते हैं)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

**दैनिक शॉर्टकट:** `um-ui` (इंटरैक्टिव SSH कंसोल) · `umbramux info` (लॉगिन कार्ड) · `umbramux verify` (SHA-256 जाँच) · `umbramux rescue` (बिना निर्भरता आपातकालीन रिकवरी)।

## आर्किटेक्चर और मुख्य पथ

Umbramux प्रमाणित Unix Socket IPC पर `pkg/contract` द्वारा जुड़े तीन स्वतंत्र ब्लॉकों में विभाजित है:

| ब्लॉक | रिपॉज़िटरी पथ | लाइसेंस |
|---|---|---|
| **`umbramux-ui`** | रूट `/` (`webui/`, `locales/`, `cli/`, `cmd/`) | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/` (`portd`, Docker, TLS, API) | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/` (वैकल्पिक BBR और निदान) | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/` (साझा SemVer, IPC, i18n स्कीमा) | **MPL-2.0** |

**VPS इंस्टॉल लेआउट**: `/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

## अपस्ट्रीम निर्भरताएँ और कर्नेल स्रोत

Umbramux स्वयं **शून्य बाहरी Go निर्भरताओं** के साथ कंपाइल होता है और **Docker Engine + Compose v2**, **Linux systemd/OpenRC**, तथा **ACME TLS** के माध्यम से ओपन-सोर्स कंटेनरों को संचालित करता है।

**प्रॉक्सी कर्नेल — Standard संस्करण (5 प्रमुख कोर):**
- **Xray-core** (`ghcr.io/xtls/xray-core`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- **Sing-box** (`ghcr.io/sagernet/sing-box`) — [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- **Hysteria 2** (`tobyxdd/hysteria`) — [github.com/apernet/hysteria](https://github.com/apernet/hysteria)
- **NaiveProxy** (`tinyserve/naiveproxy`) — [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)
- **WireGuard** (`lscr.io/linuxserver/wireguard`) — [wireguard.com](https://www.wireguard.com/)

**प्रॉक्सी और लिगेसी कर्नेल — Full संस्करण अतिरिक्त:**
- **Mihomo / Clash Meta** (`metacubex/mihomo`) — [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- **TUIC v5** (`itsusinn/tuic-server`) — [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic)
- **Shadowsocks-Rust** (`ghcr.io/shadowsocks/ssserver-rust`) — [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust)
- **OpenVPN Server** (`hwdsl2/openvpn-server`) — [openvpn.net](https://openvpn.net/)
- **V2Ray-core v4 / v5** (`v2fly/v2fly-core`) — [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core)
- **Xray-core पुराने ट्रैक** (`ghcr.io/xtls/xray-core:26.3.27`, `teddysun/xray:1.8.24`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)

**वेब, रनटाइम, डेटाबेस और बिल्ट-इन ऐप स्टोर:**
- **Standard**: [Nginx](https://nginx.org/), [Caddy](https://caddyserver.com/), [Python](https://www.python.org/), [Go](https://go.dev/), [Node.js](https://nodejs.org/), [GNU Bash](https://www.gnu.org/software/bash/), [Redis](https://redis.io/), साथ ही [OpenSpeedTest](https://openspeedtest.com), [FileBrowser](https://filebrowser.org), [Uptime Kuma](https://uptime.kuma.pet), [vlmcsd](https://github.com/Wind4/vlmcsd) और [Halo CMS](https://www.halo.run) टेम्पलेट।
- **Full**: [HAProxy](https://www.haproxy.org/), [Apache HTTP Server](https://httpd.apache.org/), [GCC / C++](https://gcc.gnu.org/), [PHP](https://www.php.net/), [Rust](https://www.rust-lang.org/), [MySQL](https://www.mysql.com/), [MariaDB](https://mariadb.org/), [PostgreSQL](https://www.postgresql.org/), [WordPress](https://wordpress.org/) और [Alpine Linux](https://www.alpinelinux.org/)।

## दान (Donations) और ओपन-सोर्स प्रतिबद्धता

**Project AU** के अंतर्गत हर प्रोजेक्ट **निःशुल्क और ओपन-सोर्स** रहेगा, बिना किसी पेड टियर या पेवॉल के।

ईमानदारी से कहें तो स्वतंत्र डेवलपर के लिए टेस्ट सर्वर और AI टोकन लागत में वास्तविक संसाधन लगते हैं। फिर भी इस समय दान चैनल चलाना लाभ से अधिक झंझट है, इसलिए **कम से कम 1,000 स्टार्स तक पहुँचने से पहले हम कोई दान चैनल नहीं खोलेंगे**।

यदि Umbramux आपके लिए उपयोगी है, तो कृपया ऊपर सूचीबद्ध अपस्ट्रीम ओपन-सोर्स प्रोजेक्ट्स को सीधे समर्थन दें — या अपने लिए एक अच्छा AI सब्सक्रिप्शन लें।

## लाइसेंस

- **`umbramux-ui` (रूट), `umbramux-core/`, `pkg/contract/`**: [**MPL-2.0**](../../LICENSE) (MPL-2.0 §3.3 के तहत GPL-3.0 Larger Works के संगत)।
- **`umbramux-features/` और `umbramux-aio`**: [**GPL-3.0**](../../umbramux-features/LICENSE)। `umbramux-features` के बिना भी `umbramux-core` 100% स्वतंत्र रूप से चलता है।

## विस्तृत दस्तावेज़ और संदर्भ

[English Full Guide](../GUIDE.md) · [简体中文完整技术指南](../GUIDE.zh-CN.md) · [UI & SSH Showcase](../SHOWCASE.md) · [Origin Story](../ORIGIN_STORY.md) · [Dev Logs](../dev-logs/README.md) · [Core Package Map](../../umbramux-core/README.md) · [Production Operations](../../umbramux-core/OPERATIONS.md) · [Ports & TLS](../../umbramux-core/docs/ports-and-tls.md) · [Security & IPC](../../umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [Repository Map](../../REPO_MAP.md) · [Governance](../../GOVERNANCE.md) · [Changelog](../../CHANGELOG.md)
