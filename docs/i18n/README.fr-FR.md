<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

# Umbramux (`v1.0.0` · `20270101`)

> **Documentation principale**: [English (Installation rapide)](../../README.md) · [**English (Guide complet)**](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**Galerie UI & SSH**](../SHOWCASE.md)  
> **Couvertures localisées**: [**简体中文**](README.zh-CN.md) · [**繁體中文**](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · **Français**  
> *Note : Le guide technique complet n'est maintenu qu'en anglais et en chinois simplifié. Cette page est une couverture simplifiée basée sur `README.md` ; pour consulter la documentation complète en français, utilisez la traduction intégrée de votre navigateur sur [`docs/GUIDE.md`](../GUIDE.md).*

> [!IMPORTANT]
> **À lire avant l'installation — Statut de développement et annonces :** Umbramux évolue activement. Veuillez consulter [**Annonces officielles (`notices/announcement.md`)**](../../notices/announcement.md) et [**Statut de développement actuel (`notices/dev-status.md`)**](../../notices/dev-status.md) avant de déployer afin de connaître les limites connues et les dernières notes.

**Umbramux** est un routeur de ports L4 hôte modulaire, un orchestrateur de proxys multi-cœurs, un centre d'applications et d'environnements d'exécution, ainsi qu'un tableau de bord Web UI monochrome — conçu strictement sur la **bibliothèque standard Go** (zéro dépendance Go tierce à l'exécution).

<p align="center">
  <a href="../SHOWCASE.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/overview-en-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="../assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI Overview" src="../assets/screenshots/overview-en-dark.jpg" width="100%">
    </picture>
  </a>
</p>

> *Difficile d'imaginer le rendu à partir du texte ? Découvrez directement le produit fini :* [**Galerie complète Web UI & Console SSH en 9 catégories (EN)**](../SHOWCASE.md) · [**简体中文图览**](../SHOWCASE.zh-CN.md) · [**繁體中文圖覽**](../SHOWCASE.zh-TW.md)

## Installation rapide (VPS Linux)

Exécutez dans une session SSH `root` sous Ubuntu, Debian, CentOS, Rocky ou Alpine Linux. L'installateur vérifie Docker Engine + Compose v2, télécharge les archives adaptées à l'architecture (ou compile depuis les sources), vérifie SHA-256, démarre `umbramux-portd` + `umbramux-core` et affiche la carte de connexion.

**Dernière version standard (Recommandé — les 3 composants) :**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Installer une version précise, une édition ou désinstaller :**
```bash
# Installer un tag de version précis (ex. v1.0.0)
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Installation pure MPL-2.0 (umbramux-ui + umbramux-core uniquement, sans le pack GPL-3.0 optionnel)
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Présélectionner la langue (ex. fr-FR)
UMBRAMUX_LANG=fr-FR bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Désinstaller les services (conserve les configs, certificats et données dans /opt/umbramux)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

**Raccourcis quotidiens :** `um-ui` (console SSH interactive) · `umbramux info` (carte de connexion) · `umbramux verify` (vérification SHA-256) · `umbramux rescue` (récupération sans dépendance).

## Architecture et chemins clés

Umbramux est divisé en trois blocs indépendants reliés par `pkg/contract` via IPC Unix Socket authentifié :

| Bloc | Chemin du dépôt | Licence |
|---|---|---|
| **`umbramux-ui`** | Racine `/` (`webui/`, `locales/`, `cli/`, `cmd/`) | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/` (`portd`, Docker, TLS, API) | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/` (BBR & diagnostics optionnels) | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/` (SemVer, IPC, schéma i18n partagés) | **MPL-2.0** |

**Disposition sur VPS** : `/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

## Dépendances amont et sources des noyaux

Umbramux lui-même compile avec **zéro dépendance Go externe** et orchestre des conteneurs open source via **Docker Engine + Compose v2**, **Linux systemd/OpenRC** et **ACME TLS**.

**Noyaux proxy — Édition Standard (5 cœurs principaux) :**
- **Xray-core** (`ghcr.io/xtls/xray-core`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- **Sing-box** (`ghcr.io/sagernet/sing-box`) — [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- **Hysteria 2** (`tobyxdd/hysteria`) — [github.com/apernet/hysteria](https://github.com/apernet/hysteria)
- **NaiveProxy** (`tinyserve/naiveproxy`) — [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)
- **WireGuard** (`lscr.io/linuxserver/wireguard`) — [wireguard.com](https://www.wireguard.com/)

**Noyaux proxy et hérités — Ajouts Édition Full :**
- **Mihomo / Clash Meta** (`metacubex/mihomo`) — [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- **TUIC v5** (`itsusinn/tuic-server`) — [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic)
- **Shadowsocks-Rust** (`ghcr.io/shadowsocks/ssserver-rust`) — [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust)
- **OpenVPN Server** (`hwdsl2/openvpn-server`) — [openvpn.net](https://openvpn.net/)
- **V2Ray-core v4 / v5** (`v2fly/v2fly-core`) — [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core)
- **Branches héritées Xray-core** (`ghcr.io/xtls/xray-core:26.3.27`, `teddysun/xray:1.8.24`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)

**Web, runtimes, bases de données et App Store intégré :**
- **Standard** : [Nginx](https://nginx.org/), [Caddy](https://caddyserver.com/), [Python](https://www.python.org/), [Go](https://go.dev/), [Node.js](https://nodejs.org/), [GNU Bash](https://www.gnu.org/software/bash/), [Redis](https://redis.io/), ainsi que les modèles [OpenSpeedTest](https://openspeedtest.com), [FileBrowser](https://filebrowser.org), [Uptime Kuma](https://uptime.kuma.pet), [vlmcsd](https://github.com/Wind4/vlmcsd) et [Halo CMS](https://www.halo.run).
- **Full** : [HAProxy](https://www.haproxy.org/), [Apache HTTP Server](https://httpd.apache.org/), [GCC / C++](https://gcc.gnu.org/), [PHP](https://www.php.net/), [Rust](https://www.rust-lang.org/), [MySQL](https://www.mysql.com/), [MariaDB](https://mariadb.org/), [PostgreSQL](https://www.postgresql.org/), [WordPress](https://wordpress.org/) et [Alpine Linux](https://www.alpinelinux.org/).

## Dons et engagement Open Source

Chaque projet de **Project AU** restera **gratuit et open source**, sans formule payante ni mur payant.

En toute franchise, maintenir des serveurs de test et des coûts de tokens IA demande de vraies ressources pour un développeur indépendant. Toutefois, gérer des dons à ce stade représente plus de contraintes que de bénéfices : **aucun canal de don ne sera ouvert avant au moins 1 000 étoiles sur ce dépôt**.

Si Umbramux vous est utile, pensez à soutenir directement les projets open source amont listés ci-dessus — ou offrez-vous un abonnement IA.

## Licence

- **`umbramux-ui` (racine), `umbramux-core/`, `pkg/contract/`** : [**MPL-2.0**](../../LICENSE) (compatible avec les œuvres combinées GPL-3.0 selon MPL-2.0 §3.3).
- **`umbramux-features/` & `umbramux-aio`** : [**GPL-3.0**](../../umbramux-features/LICENSE). Sans `umbramux-features`, `umbramux-core` fonctionne de manière 100 % autonome.

## Documentation approfondie et références

[English Full Guide](../GUIDE.md) · [简体中文完整技术指南](../GUIDE.zh-CN.md) · [UI & SSH Showcase](../SHOWCASE.md) · [Origin Story](../ORIGIN_STORY.md) · [Dev Logs](../dev-logs/README.md) · [Core Package Map](../../umbramux-core/README.md) · [Production Operations](../../umbramux-core/OPERATIONS.md) · [Ports & TLS](../../umbramux-core/docs/ports-and-tls.md) · [Security & IPC](../../umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [Repository Map](../../REPO_MAP.md) · [Governance](../../GOVERNANCE.md) · [Changelog](../../CHANGELOG.md)
