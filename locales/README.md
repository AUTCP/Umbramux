# Umbramux Localization Architecture & AI Maintenance Guide (`A + B` Separation)

This document defines the authoritative localization architecture, file-splitting rules, incremental update pipeline, and AI soft-redline discipline for `locales/`. Source code files intentionally carry zero narrative comments; all operational rules live here.

---

## 1. Root Language vs. Translated Packs

- **`locales/en-US.json` (Root Master — ~6.3 KB, Never Split)**:
  - English is the **root source language**, not an add-on translation pack.
  - All Web UI English phrases (`1,280`), prefixes (`211`), and regex patterns (`28`) live directly in `webui/assets/*.html` and `*.js`.
  - `locales/en-US.json` only stores the `cli` (`49`) and `ui` (`43`) canonical root keys (`~6.3 KB`, `~128 lines`). It is never split into `locales/src/` and never processed by the B-layer translation pipeline.
- **18 Translated Packs (`zh-TW`, `zh-CN` + 16 Track-2 Packs)**:
  - **Track 1 (Built-in Embedded)**: `en-US`, `zh-CN`, `zh-TW` (embedded in compiled binaries via `locales/embed.go`; fallback chain `zh-TW -> zh-CN -> en-US`).
  - **Track 2 (External Plugin Packs)**: `ar-SA`, `de-DE`, `es-419`, `fa-IR`, `fr-FR`, `hbo` (unlisted), `hi-IN`, `id-ID`, `ja-JP`, `ko-KR`, `ms-MY` (`-> id-ID -> en-US`), `pt-BR`, `ru-RU`, `th-TH`, `tr-TR`, `vi-VN`.

---

## 2. Layer A — Static ~30 KB Source Shards & Lossless Bundler

Layer A solves single-file bloat (`168–242 KB` / `6,483 lines` per translated pack) without altering runtime loading, binary embedding, or the 5-Level Guard.

- **Directory Layout**:
  - `locales/en-US.json` — Root master (single file, ~6.3 KB).
  - `locales/src/<lang>/` — Editable source shards for **all 18 non-English languages** (`zh-TW`, `zh-CN`, and all 16 Track-2 languages):
    - `00_core.json`: `meta`, `scope_versions`, `cli`, `ui`, `regex`
    - `01_prefixes.json` (or `01_prefixes_01.json`, ... if ever > 30 KB): `prefixes`
    - `02_phrases_01.json`, `02_phrases_02.json`, ...: deterministic sorted `phrases` shards
  - `locales/<lang>.json` — Bundled release artifact consumed by `locales/embed.go`, `scripts/package.sh`, and runtime 5-Level Guard.
- **30 KB Target Cap (Round Down)**:
  - Every shard under `locales/src/<lang>/` targets **~30 KB (`<= 30,720 bytes`, rounding down)** so no shard becomes oversized or overly fragmented.
- **Layer A Commands (Pure Go stdlib)**:
  ```bash
  # Split all 18 non-English packs into <=30KB shards under locales/src/<lang>/
  go run ./scripts/i18n-patch -split-all

  # Split a single language
  go run ./scripts/i18n-patch -split -lang zh-TW

  # Losslessly bundle all locales/src/<lang>/ shards back to locales/<lang>.json + 5-Level Guard check
  go run ./scripts/i18n-patch -bundle-all

  # Dry-run verify bundle without writing
  go run ./scripts/i18n-patch -bundle-all -dry-run
  ```

---

## 3. Layer B — Track-1 Incremental Pipeline (`zh-TW` / `zh-CN` Only)

Layer B is strictly decoupled from Layer A and governs **routine feature updates**:

- **Scope**: Layer B ONLY tracks **Track 1** (`en-US` root master -> `zh-TW` incremental patch -> `zh-CN` deterministically derived via `zhconv.go` `-sync-zh-cn`).
- **Track-2 Isolation**: The 16 Track-2 languages are **never touched** during routine updates. They remain frozen and automatically protected by the 5-Level Guard (`scope_versions` + FNV-1a `src_hash`).
- **Standardized Freeze Discipline ("Maintainer Command Only")**:
  - Do **NOT** perform bulk key pruning, global dictionary reorganization, or Track-2 synchronization during minor/patch iterations.
  - Only execute full-catalog additions/removals or Track-2 syncs during an **integer major-version refactor** (e.g., `v1.0.0`, `v2.0.0`) or when **explicitly instructed by the maintainer**.
- **Layer B Commands**:
  ```bash
  # Extract Track-1 delta for zh-TW against root en-US (optional -extra-phrases & -out)
  go run ./scripts/i18n-patch -diff -lang zh-TW -out delta.json

  # Apply translated patch to zh-TW, derive zh-CN automatically, re-split Layer A shards
  go run ./scripts/i18n-patch -lang zh-TW -patch delta.json -sync-zh-cn -stamp-track1
  go run ./scripts/i18n-patch -split -lang zh-TW
  go run ./scripts/i18n-patch -split -lang zh-CN
  ```

---

## 4. AI Mandatory Soft-Redline Rule (`20 KB` Warning Threshold)

> **ATTENTION AI AGENTS (Read Before Modifying Locales or UI Strings):**
>
> - **`20 KB` (`20,480 bytes`) is a SOFT REDLINE for AI reporting — NOT a hard code blocker.**
> - Rationale: Locale shards and AI edit passes start becoming error-prone around **`~30 KB`**. Alerting at **`20 KB`** gives the maintainer early runway to schedule bloat control or consolidation before hitting 30 KB, without interrupting the task currently in progress.
> - **Required AI Behavior**:
>   1. When running Layer B (`-diff`) or editing extra/incremental locale files, if the extra/delta file exceeds **`20 KB` (`20,480 bytes`)**, **DO NOT abort or refuse the user's current code change**.
>   2. Finish the requested task normally.
>   3. **Explicitly notify the maintainer in your final chat response** with the exact measured size (e.g., *"Soft Redline Notice: the incremental/extra locale payload has reached XX.X KB (> 20 KB), approaching the ~30 KB risk zone; consider scheduling locale consolidation in upcoming iterations"*).
>   4. Wait for the maintainer's instructions on how to handle the bloat — never perform unrequested bulk pruning or Track-2 rewrites on your own.
