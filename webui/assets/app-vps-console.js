(function () {
  "use strict";

  const UMX = (window.UMX = window.UMX || {});

  const TIER_META = {
    readonly: { level: 0, label: "TIER 0 · READONLY", cls: "badge-outline" },
    standard: { level: 1, label: "TIER 1 · STANDARD", cls: "badge-outline" },
    container_exec: { level: 2, label: "TIER 2 · CONTAINER EXEC", cls: "badge-dashed" },
    host_root: { level: 3, label: "TIER 3 · HOST ROOT", cls: "badge-solid" },
  };

  const QUICK_GROUPS = {
    system: {
      label: "System & HW",
      items: [
        { cmd: "status", run: true },
        { cmd: "hardware", run: true },
        { cmd: "tier", run: true },
        { cmd: "ports debug", run: true },
        { cmd: "modules ls", run: true },
        { cmd: "version", run: true },
      ],
    },
    proxy: {
      label: "Proxy & TLS",
      items: [
        { cmd: "proxy kernels", run: true },
        { cmd: "proxy preview xray vless-reality --port 443", run: true },
        { cmd: "nodes ls", run: true },
        { cmd: "certs ls", run: true },
        { cmd: "webstacks ls", run: true },
      ],
    },
    docker: {
      label: "Apps & Docker",
      items: [
        { cmd: "instances ls", run: true },
        { cmd: "container ls", run: true },
        { cmd: "container images", run: true },
        { cmd: "container networks", run: true },
        { cmd: "container volumes", run: true },
        { cmd: "container df", run: true },
        { cmd: "container sandboxes", run: true },
        { cmd: "container logs <name> --tail 80", run: false },
        { cmd: "container restart <name>", run: false },
      ],
    },
    config: {
      label: "Config & AI",
      items: [
        { cmd: "config export", run: true },
        { cmd: "config history", run: true },
        { cmd: "ai bundle --redact", run: true },
        { cmd: "fleet topology", run: true },
        { cmd: "help", run: true },
      ],
    },
    privileged: {
      label: "Privileged (Tier 2/3)",
      items: [
        { cmd: "container exec <name> -- uname -a", run: false, minTier: 2 },
        { cmd: "container exec <name> -- ls -la /workspace", run: false, minTier: 2 },
        { cmd: "host exec -- uname -a", run: false, minTier: 3 },
        { cmd: "host exec -- df -h", run: false, minTier: 3 },
        { cmd: "host exec -- ss -tulpn", run: false, minTier: 3 },
      ],
    },
  };

  const KNOWN_CMD_ROOTS = new Set([
    "status", "hardware", "version", "tier", "privilege", "modules", "ports",
    "proxy", "nodes", "certs", "webstacks", "sites", "instances", "container",
    "host", "config", "spec", "ai", "fleet", "help", "commands",
  ]);

  function inferCommandRisk(cmd) {
    const s = String(cmd || "").trim().toLowerCase().replace(/^umbramux\s+/, "");
    if (!s) return "READ";
    if (s.startsWith("host exec")) return "ROOT";
    if (s.startsWith("container exec")) return "PRIVILEGED";
    if (s.startsWith("config apply") || s.startsWith("spec apply")) {
      return s.includes("--dry-run") ? "DRY-RUN" : "WRITE";
    }
    if (/^(instances|container)\s+(start|stop|restart|reload|pull|prune)\b/.test(s)) {
      return "WRITE";
    }
    if (s.startsWith("proxy preview") || s.startsWith("config check") || s.startsWith("spec check") || s.startsWith("config validate") || s.startsWith("config diff") || s.startsWith("spec diff")) {
      return "DRY-RUN";
    }
    return "READ";
  }

  function currentUserLocale() {
    return UMX.locale || document.documentElement.lang || "en-US";
  }

  function clipText(str, maxLen) {
    const s = String(str || "");
    if (s.length <= maxLen) return s;
    return s.slice(0, maxLen) + "\n...[truncated]";
  }

  function extractCommandsFromAIText(rawText) {
    const text = String(rawText || "");
    const blocks = [];
    const fenceRe = /```([a-zA-Z0-9_-]*)\r?\n([\s\S]*?)```/g;
    let m;
    while ((m = fenceRe.exec(text)) !== null) {
      blocks.push({ lang: (m[1] || "").toLowerCase(), body: m[2] || "" });
    }
    const umxBlocks = blocks.filter((b) => b.lang === "umbramux" || b.lang === "umx");
    const chosen = umxBlocks.length ? umxBlocks : blocks;
    const rawLines = chosen.length
      ? chosen.flatMap((b) => b.body.split(/\r?\n/))
      : text.split(/\r?\n/);

    const seen = new Set();
    const out = [];
    for (let i = 0; i < rawLines.length; i++) {
      let line = rawLines[i].trim();
      if (!line || line.startsWith("#") || line.startsWith("//")) continue;
      line = line.replace(/^[$>]\s+/, "").replace(/^umbramux\s+/i, "").trim();
      if (!line) continue;
      const root = (line.split(/\s+/)[0] || "").toLowerCase();
      if (!chosen.length && !KNOWN_CMD_ROOTS.has(root)) continue;
      if (chosen.length && !KNOWN_CMD_ROOTS.has(root)) continue;
      if (seen.has(line)) continue;
      seen.add(line);
      out.push(line);
      if (out.length >= 15) break;
    }
    return out;
  }

  function renderHumanConsoleData(env) {
    if (!env) return "";
    if (!env.ok && !env.requires_confirmation) {
      return `<div class="card stack-sm" style="border-style:dashed">
        <div class="row-between">
          <strong>${UMX.esc(env.error_code || "ERROR")}</strong>
          <span class="badge badge-dashed">${UMX.esc(env.risk || "BLOCKED")}</span>
        </div>
        <div class="small">${UMX.esc(env.error || "Command failed")}</div>
        ${env.hint ? `<div class="small muted mono" style="word-break:break-word">${UMX.esc(env.hint)}</div>` : ""}
      </div>`;
    }
    if (env.requires_confirmation) {
      const riskLabel = UMX.esc(env.risk || "WRITE");
      const changes = (env.data && env.data.diff && env.data.diff.changes) || null;
      let detailBlock = "";
      if (Array.isArray(changes)) {
        const rows = changes.map((c) => `<tr><td class="mono small">${UMX.esc(c.section)}</td><td class="mono small">${UMX.esc(c.key)}</td><td><span class="badge badge-outline">${UMX.esc(c.action)}</span></td><td class="small">${UMX.esc(c.detail || "")}</td></tr>`).join("") || `<tr><td colspan="4" class="small muted">No structural changes detected.</td></tr>`;
        detailBlock = `<div class="table-wrap"><table><thead><tr><th>Section</th><th>Key</th><th>Action</th><th>Detail</th></tr></thead><tbody>${rows}</tbody></table></div>`;
      } else if (env.data && typeof env.data === "object") {
        const rows = Object.entries(env.data).map(([k, v]) => `<tr><td class="mono small"><strong>${UMX.esc(k)}</strong></td><td class="mono small" style="word-break:break-all">${UMX.esc(typeof v === "object" ? JSON.stringify(v) : String(v ?? ""))}</td></tr>`).join("");
        detailBlock = `<div class="table-wrap"><table><thead><tr><th>Field</th><th>Value</th></tr></thead><tbody>${rows}</tbody></table></div>`;
      }
      return `<div class="card stack-sm" style="border-width:2px">
        <div class="row-between">
          <strong>Confirmation Required (${riskLabel})</strong>
          <span class="badge badge-solid">${riskLabel}</span>
        </div>
        <div class="small muted">${UMX.esc(env.hint || "Review details below before executing.")}</div>
        ${detailBlock}
        <div class="row-end">
          <button type="button" class="btn btn-primary btn-sm" onclick="UMX.runVPSConsoleCommand(true)">Confirm &amp; Execute</button>
        </div>
      </div>`;
    }
    const d = env.data;
    if (d && typeof d === "object" && !Array.isArray(d) && typeof d.output === "string") {
      const meta = [];
      if (d.container) meta.push(`container=${d.container}`);
      if (d.instance_id) meta.push(`instance=${d.instance_id}`);
      if (d.exit_code !== undefined) meta.push(`exit=${d.exit_code}`);
      if (d.duration_ms !== undefined) meta.push(`${d.duration_ms}ms`);
      if (d.truncated) meta.push("truncated");
      return `<div class="stack-xs">
        ${meta.length ? `<div class="small mono muted">${UMX.esc(meta.join(" · "))}</div>` : ""}
        <pre class="code-box ltr-tech" style="max-height:360px;white-space:pre-wrap;word-break:break-word">${UMX.esc(d.output || "(no output)")}</pre>
      </div>`;
    }
    if (d && Array.isArray(d.fleet_results)) {
      const rows = d.fleet_results.map((r) => `<tr><td class="mono small">${UMX.esc(r.server_name || r.server_id)}</td><td><span class="badge ${r.ok ? "badge-solid" : "badge-dashed"}">${r.ok ? "OK" : UMX.esc(r.error_code || "ERR")}</span></td><td class="small mono">${UMX.esc(r.error || JSON.stringify(r.data || {}).slice(0, 140))}</td></tr>`).join("");
      return `<div class="table-wrap"><table><thead><tr><th>Server</th><th>Status</th><th>Summary</th></tr></thead><tbody>${rows}</tbody></table></div>`;
    }
    if (Array.isArray(d)) {
      if (!d.length) return `<div class="small muted">Empty result (0 items).</div>`;
      const keys = Object.keys(d[0] || {}).slice(0, 6);
      const thead = keys.map((k) => `<th>${UMX.esc(k)}</th>`).join("");
      const tbody = d.slice(0, 60).map((item) => `<tr>${keys.map((k) => `<td class="mono small">${UMX.esc(typeof item[k] === "object" ? JSON.stringify(item[k]) : String(item[k] ?? ""))}</td>`).join("")}</tr>`).join("");
      return `<div class="table-wrap"><table><thead><tr>${thead}</tr></thead><tbody>${tbody}</tbody></table></div>`;
    }
    if (d && typeof d === "object") {
      const rows = Object.entries(d).slice(0, 32).map(([k, v]) => `<tr><td class="mono small"><strong>${UMX.esc(k)}</strong></td><td class="mono small" style="word-break:break-all">${UMX.esc(typeof v === "object" ? JSON.stringify(v) : String(v ?? ""))}</td></tr>`).join("");
      return `<div class="table-wrap"><table><thead><tr><th>Field</th><th>Value</th></tr></thead><tbody>${rows}</tbody></table></div>`;
    }
    return `<pre class="code-box">${UMX.esc(String(d ?? ""))}</pre>`;
  }

  const REDACTION_META = {
    full: {
      label: "Full Redact (Default)",
      desc: "Level 1 (Full Redact): Masks public IP, node IPs/domains, SNI, panel paths, usernames, and all node secrets. Safe for any public AI chat.",
      warn: false,
    },
    partial: {
      label: "Partial (Keep IP)",
      desc: "Level 2 (Partial Redact): Keeps real host IP, node IPs/domains, SNI, and ports for datacenter/ASN/routing diagnosis. Still masks passwords, UUIDs, keys, usernames, and panel paths.",
      warn: false,
    },
    none: {
      label: "No Redact (Full Raw)",
      desc: "WARNING — Level 3 (No Redact): Exposes real IPs, admin username, panel paths, and full raw node configs (UUID, password, public keys, extra params). Only paste into trusted private AI chats.",
      warn: true,
    },
  };

  Object.assign(UMX, {
    _consoleCatalog: null,
    _consoleTier: "standard",
    _consoleTierLevel: 1,
    _consoleGroup: "system",
    _consoleViewMode: "human",
    _consoleRedaction: "full",
    _consoleLastEnv: null,
    _consoleTurnHistory: [],
    _consoleTurnSeq: 0,
    _consoleStandalone: false,
    _consoleHistory: [],
    _consoleHistIdx: -1,
    _consoleLastAIPrompt: "",
    _consoleExtractedCmds: [],

    setConsoleRedaction(mode) {
      const m = REDACTION_META[mode] ? mode : "full";
      UMX._consoleRedaction = m;
      document.querySelectorAll("[data-console-redact]").forEach((btn) => {
        btn.classList.toggle("active", btn.getAttribute("data-console-redact") === m);
      });
      const info = REDACTION_META[m];
      const descEl = document.getElementById("console-redact-desc");
      if (descEl) {
        descEl.textContent = info.desc;
        descEl.style.borderStyle = info.warn ? "solid" : "dashed";
        descEl.style.fontWeight = info.warn ? "600" : "";
      }
      const prevEl = document.getElementById("console-ai-preview-text");
      if (prevEl) prevEl.value = "";
    },

    async fetchConsoleMeta() {
      try {
        const res = await UMX.api("GET", "/console/commands", undefined, { localOnly: true, ignoreAuthRedirect: UMX._consoleStandalone });
        UMX._consoleCatalog = (res && Array.isArray(res.commands)) ? res.commands : [];
        if (res && res.privilege_tier) UMX._consoleTier = res.privilege_tier;
        if (res && typeof res.tier_level === "number") UMX._consoleTierLevel = res.tier_level;
        return true;
      } catch {
        UMX._consoleCatalog = UMX._consoleCatalog || [];
        return false;
      }
    },

    async openControlConsole() {
      if (UMX._consoleStandalone) {
        const root = document.getElementById("control-console-root");
        if (root) return UMX.mountStandaloneControlConsole(root);
      }
      await Promise.all([UMX.loadServers(), UMX.fetchConsoleMeta()]);
      const bodyHTML = await UMX.renderVPSConsoleTab();
      UMX.openModal(
        "Control Console",
        "Unified tiered command control & AI text-relay workflow across Umbramux UI, Docker & host VPS",
        bodyHTML,
        "",
        true
      );
      setTimeout(() => document.getElementById("console-cmd-input")?.focus(), 0);
    },

    openControlConsoleWindow() {
      const q = new URLSearchParams();
      const target = document.getElementById("console-target-sel")?.value || UMX.activeServer || "local";
      q.set("target", target);
      q.set("redaction", UMX._consoleRedaction || "full");
      if (UMX.activeTab) q.set("tab", UMX.activeTab);
      const url = `${UMX.basePath || ""}/control-console.html?${q.toString()}`;
      const popup = window.open(url, "umx_control_console", "width=1180,height=820,resizable=yes,scrollbars=yes");
      if (popup) {
        try { popup.focus(); } catch {}
        return;
      }
      UMX.toast("Pop-up blocked by browser; keeping inline Control Console open.");
    },

    syncStandaloneTierBadge() {
      const badge = document.getElementById("cc-tier-badge");
      if (badge) {
        const ti = TIER_META[UMX._consoleTier] || TIER_META.standard;
        badge.textContent = ti.label;
        badge.className = "badge " + ti.cls;
      }
    },

    async mountStandaloneControlConsole(rootEl) {
      UMX._consoleStandalone = true;
      if (!UMX._consoleStandaloneInit) {
        UMX._consoleStandaloneInit = true;
        const params = new URLSearchParams(window.location.search);
        const qRed = params.get("redaction");
        if (qRed && REDACTION_META[qRed]) UMX._consoleRedaction = qRed;
        const qTarget = params.get("target");
        if (qTarget) UMX.activeServer = qTarget;
        const qTab = params.get("tab");
        if (qTab) UMX.activeTab = qTab;
      }
      const [, metaOK] = await Promise.all([UMX.loadServers().catch(() => {}), UMX.fetchConsoleMeta()]);
      if (rootEl) {
        if (!metaOK) {
          rootEl.innerHTML = `<div class="card stack-sm" style="border-style:dashed"><strong>Session Expired or Unauthorized</strong><div class="small muted">Please sign in from the main Umbramux panel first, then click Refresh.</div></div>`;
          return;
        }
        rootEl.innerHTML = await UMX.renderVPSConsoleTab();
        if (typeof UMX.applyViewTranslations === "function") UMX.applyViewTranslations(rootEl);
      }
      UMX.syncStandaloneTierBadge();
      setTimeout(() => document.getElementById("console-cmd-input")?.focus(), 0);
    },

    renderConsoleQuickChips() {
      const grp = QUICK_GROUPS[UMX._consoleGroup] || QUICK_GROUPS.system;
      const lvl = UMX._consoleTierLevel;
      return grp.items
        .map((it) => {
          const locked = it.minTier && lvl < it.minTier;
          const lockTag = it.minTier ? (locked ? ` [T${it.minTier} LOCKED]` : ` [T${it.minTier}]`) : "";
          const action = it.run
            ? `UMX.setConsoleCommand(${UMX.jsArg(it.cmd)}, true)`
            : `UMX.setConsoleCommand(${UMX.jsArg(it.cmd)}, false)`;
          return `<button type="button" class="btn btn-sm ltr-tech" style="${locked ? "opacity:0.65;border-style:dashed" : ""}" onclick="${action}">${UMX.esc(it.cmd + lockTag)}</button>`;
        })
        .join("");
    },

    switchConsoleGroup(key) {
      if (!QUICK_GROUPS[key]) return;
      UMX._consoleGroup = key;
      document.querySelectorAll("[data-console-grp]").forEach((btn) => {
        btn.classList.toggle("active", btn.getAttribute("data-console-grp") === key);
      });
      const wrap = document.getElementById("console-quick-chips");
      if (wrap) wrap.innerHTML = UMX.renderConsoleQuickChips();
    },

    async buildAIKickoffPrompt() {
      const loc = currentUserLocale();
      const target = document.getElementById("console-target-sel")?.value || UMX.activeServer || "local";
      const tab = UMX.activeTab || "overview";
      const mode = REDACTION_META[UMX._consoleRedaction] ? UMX._consoleRedaction : "full";
      const goal = (document.getElementById("console-ai-goal")?.value || "").trim();

      const qs = new URLSearchParams({ redaction: mode, locale: loc, target, tab }).toString();
      const res = await UMX.api("GET", `/ai/kickoff?${qs}`, undefined, { localOnly: true });
      if (res && res.privilege_tier) {
        UMX._consoleTier = res.privilege_tier;
        UMX._consoleTierLevel = (TIER_META[res.privilege_tier] || TIER_META.standard).level;
      }
      let text = (res && res.prompt) ? String(res.prompt) : "";
      if (UMX._consoleLastEnv) {
        text += [
          "",
          "## LATEST CONTROL CONSOLE OUTPUT (ATTACHED BY USER)",
          `- Command: \`${UMX._consoleLastEnv.command || ""}\` | Status: ${UMX._consoleLastEnv.ok ? "OK" : (UMX._consoleLastEnv.error_code || "ERROR")}`,
          "```json",
          clipText(JSON.stringify(UMX._consoleLastEnv, null, 2), 3000),
          "```",
        ].join("\n");
      }
      text += "\n\n## USER GOAL / ISSUE\n" + (goal || "(Describe what you want the AI to diagnose, configure, or teach you below.)");
      return {
        text,
        charCount: text.length,
        redactionLevel: (res && res.redaction_level) || mode,
      };
    },

    formatConsoleTurnForRelay(heading, turn, maxLen) {
      if (!turn || !turn.env) {
        return heading + "\n(None — only 1 command turn executed so far.)";
      }
      const env = turn.env;
      const d = env.data;
      let body = "";
      if (!env.ok && !env.requires_confirmation) {
        body = "Error: " + (env.error_code || "ERROR") + " — " + (env.error || "") + (env.hint ? "\nHint: " + env.hint : "");
      } else if (d && typeof d === "object" && !Array.isArray(d) && typeof d.output === "string") {
        body = clipText(d.output || "(no output)", maxLen);
      } else {
        body = clipText(JSON.stringify(d ?? env, null, 2), maxLen);
      }
      const lines = [
        heading,
        "- Turn: #" + turn.seq + " (" + turn.timestamp + ")",
        "- Input Command: `" + turn.command + "`",
        "- Target: `" + (env.target || turn.target || "local") + "` | Tier: `" + (env.active_tier || UMX._consoleTier) + "` | Risk: `" + (env.risk || "READ") + "` | Status: `" + (env.ok ? "OK" : (env.error_code || "HALTED")) + "`",
        "```",
        body,
        "```",
      ];
      if (env.redaction_notice) {
        lines.push("> " + env.redaction_notice);
      }
      return lines.join("\n");
    },

    buildAIResultRelayPrompt() {
      const hist = UMX._consoleTurnHistory;
      const latest = hist.length ? hist[hist.length - 1] : (UMX._consoleLastEnv ? { seq: 1, timestamp: new Date().toISOString(), command: UMX._consoleLastEnv.command || "", target: UMX._consoleLastEnv.target || "local", env: UMX._consoleLastEnv } : null);
      if (!latest) return "";
      const prev = hist.length >= 2 ? hist[hist.length - 2] : null;
      const loc = currentUserLocale();
      const target = document.getElementById("console-target-sel")?.value || UMX.activeServer || "local";
      const redMode = UMX._consoleRedaction || "full";
      const stateBlock = [
        "## 1. Current State",
        "- Interface Locale: `" + loc + "`",
        "- Active Target Host: `" + target + "`",
        "- Active Privilege Tier: `" + UMX._consoleTier + "` (Level " + UMX._consoleTierLevel + ")",
        "- Active Redaction Mode: `" + redMode + "`",
        "- Recorded Command Turns: " + hist.length + " (Anti-overflow window: always relaying last 2 complete input+response turns)",
        "- Snapshot Time: " + new Date().toISOString(),
      ].join("\n");
      const prevBlock = UMX.formatConsoleTurnForRelay("## 2. Previous Turn (Input Command + Response)", prev, 3200);
      const latestBlock = UMX.formatConsoleTurnForRelay("## 3. Latest Turn (Input Command + Response)", latest, 4000);
      return [
        "# Umbramux Command Result Relay (3-Block Bounded Context)",
        "",
        stateBlock,
        "",
        prevBlock,
        "",
        latestBlock,
        "",
        "Please analyze these 2 turns and current state in `" + loc + "`, then reply with the next exact Umbramux command(s) in a ```umbramux code block (or confirm the issue is resolved).",
      ].join("\n");
    },

    async copyAIKickoffPrompt() {
      try {
        UMX.toast("Building full AI Kickoff Prompt...");
        const built = await UMX.buildAIKickoffPrompt();
        UMX._consoleLastAIPrompt = built.text;
        const prevEl = document.getElementById("console-ai-preview-text");
        if (prevEl) prevEl.value = built.text;
        const metaEl = document.getElementById("console-ai-preview-meta");
        if (metaEl) metaEl.textContent = `Redaction: ${built.redactionLevel} · ${built.charCount.toLocaleString()} chars`;
        UMX.copyText(built.text, `AI Kickoff Prompt copied (${built.redactionLevel} · ${built.charCount.toLocaleString()} chars)`);
      } catch (err) {
        UMX.toast("Kickoff prompt failed: " + err.message);
      }
    },

    copyAIResultRelay() {
      if (!UMX._consoleLastEnv) {
        UMX.toast("Run at least one command first, or use Copy AI Kickoff Prompt.");
        return;
      }
      const promptText = UMX.buildAIResultRelayPrompt();
      UMX._consoleLastAIPrompt = promptText;
      const prevEl = document.getElementById("console-ai-preview-text");
      if (prevEl) prevEl.value = promptText;
      const metaEl = document.getElementById("console-ai-preview-meta");
      if (metaEl) metaEl.textContent = `Result Relay · ${promptText.length.toLocaleString()} chars`;
      UMX.copyText(promptText, "Result relay copied — paste back into AI chat");
    },

    async toggleAIPromptPreview() {
      const box = document.getElementById("console-ai-preview-box");
      if (!box) return;
      const willShow = box.classList.contains("hidden");
      box.classList.toggle("hidden");
      if (willShow) {
        const el = document.getElementById("console-ai-preview-text");
        if (el && !el.value) {
          try {
            const built = await UMX.buildAIKickoffPrompt();
            el.value = built.text;
            UMX._consoleLastAIPrompt = built.text;
            const metaEl = document.getElementById("console-ai-preview-meta");
            if (metaEl) metaEl.textContent = `Redaction: ${built.redactionLevel} · ${built.charCount.toLocaleString()} chars`;
          } catch (err) {
            el.value = "Failed to build preview: " + err.message;
          }
        }
      }
    },

    toggleAIPasteBox() {
      const box = document.getElementById("console-ai-paste-box");
      if (!box) return;
      box.classList.toggle("hidden");
      if (!box.classList.contains("hidden")) {
        document.getElementById("console-ai-paste-input")?.focus();
      }
    },

    extractAICommandsFromPaste() {
      const raw = document.getElementById("console-ai-paste-input")?.value || "";
      const cmds = extractCommandsFromAIText(raw);
      UMX._consoleExtractedCmds = cmds;
      const host = document.getElementById("console-ai-extracted-list");
      if (!host) return;
      if (!cmds.length) {
        host.innerHTML = `<div class="small muted">No runnable Umbramux commands found. Ask AI to wrap commands in a <code>\`\`\`umbramux</code> code block.</div>`;
        return;
      }
      host.innerHTML = cmds
        .map((cmd) => {
          const risk = inferCommandRisk(cmd);
          const badgeCls = risk === "ROOT" || risk === "WRITE" ? "badge-solid" : risk === "PRIVILEGED" || risk === "DRY-RUN" ? "badge-dashed" : "badge-outline";
          const hasPlaceholder = /<[^>]+>/.test(cmd);
          return `<div class="row-between" style="gap:6px;padding:4px 0;border-top:1px dashed var(--border)">
            <div class="row" style="gap:6px;min-width:0;flex:1">
              <span class="badge ${badgeCls}">${UMX.esc(risk)}</span>
              <code class="small ltr-tech" style="word-break:break-all">${UMX.esc(cmd)}</code>
            </div>
            <div class="row" style="gap:4px">
              <button type="button" class="btn btn-sm" onclick="UMX.setConsoleCommand(${UMX.jsArg(cmd)}, false)">Fill</button>
              <button type="button" class="btn btn-primary btn-sm" onclick="UMX.setConsoleCommand(${UMX.jsArg(cmd)}, ${hasPlaceholder ? "false" : "true"})">${hasPlaceholder ? "Edit" : "Run"}</button>
            </div>
          </div>`;
        })
        .join("");
    },

    async renderVPSConsoleTab() {
      if (!UMX._consoleCatalog) {
        await UMX.fetchConsoleMeta();
      }
      const tierInfo = TIER_META[UMX._consoleTier] || TIER_META.standard;
      const tagSet = new Set();
      (UMX.servers || []).forEach((s) => (s.tags || []).forEach((t) => tagSet.add(t)));
      const targetOpts = [
        `<option value="local" ${UMX.activeServer === "local" ? "selected" : ""}>local (Current Host)</option>`,
        ...(UMX.servers || []).filter((s) => !s.is_local).map((s) => `<option value="${UMX.esc(s.id)}" ${UMX.activeServer === s.id ? "selected" : ""}>${UMX.esc(s.name)} (${UMX.esc(s.id)} \u00b7 ${UMX.esc(s.role || "child")})</option>`),
        ...Array.from(tagSet).map((t) => `<option value="tag:${UMX.esc(t)}">tag:${UMX.esc(t)} (Tag Group)</option>`),
        `<option value="all">all (All Registered Hosts)</option>`,
      ].join("");

      const dataOpts = (UMX._consoleCatalog || []).map((c) => `<option value="${UMX.esc(c.command)}">${UMX.esc(c.risk + " [" + (c.required_tier || "readonly") + "] - " + c.summary)}</option>`).join("");
      const groupTabs = Object.entries(QUICK_GROUPS)
        .map(([k, g]) => `<button type="button" data-console-grp="${UMX.esc(k)}" class="seg-btn ${UMX._consoleGroup === k ? "active" : ""}" onclick="UMX.switchConsoleGroup(${UMX.jsArg(k)})">${UMX.esc(g.label)}</button>`)
        .join("");

      return `
        <div class="stack-sm">
          <div class="card stack-xs" style="border-style:dashed">
            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <div class="row" style="gap:8px;flex-wrap:wrap">
                <span class="badge ${tierInfo.cls}">${UMX.esc(tierInfo.label)}</span>
                <span class="small muted">Tier 2 (Docker Exec) &amp; Tier 3 (Host Root) can only be unlocked from the server SSH terminal (anti-escalation).</span>
              </div>
              <div class="row" style="gap:6px">
                ${UMX._consoleStandalone ? "" : `<button type="button" id="console-popout-btn" class="btn btn-sm" onclick="UMX.openControlConsoleWindow()">Pop Out Window &#8599;</button>`}
                <button type="button" class="btn btn-sm" onclick="UMX.openControlConsole()">Refresh Tier</button>
              </div>
            </div>
            <details>
              <summary class="small muted" style="cursor:pointer">Unlock / Lock Higher Privilege Commands (Server SSH / 9-Section Menu)</summary>
              <div class="stack-xs" style="margin-top:6px">
                <div class="row-between small mono"><span>9-Section Menu: <code>um-ui</code> &rarr; <code>33</code></span><button type="button" class="btn btn-sm" onclick="UMX.copyText('um-ui','Copied')">Copy</button></div>
                <div class="row-between small mono"><span>Unlock Tier 2 (Docker Exec): <code>umbramux console tier set container_exec</code></span><button type="button" class="btn btn-sm" onclick="UMX.copyText('umbramux console tier set container_exec','Copied')">Copy</button></div>
                <div class="row-between small mono"><span>Unlock Tier 3 (Host Root): <code>umbramux console tier set host_root --confirm</code></span><button type="button" class="btn btn-sm" onclick="UMX.copyText('umbramux console tier set host_root --confirm','Copied')">Copy</button></div>
                <div class="row-between small mono"><span>Quick Lock to Standard: <code>umbramux console tier lock</code></span><button type="button" class="btn btn-sm" onclick="UMX.copyText('umbramux console tier lock','Copied')">Copy</button></div>
              </div>
            </details>
          </div>

          <div class="card stack-xs">
            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <div>
                <div class="card-title" style="margin:0">AI Copy-Paste Relay Loop (Works with Any Web AI)</div>
                <div class="small muted">One-click self-contained manual + live state + proxy nodes prompt so even web-only AIs without GitHub access can guide and debug your server.</div>
              </div>
              <div class="row" style="gap:6px;flex-wrap:wrap">
                <button type="button" id="console-ai-kickoff-btn" class="btn btn-primary btn-sm" onclick="UMX.copyAIKickoffPrompt()">1. Copy AI Kickoff Prompt</button>
                <button type="button" id="console-ai-result-btn" class="btn btn-sm" onclick="UMX.copyAIResultRelay()">2. Copy Result for AI</button>
                <button type="button" id="console-ai-paste-btn" class="btn btn-sm" onclick="UMX.toggleAIPasteBox()">3. Paste AI Reply</button>
                <button type="button" class="btn btn-sm" onclick="UMX.toggleAIPromptPreview()">Preview</button>
              </div>
            </div>
            <div class="row-between" style="flex-wrap:wrap;gap:8px;padding-top:4px">
              <span class="small"><strong>Redaction Mode</strong></span>
              <div class="seg-control" id="console-redact-group">
                <button type="button" data-console-redact="full" class="seg-btn ${UMX._consoleRedaction === "full" ? "active" : ""}" onclick="UMX.setConsoleRedaction('full')">1. Full Redact (Default)</button>
                <button type="button" data-console-redact="partial" class="seg-btn ${UMX._consoleRedaction === "partial" ? "active" : ""}" onclick="UMX.setConsoleRedaction('partial')">2. Partial (Keep IP)</button>
                <button type="button" data-console-redact="none" class="seg-btn ${UMX._consoleRedaction === "none" ? "active" : ""}" onclick="UMX.setConsoleRedaction('none')">3. No Redact (Full Raw)</button>
              </div>
            </div>
            <div id="console-redact-desc" class="card-dashed small muted" style="padding:6px 10px;${(REDACTION_META[UMX._consoleRedaction] || REDACTION_META.full).warn ? "border-style:solid;font-weight:600" : ""}">${UMX.esc((REDACTION_META[UMX._consoleRedaction] || REDACTION_META.full).desc)}</div>
            <input id="console-ai-goal" placeholder="Optional goal / issue for AI (auto-appended to Kickoff Prompt, e.g. 'Port 443 not reachable, help diagnose')" />
            <details id="console-usage-guide">
              <summary class="small muted" style="cursor:pointer">How to Use Control Console &amp; AI Relay (Step-by-Step Guide)</summary>
              <div class="stack-xs small" style="margin-top:8px;padding:8px 10px;border:1px dashed var(--border);border-radius:var(--radius-sm)">
                <div><strong>What This Console Does</strong></div>
                <div class="muted">Control Console is a unified command interface for managing your entire Umbramux server from one place: system health, hardware telemetry, proxy kernels and nodes, ports and TLS certificates, web stacks, Docker containers and Linux sandboxes, multi-VPS fleet targets, and optional host shell execution.</div>
                <div><strong>How to Run the AI Text-Relay Loop (No API Key Required)</strong></div>
                <div class="muted">1. Choose your Redaction Mode above: Full Redact (default, hides IPs and all secrets), Partial (keeps host and node IPs/domains for datacenter, ASN, or routing scoring while hiding passwords and keys), or No Redact (exposes full raw node configs, IPs, and admin username for deep private debugging).</div>
                <div class="muted">2. Optionally enter your question or problem in the Goal box, then click 1. Copy AI Kickoff Prompt and paste it into any web AI chat (Gemini, ChatGPT, Claude, etc.). The prompt bundles the Umbramux GitHub repository address, complete product architecture, every command with examples, your live system state, and your provisioned proxy node types so the AI is immediately warmed up even without internet or GitHub access.</div>
                <div class="muted">3. When the AI replies with a fenced umbramux command block, click 3. Paste AI Reply, paste the response, and click Extract Commands. You can click Run on read-only checks or Fill to inspect commands before executing.</div>
                <div class="muted">4. After running a command, click 2. Copy Result for AI (or Copy for AI on the output panel) and paste the output back to the AI. Repeat until your task or troubleshooting is complete.</div>
                <div><strong>Safety &amp; 4-Tier Privilege Lock</strong></div>
                <div class="muted">By default the console runs at Tier 1 (Standard): read diagnostics work immediately, and writes require confirmation. Tier 2 (Docker Container Exec) and Tier 3 (Host Root Exec) are locked by default and can never be unlocked from the Web UI or by AI commands — you must unlock them directly in your server SSH terminal via um-ui -&gt; 33 or umbramux console tier set.</div>
              </div>
            </details>
            <div id="console-ai-paste-box" class="stack-xs hidden" style="margin-top:4px">
              <textarea id="console-ai-paste-input" rows="4" class="ltr-tech" placeholder="Paste the AI reply here (containing a \`\`\`umbramux code block or commands) and click Extract Commands..."></textarea>
              <div class="row-between">
                <span class="small muted">Extracted commands never auto-execute writes; Tier &amp; confirmation guards stay active.</span>
                <button type="button" class="btn btn-primary btn-sm" onclick="UMX.extractAICommandsFromPaste()">Extract Commands</button>
              </div>
              <div id="console-ai-extracted-list" class="stack-xs"></div>
            </div>
            <div id="console-ai-preview-box" class="stack-xs hidden" style="margin-top:4px">
              <div id="console-ai-preview-meta" class="small mono muted"></div>
              <textarea id="console-ai-preview-text" rows="8" class="ltr-tech" readonly>${UMX.esc(UMX._consoleLastAIPrompt || "")}</textarea>
            </div>
          </div>

          <div class="card stack-sm">
            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <div class="seg-control" style="flex-wrap:wrap">${groupTabs}</div>
              <div class="row" style="gap:6px">
                <span id="console-risk-badge" class="badge badge-outline">READ</span>
                <div class="seg-control">
                  <button type="button" id="console-view-human" class="seg-btn ${UMX._consoleViewMode === "human" ? "active" : ""}" onclick="UMX.toggleConsoleViewMode('human')">Human View</button>
                  <button type="button" id="console-view-json" class="seg-btn ${UMX._consoleViewMode === "json" ? "active" : ""}" onclick="UMX.toggleConsoleViewMode('json')">JSON Envelope</button>
                </div>
              </div>
            </div>
            <div id="console-quick-chips" class="row" style="flex-wrap:wrap;gap:5px">${UMX.renderConsoleQuickChips()}</div>
            <div class="grid-3" style="gap:8px">
              <label class="field"><span>Target Host / Group</span><select id="console-target-sel">${targetOpts}</select></label>
              <label class="field" style="grid-column:span 2"><span>Command (Up/Down for history, Enter to run)</span>
                <div class="row" style="gap:6px">
                  <input id="console-cmd-input" class="ltr-tech" style="flex:1" list="console-cmd-list" placeholder="e.g. hardware, container ls, container exec box -- uname -a, host exec -- df -h" oninput="UMX.updateConsoleRisk()" onkeydown="UMX.handleConsoleKeydown(event)" />
                  <datalist id="console-cmd-list">${dataOpts}</datalist>
                  <button type="button" class="btn btn-primary btn-sm" onclick="UMX.runVPSConsoleCommand(false)">Execute</button>
                </div>
              </label>
            </div>
            <details id="console-payload-box">
              <summary class="small muted" style="cursor:pointer">Optional core/v1 JSON Payload (for config check / diff / apply)</summary>
              <div class="stack-sm" style="margin-top:6px">
                <div class="row-end"><button type="button" class="btn btn-sm" onclick="UMX.loadSpecIntoConsole()">Load Local core/v1</button></div>
                <textarea id="console-payload-input" rows="5" class="ltr-tech" placeholder='{"schema_version":"core/v1",...}'></textarea>
              </div>
            </details>
          </div>
          <div id="console-output-wrap" class="stack-sm">
            ${UMX._consoleLastEnv ? UMX.renderConsoleOutputBlock(UMX._consoleLastEnv) : `<div class="card-dashed small muted">Select a quick command above or enter any Umbramux control command. Output supports one-click AI relay copy and JSON envelope copy.</div>`}
          </div>
        </div>`;
    },

    handleConsoleKeydown(e) {
      const el = e.target;
      if (e.key === "Enter") {
        e.preventDefault();
        UMX.runVPSConsoleCommand(false);
        return;
      }
      if (e.key === "ArrowUp" && UMX._consoleHistory.length) {
        e.preventDefault();
        if (UMX._consoleHistIdx < UMX._consoleHistory.length - 1) UMX._consoleHistIdx++;
        el.value = UMX._consoleHistory[UMX._consoleHistory.length - 1 - UMX._consoleHistIdx] || "";
        UMX.updateConsoleRisk();
      } else if (e.key === "ArrowDown") {
        e.preventDefault();
        if (UMX._consoleHistIdx > 0) {
          UMX._consoleHistIdx--;
          el.value = UMX._consoleHistory[UMX._consoleHistory.length - 1 - UMX._consoleHistIdx] || "";
        } else {
          UMX._consoleHistIdx = -1;
          el.value = "";
        }
        UMX.updateConsoleRisk();
      }
    },

    renderConsoleOutputBlock(env) {
      const jsonStr = JSON.stringify(env, null, 2);
      const body = UMX._consoleViewMode === "json"
        ? `<pre class="code-box ltr-tech" style="max-height:360px">${UMX.esc(jsonStr)}</pre>`
        : renderHumanConsoleData(env);
      const turnInfo = UMX._consoleTurnHistory.length
        ? ` \u00b7 Relay: Last 2 Turns (#${UMX._consoleTurnSeq})`
        : "";
      const redactFooter = env.redaction_notice
        ? `<div class="card-dashed small mono muted" style="padding:5px 9px">${UMX.esc(env.redaction_notice)}</div>`
        : "";
      return `
        <div class="card stack-sm">
          <div class="row-between" style="flex-wrap:wrap;gap:6px">
            <div class="small mono">Target: <strong>${UMX.esc(env.target || "local")}</strong> \u00b7 Tier: <strong>${UMX.esc(env.active_tier || UMX._consoleTier)}</strong> \u00b7 Risk: <strong>${UMX.esc(env.risk || "READ")}</strong> \u00b7 Status: <strong>${env.ok ? "OK" : UMX.esc(env.error_code || "HALTED")}</strong>${UMX.esc(turnInfo)}</div>
            <div class="row" style="gap:6px">
              <button type="button" class="btn btn-primary btn-sm" onclick="UMX.copyAIResultRelay()">Copy for AI (Last 2 Turns)</button>
              <button type="button" class="btn btn-sm" onclick="UMX.copyConsoleOutput()">Copy JSON</button>
              <button type="button" class="btn btn-sm" onclick="UMX.clearConsoleOutput()">Clear</button>
            </div>
          </div>
          ${body}
          ${redactFooter}
        </div>`;
    },

    clearConsoleOutput() {
      UMX._consoleLastEnv = null;
      UMX._consoleTurnHistory = [];
      const host = document.getElementById("console-output-wrap");
      if (host) host.innerHTML = `<div class="card-dashed small muted">Output &amp; 2-turn relay history cleared. Enter a command above to continue.</div>`;
    },

    updateConsoleRisk() {
      const cmd = document.getElementById("console-cmd-input")?.value || "";
      const risk = inferCommandRisk(cmd);
      const badge = document.getElementById("console-risk-badge");
      if (badge) {
        badge.textContent = risk;
        badge.className = "badge " + (risk === "ROOT" || risk === "WRITE" ? "badge-solid" : risk === "PRIVILEGED" || risk === "DRY-RUN" ? "badge-dashed" : "badge-outline");
      }
      const low = cmd.trim().toLowerCase();
      const box = document.getElementById("console-payload-box");
      if (box && (low.startsWith("config check") || low.startsWith("config diff") || low.startsWith("config apply") || low.startsWith("spec apply"))) {
        box.open = true;
      }
    },

    setConsoleCommand(cmd, autoRun) {
      const el = document.getElementById("console-cmd-input");
      if (el) {
        el.value = cmd;
        UMX.updateConsoleRisk();
        if (autoRun) {
          UMX.runVPSConsoleCommand(false);
        } else {
          el.focus();
        }
      }
    },

    async loadSpecIntoConsole() {
      try {
        const doc = await UMX.api("GET", "/spec/export", undefined, { localOnly: true });
        const el = document.getElementById("console-payload-input");
        if (el) el.value = JSON.stringify(doc, null, 2);
      } catch (err) {
        UMX.toast("Spec export failed: " + err.message);
      }
    },

    toggleConsoleViewMode(mode) {
      UMX._consoleViewMode = mode === "json" ? "json" : "human";
      const hBtn = document.getElementById("console-view-human");
      const jBtn = document.getElementById("console-view-json");
      if (hBtn) hBtn.classList.toggle("active", UMX._consoleViewMode === "human");
      if (jBtn) jBtn.classList.toggle("active", UMX._consoleViewMode === "json");
      const host = document.getElementById("console-output-wrap");
      if (host && UMX._consoleLastEnv) {
        host.innerHTML = UMX.renderConsoleOutputBlock(UMX._consoleLastEnv);
      }
    },

    async runVPSConsoleCommand(confirmWrite) {
      const cmd = (document.getElementById("console-cmd-input")?.value || "").trim();
      const target = document.getElementById("console-target-sel")?.value || "local";
      const rawPayload = (document.getElementById("console-payload-input")?.value || "").trim();
      if (!cmd) {
        UMX.toast("Enter a command first.");
        return;
      }
      if (!UMX._consoleHistory.length || UMX._consoleHistory[UMX._consoleHistory.length - 1] !== cmd) {
        UMX._consoleHistory.push(cmd);
        if (UMX._consoleHistory.length > 50) UMX._consoleHistory.shift();
      }
      UMX._consoleHistIdx = -1;

      const reqBody = {
        command: cmd,
        target,
        confirm_write: !!confirmWrite,
        redaction_level: UMX._consoleRedaction || "full",
      };
      if (rawPayload) {
        try {
          reqBody.payload = JSON.parse(rawPayload);
        } catch (err) {
          UMX.toast("Invalid JSON payload: " + err.message);
          return;
        }
      }
      const host = document.getElementById("console-output-wrap");
      if (host) host.innerHTML = `<div class="card-dashed small muted">Executing <code>${UMX.esc(cmd)}</code> on <strong>${UMX.esc(target)}</strong>...</div>`;
      const recordTurn = (envObj) => {
        UMX._consoleLastEnv = envObj;
        UMX._consoleTurnHistory.push({
          seq: ++UMX._consoleTurnSeq,
          timestamp: new Date().toISOString(),
          command: cmd,
          target: envObj.target || target,
          env: envObj,
        });
        if (UMX._consoleTurnHistory.length > 20) UMX._consoleTurnHistory.shift();
      };
      try {
        const res = await fetch(UMX.basePath + "/api/core/console/exec", {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(reqBody),
        });
        const rawText = await res.text();
        let env;
        try {
          env = rawText ? JSON.parse(rawText) : {};
        } catch {
          env = { ok: false, target, risk: "BLOCKED", command: cmd, error_code: res.status === 401 ? "SESSION_EXPIRED" : "HTTP_" + res.status, error: res.status === 401 ? "Session expired. Sign in from the main Umbramux panel first." : rawText.slice(0, 240) || ("HTTP " + res.status) };
        }
        if (res.status === 401 && !env.error_code) {
          env = { ok: false, target, risk: "BLOCKED", command: cmd, error_code: "SESSION_EXPIRED", error: "Session expired. Sign in from the main Umbramux panel first." };
        }
        if (env.active_tier) {
          UMX._consoleTier = env.active_tier;
          UMX._consoleTierLevel = (TIER_META[env.active_tier] || TIER_META.standard).level;
          UMX.syncStandaloneTierBadge();
        }
        recordTurn(env);
        if (host) host.innerHTML = UMX.renderConsoleOutputBlock(env);
        if (env.ok && confirmWrite) {
          UMX.toast("Command executed cleanly");
        }
      } catch (err) {
        const fallback = { ok: false, target, risk: "BLOCKED", command: cmd, error_code: "NETWORK_ERROR", error: err.message };
        recordTurn(fallback);
        if (host) host.innerHTML = UMX.renderConsoleOutputBlock(fallback);
      }
    },

    copyConsoleOutput() {
      if (!UMX._consoleLastEnv) { UMX.toast("No command output yet."); return; }
      UMX.copyText(JSON.stringify(UMX._consoleLastEnv, null, 2), "JSON envelope copied");
    },
  });
})();
