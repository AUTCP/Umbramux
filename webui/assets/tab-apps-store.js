(function () {
  "use strict";

  const Core = (window.UMXViewsCore = window.UMXViewsCore || {});
  Object.assign(Core, {
    renderSitesSubThirdParty(ctx) {
      const st = ctx.appStoreState;
      const disclaimer = (ctx.rtSettings && ctx.rtSettings.disclaimer) || {
        version: "2026-12-v1",
        title: "Third-Party App Store Security & Liability Notice",
        summary: "External third-party app stores and custom Docker Compose URLs are maintained independently by outside authors and are disabled by default.",
        points: [
          "Third-party applications and container images have NOT undergone Umbramux code auditing or security review.",
          "External templates may contain bugs, breaking updates, outdated images, or elevated container privileges.",
          "Umbramux is not affiliated with third-party store maintainers and assumes no responsibility or liability for issues caused by external apps.",
          "Always inspect the Compose static permission scan report before deploying.",
        ],
      };

      let gateBlock = "";
      if (!st.disclaimer_accepted) {
        gateBlock = `
          <div class="app-gate-card">
            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <strong style="font-size:15px">${UMX.esc(disclaimer.title)}</strong>
              <span class="badge badge-dashed">Required Before Enabling Sources</span>
            </div>
            <div class="small muted">${UMX.esc(disclaimer.summary)}</div>
            <div class="stack-xs">
              ${(disclaimer.points || [])
                .map((pt, idx) => `<div class="small"><strong>${idx + 1}.</strong> ${UMX.esc(pt)}</div>`)
                .join("")}
            </div>
            <label class="check-row">
              <input type="checkbox" id="app-disclaimer-ack" />
              <span>I understand that third-party app store templates are unreviewed external code and accept full responsibility.</span>
            </label>
            <div class="row">
              <button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsCore.confirmAcceptAppStoreDisclaimer()">Accept Disclaimer &amp; Unlock Store Sources</button>
              <button type="button" class="btn btn-sm" onclick="UMXViewsCore.switchSitesSubTab('settings')">Open Source Settings</button>
            </div>
          </div>`;
      } else if (ctx.enabledSources.length === 0) {
        gateBlock = `
          <div class="app-gate-card">
            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <strong>Select Download Sources to Activate Third-Party Store</strong>
              <span class="badge badge-solid">Disclaimer Accepted</span>
            </div>
            <div class="small muted">No external store sources are enabled yet. Toggle an optional preset source below or add your own custom HTTPS catalog URL in Sub-tab 4.</div>
            <div class="stack-xs">
              ${ctx.sources
                .map(
                  (src) => `<div class="app-source-row">
                    <div class="stack-xs" style="gap:3px">
                      <div class="row" style="gap:6px;flex-wrap:wrap">
                        <strong>${UMX.esc(src.name)}</strong>
                        <span class="badge badge-outline">${UMX.esc(src.format || "casaos-v1")}</span>
                        ${src.builtin ? `<span class="badge badge-outline">Preset</span>` : `<span class="badge badge-dashed">Custom</span>`}
                      </div>
                      <div class="mono small muted ltr-tech" dir="ltr">${UMX.esc(src.url)}</div>
                    </div>
                    <button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsCore.toggleAppStoreSource(${UMX.jsArg(src.id)}, true)">Enable Source</button>
                  </div>`
                )
                .join("")}
            </div>
            <div class="row">
              <button type="button" class="btn btn-sm" onclick="UMXViewsCore.switchSitesSubTab('settings')">Add Custom Store URL (Sub-tab 4)</button>
            </div>
          </div>`;
      } else {
        const extApps = (ctx.extCatalog && Array.isArray(ctx.extCatalog.apps)) ? ctx.extCatalog.apps : [];
        const srcStatuses = (ctx.extCatalog && Array.isArray(ctx.extCatalog.source_statuses)) ? ctx.extCatalog.source_statuses : [];
        const catsSet = new Set(["all"]);
        extApps.forEach((a) => {
          if (a.category) catsSet.add(a.category);
        });
        const q = String(Core._extSearch || "").trim().toLowerCase();
        const catSel = Core._extCategory || "all";
        const filteredExt = extApps.filter((a) => {
          if (catSel !== "all" && a.category !== catSel) return false;
          if (!q) return true;
          return (
            String(a.name || "").toLowerCase().includes(q) ||
            String(a.id || "").toLowerCase().includes(q) ||
            String(a.summary || "").toLowerCase().includes(q) ||
            String(a.source_name || "").toLowerCase().includes(q)
          );
        });
        const shownExt = filteredExt.slice(0, 36);

        gateBlock = `
          <div class="card-strong stack-md">
            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <div>
                <h3 style="margin:0">External Community Store Catalog (${extApps.length} apps)</h3>
                <div class="small muted">Disclaimer accepted (${UMX.esc(st.disclaimer_version || "v1")}). Every external app is fetched on demand, parsed for CasaOS/Compose ENV vars, and security-scanned before deployment.</div>
              </div>
              <div class="row" style="flex-wrap:wrap">
                <button type="button" class="btn btn-sm" onclick="UMXViewsCore.refreshExternalCatalog()">Refresh Catalog</button>
                <button type="button" class="btn btn-sm" onclick="UMXViewsCore.switchSitesSubTab('settings')">Manage Store Sources</button>
              </div>
            </div>

            ${
              srcStatuses.length > 0
                ? `<div class="stack-xs">
                    ${srcStatuses
                      .map(
                        (ss) => `<div class="app-source-row" style="padding:8px 10px">
                          <div class="row" style="gap:6px;flex-wrap:wrap">
                            <strong>${UMX.esc(ss.source_name || ss.source_id)}</strong>
                            <span class="badge badge-outline">${UMX.esc(ss.format || "casaos-v1")}</span>
                            <span class="badge ${ss.ok ? "badge-solid" : "badge-dashed"}">${ss.ok ? `Synced \u00b7 ${ss.app_count} apps` : "Sync Error"}</span>
                            ${ss.cached ? `<span class="badge badge-outline">Cached</span>` : ""}
                          </div>
                          ${ss.error ? `<span class="small muted">${UMX.esc(ss.error)}</span>` : `<span class="mono small muted ltr-tech" dir="ltr">${UMX.esc(ss.url)}</span>`}
                        </div>`
                      )
                      .join("")}
                  </div>`
                : ""
            }

            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <input id="ext-search-input" style="max-width:320px;padding:7px 10px;border:1px solid var(--border);border-radius:6px;background:var(--bg);color:var(--fg);font-size:13px" value="${UMX.esc(Core._extSearch)}" oninput="UMXViewsCore.setExternalSearch(this.value)" placeholder="Search apps by name or keyword..." />
              <div class="seg-control">
                ${Array.from(catsSet)
                  .slice(0, 8)
                  .map(
                    (c) => `<button class="seg-btn ${catSel === c ? "active" : ""}" onclick="UMXViewsCore.setExternalCategory(${UMX.jsArg(c)})">${UMX.esc(c === "all" ? "All" : c)}</button>`
                  )
                  .join("")}
              </div>
            </div>

            ${
              shownExt.length === 0
                ? `<div class="card muted">No matching applications found in enabled sources. Try Refresh Catalog, broaden your search, or paste a direct Compose URL below.</div>`
                : `<div class="grid-3">
                    ${shownExt
                      .map(
                        (app) => `<div class="app-template-card">
                          <div class="row-between" style="gap:6px">
                            <strong>${UMX.esc(app.name)}</strong>
                            <span class="badge badge-outline">${UMX.esc(app.category || "Community")}</span>
                          </div>
                          <div class="small muted">${UMX.esc(app.summary || "External Docker Compose application.")}</div>
                          <div class="mono small muted ltr-tech" dir="ltr">${UMX.esc(app.source_id)}</div>
                          <div class="row-between" style="margin-top:auto;padding-top:6px">
                            ${UMX.safeExternalURL(app.homepage) ? `<a class="btn btn-sm" href="${UMX.esc(UMX.safeExternalURL(app.homepage))}" target="_blank" rel="noopener noreferrer">Repo \u2197</a>` : `<span></span>`}
                            <button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsCore.inspectCatalogApp(${UMX.jsArg(app.source_id)},${UMX.jsArg(app.id)})">Inspect &amp; Deploy</button>
                          </div>
                        </div>`
                      )
                      .join("")}
                  </div>`
            }
            ${filteredExt.length > shownExt.length ? `<div class="small muted">Showing first ${shownExt.length} of ${filteredExt.length} matching apps. Narrow results with the search box above.</div>` : ""}
          </div>`;
      }

      const directURLCard = st.disclaimer_accepted
        ? `<div class="card-strong stack-sm">
             <div>
               <h3 style="margin:0">Direct Remote Compose URL (HTTPS / GitHub)</h3>
               <div class="small muted">Paste any external HTTPS <code>docker-compose.yml</code> URL (including GitHub blob links). Umbramux fetches via an SSRF-safe client, runs the static risk scanner, and builds an ENV deployment form.</div>
             </div>
             <div class="row" style="gap:8px;flex-wrap:wrap">
               <input id="ext-remote-url" class="ltr-tech" dir="ltr" style="flex:1;min-width:260px;padding:8px 10px;border:1px solid var(--border);border-radius:6px;background:var(--bg);color:var(--fg);font-size:13px" value="${UMX.esc(Core._extRemoteURL)}" oninput="UMXViewsCore._extRemoteURL=this.value" placeholder="https://raw.githubusercontent.com/org/repo/main/docker-compose.yml" />
               <button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsCore.fetchAndOpenThirdPartyDeployURL()">Fetch, Scan &amp; Deploy</button>
             </div>
           </div>`
        : "";

      const scanRep = Core._scanResult;
      let scanResultHTML = "";
      if (scanRep) {
        const riskUpper = String(scanRep.risk_level || "unknown").toUpperCase();
        const isCritical = scanRep.risk_level === "critical" || scanRep.has_critical;
        scanResultHTML = `
          <div class="app-risk-banner ${isCritical ? "app-risk-critical" : ""}">
            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <div class="row" style="gap:6px;flex-wrap:wrap">
                <strong>Scan Result:</strong>
                <span class="badge ${isCritical || scanRep.risk_level === "high" ? "badge-solid" : "badge-outline"}">${UMX.esc(riskUpper)} (${scanRep.risk_score || 0}/100)</span>
                ${scanRep.strict_scan_blocked ? `<span class="badge badge-dashed">Blocked by Strict Scan Mode</span>` : ""}
                ${scanRep.has_casaos_meta ? `<span class="badge badge-outline">CasaOS x-casaos Detected</span>` : ""}
              </div>
              <span class="small muted">${UMX.esc(scanRep.summary || "")}</span>
            </div>
            <div class="bar-track"><div class="bar-fill" style="width:${Math.min(100, scanRep.risk_score || 0)}%"></div></div>
            <div class="grid-3">
              <div class="card" style="padding:8px 10px">
                <div class="small muted">Services (${(scanRep.services || []).length})</div>
                <div class="mono small ltr-tech" dir="ltr">${UMX.esc((scanRep.services || []).join(", ") || "\u2014")}</div>
              </div>
              <div class="card" style="padding:8px 10px">
                <div class="small muted">Images (${(scanRep.images || []).length})</div>
                <div class="mono small ltr-tech" dir="ltr">${UMX.esc((scanRep.images || []).join(", ") || "\u2014")}</div>
              </div>
              <div class="card" style="padding:8px 10px">
                <div class="small muted">Detected ENV Vars (${(scanRep.env_vars || []).length})</div>
                <div class="mono small ltr-tech" dir="ltr">${UMX.esc((scanRep.env_vars || []).join(", ") || "\u2014")}</div>
              </div>
            </div>
            ${
              (scanRep.findings || []).length === 0
                ? `<div class="small">No elevated permission or host-exposure findings detected.</div>`
                : `<div class="stack-xs">
                    ${scanRep.findings
                      .map(
                        (f) => `<div class="app-finding-item">
                          <div class="row-between" style="gap:8px;flex-wrap:wrap">
                            <div class="row" style="gap:6px;flex-wrap:wrap">
                              <span class="badge ${f.severity === "critical" || f.severity === "high" ? "badge-solid" : "badge-outline"}">${UMX.esc(String(f.severity || "").toUpperCase())}</span>
                              <strong class="mono small ltr-tech" dir="ltr">${UMX.esc(f.code)}</strong>
                              ${f.service ? `<span class="badge badge-outline ltr-tech" dir="ltr">${UMX.esc(f.service)}.${UMX.esc(f.field)}</span>` : ""}
                            </div>
                          </div>
                          <div class="small">${UMX.esc(f.detail)}</div>
                          ${f.remediation ? `<div class="small muted">Fix: ${UMX.esc(f.remediation)}</div>` : ""}
                        </div>`
                      )
                      .join("")}
                  </div>`
            }
          </div>`;
      }

      return `
        <div class="stack-lg">
          ${gateBlock}
          ${directURLCard}
          ${Core.renderDeployedAppStoreCards("Deployed Third-Party Apps", ctx.thirdPartyDeployed, "No third-party store apps deployed yet.")}
          <div class="card-strong stack-md">
            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <div>
                <h3 style="margin:0">Compose Static Security &amp; Permission Scanner</h3>
                <div class="small muted">Pre-flight audit for any third-party docker-compose.yml (checks privileged mode, docker.sock, /opt/umbramux &amp; host mounts, host networking, capabilities, and 80/443 port conflicts).</div>
              </div>
              <div class="row">
                <button type="button" class="btn btn-sm" onclick="UMXViewsCore.loadSampleCompose('safe')">Load Safe Sample</button>
                <button type="button" class="btn btn-sm" onclick="UMXViewsCore.loadSampleCompose('risk')">Load High-Risk Sample</button>
                <button type="button" class="btn btn-sm" onclick="UMXViewsCore.clearComposeSecurityScan()">Clear</button>
              </div>
            </div>
            <label class="field">
              <span>Paste Third-Party docker-compose.yml</span>
              <textarea id="app-scan-yaml" class="ltr-tech" dir="ltr" rows="8" oninput="UMXViewsCore._scanYAML=this.value" placeholder="services:\n  app:\n    image: filebrowser/filebrowser:v2.31.2\n    volumes:\n      - ./data:/srv">${UMX.esc(Core._scanYAML)}</textarea>
            </label>
            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <span class="small muted">Strict Scan Mode: <strong>${st.strict_scan_mode ? "Enabled (flags critical blocks)" : "Advisory Only"}</strong></span>
              <div class="row">
                ${scanRep && scanRep.valid && st.disclaimer_accepted ? `<button type="button" class="btn btn-sm" onclick="UMXViewsCore.openThirdPartyDeployFromScan()">Deploy Scanned Compose \u2192</button>` : ""}
                <button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsCore.runComposeSecurityScan()">Scan Compose Security</button>
              </div>
            </div>
            ${scanResultHTML}
          </div>
        </div>`;
    },

    async confirmAcceptAppStoreDisclaimer() {
      const ack = document.getElementById("app-disclaimer-ack");
      if (!ack || !ack.checked) {
        UMX.toast("Check the acknowledgement box before accepting the third-party disclaimer");
        return;
      }
      await Core.acceptAppStoreDisclaimer(true);
    },

    async acceptAppStoreDisclaimer(accept) {
      if (!accept && !confirm("Revoke third-party disclaimer and automatically disable all external app store sources?")) {
        return;
      }
      try {
        await UMX.api("POST", "/appstore/disclaimer/accept", { accept: !!accept });
        UMX.toast(accept ? "Third-party disclaimer accepted" : "Disclaimer revoked and all external sources disabled");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Failed to update disclaimer state: " + err.message);
      }
    },

    async toggleAppStoreSource(sourceId, enable) {
      const st = Core._appSourcesCache || { sources: [] };
      const nextSources = (st.sources || []).map((s) => (s.id === sourceId ? Object.assign({}, s, { enabled: !!enable }) : s));
      try {
        await UMX.api("PUT", "/appstore/sources", { sources: nextSources });
        UMX.toast(enable ? `Enabled source: ${sourceId}` : `Disabled source: ${sourceId}`);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Update source failed: " + err.message);
      }
    },

    async addCustomStoreSource() {
      const val = (id) => {
        const el = document.getElementById(id);
        return el ? el.value.trim() : "";
      };
      const id = val("src-id");
      const name = val("src-name") || id;
      const url = val("src-url");
      const format = val("src-format") || "casaos-v1";
      const description = val("src-desc");
      if (!id || !url) {
        UMX.toast("Source ID and HTTPS URL are required");
        return;
      }
      const st = Core._appSourcesCache || { sources: [] };
      const nextSources = [
        ...(st.sources || []),
        { id, name, url, format, description, enabled: false },
      ];
      try {
        await UMX.api("PUT", "/appstore/sources", { sources: nextSources });
        UMX.toast("Added custom store source: " + id);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Failed to add source: " + err.message);
      }
    },

    async removeCustomStoreSource(sourceId) {
      if (!confirm(`Delete custom store source "${sourceId}"?`)) return;
      const st = Core._appSourcesCache || { sources: [] };
      const nextSources = (st.sources || []).filter((s) => s.id !== sourceId);
      try {
        await UMX.api("PUT", "/appstore/sources", { sources: nextSources });
        UMX.toast("Removed store source: " + sourceId);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Failed to remove source: " + err.message);
      }
    },

    loadSampleCompose(kind) {
      if (kind === "risk") {
        Core._scanYAML = [
          "services:",
          "  external-agent:",
          "    image: example/agent:latest",
          "    privileged: true",
          "    network_mode: host",
          "    cap_add:",
          "      - SYS_ADMIN",
          "    ports:",
          '      - "443:443/tcp"',
          "    volumes:",
          "      - /var/run/docker.sock:/var/run/docker.sock",
          "      - /opt/umbramux:/mnt/panel",
        ].join("\n");
      } else {
        Core._scanYAML = [
          "name: filebrowser",
          "services:",
          "  filebrowser:",
          "    image: filebrowser/filebrowser:v2.31.2",
          "    environment:",
          "      - PUID=1000",
          "      - FB_BASEURL=${BASE_URL:-/files}",
          "    volumes:",
          "      - ./data:/srv",
          "x-casaos:",
          "  title:",
          "    en_us: FileBrowser",
        ].join("\n");
      }
      const ta = document.getElementById("app-scan-yaml");
      if (ta) ta.value = Core._scanYAML;
    },

    clearComposeSecurityScan() {
      Core._scanYAML = "";
      Core._scanResult = null;
      UMX.renderActiveTab();
    },

    async runComposeSecurityScan() {
      const ta = document.getElementById("app-scan-yaml");
      const yamlBody = (ta ? ta.value : Core._scanYAML || "").trim();
      Core._scanYAML = yamlBody;
      if (!yamlBody) {
        UMX.toast("Paste a docker-compose.yml first");
        return;
      }
      try {
        const res = await UMX.api("POST", "/appstore/scan-compose", { compose_yaml: yamlBody });
        Core._scanResult = res && res.report ? res.report : null;
        Core._scanStrict = !!(res && res.strict_scan_mode);
        UMX.toast("Compose security scan completed");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Scan failed: " + err.message);
      }
    },

    async refreshExternalCatalog() {
      UMX.toast("Syncing external store sources...");
      try {
        Core._extCatalogCache = await UMX.api("GET", "/appstore/catalog?refresh=true");
        UMX.toast("External store catalog updated");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Catalog sync failed: " + err.message);
      }
    },

    setExternalSearch(q) {
      Core._extSearch = q;
      UMX.renderActiveTab().then(() => {
        const inp = document.getElementById("ext-search-input");
        if (inp) {
          inp.focus();
          inp.setSelectionRange(inp.value.length, inp.value.length);
        }
      });
    },

    setExternalCategory(cat) {
      Core._extCategory = cat || "all";
      UMX.renderActiveTab();
    },

    async inspectCatalogApp(sourceID, appID) {
      const apps = (Core._extCatalogCache && Core._extCatalogCache.apps) || [];
      const app = apps.find((a) => a.source_id === sourceID && a.id === appID);
      if (!app) {
        UMX.toast("External app entry not found");
        return;
      }
      UMX.toast(`Fetching & scanning ${app.name}...`);
      try {
        const res = await UMX.api("POST", "/appstore/fetch-compose", {
          url: app.compose_url || "",
          compose_yaml: app.compose_yaml || "",
          fallback_id: app.id,
          source_id: app.source_id,
        });
        Core.openThirdPartyDeployModal(Object.assign({}, res, { url: app.compose_url || "", source_id: app.source_id || "community" }));
      } catch (err) {
        UMX.toast("Fetch & scan failed: " + err.message);
      }
    },

    async fetchAndOpenThirdPartyDeployURL() {
      const el = document.getElementById("ext-remote-url");
      const rawURL = (el ? el.value : Core._extRemoteURL || "").trim();
      Core._extRemoteURL = rawURL;
      if (!rawURL) {
        UMX.toast("Enter an HTTPS docker-compose.yml URL first");
        return;
      }
      UMX.toast("Fetching remote Compose via SSRF-safe client...");
      try {
        const res = await UMX.api("POST", "/appstore/fetch-compose", {
          url: rawURL,
          source_id: "direct-url",
        });
        Core.openThirdPartyDeployModal(Object.assign({}, res, { url: rawURL, source_id: "direct-url" }));
      } catch (err) {
        UMX.toast("Remote fetch failed: " + err.message);
      }
    },

    async openThirdPartyDeployFromScan() {
      const yamlBody = (Core._scanYAML || "").trim();
      if (!yamlBody) {
        UMX.toast("Paste and scan a Compose YAML first");
        return;
      }
      try {
        const res = await UMX.api("POST", "/appstore/fetch-compose", {
          compose_yaml: yamlBody,
          source_id: "pasted-yaml",
        });
        Core.openThirdPartyDeployModal(Object.assign({}, res, { url: "", source_id: "pasted-yaml" }));
      } catch (err) {
        UMX.toast("Failed to prepare Compose deploy wizard: " + err.message);
      }
    },

    openThirdPartyDeployModal(draft) {
      Core._extDeployDraft = draft || {};
      const mf = (draft && draft.manifest) || {};
      const rep = (draft && draft.report) || {};
      const riskUpper = String(rep.risk_level || "unknown").toUpperCase();
      const isCrit = rep.risk_level === "critical" || rep.has_critical;

      const findingsHTML =
        (rep.findings || []).length === 0
          ? `<div class="small">No elevated host privileges or sensitive mounts detected.</div>`
          : `<div class="stack-xs" style="max-height:190px;overflow-y:auto">
              ${rep.findings
                .map(
                  (f) => `<div class="app-finding-item">
                    <div class="row" style="gap:6px;flex-wrap:wrap">
                      <span class="badge ${f.severity === "critical" || f.severity === "high" ? "badge-solid" : "badge-outline"}">${UMX.esc(String(f.severity || "").toUpperCase())}</span>
                      <strong class="mono small ltr-tech" dir="ltr">${UMX.esc(f.code)}</strong>
                      ${f.service ? `<span class="badge badge-outline ltr-tech" dir="ltr">${UMX.esc(f.service)}.${UMX.esc(f.field)}</span>` : ""}
                    </div>
                    <div class="small">${UMX.esc(f.detail)}</div>
                  </div>`
                )
                .join("")}
            </div>`;

      const envFieldsHTML = (mf.env_vars || [])
        .map(
          (ev) => `<label class="field">
            <span><code class="ltr-tech" dir="ltr">${UMX.esc(ev.key)}</code>${ev.secret ? " (secret)" : ""}</span>
            <input class="ext-env-input ltr-tech" dir="ltr" type="${ev.secret ? "password" : "text"}" data-env-key="${UMX.esc(ev.key)}" value="${UMX.esc(ev.default || "")}" placeholder="${UMX.esc(ev.description || ev.default || "")}" />
          </label>`
        )
        .join("");

      UMX.openModal(
        `Deploy Third-Party App: ${mf.name || mf.id || "Compose Stack"}`,
        `Source: ${(draft && draft.source_id) || "external"} \u00b7 Risk: ${riskUpper} (${rep.risk_score || 0}/100)`,
        `<div class="stack-md">
          <div class="app-risk-banner ${isCrit ? "app-risk-critical" : ""}">
            <div class="row-between" style="flex-wrap:wrap;gap:6px">
              <div class="row" style="gap:6px;flex-wrap:wrap">
                <strong>Static Security Audit:</strong>
                <span class="badge ${isCrit || rep.risk_level === "high" ? "badge-solid" : "badge-outline"}">${UMX.esc(riskUpper)} (${rep.risk_score || 0}/100)</span>
                ${rep.has_casaos_meta ? `<span class="badge badge-outline">CasaOS x-casaos</span>` : ""}
                ${rep.strict_scan_blocked ? `<span class="badge badge-dashed">Strict Scan Blocked</span>` : ""}
              </div>
              <span class="small muted">${UMX.esc(rep.summary || "")}</span>
            </div>
            <div class="bar-track"><div class="bar-fill" style="width:${Math.min(100, rep.risk_score || 0)}%"></div></div>
            ${findingsHTML}
          </div>

          <div class="grid-3">
            <label class="field">
              <span>Instance Name (blank = auto)</span>
              <input id="ext-dep-name" class="ltr-tech" dir="ltr" value="${UMX.esc(mf.id || "")}" placeholder="e.g. my-app" />
            </label>
            <label class="field">
              <span>Internal Web UI Port</span>
              <input id="ext-dep-port" class="ltr-tech" dir="ltr" type="number" value="${UMX.esc(mf.web_ui_port || 80)}" />
            </label>
            <label class="field">
              <span>Web UI Entry Path</span>
              <input id="ext-dep-path" class="ltr-tech" dir="ltr" value="${UMX.esc(mf.web_ui_path || "/")}" />
            </label>
          </div>

          <div class="card stack-sm">
            <label class="check-row"><input type="checkbox" id="ext-dep-bind443" onchange="document.getElementById('ext-dep-domain-wrap').classList.toggle('hidden', !this.checked)" /> Auto-bind HTTPS subdomain via Tab 04 Port 443 (mid-nginx)</label>
            <div id="ext-dep-domain-wrap" class="hidden">
              <label class="field">
                <span>443 HTTPS Subdomain</span>
                <input id="ext-dep-domain" class="ltr-tech" dir="ltr" placeholder="e.g. ${UMX.esc(mf.id || "app")}.example.com" />
              </label>
            </div>
          </div>

          ${envFieldsHTML ? `<div class="stack-sm"><div class="small" style="font-weight:700">Auto-Detected Environment Variables (${(mf.env_vars || []).length})</div><div class="grid-2">${envFieldsHTML}</div></div>` : ""}

          <label class="check-row"><input type="checkbox" id="ext-dep-start" checked /> Start Compose stack immediately on umbramux-net</label>

          ${
            rep.requires_explicit_ack
              ? `<label class="check-row alert-box"><input type="checkbox" id="ext-dep-ack-risks" /> <span><strong>Required:</strong> I have reviewed the HIGH/CRITICAL security findings above and accept full responsibility.</span></label>`
              : ""
          }
          ${
            rep.strict_scan_blocked
              ? `<label class="check-row alert-box"><input type="checkbox" id="ext-dep-override-strict" /> <span><strong>Strict Mode Override:</strong> Explicitly allow deploying this CRITICAL-risk third-party Compose stack.</span></label>`
              : ""
          }
        </div>`,
        `<button class="btn" onclick="UMX.closeModal()">Cancel</button>
         <button class="btn btn-primary" onclick="UMXViewsCore.submitThirdPartyDeploy()">Deploy Third-Party App</button>`,
        true
      );
    },

    async submitThirdPartyDeploy() {
      const draft = Core._extDeployDraft || {};
      const mf = draft.manifest || {};
      const rep = draft.report || {};
      const val = (id) => {
        const el = document.getElementById(id);
        return el ? el.value.trim() : "";
      };
      const chk = (id) => {
        const el = document.getElementById(id);
        return !!(el && el.checked);
      };
      if (rep.requires_explicit_ack && !chk("ext-dep-ack-risks")) {
        UMX.toast("You must confirm the HIGH/CRITICAL risk acknowledgement checkbox");
        return;
      }
      if (rep.strict_scan_blocked && !chk("ext-dep-override-strict")) {
        UMX.toast("Strict scan mode requires explicit critical-risk override confirmation");
        return;
      }
      const bind443 = chk("ext-dep-bind443");
      const domain = val("ext-dep-domain");
      if (bind443 && !domain) {
        UMX.toast("Enter a 443 HTTPS subdomain or uncheck 443 auto-bind");
        return;
      }
      const env = {};
      document.querySelectorAll(".ext-env-input").forEach((inp) => {
        const k = inp.getAttribute("data-env-key");
        if (k) env[k] = inp.value;
      });
      const payload = {
        url: draft.url || "",
        compose_yaml: draft.compose_yaml || "",
        app_id: mf.id || "",
        source_id: draft.source_id || mf.source_id || "external",
        instance_name: val("ext-dep-name"),
        description: mf.name || mf.id || "",
        internal_port: parseInt(val("ext-dep-port") || "80", 10) || 80,
        web_ui_path: val("ext-dep-path") || "/",
        domain,
        bind_port_443: bind443,
        env,
        ack_risks: chk("ext-dep-ack-risks"),
        override_strict_scan: chk("ext-dep-override-strict"),
        auto_start: chk("ext-dep-start"),
      };
      try {
        const res = await UMX.api("POST", "/appstore/deploy", payload);
        UMX.toast("Deployed third-party app: " + ((res.instance && res.instance.id) || mf.id || "app"));
        const stagesHTML = (res.stages || [])
          .map((s) => `<div class="mono small ltr-tech" dir="ltr">[${UMX.esc(s.status)}] ${UMX.esc(s.stage)}: ${UMX.esc(s.message)}</div>`)
          .join("");
        const safeOpenURL = UMX.safeExternalURL(res.web_ui_url);
        const openBlock = safeOpenURL
          ? `<div class="card row-between" style="gap:8px;flex-wrap:wrap">
               <span class="mono small ltr-tech" dir="ltr"><strong>${UMX.esc(safeOpenURL)}</strong></span>
               <a class="btn btn-primary btn-sm" href="${UMX.esc(safeOpenURL)}" target="_blank" rel="noopener noreferrer">Open Web UI \u2197</a>
             </div>`
          : "";
        UMX.openModal(
          `Third-Party App Deployed: ${(res.instance && res.instance.id) || mf.id || "app"}`,
          res.bound_domain ? `443 HTTPS: https://${res.bound_domain}` : "Running on umbramux-net",
          `<div class="stack-sm">${openBlock}${stagesHTML}</div>`,
          `<button class="btn btn-primary" onclick="UMX.closeModal()">Done</button>`
        );
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Third-party deploy failed: " + err.message);
      }
    },

  });
})();
