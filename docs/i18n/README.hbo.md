<div dir="rtl">

# Umbramux (`v0.6.4`)

> **הערת תחזוקה**: מסמך זה מסונכרן לגרסה `v0.6.4` ושמור כמגילה פעילה ונסתרת (אינו מופיע בסרגל הלשונות הגלוי בחזית). הסמכות הרשמית והמעודכנת ביותר של מיזם Umbramux היא המסמך האנגלי הראשי [`README.md`](../../README.md).

**Umbramux** היא מערכת מודולרית הכתובה כולה בספרייה התקנית של שפת Go (ללא תלות חיצונית בזמן ריצה), המאחדת נתב שערים L4 ברמת המארח, מנהל שליחי פרוקסי וכלי Docker, מרכיב מערכות רשת ולוח משמרת מונוכרומטי בשלוש חטיבות עצמאיות.

---

## א. מתכונת שלוש החטיבות ומבנה המאגר

| מזהה חטיבה | נתיב במאגר | נתיב התקנה ב-VPS | רישיון | רכיבים ותפקידים |
|---|---|---|---|---|
| **`umbramux-ui`** | שורש `/` (`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`) | `/opt/umbramux/components/umbramux-ui` + `/opt/umbramux/bin/umbramux` | **MPL-2.0** | לוח Web UI מונוכרומטי דו-מראה בתמיכת RTL מלאה, חבילות לשון חיצוניות `locales/*.json` עם משמר חמש מדרגות ו-`src_hash`, מסוף SSH אינטראקטיבי בעל תשע מחלקות (`um-ui`), כלי הצלה עצמאי ללא תלות (`umbramux rescue`) וסקריפט התקנה בשורה אחת (`install.sh`). |
| **`umbramux-core`** | `umbramux-core/` | `/opt/umbramux/components/umbramux-core` | **MPL-2.0** | נתב השערים החיצוניים L4 המקומי `umbramux-portd` (`direct`/`mux`/`raw`, נעילת תחום 1-ל-1, תחומים כלליים `*.`/`**.`) ושירות הליבה `umbramux-core` (תזמור Docker, 31 יחידות [Standard 13 / Full 18], השלמת גרעין ומראת צלמים, אוצר `umbramux-app/v1` עם סורק אבטחה סטטי ל-CasaOS Compose, מסוף PTY טהור ב-Go, בונה שליח PassWall, 5 תבניות מהירות, ערי מקלט Linux ללא `sshd`, שרת `mid-nginx`, בית תעודות TLS/ACME, קצבות חודשיות, מפרט הצהרתי `core/v1` ו-API). |
| **`umbramux-features`** | `umbramux-features/` | `/opt/umbramux/components/umbramux-features` | **GPL-3.0** | חטיבת עזר רשות הכוללת ניקוד חשיפה RPRX בשישה ממדים וכלי חיזוק, כוונון TCP BBR, רופא תכונות Config Doctor ובחינת רשת VPS `[80]`. הליבה `umbramux-core` פועלת בעצמאות מלאה גם בלעדיה. |
| **חוזה משותף (`pkg/contract`)** | `pkg/contract/` | `/opt/umbramux/manifest.json` | **MPL-2.0** | גרסת SemVer משולשת (`0.6.4`), מפת נתיבים תקנית, מנוע לשונות בעל חמש מדרגות בידוד תקלות, אימות SHA-256, תקשורת Unix Socket IPC וטוען חטיבות. |

---

## ב. מערכת הלשונות בחמש מדרגות בידוד תקלות (RTL + בידוד טכני LTR)

- **משמר לשונות בעל חמש מדרגות (`5-Level Locale Guard`)**: כל ערך תרגום נבחן בגיבוב FNV-1a (`src_hash`), בהתאמה קפדנית של שומרי מקום (`%s`, `%d`, `{var}`, `$1`) ובטבלת 18 גרסאות תחום (`scope_versions`), כך שכל סטייה בחבילה חיצונית או מותאמת מחזירה אך ורק את המפתח או התחום הפגום אל `en-US` בלא להפיל את הלוח או את ה-CLI.
- **ממשק RTL ובידוד מונחים טכניים ב-LTR**: במצב ימין-לשמאל (`hbo`, `fa-IR`, `ar-SA`) כיוון הקריאה והפריסה הם RTL מלא, ואילו נתיבים, פקודות מעטפת, כתובות IP, שמות SNI, קטעי JSON ומונחי ליבה (`VLESS`, `REALITY`, `Hysteria 2`, `WireGuard`, `PassWall`, `mid-nginx`, `core/v1`) נשמרים בבידוד LTR נקי; ובמסוף SSH מוצגים קווים פתוחים בלא מסגרת סגורה מימין.
- **אוצר לשונות מותאם מדרגה 2 (`Custom Language Library [Level 2]`)**: מתוך תפריט `[20]` או חקות הלשון בלוח הרשת ניתן לכתוב את תבנית הייחוס `en-US` אל `custom.json` ולהניח קובצי לשון אישיים תחת `custom/*.json` לטעינה מחדש תחת הגנת המשמר בלא לגעת בליבה.

---

## ג. התקנה בשורה אחת על שרת Linux VPS

הרץ פקודה זו בישיבת SSH של משתמש `root` (Ubuntu, Debian, CentOS, Rocky או Alpine Linux):

</div>

```bash
# Public Repository
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Private Repository (with GITHUB_TOKEN)
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN

# Offline locale packs bundle (air-gapped hosts)
export UMBRAMUX_LOCALE_BUNDLE="/path/to/umbramux-locales-all.tar.gz"
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

<div dir="rtl">

משתני סביבה שימושיים בעת ההתקנה:
- `UMBRAMUX_INSTALL_FEATURES=0`: דלג על החטיבה הרשות `umbramux-features` (התקן רק `umbramux-ui` ו-`umbramux-core`).
- `UMBRAMUX_ROLE=standalone|master|agent` ו-`UMBRAMUX_MASTER_ENDPOINT=https://...`: קביעת תפקיד Multi-VPS מראש.
- `UMBRAMUX_SPEC_FILE=/path/to/core.json`: קיום אוטומטי של מפרט הצהרתי `core/v1` מיד לאחר ההתקנה.
- `UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz`: פריסת חבילות לשון חיצוניות בלא גישה מקוונת.

---

## ד. תקציר פקודות CLI ומפתח המסמכים הרשמיים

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

### מסמכים רשמיים (אנגלית)
- תיעוד ראשי: [`README.md`](../../README.md)
- מפת המאגר: [`REPO_MAP.md`](../../REPO_MAP.md)
- מדריך הליבה: [`umbramux-core/README.md`](../../umbramux-core/README.md)
- ספר התפעול והתחזוקה: [`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- ממשל וגרסאות: [`GOVERNANCE.md`](../../GOVERNANCE.md)
- יומן שינויים: [`CHANGELOG.md`](../../CHANGELOG.md)

</div>
