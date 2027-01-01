(function () {
  "use strict";

  const Core = (window.UMXViewsCore = window.UMXViewsCore || {});
  Object.assign(Core, {
    async renderWebRuntimeCenter(root) {
      const validTabs = new Set(["templates", "thirdparty", "composer", "settings"]);
      const activeSub = validTabs.has(UMX.subTabs.sites) ? UMX.subTabs.sites : "templates";
      UMX.subTabs.sites = activeSub;

      const [instances, modules, pcfg, wsCat, webStacks, supReport, rtSettings, tplData, extCatData] = await Promise.all([
        UMX.api("GET", "/instances"),
        UMX.api("GET", "/modules?edition=full"),
        UMX.api("GET", "/panel-config"),
        Core._wsCatalog ? Promise.resolve(Core._wsCatalog) : UMX.api("GET", "/webstacks/catalog"),
        UMX.api("GET", "/webstacks"),
        UMX.api("GET", "/runtime/supplement?domain=runtime").catch(() => null),
        UMX.api("GET", "/runtime/settings").catch(() => null),
        UMX.api("GET", "/appstore/templates").catch(() => null),
        activeSub === "thirdparty" ? UMX.api("GET", "/appstore/catalog").catch(() => null) : Promise.resolve(Core._extCatalogCache),
      ]);
      Core._wsCatalog = wsCat || { ingress_pieces: [], runtime_pieces: [], addon_pieces: [], presets: [] };
      Core._supLastReport = supReport;
      Core._rtSettingsCache = rtSettings;
      if (tplData) Core._tplCatalogCache = tplData;
      if (extCatData) Core._extCatalogCache = extCatData;

      const appStoreState = (rtSettings && rtSettings.app_store) || {
        disclaimer_accepted: !!(pcfg && pcfg.app_store_disclaimer_accepted),
        strict_scan_mode: true,
        sources: [],
      };
      Core._appSourcesCache = appStoreState;

      const curEd = (rtSettings && rtSettings.runtime_edition) || (supReport && supReport.runtime_edition) || (pcfg && pcfg.runtime_edition) || (rtSettings && rtSettings.edition) || "standard";
      const curProxyEd = (rtSettings && rtSettings.proxy_edition) || (supReport && supReport.proxy_edition) || (pcfg && pcfg.proxy_edition) || (rtSettings && rtSettings.edition) || "standard";
      const standaloneSiteInstances = (instances || []).filter(
        (i) => !UMX.isBuiltinProxy(i) && !UMX.isExternalDocker(i) && !(i.blueprint_id && i.blueprint_id.startsWith("webstack:"))
      );
      const builtinDeployed = (tplData && Array.isArray(tplData.deployed))
        ? tplData.deployed
        : (instances || []).filter((i) => String(i.blueprint_id || "").startsWith("appstore:builtin:"));
      const thirdPartyDeployed = (extCatData && Array.isArray(extCatData.deployed))
        ? extCatData.deployed
        : (instances || []).filter((i) => String(i.blueprint_id || "").startsWith("appstore:thirdparty:"));
      const activeAppCount = builtinDeployed.length + (webStacks || []).length + standaloneSiteInstances.length;
      const sources = Array.isArray(appStoreState.sources) ? appStoreState.sources : [];
      const enabledSources = sources.filter((s) => s.enabled);
      const cachedCount = supReport ? supReport.total_cached_count || 0 : 0;
      const totalModCount = supReport ? supReport.total_module_count || (modules || []).length : (modules || []).length;

      const ctx = {
        instances: instances || [],
        modules: modules || [],
        pcfg: pcfg || {},
        wsCat: Core._wsCatalog,
        webStacks: webStacks || [],
        standaloneSiteInstances,
        builtinTemplates: (tplData && Array.isArray(tplData.templates)) ? tplData.templates : [],
        builtinDeployed,
        extCatalog: extCatData || { apps: [], source_statuses: [], deployed: thirdPartyDeployed },
        thirdPartyDeployed,
        supReport,
        rtSettings: rtSettings || { edition: curEd, proxy_edition: curProxyEd, runtime_edition: curEd, custom_core_urls: {}, image_registry_mirror: "", app_store: appStoreState },
        appStoreState,
        sources,
        enabledSources,
        curEd,
        curProxyEd,
      };

      let subHTML = "";
      if (activeSub === "templates") {
        subHTML = Core.renderSitesSubTemplates(ctx);
      } else if (activeSub === "thirdparty") {
        subHTML = Core.renderSitesSubThirdParty(ctx);
      } else if (activeSub === "composer") {
        subHTML = Core.renderSitesSubComposer(ctx);
      } else {
        subHTML = Core.renderSitesSubSettings(ctx);
      }

      root.innerHTML = `
        <div class="stack-lg">
          <div class="card-dashed row-between" style="flex-wrap:wrap;gap:10px">
            <div>
              <div class="row" style="gap:8px;flex-wrap:wrap">
                <strong>03 App &amp; Runtime Center</strong>
                <span class="badge ${curEd === "full" ? "badge-solid" : "badge-outline"}">${curEd === "full" ? "App & Runtime Full" : "App & Runtime Standard"}</span>
                ${supReport ? `<span class="badge badge-outline">App Cache ${cachedCount}/${totalModCount}</span>` : ""}
                <span class="badge ${enabledSources.length > 0 ? "badge-solid" : "badge-dashed"}">${appStoreState.disclaimer_accepted ? `${enabledSources.length} External Source(s)` : "3rd-Party Locked"}</span>
              </div>
              <div class="small muted" style="margin-top:4px">Unified hub for built-in starter templates, guarded third-party app stores, custom stack composer with kernel supplement, and download mirror settings.</div>
            </div>
            <div class="row">
              <button class="btn btn-sm" onclick="UMXViewsOps.openPortMindMap(443,'tcp')">View 443 Mind-Map</button>
              <button class="btn btn-sm" onclick="UMX.switchTab('docker')">05 Docker &amp; Sandbox</button>
            </div>
          </div>

          <div class="app-subnav" role="tablist">
            <button type="button" class="app-subtab-btn ${activeSub === "templates" ? "active" : ""}" onclick="UMXViewsCore.switchSitesSubTab('templates')">
              <div class="row-between">
                <strong>1. Template Apps</strong>
                <span class="badge badge-outline">${activeAppCount} active</span>
              </div>
              <div class="small muted">Curated official-image templates &amp; deployed app cards</div>
            </button>

            <button type="button" class="app-subtab-btn ${activeSub === "thirdparty" ? "active" : ""}" onclick="UMXViewsCore.switchSitesSubTab('thirdparty')">
              <div class="row-between">
                <strong>2. Third-Party Apps</strong>
                <span class="badge badge-outline">${appStoreState.disclaimer_accepted ? `${enabledSources.length} on` : "Notice"}</span>
              </div>
              <div class="small muted">External store sources, disclaimer gate &amp; Compose scanner</div>
            </button>

            <button type="button" class="app-subtab-btn ${activeSub === "composer" ? "active" : ""}" onclick="UMXViewsCore.switchSitesSubTab('composer')">
              <div class="row-between">
                <strong>3. Custom Composer &amp; Supplement</strong>
                <span class="badge badge-outline">${cachedCount}/${totalModCount}</span>
              </div>
              <div class="small muted">Upgraded stack builder &amp; on-demand kernel supplement</div>
            </button>

            <button type="button" class="app-subtab-btn ${activeSub === "settings" ? "active" : ""}" onclick="UMXViewsCore.switchSitesSubTab('settings')">
              <div class="row-between">
                <strong>4. Runtime &amp; Sources</strong>
                <span class="badge badge-outline">${curEd === "full" ? "Full" : "Standard"}</span>
              </div>
              <div class="small muted">Edition tier, image mirror, custom core URLs &amp; store URLs</div>
            </button>
          </div>

          ${subHTML}
        </div>`;
    },

    switchSitesSubTab(tabId) {
      UMX.subTabs.sites = tabId;
      UMX.renderActiveTab();
    },

    renderSitesSubTemplates(ctx) {
      const templates = ctx.builtinTemplates || [];
      const deployedApps = ctx.builtinDeployed || [];

      return `
        <div class="stack-lg">
          <div class="card-strong stack-md">
            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <div>
                <h3 style="margin:0">Built-In Minimal Official Templates (${templates.length})</h3>
                <div class="small muted">Curated zero-bloat official upstream images with automatic umbramux-net isolation, mirror support, and one-click Tab 04 443 HTTPS subdomain or high-port publishing.</div>
              </div>
              <div class="row">
                <button class="btn btn-sm" onclick="UMXViewsCore.switchSitesSubTab('composer')">Open Custom Composer</button>
                <button class="btn btn-sm" onclick="UMXViewsCore.switchSitesSubTab('thirdparty')">Third-Party Store</button>
              </div>
            </div>

            <div class="grid-3">
              ${templates
                .map((tpl) => {
                  const firstPort = (tpl.ports && tpl.ports[0]) || null;
                  const portDesc = firstPort ? `${firstPort.container_port}/${firstPort.protocol || "tcp"}` : "internal";
                  return `<div class="app-template-card">
                    <div class="row-between" style="gap:6px">
                      <strong>${UMX.esc(tpl.name)}</strong>
                      <span class="badge ${tpl.edition === "full" ? "badge-dashed" : "badge-outline"}">${tpl.edition === "full" ? "Full" : "Standard"}</span>
                    </div>
                    <div class="small muted">${UMX.esc(tpl.summary)}</div>
                    <div class="mono small muted ltr-tech" dir="ltr">${UMX.esc(tpl.image)} \u00b7 ${UMX.esc(portDesc)}</div>
                    ${tpl.access_notes ? `<div class="small muted">${UMX.esc(tpl.access_notes)}</div>` : ""}
                    <div class="row-between" style="margin-top:auto;padding-top:6px">
                      <div class="row" style="gap:4px">
                        <span class="badge badge-outline">${UMX.esc(tpl.category)}</span>
                        ${tpl.supports_443 ? `<span class="badge badge-outline">443 Ready</span>` : `<span class="badge badge-dashed">Direct TCP</span>`}
                      </div>
                      <button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsCore.openBuiltinTemplateDeployModal(${UMX.jsArg(tpl.id)})">Configure &amp; Deploy</button>
                    </div>
                  </div>`;
                })
                .join("")}
            </div>
          </div>

          ${Core.renderDeployedAppStoreCards("Deployed Template Apps", deployedApps, "No built-in template apps deployed yet. Click Configure & Deploy on any official template card above.")}
          ${Core.renderDeployedWebStacksSection(ctx.webStacks, ctx.standaloneSiteInstances)}
        </div>`;
    },

    renderDeployedAppStoreCards(heading, apps, emptyHint) {
      const list = apps || [];
      return `
        <div>
          <div class="section-head">
            <h3>${UMX.esc(heading)} (${list.length})</h3>
          </div>
          ${
            list.length === 0
              ? `<div class="card muted">${UMX.esc(emptyHint)}</div>`
              : `<div class="grid-2">
                  ${list
                    .map((inst) => {
                      const pubPorts = (inst.ports || []).map((p) => `${p.host_port}:${p.container_port}/${p.protocol || "tcp"}`).join(", ");
                      const accessURL = UMX.safeExternalURL(inst.web_ui_url || (inst.bound_domain ? `https://${inst.bound_domain}${inst.web_ui_path && inst.web_ui_path !== "/" ? inst.web_ui_path : ""}` : ""));
                      const bindTarget = `${inst.id}:${inst.internal_port || 80}`;
                      return `<div class="ws-stack-card">
                        <div class="row-between" style="gap:8px;flex-wrap:wrap">
                          <div>
                            <strong class="mono ltr-tech" dir="ltr">${UMX.esc(inst.id)}</strong>
                            ${inst.description ? `<span class="small muted"> \u00b7 ${UMX.esc(inst.description)}</span>` : ""}
                          </div>
                          <span class="badge ${inst.status === "running" ? "badge-solid" : "badge-outline"}">${UMX.esc(inst.status)}</span>
                        </div>
                        <div class="mono small muted ltr-tech" dir="ltr">${UMX.esc(inst.image)}:${UMX.esc(inst.pinned_tag)}${pubPorts ? ` \u00b7 Ports: ${UMX.esc(pubPorts)}` : ` \u00b7 Internal :${inst.internal_port || 80}`}</div>
                        ${
                          accessURL
                            ? `<div class="row-between small card" style="padding:7px 10px;gap:8px;flex-wrap:wrap">
                                 <span class="mono ltr-tech" dir="ltr" style="word-break:break-all"><strong>${UMX.esc(accessURL)}</strong></span>
                                 <a class="btn btn-primary btn-sm" href="${UMX.esc(accessURL)}" target="_blank" rel="noopener noreferrer">Open Web UI \u2197</a>
                               </div>`
                            : ""
                        }
                        <div class="row" style="flex-wrap:wrap">
                          <button class="btn btn-sm" onclick="UMX.runInstanceAction(${UMX.jsArg(inst.id)},'${inst.status === "running" ? "stop" : "start"}')">${inst.status === "running" ? "Stop" : "Start"}</button>
                          <button class="btn btn-sm" onclick="UMX.runInstanceAction(${UMX.jsArg(inst.id)},'restart')">Restart</button>
                          ${!inst.bound_domain && inst.internal_port && inst.internal_port !== 1688 ? `<button class="btn btn-sm btn-primary" onclick="UMXViewsOps.openMidRouteModal(${UMX.jsArg(bindTarget)})">Bind 443 Domain</button>` : ""}
                          <button class="btn btn-sm" onclick="UMX.openEscapeDrawer(${UMX.jsArg(inst.id)},'logs')">Logs</button>
                          <button class="btn btn-sm" onclick="UMX.openEscapeDrawer(${UMX.jsArg(inst.id)},'files')">Files</button>
                          <button class="btn btn-sm btn-danger" onclick="UMX.runInstanceAction(${UMX.jsArg(inst.id)},'delete')">Delete</button>
                        </div>
                      </div>`;
                    })
                    .join("")}
                </div>`
          }
        </div>`;
    },

    openBuiltinTemplateDeployModal(tplID) {
      const list = (Core._tplCatalogCache && Core._tplCatalogCache.templates) || [];
      const tpl = list.find((t) => t.id === tplID);
      if (!tpl) {
        UMX.toast("Template not found: " + tplID);
        return;
      }
      const firstPort = (tpl.ports && tpl.ports[0]) || null;
      const defHostPort = firstPort ? firstPort.default_host_port || "" : "";
      const envHTML = (tpl.env_vars || [])
        .map(
          (ev) => `<label class="field">
            <span>${UMX.esc(ev.label || ev.key)} <code class="ltr-tech" dir="ltr">${UMX.esc(ev.key)}</code></span>
            <input class="tpl-env-input ltr-tech" dir="ltr" type="${ev.secret ? "password" : "text"}" data-env-key="${UMX.esc(ev.key)}" value="${UMX.esc(ev.default || "")}" placeholder="${UMX.esc(ev.description || "")}" />
          </label>`
        )
        .join("");

      UMX.openModal(
        `Deploy Template: ${tpl.name}`,
        `Official image: ${tpl.image}`,
        `<div class="stack-md">
          <div class="card-dashed small">
            ${UMX.esc(tpl.summary)}${tpl.access_notes ? `<div class="muted" style="margin-top:4px">${UMX.esc(tpl.access_notes)}</div>` : ""}
          </div>
          <div class="grid-2">
            <label class="field">
              <span>Instance Name (blank = auto)</span>
              <input id="tpl-dep-name" class="ltr-tech" dir="ltr" placeholder="e.g. ${UMX.esc(tpl.id)}" />
            </label>
            <label class="field">
              <span>Direct Host TCP Port (${tpl.supports_443 ? "0 = 443 reverse proxy only" : "required TCP port"})</span>
              <input id="tpl-dep-port" class="ltr-tech" dir="ltr" type="number" value="${UMX.esc(defHostPort)}" placeholder="${UMX.esc(defHostPort)}" />
            </label>
          </div>
          ${
            tpl.supports_443
              ? `<div class="card stack-sm">
                   <label class="check-row"><input type="checkbox" id="tpl-dep-bind443" onchange="document.getElementById('tpl-dep-domain-wrap').classList.toggle('hidden', !this.checked)" /> Auto-bind HTTPS subdomain via Tab 04 Port 443 (mid-nginx)</label>
                   <div id="tpl-dep-domain-wrap" class="hidden">
                     <label class="field">
                       <span>443 HTTPS Subdomain</span>
                       <input id="tpl-dep-domain" class="ltr-tech" dir="ltr" placeholder="e.g. ${UMX.esc(tpl.id)}.example.com" />
                     </label>
                   </div>
                 </div>`
              : ""
          }
          ${envHTML ? `<div class="stack-sm"><div class="small" style="font-weight:700">Environment Variables</div>${envHTML}</div>` : ""}
          <label class="check-row"><input type="checkbox" id="tpl-dep-start" checked /> Start container immediately after deployment</label>
        </div>`,
        `<button class="btn" onclick="UMX.closeModal()">Cancel</button>
         <button class="btn btn-primary" onclick="UMXViewsCore.submitBuiltinTemplateDeploy(${UMX.jsArg(tpl.id)})">Deploy Template</button>`,
        true
      );
    },

    async submitBuiltinTemplateDeploy(tplID) {
      const val = (id) => {
        const el = document.getElementById(id);
        return el ? el.value.trim() : "";
      };
      const chk = (id) => {
        const el = document.getElementById(id);
        return !!(el && el.checked);
      };
      const env = {};
      document.querySelectorAll(".tpl-env-input").forEach((inp) => {
        const k = inp.getAttribute("data-env-key");
        if (k) env[k] = inp.value;
      });
      const portRaw = val("tpl-dep-port");
      const bind443 = chk("tpl-dep-bind443");
      const domain = val("tpl-dep-domain");
      if (bind443 && !domain) {
        UMX.toast("Enter a 443 HTTPS subdomain or uncheck 443 auto-bind");
        return;
      }
      const payload = {
        template_id: tplID,
        instance_name: val("tpl-dep-name"),
        host_port: portRaw === "" ? (bind443 ? 0 : undefined) : parseInt(portRaw, 10) || 0,
        domain,
        bind_port_443: bind443,
        env,
        auto_start: chk("tpl-dep-start"),
      };
      try {
        const res = await UMX.api("POST", "/appstore/templates/deploy", payload);
        UMX.toast("Deployed template: " + (res.instance && res.instance.id ? res.instance.id : tplID));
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
          `Template Deployed: ${(res.instance && res.instance.id) || tplID}`,
          res.bound_domain ? `443 HTTPS: https://${res.bound_domain}` : res.host_port ? `Host TCP :${res.host_port}` : "Running on umbramux-net",
          `<div class="stack-sm">${openBlock}${stagesHTML}</div>`,
          `<button class="btn btn-primary" onclick="UMX.closeModal()">Done</button>`
        );
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Template deploy failed: " + err.message);
      }
    },

    renderDeployedWebStacksSection(webStacks, standaloneSiteInstances) {
      const stacksHTML =
        (webStacks || []).length === 0
          ? `<div class="card muted">No app stacks deployed yet. Open <strong>3. Custom Composer &amp; Supplement</strong> to assemble a custom stack, or deploy one of the 5 built-in starter templates in <strong>1. Template Apps</strong>.</div>`
          : `<div class="grid-2">
              ${webStacks
                .map(
                  (g) => `<div class="ws-stack-card">
                    <div class="row-between">
                      <div>
                        <strong class="mono ltr-tech" dir="ltr">${UMX.esc(g.stack_name)}</strong>
                        ${g.ingress_module ? `<span class="badge badge-solid">${UMX.esc(g.ingress_module)}</span>` : ""}
                        ${(g.runtime_ids || []).map((id) => `<span class="badge badge-outline">${UMX.esc(id)}</span>`).join(" ")}
                        ${(g.addon_ids || []).map((id) => `<span class="badge badge-dashed">${UMX.esc(id)}</span>`).join(" ")}
                      </div>
                      <span class="badge ${g.running_count === g.total_count && g.total_count > 0 ? "badge-solid" : "badge-outline"}">${g.running_count}/${g.total_count} running</span>
                    </div>
                    ${
                      g.bound_domain
                        ? `<div class="row-between small card" style="padding:6px 10px">
                             <span class="mono ltr-tech" dir="ltr">443 HTTPS: <strong>https://${UMX.esc(g.bound_domain)}</strong></span>
                             <div class="row" style="gap:6px">
                               ${UMX.safeExternalURL("https://" + g.bound_domain) ? `<a class="btn btn-primary btn-sm" href="${UMX.esc(UMX.safeExternalURL("https://" + g.bound_domain))}" target="_blank" rel="noopener noreferrer">Open Web UI \u2197</a>` : ""}
                               <button class="btn btn-sm" onclick="UMXViewsOps.openPortMindMap(443,'tcp')">View in Tab 04</button>
                             </div>
                           </div>`
                        : ""
                    }
                    <div class="stack-xs">
                      ${(g.instances || [])
                        .map(
                          (inst) => `<div class="row-between small" style="padding:4px 0;border-bottom:1px solid var(--border)">
                            <span class="mono ltr-tech" dir="ltr"><strong>${UMX.esc(inst.id)}</strong> <span class="muted">(${UMX.esc(inst.module_id)} \u00b7 ${UMX.esc(inst.status)})</span></span>
                            <div class="row" style="gap:4px">
                              ${inst.category === "runtime" ? `<button class="btn btn-sm" onclick="UMXViewsCore.buildRuntime(${UMX.jsArg(inst.id)})">Build</button>` : ""}
                              <button class="btn btn-sm" onclick="UMX.openEscapeDrawer(${UMX.jsArg(inst.id)},'files')">Files</button>
                              <button class="btn btn-sm" onclick="UMX.openEscapeDrawer(${UMX.jsArg(inst.id)},'logs')">Logs</button>
                            </div>
                          </div>`
                        )
                        .join("")}
                    </div>
                    <div class="row">
                      <button class="btn btn-sm" onclick="UMXViewsCore.runWebStackBatch(${UMX.jsArg(g.stack_name)},'start')">Start Stack</button>
                      <button class="btn btn-sm" onclick="UMXViewsCore.runWebStackBatch(${UMX.jsArg(g.stack_name)},'stop')">Stop Stack</button>
                      ${!g.bound_domain && g.ingress_id ? `<button class="btn btn-sm btn-primary" onclick="UMXViewsOps.openMidRouteModal(${UMX.jsArg(g.ingress_id + ":80")})">Bind 443 Domain</button>` : ""}
                      <button class="btn btn-sm btn-danger" onclick="UMXViewsCore.deleteWebStack(${UMX.jsArg(g.stack_name)})">Delete Stack</button>
                    </div>
                  </div>`
                )
                .join("")}
            </div>`;

      const standaloneHTML =
        (standaloneSiteInstances || []).length === 0
          ? ""
          : `<div>
              <div class="section-head"><h3>Standalone Web &amp; Runtime Containers (${standaloneSiteInstances.length})</h3></div>
              <div class="grid-3">
                ${standaloneSiteInstances
                  .map(
                    (inst) => `<div class="card stack-sm">
                      <div class="row-between">
                        <strong class="mono ltr-tech" dir="ltr">${UMX.esc(inst.id)}</strong>
                        <span class="badge ${inst.status === "running" ? "badge-solid" : "badge-outline"}">${UMX.esc(inst.status)}</span>
                      </div>
                      <div class="mono small muted ltr-tech" dir="ltr">${UMX.esc(inst.module_id)} \u00b7 ${UMX.esc(inst.image)}:${UMX.esc(inst.pinned_tag)}</div>
                      <div class="row">
                        <button class="btn btn-sm" onclick="UMX.runInstanceAction(${UMX.jsArg(inst.id)},'${inst.status === "running" ? "stop" : "start"}')">${inst.status === "running" ? "Stop" : "Start"}</button>
                        ${inst.category === "runtime" ? `<button class="btn btn-primary btn-sm" onclick="UMXViewsCore.buildRuntime(${UMX.jsArg(inst.id)})">Build</button>` : ""}
                        <button class="btn btn-sm" onclick="UMX.openEscapeDrawer(${UMX.jsArg(inst.id)},'logs')">Logs</button>
                        <button class="btn btn-sm" onclick="UMX.openEscapeDrawer(${UMX.jsArg(inst.id)},'files')">Files</button>
                        <button class="btn btn-sm btn-danger" onclick="UMX.runInstanceAction(${UMX.jsArg(inst.id)},'delete')">Delete</button>
                      </div>
                    </div>`
                  )
                  .join("")}
              </div>
            </div>`;

      return `
        <div>
          <div class="section-head">
            <h3>Deployed App &amp; Web Stacks (${(webStacks || []).length})</h3>
          </div>
          ${stacksHTML}
        </div>
        ${standaloneHTML}`;
    },

    renderSitesSubSettings(ctx) {
      const rt = ctx.rtSettings || {};
      const st = ctx.appStoreState;
      const customURLs = rt.custom_core_urls || {};
      const customEntries = Object.entries(customURLs).sort((a, b) => a[0].localeCompare(b[0]));
      const allModOptions = (ctx.modules || [])
        .map((m) => `<option value="${UMX.esc(m.id)}">${UMX.esc(m.id)} \u2014 ${UMX.esc(m.name)}</option>`)
        .join("");

      return `
        <div class="stack-lg">
          <div class="card-strong stack-md">
            <div>
              <h3 style="margin:0">Edition Specification &amp; Docker Image Mirror</h3>
              <div class="small muted">Control App &amp; Runtime Edition (Tab 03) and Proxy Kernels Edition (Tab 02) independently, plus optional Docker Hub mirror prefix applied automatically during pulls and compose generation.</div>
            </div>
            <div class="grid-3">
              <label class="field">
                <span>App &amp; Runtime Edition (Tab 03)</span>
                <select id="rt-runtime-edition">
                  <option value="standard" ${ctx.curEd !== "full" ? "selected" : ""}>App Standard (Nginx/Caddy, Python/Node/Go/Bash, Redis)</option>
                  <option value="full" ${ctx.curEd === "full" ? "selected" : ""}>App &amp; Runtime Full (C++/Rust/PHP, MariaDB/Postgres/MySQL, HAProxy/Apache)</option>
                </select>
              </label>
              <label class="field">
                <span>Proxy Kernels Edition (Tab 02)</span>
                <select id="rt-proxy-edition">
                  <option value="standard" ${ctx.curProxyEd !== "full" ? "selected" : ""}>Proxy Standard (5 Modern Primary Cores Only)</option>
                  <option value="full" ${ctx.curProxyEd === "full" ? "selected" : ""}>Proxy Full (Adds Standalone TUIC, SS-Rust, Mihomo, OpenVPN &amp; Legacy)</option>
                </select>
              </label>
              <label class="field">
                <span>Docker Image Registry Mirror (blank = direct upstream)</span>
                <input id="rt-mirror" class="ltr-tech" dir="ltr" value="${UMX.esc(rt.image_registry_mirror || "")}" placeholder="e.g. mirror.example.com" />
              </label>
            </div>
            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <span class="small muted">Mirror applies to Docker Hub images; ghcr.io and lscr.io remain direct unless overridden per module below.</span>
              <button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsCore.saveRuntimeCoreSettings()">Save Edition &amp; Mirror</button>
            </div>
          </div>

          <div class="card-strong stack-md">
            <div>
              <h3 style="margin:0">Per-Module Custom Image / Download URLs (CustomCoreURLs)</h3>
              <div class="small muted">Override a specific module with a custom Docker image reference (e.g. <code>registry.example.com/org/xray:26.9.30</code>) or store a custom HTTPS archive URL.</div>
            </div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Module ID</th><th>Custom Image Ref / URL</th><th class="right">Action</th></tr></thead>
                <tbody>
                  ${
                    customEntries.length === 0
                      ? `<tr><td colspan="3" class="muted">No custom module overrides configured (using upstream defaults or global mirror)</td></tr>`
                      : customEntries
                          .map(
                            ([modID, urlVal]) => `<tr>
                              <td class="mono ltr-tech" dir="ltr"><strong>${UMX.esc(modID)}</strong></td>
                              <td class="mono small ltr-tech" dir="ltr">${UMX.esc(urlVal)}</td>
                              <td class="right"><button type="button" class="btn btn-sm btn-danger" onclick="UMXViewsCore.removeCustomCoreURL(${UMX.jsArg(modID)})">Remove</button></td>
                            </tr>`
                          )
                          .join("")
                  }
                </tbody>
              </table>
            </div>
            <div class="grid-3">
              <label class="field">
                <span>Target Module</span>
                <select id="rt-core-mod">${allModOptions}</select>
              </label>
              <label class="field" style="grid-column:span 2">
                <span>Custom Docker Image Ref or HTTPS URL</span>
                <div class="row" style="gap:8px">
                  <input id="rt-core-url" class="ltr-tech" dir="ltr" placeholder="e.g. registry.example.com/custom/sing-box:v1.11.0" />
                  <button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsCore.addCustomCoreURL()">Add / Update</button>
                </div>
              </label>
            </div>
          </div>

          <div class="card-strong stack-md">
            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <div>
                <h3 style="margin:0">Third-Party App Store Sources &amp; Safety Policy</h3>
                <div class="small muted">Preset community sources are disabled by default. Accepting the disclaimer is required before enabling any external catalog.</div>
              </div>
              <div class="row" style="flex-wrap:wrap">
                <span class="badge ${st.disclaimer_accepted ? "badge-solid" : "badge-dashed"}">${st.disclaimer_accepted ? "Disclaimer Accepted" : "Disclaimer Not Accepted"}</span>
                ${
                  st.disclaimer_accepted
                    ? `<button type="button" class="btn btn-sm btn-danger" onclick="UMXViewsCore.acceptAppStoreDisclaimer(false)">Revoke &amp; Disable All</button>`
                    : `<button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsCore.switchSitesSubTab('thirdparty')">Review Disclaimer</button>`
                }
              </div>
            </div>

            <label class="check-row">
              <input type="checkbox" ${st.strict_scan_mode ? "checked" : ""} onchange="UMXViewsCore.toggleStrictScanMode(this.checked)" />
              <span><strong>Strict Security Scan Mode</strong> \u2014 Block Compose templates with critical findings (privileged, docker.sock, /opt/umbramux or root mounts) by default.</span>
            </label>

            <div class="stack-xs">
              ${ctx.sources
                .map(
                  (src) => `<div class="app-source-row">
                    <div class="stack-xs" style="gap:3px;min-width:0;flex:1">
                      <div class="row" style="gap:6px;flex-wrap:wrap">
                        <strong>${UMX.esc(src.name)}</strong>
                        <span class="badge badge-outline">${UMX.esc(src.format || "casaos-v1")}</span>
                        ${src.builtin ? `<span class="badge badge-outline">Preset</span>` : `<span class="badge badge-dashed">Custom</span>`}
                        <span class="badge ${src.enabled ? "badge-solid" : "badge-outline"}">${src.enabled ? "Enabled" : "Disabled"}</span>
                      </div>
                      <div class="mono small muted ltr-tech" dir="ltr" style="word-break:break-all">${UMX.esc(src.url)}</div>
                      ${src.description ? `<div class="small muted">${UMX.esc(src.description)}</div>` : ""}
                    </div>
                    <div class="row" style="gap:6px">
                      <button type="button" class="btn btn-sm ${src.enabled ? "" : "btn-primary"}" ${!st.disclaimer_accepted && !src.enabled ? "disabled title=\"Accept disclaimer first\"" : ""} onclick="UMXViewsCore.toggleAppStoreSource(${UMX.jsArg(src.id)}, ${!src.enabled})">${src.enabled ? "Disable" : "Enable"}</button>
                      ${!src.builtin ? `<button type="button" class="btn btn-sm btn-danger" onclick="UMXViewsCore.removeCustomStoreSource(${UMX.jsArg(src.id)})">Delete</button>` : ""}
                    </div>
                  </div>`
                )
                .join("")}
            </div>

            <div class="card stack-sm">
              <div class="card-title" style="margin:0">Add Custom Third-Party Store Source (HTTPS Only)</div>
              <div class="grid-3">
                <label class="field"><span>Source ID</span><input id="src-id" class="ltr-tech" dir="ltr" placeholder="e.g. my-team-apps" /></label>
                <label class="field"><span>Display Name</span><input id="src-name" placeholder="e.g. Team Internal Catalog" /></label>
                <label class="field">
                  <span>Catalog Format</span>
                  <select id="src-format">
                    <option value="casaos-v1">CasaOS Compatible (casaos-v1)</option>
                    <option value="umbramux-v1">Umbramux Manifest (umbramux-v1)</option>
                    <option value="compose-url">Direct Compose URL (compose-url)</option>
                  </select>
                </label>
              </div>
              <div class="grid-2">
                <label class="field"><span>HTTPS Catalog URL</span><input id="src-url" class="ltr-tech" dir="ltr" placeholder="https://github.com/org/app-store" /></label>
                <label class="field"><span>Description (optional)</span><input id="src-desc" placeholder="Short note about this external source" /></label>
              </div>
              <div class="row">
                <button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsCore.addCustomStoreSource()">Add Custom Store Source</button>
              </div>
            </div>
          </div>
        </div>`;
    },

    async saveRuntimeCoreSettings() {
      const rtEdEl = document.getElementById("rt-runtime-edition");
      const pxEdEl = document.getElementById("rt-proxy-edition");
      const mirEl = document.getElementById("rt-mirror");
      const payload = {
        runtime_edition: rtEdEl ? rtEdEl.value : "standard",
        proxy_edition: pxEdEl ? pxEdEl.value : "standard",
        image_registry_mirror: mirEl ? mirEl.value.trim() : "",
      };
      try {
        await UMX.api("PUT", "/runtime/settings", payload);
        Core._proxyKernels = null;
        UMX.toast("Saved independent Proxy / App edition and image mirror settings");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Save failed: " + err.message);
      }
    },

    async addCustomCoreURL() {
      const modEl = document.getElementById("rt-core-mod");
      const urlEl = document.getElementById("rt-core-url");
      const modID = modEl ? modEl.value.trim() : "";
      const urlVal = urlEl ? urlEl.value.trim() : "";
      if (!modID || !urlVal) {
        UMX.toast("Select a module and enter a custom Docker image ref or HTTPS URL");
        return;
      }
      const nextMap = Object.assign({}, (Core._rtSettingsCache && Core._rtSettingsCache.custom_core_urls) || {});
      nextMap[modID] = urlVal;
      try {
        await UMX.api("PUT", "/runtime/settings", { custom_core_urls: nextMap });
        UMX.toast(`Saved custom source for ${modID}`);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Save custom source failed: " + err.message);
      }
    },

    async removeCustomCoreURL(modID) {
      const nextMap = Object.assign({}, (Core._rtSettingsCache && Core._rtSettingsCache.custom_core_urls) || {});
      delete nextMap[modID];
      try {
        await UMX.api("PUT", "/runtime/settings", { custom_core_urls: nextMap });
        UMX.toast(`Removed custom source for ${modID}`);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Remove custom source failed: " + err.message);
      }
    },

    async toggleStrictScanMode(enabled) {
      try {
        await UMX.api("PUT", "/runtime/settings", { strict_scan_mode: !!enabled });
        UMX.toast(enabled ? "Strict security scan mode enabled" : "Strict security scan mode set to advisory");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Failed to update strict scan mode: " + err.message);
      }
    },

    async renderTemplates(root) {
      return Core.renderProxyAndBuiltin(root);
    },

    openCreateBuiltinModal(modID, modName, defaultTag) {
      UMX.openModal(
        `Create Instance: ${modName}`,
        `Module ID: ${modID} (provisions an isolated Docker Compose workspace and snapshot history)`,
        `<div class="stack-sm">
          <label class="field"><span>Instance Name (blank = auto)</span><input id="mod-inst-name" placeholder="e.g. ${UMX.esc(modID)}-main" /></label>
          <label class="field"><span>Pinned Tag</span><input id="mod-inst-tag" value="${UMX.esc(defaultTag)}" /></label>
          <label class="check-row"><input type="checkbox" id="mod-inst-start" checked /> Start container immediately after creation</label>
        </div>`,
        `<button class="btn" onclick="UMX.closeModal()">Cancel</button>
         <button class="btn btn-primary" onclick="UMXViewsCore.submitCreateBuiltin(${UMX.jsArg(modID)})">Create</button>`
      );
    },

    async submitCreateBuiltin(modID) {
      const name = document.getElementById("mod-inst-name").value.trim();
      const pinned_tag = document.getElementById("mod-inst-tag").value.trim();
      const autoStart = document.getElementById("mod-inst-start").checked;
      let inst = null;
      try {
        inst = await UMX.api("POST", "/instances", { module_id: modID, name, pinned_tag });
      } catch (err) {
        UMX.toast("Create failed: " + err.message);
        return;
      }
      if (autoStart) {
        try {
          await UMX.api("POST", `/instances/${encodeURIComponent(inst.id)}/start`);
          UMX.toast("Created and started instance: " + inst.id);
        } catch (err) {
          UMX.toast(`Created ${inst.id}, but start failed: ${err.message}`);
        }
      } else {
        UMX.toast("Created instance: " + inst.id);
      }
      UMX.closeModal();
      await UMX.renderActiveTab();
    },

    async buildRuntime(id) {
      UMX.toast("Running containerized build...");
      try {
        const res = await UMX.api("POST", `/instances/${encodeURIComponent(id)}/build`);
        UMX.openModal(
          `Runtime Build Result: ${id}`,
          res.success ? `Succeeded (${res.duration_ms}ms)` : "Build Failed",
          `<pre class="code-box">${UMX.esc(res.output || "(no output)")}</pre>`
        );
      } catch (err) {
        UMX.toast("Build failed: " + err.message);
      }
    },

  });
})();
