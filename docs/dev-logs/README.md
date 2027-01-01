# Umbramux — Development Logs & Versioning Policy (`v1.0+`)

> **Authoritative In-Repository Log Policy**: Starting from **`v1.0.0`**, all active technical development logs live inside this directory (`docs/dev-logs/`). Every file in this tree must remain strictly technical, public-audit-ready, and free of personal identifiers, real IPs, credentials, or local filesystem paths.

For the condensed pre-1.0 origin story and architectural evolution (`v0.1` → `v0.9.8`), see [`docs/ORIGIN_STORY.md`](../ORIGIN_STORY.md).

---

## 1. Three-Digit SemVer Semantics (`vX.Y.Z`)

| Digit | Role | Meaning | Archiving Trigger |
| :---: | :--- | :--- | :--- |
| **`X`** | Major | Architectural generation (`1`). Stays fixed in normal operation. | Rare generational shift |
| **`Y`** | Minor | Complete development cycle (`1.0`, `1.1`, `1.2`, ...). | **Archive trigger**: move `vX.Y/` into `archive/vX.Y/` only when `Y` increments |
| **`Z`** | Patch | Incremental iteration, fix, or polish (`1.0.0` → `1.0.1`). | **Do not archive**; append inside the active `vX.Y/` folder |

---

## 2. Directory Layout

```text
docs/dev-logs/
├── README.md        # This policy & active minor pointer
├── v1.0/            # ACTIVE minor cycle (DEV_LOG.md, CHANGELOG.md)
└── archive/         # Completed minor cycles (moved here ONLY when Y changes)
    └── README.md
```

- **Current Active Minor Folder**: [`v1.0/`](v1.0/)
- **When `v1.1.0` begins**:
  1. Move `docs/dev-logs/v1.0/` → `docs/dev-logs/archive/v1.0/`.
  2. Create `docs/dev-logs/v1.1/` with fresh `DEV_LOG.md` and `CHANGELOG.md`.
  3. Update the active pointer in this file and `docs/dev-logs/archive/README.md`.
