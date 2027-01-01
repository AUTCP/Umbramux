(function () {
  "use strict";

  const Core = (window.UMXViewsCore = window.UMXViewsCore || {});
  Object.assign(Core, {
    renderSitesSubComposer(ctx) {
      const wsCat = ctx.wsCat;
      const st = Core._wsState;
      const sup = ctx.supReport;
      const curEd = ctx.curEd;

      const supByID = {};
      if (sup && Array.isArray(sup.modules)) {
        for (const m of sup.modules) {
          supByID[m.id] = m;
        }
      }

      const supFilter = UMX.subTabs.supplementFilter || "all";
      const allSupMods = (sup && Array.isArray(sup.modules)) ? sup.modules : [];
      const filteredSupMods = allSupMods.filter((m) => {
        if (supFilter === "standard") return m.edition === "standard";
        if (supFilter === "full") return m.edition === "full";
        if (supFilter === "missing") return !m.cached;
        if (supFilter === "cached") return !!m.cached;
        return true;
      });
      const selectedSet = new Set(Core._supSelected || []);
      let selectedMB = 0;
      for (const id of selectedSet) {
        if (supByID[id]) selectedMB += supByID[id].approx_size_mb || 0;
      }

      const stdPct = sup && sup.standard_total ? Math.round((sup.standard_cached / sup.standard_total) * 100) : 0;
      const fullPct = sup && sup.full_total ? Math.round((sup.full_cached / sup.full_total) * 100) : 0;

      const edFilter = UMX.subTabs.composerEditionFilter || "all";
      const keepPiece = (p) => edFilter !== "standard" || p.edition === "standard";

      const pieceByID = {};
      for (const p of [...(wsCat.ingress_pieces || []), ...(wsCat.runtime_pieces || []), ...(wsCat.addon_pieces || [])]) {
        pieceByID[p.id] = p;
      }
      const estMB =
        (st.ingress && st.ingress !== "none" && pieceByID[st.ingress] ? pieceByID[st.ingress].approx_size_mb || 0 : 0) +
        (st.runtimes || []).reduce((acc, id) => acc + ((pieceByID[id] && pieceByID[id].approx_size_mb) || 0), 0) +
        (st.addons || []).reduce((acc, id) => acc + ((pieceByID[id] && pieceByID[id].approx_size_mb) || 0), 0);

      const flowPills = [];
      if (st.bindPort443 && st.domain) {
        flowPills.push(`<span class="badge badge-solid ltr-tech" dir="ltr">443 HTTPS: ${UMX.esc(st.domain)}</span><span>\u2192</span>`);
      }
      if (st.ingress && st.ingress !== "none") {
        flowPills.push(`<span class="badge badge-solid ltr-tech" dir="ltr">Ingress: ${UMX.esc(st.ingress)} :80</span>`);
      }
      if ((st.runtimes || []).length > 0) {
        if (flowPills.length > 0) flowPills.push(`<span>\u2192</span>`);
        flowPills.push(
          st.runtimes
            .map((id, i) => {
              const p = pieceByID[id];
              const rtPath = p && p.supports_http ? (st.routeMode === "proxy_root" && i === 0 ? " (/)" : ` (/api/${id}/)`) : "";
              return `<span class="badge badge-outline ltr-tech" dir="ltr">${UMX.esc(id)}${p && p.default_port ? ":" + p.default_port : ""}${UMX.esc(rtPath)}</span>`;
            })
            .join(" + ")
        );
      }
      if ((st.addons || []).length > 0) {
        if (flowPills.length > 0) flowPills.push(`<span>\u2192</span>`);
        flowPills.push(st.addons.map((id) => `<span class="badge badge-dashed ltr-tech" dir="ltr">${UMX.esc(id)} (umbramux-net)</span>`).join(" + "));
      }
      if (flowPills.length === 0) {
        flowPills.push(`<span class="small muted">Select at least one puzzle piece above</span>`);
      }

      const renderCachePill = (pieceID, approxMB) => {
        const sm = supByID[pieceID];
        if (sm && sm.cached) {
          return `<span class="badge badge-solid">Cached${sm.cached_size ? " \u00b7 " + UMX.esc(sm.cached_size) : ""}</span>`;
        }
        return `<span class="badge badge-outline">${approxMB ? "~" + approxMB + "MB" : "Shared"}</span>`;
      };

      const siteFilter = UMX.subTabs.siteCatalog || "ingress";
      const filteredMods = (ctx.modules || []).filter((m) => {
        if (siteFilter === "ingress") return m.category === "ingress";
        if (siteFilter === "runtime") return m.category === "runtime";
        return m.category === "web2" || m.category === "addon";
      });

      return `
        <div class="stack-lg">
          <div class="card-strong stack-md">
            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <div>
                <h3 style="margin:0">Kernel &amp; Component Supplement Assistant</h3>
                <div class="small muted">Inspect local App &amp; Runtime Docker cache (Ingress, Languages, Databases). Upgrading here unlocks App &amp; Runtime Full only \u2014 Proxy Edition is managed independently in Tab 02.</div>
              </div>
              <div class="row" style="flex-wrap:wrap">
                ${
                  curEd !== "full"
                    ? `<button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsCore.upgradeEditionToFullNow()">Upgrade App &amp; Runtime to Full</button>`
                    : `<button type="button" class="btn btn-sm" onclick="UMXViewsCore.switchRuntimeEditionToStandard()">App Full Active (Switch to Std)</button>`
                }
                <button type="button" class="btn btn-sm" onclick="UMXViewsCore.openUnifiedCacheModal('runtime')">Unified Cache</button>
                <button type="button" class="btn btn-sm" onclick="UMXViewsCore.selectSupplementPreset('missing-standard')">Select Missing Standard</button>
                <button type="button" class="btn btn-sm" onclick="UMXViewsCore.selectSupplementPreset('full-essentials')">Select 3rd-Party Essentials</button>
                ${selectedSet.size > 0 ? `<button type="button" class="btn btn-sm" onclick="UMXViewsCore.selectSupplementPreset('clear')">Clear (${selectedSet.size})</button>` : ""}
              </div>
            </div>

            <div class="grid-3">
              <div class="card">
                <div class="metric-label">App &amp; Runtime Edition &amp; Cache</div>
                <div class="metric-val" style="font-size:18px">${curEd === "full" ? "App & Runtime Full" : "App & Runtime Standard"}</div>
                <div class="mono small muted" style="margin-top:6px">Docker: ${sup && sup.docker_ok ? "ONLINE" : "OFFLINE"} \u00b7 Cached ${sup ? sup.total_cached_count : 0}/${sup ? sup.total_module_count : 0}</div>
              </div>
              <div class="card">
                <div class="metric-label">App Standard (${sup ? sup.standard_cached : 0} / ${sup ? sup.standard_total : 8} cached)</div>
                <div class="metric-val" style="font-size:18px">${stdPct}%</div>
                <div class="bar-track" style="margin-top:6px"><div class="bar-fill" style="width:${stdPct}%"></div></div>
                <div class="mono small muted" style="margin-top:4px">Uncached est: ~${sup ? sup.standard_missing_mb : 0}MB (all \u2264 240MB/mod)</div>
              </div>
              <div class="card">
                <div class="metric-label">App Full Extensions (${sup ? sup.full_cached : 0} / ${sup ? sup.full_total : 10} cached)</div>
                <div class="metric-val" style="font-size:18px">${fullPct}%</div>
                <div class="bar-track" style="margin-top:6px"><div class="bar-fill" style="width:${fullPct}%"></div></div>
                <div class="mono small muted" style="margin-top:4px">Uncached est: ~${sup ? sup.full_missing_mb : 0}MB (compilers &amp; DBs)</div>
              </div>
            </div>

            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <div class="seg-control">
                <button class="seg-btn ${supFilter === "all" ? "active" : ""}" onclick="UMXViewsCore.setSupplementFilter('all')">All (${allSupMods.length})</button>
                <button class="seg-btn ${supFilter === "standard" ? "active" : ""}" onclick="UMXViewsCore.setSupplementFilter('standard')">Standard</button>
                <button class="seg-btn ${supFilter === "full" ? "active" : ""}" onclick="UMXViewsCore.setSupplementFilter('full')">Full</button>
                <button class="seg-btn ${supFilter === "missing" ? "active" : ""}" onclick="UMXViewsCore.setSupplementFilter('missing')">Missing Only</button>
                <button class="seg-btn ${supFilter === "cached" ? "active" : ""}" onclick="UMXViewsCore.setSupplementFilter('cached')">Cached Only</button>
              </div>
              <div class="row" style="flex-wrap:wrap">
                ${
                  curEd !== "full"
                    ? `<label class="check-row small"><input type="checkbox" ${Core._supUpgradeToFull ? "checked" : ""} onchange="UMXViewsCore._supUpgradeToFull=this.checked" /> Also unlock App &amp; Runtime Full</label>`
                    : ""
                }
                <button type="button" class="btn btn-primary btn-sm" ${selectedSet.size === 0 ? "disabled" : ""} onclick="UMXViewsCore.pullSelectedSupplements()">Pull Selected (${selectedSet.size}${selectedMB > 0 ? " \u00b7 ~" + selectedMB + "MB" : ""})</button>
              </div>
            </div>

            <div class="sup-mod-grid">
              ${filteredSupMods
                .map((m) => {
                  const isSel = selectedSet.has(m.id);
                  return `<div class="sup-mod-card ${isSel ? "selected" : ""} ${m.cached ? "cached" : ""}">
                    <div class="row-between" style="gap:6px">
                      <label class="check-row" style="font-weight:700;font-size:13px">
                        <input type="checkbox" ${isSel ? "checked" : ""} onchange="UMXViewsCore.toggleSupplementSelect(${UMX.jsArg(m.id)})" />
                        <span>${UMX.esc(m.id)}</span>
                      </label>
                      <div class="row" style="gap:4px">
                        <span class="badge ${m.edition === "full" ? "badge-dashed" : "badge-outline"}">${m.edition === "full" ? "Full" : "Standard"}</span>
                        <span class="badge ${m.cached ? "badge-solid" : "badge-outline"}">${m.cached ? (m.cached_size ? "Cached \u00b7 " + UMX.esc(m.cached_size) : "Cached") : `~${m.approx_size_mb || 0}MB`}</span>
                      </div>
                    </div>
                    <div class="small muted">${UMX.esc(m.name)}</div>
                    <div class="mono small muted ltr-tech" dir="ltr" style="word-break:break-all">${UMX.esc(m.resolved_image)}${m.image_source && m.image_source !== "default" ? ` [${UMX.esc(m.image_source)}]` : ""}</div>
                    <div class="row-between" style="margin-top:auto;padding-top:4px;gap:6px;flex-wrap:wrap">
                      <span class="small muted">${UMX.esc(m.category)} \u00b7 ${m.installed_count || 0} inst${m.running_count ? ` (${m.running_count} run)` : ""}</span>
                      <div class="row" style="gap:4px">
                        <button type="button" class="btn btn-sm" onclick="UMXViewsCore.pullSingleSupplement(${UMX.jsArg(m.id)})">${m.cached ? "Refresh" : "Install"}</button>
                        ${m.cached ? `<button type="button" class="btn btn-sm btn-danger" onclick="UMXViewsCore.uninstallSupplementModule(${UMX.jsArg(m.id)},'runtime',false)">Uninstall</button>` : ""}
                      </div>
                    </div>
                  </div>`;
                })
                .join("")}
            </div>
          </div>

          <div class="card-strong stack-md">
            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <div>
                <h3 style="margin:0">Custom Stack Composer (Upgraded Puzzle Selector)</h3>
                <div class="small muted">Combine ingress, language runtimes, and private databases with live cache awareness and one-click 443 HTTPS wiring.</div>
              </div>
              <div class="row" style="flex-wrap:wrap">
                <div class="seg-control">
                  <button class="seg-btn ${edFilter === "all" ? "active" : ""}" onclick="UMXViewsCore.setComposerEditionFilter('all')">All Pieces</button>
                  <button class="seg-btn ${edFilter === "standard" ? "active" : ""}" onclick="UMXViewsCore.setComposerEditionFilter('standard')">Standard Only</button>
                </div>
                ${(wsCat.presets || [])
                  .map(
                    (pr) => `<button type="button" class="btn btn-sm" title="${UMX.esc(pr.summary)}" onclick="UMXViewsCore.applyWebStackPreset(${UMX.jsArg(pr.id)})">${UMX.esc(pr.name)}</button>`
                  )
                  .join("")}
              </div>
            </div>

            <div class="ws-puzzle-board">
              <div class="ws-puzzle-col">
                <div class="pw-step-head" style="margin:0"><span class="pw-step-num">1</span><span>Web Ingress (Single Select)</span></div>
                <div class="ws-piece-list">
                  ${(wsCat.ingress_pieces || [])
                    .filter(keepPiece)
                    .map(
                      (p) => `<button type="button" class="ws-piece ${st.ingress === p.id ? "active" : ""}" onclick="UMXViewsCore.selectWebIngress(${UMX.jsArg(p.id)})">
                        <div class="row-between" style="gap:4px">
                          <strong>${UMX.esc(p.name)}</strong>
                          <div class="row" style="gap:4px">
                            <span class="badge ${p.edition === "full" ? "badge-dashed" : "badge-outline"}">${p.edition === "full" ? "Full" : "Std"}</span>
                            ${p.id === "none" ? `<span class="badge badge-outline">None</span>` : renderCachePill(p.id, p.approx_size_mb)}
                          </div>
                        </div>
                        <div class="small muted">${UMX.esc(p.summary)}</div>
                      </button>`
                    )
                    .join("")}
                </div>
              </div>

              <div class="ws-puzzle-col">
                <div class="pw-step-head" style="margin:0"><span class="pw-step-num">2</span><span>Language Runtimes (Multi Select)</span></div>
                <div class="ws-piece-list">
                  ${(wsCat.runtime_pieces || [])
                    .filter(keepPiece)
                    .map((p) => {
                      const on = (st.runtimes || []).includes(p.id);
                      return `<button type="button" class="ws-piece ${on ? "active" : ""}" onclick="UMXViewsCore.toggleWebRuntime(${UMX.jsArg(p.id)})">
                        <div class="row-between" style="gap:4px">
                          <strong>${on ? "\u2713 " : ""}${UMX.esc(p.name)}</strong>
                          <div class="row" style="gap:4px">
                            <span class="badge ${p.edition === "full" ? "badge-dashed" : "badge-outline"}">${p.edition === "full" ? "Full" : "Std"}</span>
                            ${renderCachePill(p.id, p.approx_size_mb)}
                          </div>
                        </div>
                        <div class="small muted">${UMX.esc(p.summary)}</div>
                      </button>`;
                    })
                    .join("")}
                </div>
              </div>

              <div class="ws-puzzle-col">
                <div class="pw-step-head" style="margin:0"><span class="pw-step-num">3</span><span>Databases &amp; Addons (Internal Only)</span></div>
                <div class="ws-piece-list">
                  ${(wsCat.addon_pieces || [])
                    .filter(keepPiece)
                    .map((p) => {
                      const on = (st.addons || []).includes(p.id);
                      return `<button type="button" class="ws-piece ${on ? "active" : ""}" onclick="UMXViewsCore.toggleWebAddon(${UMX.jsArg(p.id)})">
                        <div class="row-between" style="gap:4px">
                          <strong>${on ? "\u2713 " : ""}${UMX.esc(p.name)}</strong>
                          <div class="row" style="gap:4px">
                            <span class="badge ${p.edition === "full" ? "badge-dashed" : "badge-outline"}">${p.edition === "full" ? "Full" : "Std"}</span>
                            ${renderCachePill(p.id === "cron" ? "bash" : p.id, p.approx_size_mb)}
                          </div>
                        </div>
                        <div class="small muted">${UMX.esc(p.summary)}</div>
                      </button>`;
                    })
                    .join("")}
                </div>
              </div>
            </div>

            <div class="ws-wiring-bar">
              <strong class="small">Live Wiring:</strong>
              ${flowPills.join(" ")}
              <span class="mono small muted ltr-tech" dir="ltr" style="margin-inline-start:auto">Est. images: ~${estMB}MB</span>
            </div>

            <div class="grid-4">
              <label class="field">
                <span>Stack Name (blank = auto)</span>
                <input id="ws-name" class="ltr-tech" dir="ltr" value="${UMX.esc(st.stackName)}" oninput="UMXViewsCore._wsState.stackName=this.value" placeholder="e.g. my-portal" />
              </label>
              <label class="field">
                <span>Ingress Route Strategy</span>
                <select id="ws-route-mode" onchange="UMXViewsCore._wsState.routeMode=this.value;UMX.renderActiveTab()">
                  <option value="hybrid" ${st.routeMode !== "proxy_root" ? "selected" : ""}>Hybrid (/ static + /api/&lt;lang&gt;/ proxy)</option>
                  <option value="proxy_root" ${st.routeMode === "proxy_root" ? "selected" : ""}>Root Proxy (/ directly to first runtime)</option>
                </select>
              </label>
              <label class="field">
                <span>Bind 443 HTTPS Domain (optional)</span>
                <input id="ws-domain" class="ltr-tech" dir="ltr" value="${UMX.esc(st.domain)}" oninput="UMXViewsCore._wsState.domain=this.value" placeholder="e.g. app.example.com" />
              </label>
              <label class="field">
                <span>Direct Host TCP Port (0 = internal only)</span>
                <input id="ws-host-port" class="ltr-tech" dir="ltr" type="number" value="${UMX.esc(st.publishHostPort)}" oninput="UMXViewsCore._wsState.publishHostPort=this.value" placeholder="0 (use 443 reverse proxy)" />
              </label>
            </div>

            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <div class="row" style="flex-wrap:wrap">
                <label class="check-row"><input type="checkbox" id="ws-bind-443" ${st.bindPort443 ? "checked" : ""} onchange="UMXViewsCore._wsState.bindPort443=this.checked;UMX.renderActiveTab()" /> Auto-bind domain to Tab 04 Port 443 (mid-nginx)</label>
                <label class="check-row"><input type="checkbox" id="ws-autostart" ${st.autoStart !== false ? "checked" : ""} onchange="UMXViewsCore._wsState.autoStart=this.checked" /> Start containers immediately after build</label>
              </div>
              <div class="row">
                <button type="button" class="btn btn-sm" onclick="UMXViewsCore.previewWebStack()">Preview Proxy &amp; Compose</button>
                <button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsCore.buildWebStack()">Build Docker Stack</button>
              </div>
            </div>
          </div>

          ${Core.renderDeployedWebStacksSection(ctx.webStacks, ctx.standaloneSiteInstances)}

          <div>
            <div class="section-head">
              <h3>Single-Module Standalone Catalog (Edition: ${UMX.esc(curEd)})</h3>
              <div class="seg-control">
                <button class="seg-btn ${siteFilter === "ingress" ? "active" : ""}" onclick="UMX.subTabs.siteCatalog='ingress';UMX.renderActiveTab()">Ingress</button>
                <button class="seg-btn ${siteFilter === "runtime" ? "active" : ""}" onclick="UMX.subTabs.siteCatalog='runtime';UMX.renderActiveTab()">Runtimes</button>
                <button class="seg-btn ${siteFilter === "web2" ? "active" : ""}" onclick="UMX.subTabs.siteCatalog='web2';UMX.renderActiveTab()">Web2 &amp; DB</button>
              </div>
            </div>
            <div class="grid-3">
              ${filteredMods
                .map((m) => {
                  const sm = supByID[m.id];
                  return `<div class="card stack-sm">
                    <div class="row-between">
                      <strong>${UMX.esc(m.name)}</strong>
                      <div class="row" style="gap:4px">
                        <span class="badge ${m.edition === "full" ? "badge-dashed" : "badge-outline"}">${UMX.esc(m.edition)}</span>
                        ${sm && sm.cached ? `<span class="badge badge-solid">Cached</span>` : ""}
                      </div>
                    </div>
                    <div class="small muted">${UMX.esc(m.description)}</div>
                    <div class="mono small muted ltr-tech" dir="ltr">${UMX.esc((sm && sm.resolved_image) || (m.default_image + ":" + m.default_tag))} (~${m.approx_size_mb || 30}MB)</div>
                    <div class="row" style="flex-wrap:wrap">
                      <button class="btn btn-sm" onclick="UMXViewsCore.openCreateBuiltinModal(${UMX.jsArg(m.id)},${UMX.jsArg(m.name)},${UMX.jsArg(m.default_tag)})">Create Standalone</button>
                      <button class="btn btn-sm" onclick="UMXViewsCore.pullSingleSupplement(${UMX.jsArg(m.id)})">${sm && sm.cached ? "Refresh" : "Install"}</button>
                      ${sm && sm.cached ? `<button class="btn btn-sm btn-danger" onclick="UMXViewsCore.uninstallSupplementModule(${UMX.jsArg(m.id)},'runtime',false)">Uninstall</button>` : ""}
                    </div>
                  </div>`;
                })
                .join("")}
            </div>
          </div>
        </div>`;
    },

    setSupplementFilter(f) {
      UMX.subTabs.supplementFilter = f;
      UMX.renderActiveTab();
    },

    setComposerEditionFilter(f) {
      UMX.subTabs.composerEditionFilter = f;
      UMX.renderActiveTab();
    },

    toggleSupplementSelect(modID) {
      const list = Core._supSelected || [];
      Core._supSelected = list.includes(modID) ? list.filter((x) => x !== modID) : [...list, modID];
      UMX.renderActiveTab();
    },

    selectSupplementPreset(kind) {
      const sup = Core._supLastReport;
      if (kind === "clear" || !sup) {
        Core._supSelected = [];
      } else if (kind === "missing-standard") {
        Core._supSelected = [...(sup.recommended_standard_missing || [])];
      } else if (kind === "full-essentials") {
        const cachedSet = new Set((sup.modules || []).filter((m) => m.cached).map((m) => m.id));
        Core._supSelected = (sup.recommended_full_addons || []).filter((id) => !cachedSet.has(id));
      }
      UMX.renderActiveTab();
    },

    async pullSingleSupplement(modID, domain, fromUnified) {
      const dom = domain || "runtime";
      UMX.toast(`Pulling module ${modID}...`);
      try {
        const rep = await UMX.api("POST", "/runtime/supplement/pull", { domain: dom, module_ids: [modID], upgrade_to_full: false });
        if (fromUnified) {
          UMX.toast(rep && rep.failed_count > 0 ? `Pull failed for ${modID}` : `Installed ${modID}`);
          await Core.openUnifiedCacheModal(Core._unifiedCacheFilter || "all");
        } else {
          Core.openSupplementPullResultModal(rep);
        }
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Pull failed: " + err.message);
      }
    },

    async uninstallSupplementModule(modID, domain, force, fromUnified) {
      if (!force) {
        if (!confirm(`Uninstall local cached Docker image for "${modID}"?\nExisting port rules and configuration files are not deleted.`)) {
          return;
        }
      }
      UMX.toast(`Uninstalling module ${modID}...`);
      try {
        const rep = await UMX.api("POST", "/runtime/supplement/remove", {
          domain: domain || "",
          module_ids: [modID],
          force: !!force,
        });
        if (fromUnified) {
          UMX.toast(`Removed cached image for ${modID}`);
          await Core.openUnifiedCacheModal(Core._unifiedCacheFilter || "all");
        } else {
          Core.openSupplementRemoveResultModal(rep);
        }
        await UMX.renderActiveTab();
      } catch (err) {
        if (!force && err && err.status === 409 && err.code === "MODULE_IN_USE") {
          const results = (err.payload && err.payload.report && err.payload.report.results) || [];
          const inUse = [];
          for (const r of results) {
            for (const instId of r.in_use_instances || []) {
              if (!inUse.includes(instId)) inUse.push(instId);
            }
          }
          const listLabel = inUse.length > 0 ? inUse.join(", ") : "active container(s)";
          if (confirm(`Module "${modID}" is currently used by running instance(s): ${listLabel}.\n\nForce-remove the cached image anyway? Running instances and host port rules remain untouched, but rebuilding will re-pull the image.`)) {
            return Core.uninstallSupplementModule(modID, domain, true, fromUnified);
          }
          return;
        }
        UMX.toast("Uninstall failed: " + err.message);
      }
    },

    openSupplementRemoveResultModal(rep) {
      const rows = ((rep && rep.results) || [])
        .map(
          (r) => `<div class="app-finding-item">
            <div class="row-between">
              <strong class="mono ltr-tech" dir="ltr">${UMX.esc(r.module_id)}</strong>
              <span class="badge ${r.success ? "badge-solid" : "badge-dashed"}">${r.success ? "Removed" : r.blocked ? "Blocked (In Use)" : "Failed"}</span>
            </div>
            <div class="mono small muted ltr-tech" dir="ltr">${UMX.esc(r.resolved_image || "")}</div>
            ${r.in_use_instances && r.in_use_instances.length ? `<div class="small muted">Running instances: ${UMX.esc(r.in_use_instances.join(", "))}</div>` : ""}
            ${r.error ? `<div class="small">${UMX.esc(r.error)}</div>` : ""}
          </div>`
        )
        .join("");
      UMX.openModal(
        "Kernel & Module Uninstall Result",
        `Removed: ${(rep && rep.removed_count) || 0} \u00b7 Blocked: ${(rep && rep.blocked_count) || 0} \u00b7 Failed: ${(rep && rep.failed_count) || 0}`,
        `<div class="stack-sm">${rows || '<div class="small muted">No modules selected.</div>'}</div>`,
        `<button class="btn btn-primary" onclick="UMX.closeModal()">Done</button>`
      );
    },

    async openUnifiedCacheModal(filter) {
      const activeFilter = filter || Core._unifiedCacheFilter || "all";
      Core._unifiedCacheFilter = activeFilter;
      let rep = null;
      try {
        rep = await UMX.api("GET", "/runtime/supplement");
      } catch (err) {
        UMX.toast("Failed to load unified cache overview: " + err.message);
        return;
      }
      const allMods = (rep && Array.isArray(rep.modules)) ? rep.modules : [];
      const proxyCount = allMods.filter((m) => m.domain === "proxy").length;
      const runtimeCount = allMods.filter((m) => m.domain !== "proxy").length;
      const cachedCount = allMods.filter((m) => m.cached).length;
      const visible = allMods.filter((m) => {
        if (activeFilter === "proxy") return m.domain === "proxy";
        if (activeFilter === "runtime") return m.domain !== "proxy";
        if (activeFilter === "cached") return !!m.cached;
        return true;
      });

      const bodyHTML = `
        <div class="stack-md">
          <div class="grid-3">
            <div class="card">
              <div class="metric-label">Total Cached Images</div>
              <div class="metric-val" style="font-size:18px">${cachedCount} / ${allMods.length}</div>
              <div class="mono small muted" style="margin-top:4px">Docker: ${rep && rep.docker_ok ? "ONLINE" : "OFFLINE"}</div>
            </div>
            <div class="card">
              <div class="metric-label">Proxy Kernels (${UMX.esc((rep && rep.proxy_edition) || "standard")})</div>
              <div class="metric-val" style="font-size:18px">${(rep && (rep.proxy_standard_cached + rep.proxy_full_cached)) || 0} / ${proxyCount}</div>
              <div class="mono small muted" style="margin-top:4px">Primary ${(rep && rep.proxy_standard_cached) || 0}/${(rep && rep.proxy_standard_total) || 5} \u00b7 More/Legacy ${(rep && rep.proxy_full_cached) || 0}/${(rep && rep.proxy_full_total) || 8}</div>
            </div>
            <div class="card">
              <div class="metric-label">App &amp; Runtime (${UMX.esc((rep && rep.runtime_edition) || "standard")})</div>
              <div class="metric-val" style="font-size:18px">${(rep && (rep.runtime_standard_cached + rep.runtime_full_cached)) || 0} / ${runtimeCount}</div>
              <div class="mono small muted" style="margin-top:4px">Standard ${(rep && rep.runtime_standard_cached) || 0}/${(rep && rep.runtime_standard_total) || 8} \u00b7 Full ${(rep && rep.runtime_full_cached) || 0}/${(rep && rep.runtime_full_total) || 10}</div>
            </div>
          </div>

          <div class="seg-control">
            <button class="seg-btn ${activeFilter === "all" ? "active" : ""}" onclick="UMXViewsCore.openUnifiedCacheModal('all')">All (${allMods.length})</button>
            <button class="seg-btn ${activeFilter === "proxy" ? "active" : ""}" onclick="UMXViewsCore.openUnifiedCacheModal('proxy')">Proxy Kernels (${proxyCount})</button>
            <button class="seg-btn ${activeFilter === "runtime" ? "active" : ""}" onclick="UMXViewsCore.openUnifiedCacheModal('runtime')">App &amp; Runtime (${runtimeCount})</button>
            <button class="seg-btn ${activeFilter === "cached" ? "active" : ""}" onclick="UMXViewsCore.openUnifiedCacheModal('cached')">Cached Only (${cachedCount})</button>
          </div>

          <div class="table-wrap">
            <table>
              <thead><tr><th>Module</th><th>Domain / Edition</th><th>Image &amp; Size</th><th>Instances</th><th class="right">Actions</th></tr></thead>
              <tbody>
                ${visible
                  .map(
                    (m) => `<tr>
                      <td><strong>${UMX.esc(m.id)}</strong><div class="small muted">${UMX.esc(m.name)}</div></td>
                      <td>
                        <span class="badge badge-outline">${UMX.esc(m.domain)}</span>
                        <span class="badge ${m.edition === "full" ? "badge-dashed" : "badge-outline"}">${UMX.esc(m.edition)}</span>
                      </td>
                      <td class="mono small ltr-tech" dir="ltr">
                        <div>${UMX.esc(m.resolved_image)}</div>
                        <div class="muted">${m.cached ? "Cached" + (m.cached_size ? " \u00b7 " + UMX.esc(m.cached_size) : "") : `Est. ~${m.approx_size_mb || 0}MB`}</div>
                      </td>
                      <td class="small mono">${m.installed_count || 0} inst${m.running_count ? ` \u00b7 <strong>${m.running_count} run</strong>` : ""}</td>
                      <td class="right">
                        <div class="row" style="justify-content:flex-end;gap:4px">
                          <button type="button" class="btn btn-sm" onclick="UMXViewsCore.pullSingleSupplement(${UMX.jsArg(m.id)},${UMX.jsArg(m.domain)},true)">${m.cached ? "Refresh" : "Install"}</button>
                          ${m.cached ? `<button type="button" class="btn btn-sm btn-danger" onclick="UMXViewsCore.uninstallSupplementModule(${UMX.jsArg(m.id)},${UMX.jsArg(m.domain)},false,true)">Uninstall</button>` : ""}
                        </div>
                      </td>
                    </tr>`
                  )
                  .join("") || `<tr><td colspan="5" class="muted">No matching cached modules</td></tr>`}
              </tbody>
            </table>
          </div>
        </div>`;

      UMX.openModal(
        `Unified Docker Cache & Kernel Overview (${allMods.length} Modules)`,
        "Shared across Tab 02 Proxy Manager and Tab 03 App & Runtime Center \u00b7 Zero orphan port rules on uninstall",
        bodyHTML,
        `<button type="button" class="btn btn-primary" onclick="UMX.closeModal()">Close</button>`,
        true
      );
    },

    async pullSelectedSupplements() {
      const ids = [...(Core._supSelected || [])];
      if (ids.length === 0 && !Core._supUpgradeToFull) {
        UMX.toast("Select at least one module to pull");
        return;
      }
      UMX.toast(`Pulling ${ids.length} selected module(s)...`);
      try {
        const rep = await UMX.api("POST", "/runtime/supplement/pull", {
          domain: "runtime",
          module_ids: ids,
          upgrade_to_full: !!Core._supUpgradeToFull,
        });
        Core._supSelected = [];
        Core._supUpgradeToFull = false;
        Core.openSupplementPullResultModal(rep);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Supplement pull failed: " + err.message);
      }
    },

    async upgradeEditionToFullNow() {
      if (!confirm("Unlock App & Runtime Full Edition (independent from Tab 02 Proxy Edition)? Images remain lazy-pulled on demand.")) return;
      try {
        await UMX.api("POST", "/runtime/supplement/pull", { domain: "runtime", module_ids: [], upgrade_to_full: true });
        UMX.toast("Unlocked App & Runtime Full Edition");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Upgrade failed: " + err.message);
      }
    },

    async switchRuntimeEditionToStandard() {
      if (!confirm("Switch App & Runtime Edition back to Standard? Existing running containers are not deleted.")) return;
      try {
        await UMX.api("POST", "/runtime/supplement/pull", { domain: "runtime", module_ids: [], downgrade_to_standard: true });
        UMX.toast("Switched App & Runtime Edition to Standard");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Switch failed: " + err.message);
      }
    },

    openSupplementPullResultModal(rep) {
      const rows = ((rep && rep.results) || [])
        .map(
          (r) => `<div class="app-finding-item">
            <div class="row-between">
              <strong class="mono ltr-tech" dir="ltr">${UMX.esc(r.module_id)}</strong>
              <span class="badge ${r.success ? "badge-solid" : "badge-dashed"}">${r.success ? "Pulled" : "Failed"}</span>
            </div>
            <div class="mono small muted ltr-tech" dir="ltr">${UMX.esc(r.resolved_image || "")}</div>
            ${r.error ? `<div class="small">${UMX.esc(r.error)}</div>` : ""}
          </div>`
        )
        .join("");
      UMX.openModal(
        "Kernel Supplement Pull Result",
        `Edition: ${(rep && rep.edition) || "standard"} \u00b7 Pulled: ${(rep && rep.pulled_count) || 0} \u00b7 Failed: ${(rep && rep.failed_count) || 0}`,
        `<div class="stack-sm">${rows || '<div class="small muted">Edition updated with no images requested.</div>'}</div>`,
        `<button class="btn btn-primary" onclick="UMX.closeModal()">Done</button>`
      );
    },

    selectWebIngress(id) {
      Core._wsState.ingress = id;
      UMX.renderActiveTab();
    },

    toggleWebRuntime(id) {
      const list = Core._wsState.runtimes || [];
      Core._wsState.runtimes = list.includes(id) ? list.filter((x) => x !== id) : [...list, id];
      UMX.renderActiveTab();
    },

    toggleWebAddon(id) {
      const list = Core._wsState.addons || [];
      Core._wsState.addons = list.includes(id) ? list.filter((x) => x !== id) : [...list, id];
      UMX.renderActiveTab();
    },

    applyWebStackPreset(presetId) {
      const presets = (Core._wsCatalog && Core._wsCatalog.presets) || [];
      const pr = presets.find((p) => p.id === presetId);
      if (!pr) return;
      Core._wsState.ingress = pr.ingress || "nginx";
      Core._wsState.runtimes = [...(pr.runtimes || [])];
      Core._wsState.addons = [...(pr.addons || [])];
      UMX.toast("Applied stack preset: " + pr.name);
      UMX.renderActiveTab();
    },

    collectWebStackPayload() {
      const st = Core._wsState;
      return {
        stack_name: (st.stackName || "").trim(),
        ingress: st.ingress || "nginx",
        runtimes: [...(st.runtimes || [])],
        addons: [...(st.addons || [])],
        route_mode: st.routeMode || "hybrid",
        domain: (st.domain || "").trim(),
        bind_port_443: !!st.bindPort443 && !!(st.domain || "").trim(),
        publish_host_port: parseInt(st.publishHostPort || "0", 10) || 0,
        auto_start: st.autoStart !== false,
      };
    },

    async previewWebStack() {
      const payload = Core.collectWebStackPayload();
      try {
        const prev = await UMX.api("POST", "/webstacks/preview", payload);
        const routeHTML =
          (prev.routes || []).length > 0
            ? (prev.routes || [])
                .map((r) => `<div class="mono small">${UMX.esc(r.path)} \u2192 ${UMX.esc(r.target_addr)} (${UMX.esc(r.runtime_type)})</div>`)
                .join("")
            : `<div class="small muted">No auto HTTP reverse-proxy routes (static or worker-only stack)</div>`;
        const envHTML =
          prev.env_summary && Object.keys(prev.env_summary).length > 0
            ? `<div class="card stack-xs"><div class="card-title" style="margin:0">Injected Database Connection Variables</div><pre class="code-box">${UMX.esc(Object.entries(prev.env_summary).map(([k, v]) => `${k}=${v}`).join("\n"))}</pre></div>`
            : "";
        UMX.openModal(
          `Stack Preview: ${prev.stack_name}`,
          `Ingress: ${prev.ingress} \u00b7 Est. images ~${prev.estimated_size_mb}MB${prev.bind_domain ? " \u00b7 Auto-bind https://" + prev.bind_domain : ""}`,
          `<div class="stack-md">
            <div class="card stack-xs"><div class="card-title" style="margin:0">Generated Reverse-Proxy Routes</div>${routeHTML}</div>
            ${envHTML}
            ${prev.ingress_config ? `<div class="card stack-xs"><div class="card-title" style="margin:0">Generated Ingress Config</div><pre class="code-box">${UMX.esc(prev.ingress_config)}</pre></div>` : ""}
            <div class="card stack-xs"><div class="card-title" style="margin:0">Reference docker-compose.yml</div><pre class="code-box">${UMX.esc(prev.compose_yaml)}</pre></div>
          </div>`,
          `<button class="btn" onclick="UMX.closeModal()">Back to Workshop</button>
           <button class="btn btn-primary" onclick="UMX.closeModal();UMXViewsCore.buildWebStack()">Confirm &amp; Build Stack</button>`,
          true
        );
      } catch (err) {
        UMX.toast("Preview failed: " + err.message);
      }
    },

    async buildWebStack() {
      const payload = Core.collectWebStackPayload();
      try {
        const res = await UMX.api("POST", "/webstacks/build", payload);
        Core._wsState.stackName = "";
        UMX.toast(`Web stack ${res.stack_name} built successfully`);
        const stagesHTML = (res.stages || [])
          .map((s) => `<div class="mono small">[${UMX.esc(s.status)}] ${UMX.esc(s.stage)}: ${UMX.esc(s.message)}</div>`)
          .join("");
        UMX.openModal(
          `Stack Built: ${res.stack_name}`,
          `Created ${(res.instances || []).length} linked container(s) on umbramux-net`,
          `<div class="stack-sm">
            ${stagesHTML}
            ${res.bound_domain ? `<div class="card small">\u2713 Bound <strong>https://${UMX.esc(res.bound_domain)}</strong> in Tab 04 Port Manager</div>` : ""}
          </div>`,
          `<button class="btn btn-primary" onclick="UMX.closeModal()">Done</button>`
        );
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Build failed: " + err.message);
      }
    },

    async runWebStackBatch(stackName, action) {
      try {
        const stacks = await UMX.api("GET", "/webstacks");
        const g = (stacks || []).find((x) => x.stack_name === stackName);
        if (!g) return;
        for (const inst of g.instances || []) {
          await UMX.api("POST", `/instances/${encodeURIComponent(inst.id)}/${action}`);
        }
        UMX.toast(`Stack ${stackName}: ${action} complete`);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Batch action failed: " + err.message);
      }
    },

    async deleteWebStack(stackName) {
      if (!confirm(`Delete puzzle stack "${stackName}", all of its containers, and any linked 443 route?`)) return;
      const purge = confirm("Also delete source code and config directories on disk?\nClick OK to purge files, or Cancel to stop and remove containers only.");
      try {
        await UMX.api("DELETE", `/webstacks/${encodeURIComponent(stackName)}?purge=${purge}`);
        UMX.toast("Removed web stack: " + stackName);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Delete failed: " + err.message);
      }
    },

  });
})();
