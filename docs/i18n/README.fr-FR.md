# Umbramux (`v0.6.4` · `20261229`)

> **Langues** : [English](../../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · **Français**
>
> **Note de maintenance** : ce guide est synchronisé avec la version `v0.6.4` (`20261229`). La référence officielle unique reste le fichier anglais [`README.md`](../../README.md) ; les traductions sont mises à jour lors des versions majeures.

**Umbramux** est une plateforme modulaire conçue strictement avec la bibliothèque standard Go (zéro dépendance externe d'exécution) réunissant un routeur L4 natif, un orchestrateur de proxys, un compositeur de piles web et une console monochrome.

---

## 1. Architecture en Trois Blocs

| Composant | Chemin dans le dépôt | Licence | Responsabilités principales |
|---|---|---|---|
| **`umbramux-ui`** | Racine `/` (`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`) | **MPL-2.0** | Interface Web UI monochrome à double thème, packs `locales/*.json` externalisés avec isolation des pannes à 5 niveaux, console SSH interactive à 9 catégories (`um-ui`), CLI unifiée (`umbramux`), récupération sans dépendance et installateur (`install.sh`). |
| **`umbramux-core`** | `umbramux-core/` | **MPL-2.0** | Routeur L4 externe natif en Go `umbramux-portd` (`direct`/`mux`/`raw`, verrous de domaine 1-à-1, saut de ports NAT) et démon `umbramux-core` : 31 modules (Standard 13 / Full 18), boutique d'applications et analyseur statique de sécurité CasaOS, bacs à sable Linux sans `sshd` avec console PTY pur Go, constructeur PassWall (VLESS REALITY/Vision, Hysteria 2, WireGuard), centre TLS/ACME partagé, 2FA TOTP, Multi-VPS et spécification déclarative `core/v1`. |
| **`umbramux-features`** | `umbramux-features/` | **GPL-3.0** | Boîte à outils complémentaire facultative : score d'exposition RPRX en 6 dimensions et durcissement, réglage TCP BBR, Config Doctor et diagnostic VPS `[80]`. `umbramux-core` fonctionne de façon 100 % autonome sans ce bloc. |

---

## 2. Système Multilingue à Isolation des Pannes sur 5 Niveaux

- **18 langues publiques standard** : `en-US` et `zh-TW` sont intégrés d'origine ; les 16 autres langues sont téléchargées à la demande sous forme de packs JSON externes pour préserver la légèreté des binaires.
- **Protection anti-dérive** : 18 portées `scope_versions` et la vérification FNV-1a `src_hash` assurent une isolation à 5 niveaux — toute chaîne obsolète ou invalide bascule proprement vers `en-US` sans perturber les autres écrans.
- **Bibliothèque de langues personnalisées (Niveau 2)** : jusqu'à 99 packs locaux A–Z (dont `custom.json`) rechargeables à chaud.
- **Déploiement hors ligne** : la variable `UMBRAMUX_LOCALE_BUNDLE` permet d'installer les packs de langue sur des hôtes isolés.

---

## 3. Installation en Une Ligne (Linux VPS)

**Dépôt public :**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Dépôt privé (avec GitHub PAT `Contents: Read`) :**
```bash
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN
```

**Installation hors ligne des packs de langue :**
```bash
export UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

---

## 4. Aide-Mémoire CLI & Index de la Documentation Officielle (EN)

```bash
um-ui                        # Ouvrir la console SSH interactive à 9 catégories
umbramux info                # Afficher la carte de connexion Web UI (URL / utilisateur / 2FA)
umbramux version             # Afficher le manifeste unifié v0.6.4 (20261229)
umbramux verify              # Vérifier manifest.json et les empreintes SHA-256 des 3 blocs
umbramux port matrix         # Afficher la matrice des ports externes (direct/mux/raw)
umbramux node build --kernel xray --protocol vless-reality --port 443 --start
umbramux cert list           # Lister les certificats TLS/ACME partagés
umbramux config export       # Exporter la spécification déclarative core/v1
umbramux rescue              # Carte des chemins disque & récupération sans dépendance
```

- Documentation principale (EN) : [`README.md`](../../README.md)
- Carte du dépôt et des modules : [`REPO_MAP.md`](../../REPO_MAP.md)
- Guide du noyau `umbramux-core` : [`umbramux-core/README.md`](../../umbramux-core/README.md)
- Manuel d'exploitation en production : [`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- Gouvernance et versionnage : [`GOVERNANCE.md`](../../GOVERNANCE.md)
- Historique des versions : [`CHANGELOG.md`](../../CHANGELOG.md)
