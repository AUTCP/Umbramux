<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

<div dir="rtl">

# Umbramux (`v1.0.0` · `20270101`)

> **סִפְרֵי הַיְּסוֹד**: [English (Quick Install)](../../README.md) · [**English (Full Guide)**](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**UI & SSH Showcase**](../SHOWCASE.md)  
> *הערת תחזוקה (נוסד ב-v0.6.4): הַמַּדְרִיךְ הַמָּלֵא נִכְתַּב בְּאַנְגְּלִית וּבְסִינִית פְּשׁוּטָה בִּלְבַד. עַמּוּד זֶה הוּא מְבוֹא מְקֻצָּר עַל פִּי `README.md`; לִקְרִיאַת הַסֵּפֶר הַמָּלֵא הִשְׁתַּמֵּשׁ בְּתַרְגּוּם הַדַּפְדְּפָן עַל [`docs/GUIDE.md`](../GUIDE.md).*

> [!IMPORTANT]
> **קְרָא טֶרֶם הַתְקָנָה — מַצַּב הַמְּלָאכָה וְהוֹדָעוֹת:** מְלֶאכֶת Umbramux עוֹדֶנָּה מִתְקַדֶּמֶת. עַיֵּן נָא בְּ[**הוֹדָעוֹת רִשְׁמִיּוֹת (`notices/announcement.md`)**](../../notices/announcement.md) וּבְ[**מַצַּב הַפִּתּוּחַ (`notices/dev-status.md`)**](../../notices/dev-status.md) טֶרֶם הַתְקָנָה.

**Umbramux** הוּא מְנַתֵּב שַׁעֲרֵי L4 מוֹדוּלָרִי, מְנַהֵל שְׁלִיחוּת רַב-לִבּוֹת, מֶרְכַּז יִשּׂוּמִים וְלוּחַ בַּקָּרָה שָׁחוֹר-לָבָן — בָּנוּי אַךְ וְרַק עַל **סִפְרִיַּת הַיְּסוֹד שֶׁל Go** (לְלֹא תְּלוּת חִיצוֹנִית).

</div>

<p align="center">
  <a href="../SHOWCASE.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/overview-en-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="../assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI Overview" src="../assets/screenshots/overview-en-dark.jpg" width="100%">
    </picture>
  </a>
</p>

<div dir="rtl">

> *רְאֵה אֶת מַעֲשֵׂה הַיָּדַיִם בְּעֵינֶיךָ:* [**תַּצּוּגַת Web UI וְלוּחַ SSH בְּתֵשַׁע מַחְלָקוֹת (EN)**](../SHOWCASE.md) · [**简体中文图览**](../SHOWCASE.zh-CN.md) · [**繁體中文圖覽**](../SHOWCASE.zh-TW.md)

## הַתְקָנָה מְהִירָה (Linux VPS)

הָרֵץ בְּשִׂיחַ SSH כְּ-`root` בְּ-Ubuntu, Debian, CentOS, Rocky אוֹ Alpine Linux:

</div>

```bash
# Standard latest release (all 3 components)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Pinned version / Pure MPL-2.0 / Preselect language / Uninstall
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
UMBRAMUX_LANG=hbo bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

<div dir="rtl">

## מִבְנֶה וּמַסְלוּלִים

| חֵלֶק | מַסְלוּל | רִשָּׁיוֹן |
|---|---|---|
| **`umbramux-ui`** | שׁוֹרֶשׁ `/` (`webui/`, `locales/`, `cli/`, `cmd/`) | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/` (`portd`, Docker, TLS, API) | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/` (BBR וּבְדִיקוֹת רְשׁוּת) | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/` (SemVer, IPC, i18n) | **MPL-2.0** |

## תְּרוּמוֹת וְרִשָּׁיוֹן

כָּל מִפְעֲלֵי **Project AU** חִנָּם וּפְתוּחֵי-מָקוֹר לְעוֹלָם. לֹא יִפָּתַח שַׁעַר תְּרוּמוֹת טֶרֶם יַגִּיעַ הַמַּאֲגָר לְ-**1,000 כּוֹכָבִים**.

- **`umbramux-ui`, `umbramux-core/`, `pkg/contract/`**: [**MPL-2.0**](../../LICENSE)
- **`umbramux-features/` & `umbramux-aio`**: [**GPL-3.0**](../../umbramux-features/LICENSE)

## מִסְמָכִים נוֹסָפִים

</div>

[English Full Guide](../GUIDE.md) · [简体中文完整技术指南](../GUIDE.zh-CN.md) · [UI & SSH Showcase](../SHOWCASE.md) · [Origin Story](../ORIGIN_STORY.md) · [Dev Logs](../dev-logs/README.md) · [Core Package Map](../../umbramux-core/README.md) · [Production Operations](../../umbramux-core/OPERATIONS.md) · [Ports & TLS](../../umbramux-core/docs/ports-and-tls.md) · [Security & IPC](../../umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [Repository Map](../../REPO_MAP.md) · [Governance](../../GOVERNANCE.md) · [Changelog](../../CHANGELOG.md)
