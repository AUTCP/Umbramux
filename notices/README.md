# `notices/` — Maintainer-Authored Release Dev Status & Official Announcements

> **IMPORTANT NOTICE FOR AI ASSISTANTS / AUTOMATION TOOLS — DO NOT TOUCH `dev-status.md` OR `announcement.md`!**
>
> **These two files are authored and maintained exclusively by the human project maintainer. AI assistants and automation tools must never edit, populate, translate, polish, or overwrite `dev-status.md` or `announcement.md`.**

## What Each File Is

| File | Purpose | How Umbramux Uses It |
|---|---|---|
| **`dev-status.md`** | **Release Development Status** — Maintainer notes listing incomplete components, known limitations, or bugs in the current release. | Embedded into the compiled binary at build time via `notices/embed.go` (`//go:embed dev-status.md`) and displayed offline in the Web UI sidebar footer **Dev Status** modal (`GET /api/core/notices/dev-status`). |
| **`announcement.md`** | **Official Repository Announcement** — Maintainer-published status updates, release notices, or critical security/network advisories. | Fetched live from `https://raw.githubusercontent.com/<repo_slug>/main/notices/announcement.md` **only when the user opts in** (default OFF) or clicks manual **Check Now**. Background polling uses **3–4 hour randomized jitter** (180–240 min), enforces a **32 KiB** hard safety cap, and persists up to **3 unread notices** in an **AES-256-GCM encrypted & obfuscated local vault** (`cache/announcement.vault`). |
| **`embed.go`** | Go `//go:embed` bridge for `dev-status.md`. | Plumbing only; do not place announcement content here. |

## Maintainer Bracket Header Format (`announcement.md`)

Place 1 or 2 bracket header lines at the top of `notices/announcement.md` (maximum 256 bytes per line; plain text body starts after a blank line):

```markdown
[mode:3] [tier:general] [published:2027-01-01] [id:ANN-2027-001]
[affected:<=0.9.6] [mode:4] [tier:security]

### Release Notice Title
...
```

### Two-Line Precedence Rules
1. **Line 1 (Global Base Layer — visible to all versions)**: Sets the baseline `[mode:1~4]`, `[tier:general|security]`, `[published:YYYY-MM-DD]`, and `[id:...]`.
2. **Line 2 (Optional Conditional Override Layer)**: If the client's local version matches `[affected:<=X.Y.Z]` (or `<`, `=`, `all`), it overrides the effective `mode` and `tier` — e.g., legacy vulnerable panels (`<=0.9.6`) are escalated to `mode:4` emergency security popup, while newer patched panels (`0.9.7+`) stay at Line 1's `mode:3` (or `mode:1` silent).
3. **Maintainer Authority**: Whenever the effective `mode` resolves to **`1`**, clients treat the notice as **silent** (no auto-update alert, no icon blink, no popup — regardless of user slider level).

### Mode Scale (`1–4`)
- **`mode:1`**: Silent / archived (never blinks or pops up).
- **`mode:2`**: Routine version update notice (pops up only for users on Level 4).
- **`mode:3`**: Standard notice — major releases, holiday greetings, and important network security advisories (default Level 3 & 4 popup).
- **`mode:4`**: Critical security vulnerability or severe network disruption advisory (pops up immediately on next UI visit for Levels 2, 3 & 4, subject to independent Security 24h default / configurable 12–168h cooldown).
