(function () {
  "use strict";

  const Core = (window.UMXViewsCore = window.UMXViewsCore || {});
  Object.assign(Core, {
    _proxyKernels: null,
    _wsCatalog: null,
    _wsState: {
      stackName: "",
      ingress: "nginx",
      runtimes: ["python"],
      addons: ["redis"],
      routeMode: "hybrid",
      domain: "",
      bindPort443: false,
      publishHostPort: "",
      autoStart: true,
    },
    _supSelected: [],
    _supUpgradeToFull: false,
    _supLastReport: null,
    _rtSettingsCache: null,
    _appSourcesCache: null,
    _tplCatalogCache: null,
    _extCatalogCache: null,
    _extSearch: "",
    _extCategory: "all",
    _extRemoteURL: "",
    _extDeployDraft: null,
    _scanYAML: "",
    _scanResult: null,
    _scanStrict: true,
    _pendingConflictConfirm: null,
    _pendingConflictBack: null,
    _pendingConflictReport: null,

    async renderOverview(root) {
      const [metrics, instances, nodes, idents, ports, rprx, probes, mf, compVerify] = await Promise.all([
        UMX.api("GET", "/metrics"),
        UMX.api("GET", "/instances"),
        UMX.api("GET", "/nodes"),
        UMX.api("GET", "/identities"),
        UMX.api("GET", "/ports"),
        UMX.api("GET", "/security/exposure-score?offline=true").catch((err) => ({ _missing: err.status === 501, _error: err.status !== 501, error: err.message })),
        UMX.api("GET", "/ports/active-probes?window_hours=24"),
        UMX.api("GET", "/version"),
        UMX.api("GET", "/components").catch(() => null),
      ]);
      UMX.manifest = mf;
      if (mf && mf.display_version) {
        const sv = document.getElementById("sidebar-version");
        if (sv) sv.textContent = mf.display_version;
      }
      const compStatusMap = {};
      if (compVerify && Array.isArray(compVerify.components)) {
        compVerify.components.forEach((c) => { compStatusMap[c.id] = c.status; });
      }

      const builtinProxies = (instances || []).filter((i) => UMX.isBuiltinProxy(i));
      const builtinSites = (instances || []).filter((i) => !UMX.isBuiltinProxy(i) && !UMX.isExternalDocker(i));
      const externalApps = (instances || []).filter((i) => UMX.isExternalDocker(i));
      const runningCount = (instances || []).filter((i) => i.status === "running").length;
      const totalMonthBytes = (idents || []).reduce((acc, it) => acc + (it.up_bytes || 0) + (it.down_bytes || 0), 0);
      const memPct = metrics.mem_total_bytes ? Math.round((metrics.mem_used_bytes / metrics.mem_total_bytes) * 100) : 0;
      const diskPct = metrics.disk_total_bytes ? Math.round((metrics.disk_used_bytes / metrics.disk_total_bytes) * 100) : 0;

      root.innerHTML = `
        <div class="stack-lg">
          <div class="grid-4">
            <div class="card">
              <div class="metric-label">CPU Usage (${metrics.num_cpu || 0} cores)</div>
              <div class="metric-val">${Number(metrics.cpu_percent || 0).toFixed(1)}%</div>
              <div class="bar-track" style="margin-top:8px"><div class="bar-fill" style="width:${Math.min(100, metrics.cpu_percent || 0)}%"></div></div>
            </div>
            <div class="card">
              <div class="metric-label">Memory (${UMX.fmtBytes(metrics.mem_used_bytes)} / ${UMX.fmtBytes(metrics.mem_total_bytes)})</div>
              <div class="metric-val">${memPct}%</div>
              <div class="bar-track" style="margin-top:8px"><div class="bar-fill" style="width:${memPct}%"></div></div>
            </div>
            <div class="card">
              <div class="metric-label">Disk (${UMX.fmtBytes(metrics.disk_used_bytes)} / ${UMX.fmtBytes(metrics.disk_total_bytes)})</div>
              <div class="metric-val">${diskPct}%</div>
              <div class="bar-track" style="margin-top:8px"><div class="bar-fill" style="width:${diskPct}%"></div></div>
            </div>
            <div class="card">
              <div class="row-between" style="gap:6px">
                <div class="metric-label" style="margin:0">Public IP &amp; Live Throughput</div>
                <button type="button" id="overview-public-ip-btn" class="btn btn-sm" style="padding:2px 7px;font-size:11px" onclick="UMX.togglePublicIPReveal()">${UMX._revealPublicIP ? "Hide" : "Show"}</button>
              </div>
              <div id="overview-public-ip-val" class="mono ltr-tech" dir="ltr" data-raw-ip="${UMX.esc(metrics.public_ip || metrics.hostname || "")}" style="font-size:15px;font-weight:700;margin-top:4px;cursor:pointer" title="Click to toggle IP visibility" onclick="UMX.togglePublicIPReveal()">${UMX.esc(UMX._revealPublicIP ? (metrics.public_ip || metrics.hostname || "\u2014") : UMX.maskIPAddress(metrics.public_ip || metrics.hostname || ""))}</div>
              <div class="mono small muted" style="margin-top:6px">\u2193 ${UMX.fmtBytes(metrics.net_rx_bytes_sec)}/s \u00b7 \u2191 ${UMX.fmtBytes(metrics.net_tx_bytes_sec)}/s</div>
            </div>
          </div>

          <div class="grid-3">
            <div class="card-strong stack-sm">
              <div class="row-between">
                <div class="card-title" style="margin:0">Proxy &amp; Identity Quotas</div>
                <span class="badge badge-solid">Core Studio</span>
              </div>
              <div class="mono small muted">${builtinProxies.length} proxies \u00b7 ${nodes.length} nodes \u00b7 ${idents.length} identities</div>
              <div class="metric-val">${UMX.fmtBytes(totalMonthBytes)}</div>
              <div class="small muted">Core Studio multi-core proxy builder + 5 single-protocol quick templates</div>
              <div class="row">
                <button class="btn btn-primary btn-sm" onclick="UMX.switchTab('proxy')">Manage Proxies</button>
                <button class="btn btn-sm" onclick="UMXViewsCore.openProxyTemplatesModal()">Quick Templates (5)</button>
              </div>
            </div>

            <div class="card-strong stack-sm">
              <div class="row-between">
                <div class="card-title" style="margin:0">Outer Port Manager v3 (Host Go)</div>
                <span class="badge badge-outline">${ports.length} policies</span>
              </div>
              <div class="mono small muted">TCP 443: ${metrics.port_443_in_use ? "in use" : "free"} \u00b7 TCP 80: ${metrics.port_80_in_use ? "in use" : "free"}</div>
              <div class="metric-val">${probes.intensity_score || 0}<span class="small muted"> / 100 probe score</span></div>
              <div class="small muted">${UMX.esc(probes.threat_label || "Probe log inactive")} (24h suspicious: ${probes.suspicious_hits || 0})</div>
              <div class="row">
                <button class="btn btn-primary btn-sm" onclick="UMX.switchTab('ports')">Open Port Topology</button>
              </div>
            </div>

            <div class="card-strong stack-sm">
              <div class="row-between">
                <div class="card-title" style="margin:0">Web Stacks &amp; Docker Containers</div>
                <span class="badge ${metrics.docker_ok ? "badge-solid" : "badge-dashed"}">Docker ${metrics.docker_ok ? "ONLINE" : "OFFLINE"}</span>
              </div>
              <div class="mono small muted">Web/Runtime ${builtinSites.length} \u00b7 External ${externalApps.length} \u00b7 Running ${runningCount}/${instances.length}</div>
              <div class="metric-val">${(metrics.containers || []).length}<span class="small muted"> host containers</span></div>
              <div class="small muted">Web stacks (Tab 03) and external/sandbox Docker apps (Tab 05) stay strictly separated</div>
              <div class="row">
                <button class="btn btn-primary btn-sm" onclick="UMX.switchTab('sites')">App &amp; Runtime</button>
                <button class="btn btn-sm" onclick="UMX.switchTab('docker')">Docker &amp; Sandbox</button>
              </div>
            </div>
          </div>

          <div class="grid-2">
            <div class="card stack-sm">
              <div class="row-between">
                <div class="card-title" style="margin:0">Exposure Risk Score (Offline Baseline)</div>
                ${rprx._missing
                  ? `<span class="badge badge-outline">Not Installed</span>`
                  : rprx._error
                  ? `<span class="badge badge-dashed">Read Error</span>`
                  : `<span class="badge ${rprx.total_score > 30 ? "badge-dashed" : "badge-solid"}">${rprx.total_score} / ${rprx.max_possible} pts \u00b7 ${UMX.esc(rprx.level_label)}</span>`}
              </div>
              <div class="small muted">Scoring methodology inspired by RPRX &amp; the XTLS community.</div>
              <div class="stack-xs">
                ${rprx._missing
                  ? `<div class="small muted">Optional companion block <code>umbramux-features</code> is not installed; <code>umbramux-core</code> operates independently.</div>`
                  : rprx._error
                  ? `<div class="small muted">Exposure risk scorer error: ${UMX.esc(rprx.error || "unknown error")}</div>`
                  : (rprx.items || [])
                      .map(
                        (it) => `<div class="row-between small">
                          <span>${UMX.esc(it.name)}</span>
                          <span class="mono ${it.triggered ? "" : "muted"}">${it.triggered ? "+" + it.score + " pts" : it.indeterminate ? "online probe needed" : "0 pts \u2713"}</span>
                        </div>`
                      )
                      .join("")}
              </div>
              <div class="row" style="margin-top:4px">
                <button class="btn btn-sm" onclick="UMX.subTabs.settings='security';UMX.switchTab('settings')">Security &amp; Live Audit</button>
                <button class="btn btn-sm" onclick="UMX.subTabs.settings='diag';UMX.switchTab('settings')">VPS Diagnostics [80]</button>
              </div>
            </div>

            <div class="card stack-sm">
              <div class="row-between">
                <div class="card-title" style="margin:0">Quick Actions &amp; 3-Block Status</div>
                <span class="badge badge-outline">${UMX.esc(mf.display_version || ("v" + mf.master_version))}</span>
              </div>
              <div class="row">
                <button class="btn btn-primary btn-sm" onclick="UMXViewsCore.openCoreStudioModal()">+ Build Proxy</button>
                <button class="btn btn-sm" onclick="UMXViewsCore.openProxyTemplatesModal()">Quick Templates (5)</button>
                <button class="btn btn-sm" onclick="UMXViewsCore.globalRestart()">Restart All</button>
                <button class="btn btn-sm" onclick="UMX.openVPSManager()">Switch VPS</button>
              </div>
              <div class="stack-xs" style="margin-top:4px">
                ${(mf.components || [])
                  .map(
                    (c) => `<div class="row-between small">
                      <span><strong class="mono">${UMX.esc(c.id)}</strong> \u00b7 ${UMX.esc(c.name || c.id)}</span>
                      <span class="mono">v${UMX.esc(c.version)}${compStatusMap[c.id] ? " [" + UMX.esc(compStatusMap[c.id]) + "]" : ""}</span>
                    </div>`
                  )
                  .join("")}
              </div>
            </div>
          </div>
        </div>`;
    },

    async globalRestart() {
      if (!confirm("Restart all enabled container instances on the active VPS?")) return;
      try {
        await UMX.api("POST", "/restart-all");
        UMX.toast("Global restart completed");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Restart failed: " + err.message);
      }
    },

  });
})();
