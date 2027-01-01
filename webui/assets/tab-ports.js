(function () {
  "use strict";

  const Ops = (window.UMXViewsOps = window.UMXViewsOps || {});
  Object.assign(Ops, {
    _selectedPort: null,
    _showIdlePorts: false,
    _showLegacyMatrix: false,
    _portDetail: null,
    _sandboxCatalog: null,
    _sandboxDistro: "debian",

    async renderPortManager(root) {
      const sub = UMX.subTabs.ports || "matrix";
      const reqs = [
        UMX.api("GET", "/ports/topology"),
        UMX.api("GET", "/ports/debug"),
        UMX.api("GET", "/ports/policies"),
        UMX.api("GET", "/ports/gateway"),
        UMX.api("GET", "/ports/hopping"),
        UMX.api("GET", "/ports/active-probes?window_hours=24"),
        UMX.api("GET", "/docker/targets"),
        UMX.api("GET", "/webroot/templates"),
        UMX.api("GET", "/certs"),
        UMX.api("GET", "/mid-nginx/routes").catch(() => []),
      ];
      const sel = sub === "matrix" && Ops._selectedPort ? Ops._selectedPort : null;
      if (sel) {
        reqs.push(
          UMX.api("GET", `/ports/${sel.port}/${encodeURIComponent(sel.protocol)}/topology`).catch(() => null)
        );
      }
      const [overview, debugRep, policies, gateway, hopping, probes, targets, webTemplates, certs, midRoutes, portDetail] = await Promise.all(reqs);
      Ops._targets = targets || [];
      Ops._policies = policies || [];
      Ops._certs = certs || [];
      Ops._midRoutes = midRoutes || [];
      Ops._portDetail = portDetail || null;
      if (sel && !portDetail) {
        Ops._selectedPort = null;
      }

      const conflicts = (debugRep && debugRep.conflicts) || [];

      const tabsBar = `
        <div class="row-between" style="flex-wrap:wrap;gap:8px">
          <div class="seg-control">
            <button class="seg-btn ${sub === "matrix" ? "active" : ""}" onclick="UMX.subTabs.ports='matrix';UMX.renderActiveTab()">Port Topology (${(overview && overview.used_count) || 0}${conflicts.length ? " \u00b7 !" + conflicts.length : ""})</button>
            <button class="seg-btn ${sub === "tls" ? "active" : ""}" onclick="UMX.subTabs.ports='tls';UMX.renderActiveTab()">TLS Cert Manager (${(certs || []).length})</button>
            <button class="seg-btn ${sub === "midnginx" ? "active" : ""}" onclick="UMX.subTabs.ports='midnginx';UMX.renderActiveTab()">Mid-Nginx Sites (${(midRoutes || []).length})</button>
            <button class="seg-btn ${sub === "hopping" ? "active" : ""}" onclick="UMX.subTabs.ports='hopping';UMX.renderActiveTab()">NAT Hopping (${hopping.length})</button>
            <button class="seg-btn ${sub === "probes" ? "active" : ""}" onclick="UMX.subTabs.ports='probes';UMX.renderActiveTab()">Active Probes (${probes.intensity_score || 0})</button>
            <button class="seg-btn ${sub === "expert" ? "active" : ""}" onclick="UMX.subTabs.ports='expert';UMX.renderActiveTab()">Expert (${UMX.esc(gateway.mode)})</button>
          </div>
          <div class="row">
            <button class="btn btn-sm" onclick="UMXViewsOps.previewNginx()">Preview Config</button>
            <button class="btn btn-primary btn-sm" onclick="UMXViewsOps.applyPortMgr()">Apply &amp; Hot Reload</button>
          </div>
        </div>`;

      let content = "";

      if (sub === "matrix") {
        if (Ops._selectedPort && Ops._portDetail) {
          content = Ops.renderPortLayer2(Ops._portDetail);
        } else {
          content = Ops.renderPortLayer1(overview, debugRep, policies);
        }
      } else if (sub === "tls") {
        content = Ops.renderCertCenterSection(
          certs,
          "cert-resolve-host",
          "cert-resolve-out",
          "TLS Certificate Manager (Co-located with Outer Port Manager)",
          "Manage X.509 certificates and all bound targets (VVT, Hysteria 2, Mid-Nginx sites, Web panel). REALITY requires no X.509 certificate and is configured directly on Tab 02 cards.",
          ""
        );
      } else if (sub === "midnginx") {
        content = `
          <div class="stack-md">
            <div class="card-dashed row-between">
              <div>
                <strong>Standalone Mid-Nginx (<code>umbramux-mid-nginx</code>) \u2014 Multi-Domain HTTPS &amp; VVT Fallback</strong>
                <div class="small muted">Never binds host 443/80 directly. Serves VVT <span class="mono">:80</span> fallback sites and multi-domain HTTPS web services on 443. Deleting any proxy node never touches sites configured here.</div>
              </div>
              <div class="row">
                <button class="btn btn-sm" onclick="UMXViewsOps.previewMidNginx()">Preview mid-nginx.conf</button>
                <button class="btn btn-primary btn-sm" onclick="UMXViewsOps.openMidRouteModal('')">+ Add 443 Domain Site</button>
                <button class="btn btn-sm" onclick="UMXViewsOps.applyMidNginx()">Validate &amp; Reload</button>
              </div>
            </div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Domain (443 SNI Lock)</th><th>Path</th><th>TLS Cert</th><th>Target Type</th><th>Backend Target</th><th>WS/gRPC</th><th class="right">Actions</th></tr></thead>
                <tbody>
                  ${(midRoutes || [])
                    .map(
                      (r) => `<tr>
                        <td class="mono"><strong>${UMX.esc(r.domain)}</strong></td>
                        <td class="mono small">${UMX.esc(r.http_path || "/")}</td>
                        <td class="mono small">${UMX.esc(r.cert_domain || r.domain)}</td>
                        <td><span class="badge badge-outline">${UMX.esc(r.target_type)}</span></td>
                        <td class="mono small">${UMX.esc(r.target || "/srv/webroot")}</td>
                        <td class="small">${r.enable_ws ? "Enabled" : "Off"}</td>
                        <td class="right"><button class="btn btn-sm btn-danger" onclick="UMXViewsOps.deleteMidRoute(${UMX.jsArg(r.id)})">Delete</button></td>
                      </tr>`
                    )
                    .join("") || `<tr><td colspan="7" class="muted">No custom L7 multi-domain sites yet (default serves VVT :80 fallback and static camouflage page)</td></tr>`}
                </tbody>
              </table>
            </div>
            <div class="stack-sm">
              <div class="section-head"><h3>Static Camouflage Site Templates (/srv/webroot)</h3></div>
              <div class="grid-3">
                ${(webTemplates || [])
                  .map(
                    (t) => `<div class="card stack-sm">
                      <div class="row-between" style="gap:8px;align-items:flex-start">
                        <strong>${UMX.esc(t.name)}</strong>
                        ${t.id === "aether-1887" ? `<span class="badge badge-dashed">Demo Only</span>` : ""}
                      </div>
                      <div class="small muted">${UMX.esc(t.description)}</div>
                      ${t.id === "aether-1887" ? `<div class="alert-box small">Built-in artistic demo page. For high-stealth deployments, use a custom static site instead.</div>` : ""}
                      <button class="btn btn-sm" onclick="UMXViewsOps.applyWebTemplate(${UMX.jsArg(t.id)})">Apply as Camouflage Index</button>
                    </div>`
                  )
                  .join("")}
              </div>
            </div>
          </div>`;
      } else if (sub === "expert") {
        content = `
          <div class="card stack-md">
            <div class="card-title">Mode 3: Expert Nginx Config Override</div>
            <div class="grid-3">
              <label class="field">
                <span>Global Config Mode</span>
                <select id="gw-mode">
                  <option value="managed" ${gateway.mode === "managed" ? "selected" : ""}>managed \u2014 Compiled from ordered GUI rules</option>
                  <option value="hybrid" ${gateway.mode === "hybrid" ? "selected" : ""}>hybrid \u2014 GUI rules + custom snippets</option>
                  <option value="raw_override" ${gateway.mode === "raw_override" ? "selected" : ""}>raw_override \u2014 Full manual nginx.conf</option>
                </select>
              </label>
            </div>
            <label class="field"><span>Global stream {} snippet (hybrid mode)</span><textarea id="gw-stream" rows="4">${UMX.esc(gateway.global_stream_snippet || "")}</textarea></label>
            <label class="field"><span>Global http {} snippet (hybrid mode)</span><textarea id="gw-http" rows="4">${UMX.esc(gateway.global_http_snippet || "")}</textarea></label>
            <label class="field"><span>Full raw nginx.conf (raw_override mode; validated with nginx -t on apply)</span><textarea id="gw-raw" rows="10">${UMX.esc(gateway.raw_config || "")}</textarea></label>
            <div class="row">
              <button class="btn btn-primary" onclick="UMXViewsOps.saveGatewayConfig()">Save Expert Settings</button>
              <button class="btn" onclick="UMXViewsOps.applyPortMgr()">Validate &amp; Apply</button>
            </div>
          </div>`;
      } else if (sub === "hopping") {
        content = `
          <div class="stack-md">
            <div class="card-dashed row-between">
              <div class="small">Manages Linux kernel <span class="mono">nftables (inet umbramux_port_hop)</span> / <span class="mono">iptables (UMBRAMUX_PORT_HOP)</span> with <span class="mono">fib daddr type local</span> container-egress protection and SSH 22 safeguard.</div>
              <button class="btn btn-primary btn-sm" onclick="UMXViewsOps.applyHopping()">Apply to Linux Kernel</button>
            </div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Name</th><th>Proto</th><th>Hop Range</th><th>Target Port</th><th>Interface</th><th>Kernel State</th><th class="right">Actions</th></tr></thead>
                <tbody>
                  ${(hopping || [])
                    .map(
                      (h) => `<tr>
                        <td><strong>${UMX.esc(h.name)}</strong></td>
                        <td class="mono">${UMX.esc(h.protocol.toUpperCase())}</td>
                        <td class="mono">${h.start_port} \u2013 ${h.end_port}</td>
                        <td class="mono">\u2192 ${h.target_port}</td>
                        <td class="mono small">${UMX.esc(h.interface || "all")}</td>
                        <td><span class="badge ${h.applied ? "badge-solid" : "badge-outline"}">${h.applied ? UMX.esc(h.backend || "applied") : "pending"}</span></td>
                        <td class="right"><button class="btn btn-sm btn-danger" onclick="UMXViewsOps.deleteHopping(${UMX.jsArg(h.id)})">Delete</button></td>
                      </tr>`
                    )
                    .join("") || `<tr><td colspan="7" class="muted">No port-hopping rules configured</td></tr>`}
                </tbody>
              </table>
            </div>
            <div class="card stack-sm">
              <div class="card-title">Add Kernel NAT Port-Hopping Rule</div>
              <div class="grid-4">
                <label class="field"><span>Protocol</span><select id="hop-proto"><option value="udp">UDP (Hysteria 2)</option><option value="tcp">TCP</option></select></label>
                <label class="field"><span>Start Port</span><input id="hop-start" type="number" value="20000" /></label>
                <label class="field"><span>End Port</span><input id="hop-end" type="number" value="50000" /></label>
                <label class="field"><span>Target Port</span><input id="hop-target" type="number" value="443" /></label>
              </div>
              <div class="grid-2">
                <label class="field"><span>Rule Name</span><input id="hop-name" placeholder="e.g. hy2-udp-hopping" /></label>
                <label class="field"><span>Ingress Interface (optional)</span><input id="hop-iface" placeholder="e.g. eth0 / enp1s0" /></label>
              </div>
              <div class="row"><button class="btn btn-primary btn-sm" onclick="UMXViewsOps.addHopping()">Add Hopping Rule</button></div>
            </div>
          </div>`;
      } else if (sub === "probes") {
        const sigs = probes.by_signature || {};
        content = `
          <div class="stack-md">
            <div class="grid-4">
              <div class="card"><div class="metric-label">Active Probe Intensity</div><div class="metric-val">${probes.intensity_score || 0} / 100</div><div class="small muted">${UMX.esc(probes.threat_label || "\u2014")}</div></div>
              <div class="card"><div class="metric-label">24h Connections</div><div class="metric-val">${probes.total_connections || 0}</div></div>
              <div class="card"><div class="metric-label">Suspicious Hits</div><div class="metric-val">${probes.suspicious_hits || 0}</div></div>
              <div class="card"><div class="metric-label">Unique Suspect IPs</div><div class="metric-val">${probes.unique_suspects || 0}</div></div>
            </div>
            <div class="grid-2">
              <div class="card stack-xs">
                <div class="card-title">6 Probe Signature Counters</div>
                ${Object.entries(sigs)
                  .map(([k, v]) => `<div class="row-between small"><span class="mono">${UMX.esc(k)}</span><strong>${v}</strong></div>`)
                  .join("")}
              </div>
              <div class="card stack-xs">
                <div class="card-title">Recommendations</div>
                ${(probes.recommendations || []).map((r) => `<div class="small">\u2022 ${UMX.esc(r)}</div>`).join("")}
              </div>
            </div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Suspicious Source IP</th><th>Hits</th><th>Ports</th><th>Signatures</th><th>Last Seen</th></tr></thead>
                <tbody>
                  ${(probes.top_suspects || [])
                    .map(
                      (s) => `<tr>
                        <td class="mono"><strong>${UMX.esc(s.ip)}</strong></td>
                        <td class="mono">${s.hits}</td>
                        <td class="mono small">${UMX.esc((s.ports || []).join(", "))}</td>
                        <td class="mono small">${UMX.esc((s.signatures || []).join(", "))}</td>
                        <td class="small muted">${UMX.fmtTime(s.last_seen)}</td>
                      </tr>`
                    )
                    .join("") || `<tr><td colspan="5" class="muted">No high-risk probe sources in the last 24h</td></tr>`}
                </tbody>
              </table>
            </div>
          </div>`;
      }

      root.innerHTML = `<div class="stack-md">${tabsBar}${content}</div>`;
    },

    selectPortTopology(port, proto, skipRender) {
      Ops._selectedPort = { port: parseInt(port, 10), protocol: String(proto || "tcp").toLowerCase() };
      UMX.subTabs.ports = "matrix";
      if (!skipRender) UMX.renderActiveTab();
    },

    openPortMindMap(port, proto) {
      Ops._selectedPort = { port: parseInt(port, 10), protocol: String(proto || "tcp").toLowerCase() };
      UMX.subTabs.ports = "matrix";
      UMX.switchTab("ports", false);
    },

    backToActivePorts() {
      Ops._selectedPort = null;
      UMX.renderActiveTab();
    },

    renderPortLayer1(overview, debugRep, policies) {
      const ov = overview || { ports: [], used_count: 0, idle_count: 0, outer_router: {} };
      const allPorts = ov.ports || [];
      const visiblePorts = Ops._showIdlePorts ? allPorts : allPorts.filter((p) => p.used);
      const conflicts = (debugRep && debugRep.conflicts) || [];
      const domainLocks = (debugRep && debugRep.domain_locks) || [];
      const unmapped = (debugRep && debugRep.unmapped_containers) || [];
      const outerSt = ov.outer_router || (debugRep && debugRep.outer_router) || {};

      const statusStrip =
        conflicts.length > 0
          ? `<div class="card-strong stack-sm">
              <div class="row-between">
                <strong>Conflict Debugger: ${conflicts.length} issue(s) detected</strong>
                <span class="badge badge-dashed">Action Needed</span>
              </div>
              ${conflicts
                .map(
                  (c) => `<div class="card" style="padding:10px 12px">
                    <div class="row-between">
                      <div>
                        <span class="badge ${c.severity === "error" ? "badge-solid" : "badge-outline"}">${UMX.esc(c.kind || c.severity)}</span>
                        <strong class="mono">${c.port}/${UMX.esc((c.protocol || "tcp").toUpperCase())}</strong>
                        <span class="small">${UMX.esc(c.reason)}</span>
                      </div>
                      <div class="row">
                        <button class="btn btn-sm" onclick="UMXViewsOps.selectPortTopology(${c.port},${UMX.jsArg(c.protocol || "tcp")})">Inspect Map</button>
                        ${
                          c.kind === "bypass_multi_owner" || c.kind === "host_port_collision"
                            ? `<button class="btn btn-primary btn-sm" onclick="UMXViewsOps.promotePort(${c.port},${UMX.jsArg(c.protocol || "tcp")})">Promote to SNI Mux</button>`
                            : ""
                        }
                      </div>
                    </div>
                    <div class="small muted" style="margin-top:4px">Resolution: ${UMX.esc(c.resolution || "")}</div>
                  </div>`
                )
                .join("")}
            </div>`
          : `<div class="card-dashed row-between">
              <div>
                <strong>Layer 1: Active Ports Overview \u00b7 Host Outer Router (${UMX.esc(outerSt.engine || "host-go-l4")}) Healthy</strong>
                <div class="small muted">Shows only active, listening, or policy-configured ports. Click any port card to enter Layer 2's left-to-right connected mind-map.</div>
              </div>
              <div class="mono small">Active ${outerSt.active_conns || 0} \u00b7 Total ${outerSt.total_conns || 0} \u00b7 Listeners ${(outerSt.listeners || []).filter((l) => l.active).length}</div>
            </div>`;

      const modeBadge = (mode) => {
        if (mode === "mux" || mode === "full_takeover" || mode === "scoped_domain") return `<span class="badge badge-solid">mux</span>`;
        if (mode === "raw" || mode === "custom_config") return `<span class="badge badge-dashed">raw</span>`;
        return `<span class="badge badge-outline">direct</span>`;
      };

      const portCards =
        visiblePorts.length === 0
          ? `<div class="card stack-sm">
              <div class="muted">No active ports with bound services yet. Click "+ Add Port" or reveal idle default ports (443 / 80).</div>
              <div class="row">
                <button class="btn btn-sm" onclick="UMXViewsOps._showIdlePorts=true;UMX.renderActiveTab()">Show Idle Defaults (${ov.idle_count || 0})</button>
                <button class="btn btn-primary btn-sm" onclick="UMXViewsOps.openPortModeModal(443,'tcp','mux','mid_nginx')">Configure 443/TCP Mux</button>
              </div>
            </div>`
          : `<div class="pm-port-grid">
              ${visiblePorts
                .map((p) => {
                  const cardCls = p.conflict_count > 0 ? "pm-port-card pm-port-conflict" : !p.used ? "pm-port-card pm-port-idle" : "pm-port-card";
                  const tags = (p.preview_tags || [])
                    .map((t) => `<span class="pm-tag">${UMX.esc(t)}</span>`)
                    .join("");
                  return `
                    <button type="button" class="${cardCls}" onclick="UMXViewsOps.selectPortTopology(${p.port},${UMX.jsArg(p.protocol)})">
                      <div class="row-between">
                        <span class="pm-port-num">${p.port} / ${UMX.esc((p.protocol || "tcp").toUpperCase())}</span>
                        <div class="row" style="gap:4px">
                          ${p.is_panel_port ? `<span class="badge badge-outline">Panel</span>` : ""}
                          ${modeBadge(p.mode)}
                        </div>
                      </div>
                      <div class="small muted">${UMX.esc(p.summary_label || "\u2014")}</div>
                      ${tags ? `<div class="pm-tag-strip">${tags}</div>` : `<div class="small muted">No bound domains or containers yet</div>`}
                      <div class="pm-port-foot">
                        <span class="mono small muted">
                          Services ${p.service_count || 0} \u00b7 Rules ${p.rule_count || 0}
                          ${p.hopping_count ? ` \u00b7 Hop ${p.hopping_count}` : ""}
                          ${p.conflict_count ? ` \u00b7 !${p.conflict_count}` : ""}
                        </span>
                        <strong>Mind-Map \u2192</strong>
                      </div>
                    </button>`;
                })
                .join("")}
            </div>`;

      const unmappedCard =
        unmapped.length > 0
          ? `<div class="card stack-sm">
              <div class="row-between">
                <strong>Unmapped Internal Containers (${unmapped.length})</strong>
                <span class="small muted">Running on umbramux-net only; attach to port 443 in one click</span>
              </div>
              <div class="table-wrap">
                <table>
                  <thead><tr><th>Instance ID</th><th>Module</th><th>Status</th><th>Internal Port</th><th class="right">Bind to 443</th></tr></thead>
                  <tbody>
                    ${unmapped
                      .map(
                        (u) => `<tr>
                          <td class="mono"><strong>${UMX.esc(u.instance_id)}</strong></td>
                          <td class="small">${UMX.esc(u.module_id)}</td>
                          <td><span class="badge badge-outline">${UMX.esc(u.status)}</span></td>
                          <td class="mono small">127.0.0.1:${u.loopback_port || "\u2014"} \u2192 :${u.internal_port || 80}</td>
                          <td class="right">
                            <div class="row" style="justify-content:flex-end">
                              <button class="btn btn-sm btn-primary" onclick="UMXViewsOps.openMidRouteModal(${UMX.jsArg(u.instance_id + ":" + (u.internal_port || 80))})">Mid-Nginx HTTPS</button>
                              <button class="btn btn-sm" onclick="UMXViewsOps.openAddRuleModal(443,'tcp',${UMX.jsArg(u.instance_id)})">L4 SNI Pass</button>
                            </div>
                          </td>
                        </tr>`
                      )
                      .join("")}
                  </tbody>
                </table>
              </div>
            </div>`
          : "";

      const legacyTable = Ops._showLegacyMatrix
        ? `<div class="card stack-sm">
            <div class="row-between">
              <strong>Advanced Debug Table: 1-to-1 Domain Locks (${domainLocks.length})</strong>
              <span class="small muted">Invariant: one domain on a given port maps to exactly one backend</span>
            </div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Port</th><th>Locked Domain / SNI</th><th>Layer</th><th>Backend Target</th><th>State</th><th class="right">Actions</th></tr></thead>
                <tbody>
                  ${domainLocks
                    .map(
                      (l) => `<tr>
                        <td class="mono">${l.port}/${UMX.esc(l.protocol.toUpperCase())}</td>
                        <td class="mono"><strong>${UMX.esc(l.domain)}</strong></td>
                        <td><span class="badge badge-outline">${UMX.esc(l.owner_kind)} \u00b7 ${UMX.esc(l.target_type)}</span></td>
                        <td class="mono small">${UMX.esc(l.target || "\u2014")}</td>
                        <td><span class="badge ${l.backend_status === "missing" ? "badge-dashed" : "badge-solid"}">${UMX.esc(l.backend_status)}</span></td>
                        <td class="right">
                          <div class="row" style="justify-content:flex-end">
                            <button class="btn btn-sm" onclick="UMXViewsOps.selectPortTopology(${l.port},${UMX.jsArg(l.protocol)})">Mind-Map</button>
                            <button class="btn btn-sm btn-danger" onclick="UMXViewsOps.deleteRule(${l.port},${UMX.jsArg(l.protocol)},${UMX.jsArg(l.rule_id)})">Unlock</button>
                          </div>
                        </td>
                      </tr>`
                    )
                    .join("") || `<tr><td colspan="6" class="muted">No domain locks active</td></tr>`}
                </tbody>
              </table>
            </div>
          </div>`
        : "";

      return `
        <div class="stack-md">
          ${statusStrip}
          <div class="row-between" style="flex-wrap:wrap;gap:8px">
            <div>
              <strong>Active Ports (${ov.used_count || 0} active${ov.idle_count ? ` / ${ov.idle_count} idle` : ""})</strong>
              <div class="small muted">Click any port card to open its connected mind-map</div>
            </div>
            <div class="row">
              ${ov.idle_count > 0 ? `<button class="btn btn-sm" onclick="UMXViewsOps._showIdlePorts=!UMXViewsOps._showIdlePorts;UMX.renderActiveTab()">${Ops._showIdlePorts ? "Hide Idle Defaults" : `Show Idle Defaults (${ov.idle_count})`}</button>` : ""}
              <button class="btn btn-sm" onclick="UMXViewsOps._showLegacyMatrix=!UMXViewsOps._showLegacyMatrix;UMX.renderActiveTab()">${Ops._showLegacyMatrix ? "Hide Debug Table" : `Debug Table (${domainLocks.length})`}</button>
              <button class="btn btn-primary btn-sm" onclick="UMXViewsOps.openPortModeModal(8443,'tcp','mux','drop')">+ Add Port</button>
            </div>
          </div>
          ${portCards}
          ${unmappedCard}
          ${legacyTable}
        </div>`;
    },

    renderPortLayer2(detail) {
      const sum = detail.summary || {};
      const pol = detail.policy || {};
      const branches = detail.branches || [];
      const fb = detail.fallback || {};
      const port = sum.port || pol.port;
      const proto = sum.protocol || pol.protocol || "tcp";
      const isDirect = pol.mode === "direct" || pol.mode === "bypass";
      const hops = detail.hopping_rules || [];
      const midRoutes = detail.mid_routes || [];
      const conflicts = detail.conflicts || [];

      const arrowSVG = `<span class="pm-mm-arrow" aria-hidden="true"><svg width="26" height="14" viewBox="0 0 26 14" fill="none"><line x1="0" y1="7" x2="21" y2="7" stroke="currentColor" stroke-width="1.6"/><polyline points="16,2 22,7 16,12" stroke="currentColor" stroke-width="1.6" fill="none"/></svg></span>`;
      const dashedArrowSVG = `<span class="pm-mm-arrow" aria-hidden="true"><svg width="26" height="14" viewBox="0 0 26 14" fill="none"><line x1="0" y1="7" x2="21" y2="7" stroke="currentColor" stroke-width="1.5" stroke-dasharray="3 3"/><polyline points="16,2 22,7 16,12" stroke="currentColor" stroke-width="1.5" fill="none"/></svg></span>`;

      const inboundHopNode =
        hops.length > 0
          ? `<div class="pm-mm-inbound-col">
              <button type="button" class="pm-mm-node pm-mm-node-dashed" style="min-width:150px;max-width:185px" onclick="UMXViewsOps.openPortHoppingQuickDrawer(${port},${UMX.jsArg(proto)})">
                <span class="pm-mm-node-kicker"><span>Kernel NAT Hop</span><span class="badge badge-outline">${hops.length}</span></span>
                <span class="pm-mm-node-title mono">${hops.map((h) => `${h.start_port}-${h.end_port}`).join(", ")}</span>
                <span class="pm-mm-node-sub">Manage port-hopping rules</span>
              </button>
              ${arrowSVG}
            </div>`
          : "";

      const branchRows = branches
        .map((b, idx) => {
          const isRule = b.kind === "rule";
          const ruleClick = isRule
            ? `UMXViewsOps.openEditRuleModal(${port},${UMX.jsArg(proto)},${UMX.jsArg(b.id)})`
            : `UMXViewsOps.openDirectOwnerDrawer(${port},${UMX.jsArg(proto)},${idx})`;
          const matchCls = !b.enabled ? "pm-mm-node pm-mm-node-disabled" : "pm-mm-node";
          const tlsCls =
            b.tls_stage === "missing_cert"
              ? "pm-mm-node pm-mm-node-warn"
              : b.tls_stage === "self_signed"
              ? "pm-mm-node pm-mm-node-dashed"
              : "pm-mm-node";
          const targetCls =
            b.backend_status === "missing"
              ? "pm-mm-node pm-mm-node-warn"
              : b.target_category === "drop"
              ? "pm-mm-node pm-mm-node-dashed"
              : "pm-mm-node";

          const tlsBadge =
            b.tls_stage === "ca_cert"
              ? "CA"
              : b.tls_stage === "reality_passthrough"
              ? "REALITY"
              : b.tls_stage === "self_signed"
              ? "Self"
              : b.tls_stage === "missing_cert"
              ? "No Cert"
              : "L4";

          const statusBadge = b.backend_status || "active";

          return `
            <div class="pm-mm-row">
              <div class="pm-mm-chain">
                <button type="button" class="${matchCls}" onclick="${ruleClick}">
                  <span class="pm-mm-node-kicker">
                    <span>${isRule ? `Rule #${b.priority}` : b.kind === "panel" ? "Panel Entry" : "Direct Container"}</span>
                    <span class="badge badge-outline">${isRule ? (b.enabled ? "On" : "Off") : "direct"}</span>
                  </span>
                  <span class="pm-mm-node-title mono">${UMX.esc(b.match_label)}</span>
                  <span class="pm-mm-node-sub">${UMX.esc(b.rule_name || b.id)} \u00b7 Click to edit</span>
                </button>
                ${arrowSVG}
                <button type="button" class="${tlsCls}" onclick="UMXViewsOps.openBranchTLSDrawer(${port},${UMX.jsArg(proto)},${idx})">
                  <span class="pm-mm-node-kicker">
                    <span>TLS / Security</span>
                    <span class="badge ${b.tls_stage === "ca_cert" ? "badge-solid" : "badge-outline"}">${UMX.esc(tlsBadge)}</span>
                  </span>
                  <span class="pm-mm-node-title">${UMX.esc(b.tls_label)}</span>
                  <span class="pm-mm-node-sub">${b.cert_domain ? `Cert: ${UMX.esc(b.cert_domain)}` : "Inspect or issue cert"}</span>
                </button>
                ${arrowSVG}
                <button type="button" class="${targetCls}" onclick="UMXViewsOps.openBranchTargetDrawer(${port},${UMX.jsArg(proto)},${idx})">
                  <span class="pm-mm-node-kicker">
                    <span>${UMX.esc(b.target_type || "target")}</span>
                    <span class="badge ${statusBadge === "running" || statusBadge === "active" ? "badge-solid" : "badge-dashed"}">${UMX.esc(statusBadge)}</span>
                  </span>
                  <span class="pm-mm-node-title mono">${UMX.esc(b.target_label)}</span>
                  <span class="pm-mm-node-sub">${b.fallback_target ? `Fallback: ${UMX.esc(b.fallback_target)}` : "Inspect backend actions"}</span>
                </button>
              </div>
            </div>`;
        })
        .join("");

      const emptyBranchRow =
        branches.length === 0
          ? `<div class="pm-mm-row">
              <div class="pm-mm-chain">
                <button type="button" class="pm-mm-node pm-mm-node-dashed" onclick="UMXViewsOps.openAddRuleModal(${port},${UMX.jsArg(proto)})">
                  <span class="pm-mm-node-kicker"><span>No Routing Branches</span><span class="badge badge-outline">Empty</span></span>
                  <span class="pm-mm-node-title">+ Add First SNI / Domain Rule</span>
                  <span class="pm-mm-node-sub">Or deploy a proxy in Tab 02 to auto-wire</span>
                </button>
              </div>
            </div>`
          : "";

      const fallbackRow = `
        <div class="pm-mm-row pm-mm-fallback-row">
          <div class="pm-mm-chain">
            <button type="button" class="pm-mm-node pm-mm-node-dashed" onclick="UMXViewsOps.openPortModeModal(${port},${UMX.jsArg(proto)},${UMX.jsArg(pol.mode)},${UMX.jsArg(pol.default_action || "")})">
              <span class="pm-mm-node-kicker"><span>Unmatched Traffic</span><span class="badge badge-outline">Fallback</span></span>
              <span class="pm-mm-node-title">Default Fallback Rule</span>
              <span class="pm-mm-node-sub">Used when no rule above matches</span>
            </button>
            ${dashedArrowSVG}
            <button type="button" class="pm-mm-node pm-mm-node-dashed" style="flex:2 1 0" onclick="UMXViewsOps.openPortModeModal(${port},${UMX.jsArg(proto)},${UMX.jsArg(pol.mode)},${UMX.jsArg(pol.default_action || "")})">
              <span class="pm-mm-node-kicker"><span>Fallback Destination</span><span class="badge badge-outline">${UMX.esc(fb.action || "none")}</span></span>
              <span class="pm-mm-node-title">${UMX.esc(fb.label || "Unset")}</span>
              <span class="pm-mm-node-sub">Click to edit fallback action or switch to silent drop</span>
            </button>
          </div>
        </div>`;

      const conflictBanner =
        conflicts.length > 0
          ? `<div class="conflict-box stack-xs">
              <div class="row-between">
                <strong>${conflicts.length} conflict(s) detected on this port</strong>
                ${
                  conflicts.some((c) => c.kind === "bypass_multi_owner" || c.kind === "host_port_collision")
                    ? `<button class="btn btn-primary btn-sm" onclick="UMXViewsOps.promotePort(${port},${UMX.jsArg(proto)})">Promote to SNI Mux</button>`
                    : ""
                }
              </div>
              ${conflicts.map((c) => `<div class="small">\u2022 [${UMX.esc(c.kind)}] ${UMX.esc(c.reason)} \u2014 ${UMX.esc(c.resolution)}</div>`).join("")}
            </div>`
          : "";

      const extraStrip =
        port === 443 && proto === "tcp" && midRoutes.length > 0
          ? `<div class="card stack-xs">
              <div class="row-between">
                <strong>Mid-Nginx L7 Sites Attached to 443 (${midRoutes.length})</strong>
                <button class="btn btn-sm" onclick="UMX.subTabs.ports='midnginx';UMX.renderActiveTab()">Open Mid-Nginx Manager</button>
              </div>
              <div class="pm-tag-strip">
                ${midRoutes.map((mr) => `<span class="pm-tag">${UMX.esc(mr.domain)} \u2192 ${UMX.esc(mr.target || "/srv/webroot")}</span>`).join("")}
              </div>
            </div>`
          : proto === "udp"
          ? `<div class="card row-between">
              <div class="small">
                <strong>UDP Port Hopping (Kernel NAT)</strong>: <strong>${hops.length}</strong> rule(s) targeting UDP ${port}
                ${hops.length ? ` (${hops.map((h) => `${h.start_port}-${h.end_port}`).join(", ")})` : ""}
              </div>
              <button class="btn btn-sm" onclick="UMXViewsOps.openPortHoppingQuickDrawer(${port},${UMX.jsArg(proto)})">Manage Hopping</button>
            </div>`
          : "";

      return `
        <div class="stack-md">
          <div class="row-between" style="flex-wrap:wrap;gap:8px">
            <div class="row">
              <button class="btn btn-sm" onclick="UMXViewsOps.backToActivePorts()">&larr; Active Ports</button>
              <strong class="mono" style="font-size:16px">${port} / ${UMX.esc(proto.toUpperCase())} Connected Mind-Map</strong>
              <span class="badge ${isDirect ? "badge-outline" : "badge-solid"}">${UMX.esc(pol.mode || "direct")}</span>
              ${sum.active ? `<span class="badge badge-solid">Listening</span>` : `<span class="badge badge-outline">Idle</span>`}
            </div>
            <div class="row">
              ${isDirect ? `<button class="btn btn-sm" onclick="UMXViewsOps.promotePort(${port},${UMX.jsArg(proto)})">Promote to SNI Mux</button>` : ""}
              <button class="btn btn-primary btn-sm" onclick="UMXViewsOps.openAddRuleModal(${port},${UMX.jsArg(proto)})">+ Add Route Rule</button>
              ${port === 443 && proto === "tcp" ? `<button class="btn btn-sm" onclick="UMXViewsOps.openMidRouteModal('')">+ 443 Site (mid-nginx)</button>` : ""}
              <button class="btn btn-sm" onclick="UMXViewsOps.openPortModeModal(${port},${UMX.jsArg(proto)},${UMX.jsArg(pol.mode || "direct")},${UMX.jsArg(pol.default_action || "")})">Mode &amp; Fallback</button>
              ${sum.has_policy ? `<button class="btn btn-sm btn-danger" onclick="UMXViewsOps.deletePort(${port},${UMX.jsArg(proto)})">Delete Port</button>` : ""}
            </div>
          </div>

          ${conflictBanner}

          <div class="pm-mindmap-wrap">
            <div class="pm-mindmap-canvas">
              ${inboundHopNode}
              <div class="pm-mm-root-col">
                <button type="button" class="pm-mm-root" onclick="UMXViewsOps.openPortModeModal(${port},${UMX.jsArg(proto)},${UMX.jsArg(pol.mode || "direct")},${UMX.jsArg(pol.default_action || "")})">
                  <span class="row-between">
                    <span class="small muted">Entry Port</span>
                    <span class="badge badge-outline">${UMX.esc(sum.listener_kind || pol.mode || "direct")}</span>
                  </span>
                  <span class="pm-port-num">${port}/${UMX.esc(proto.toUpperCase())}</span>
                  <span class="small muted">${branches.length} branch(es) \u00b7 Probe Watch ${pol.probe_monitoring !== false ? "On" : "Off"}</span>
                  <span class="small muted">Click to switch direct / mux / raw mode</span>
                </button>
                <span class="pm-mm-stem" aria-hidden="true"></span>
              </div>
              <div class="pm-mm-branches">
                ${branchRows}
                ${emptyBranchRow}
                ${fallbackRow}
              </div>
            </div>
          </div>

          <div class="small muted">Tip: click any node in the mind-map (<strong>Entry Port</strong>, <strong>SNI Rule</strong>, <strong>TLS Cert</strong>, <strong>Backend Target</strong>, or <strong>Fallback</strong>) to open its detailed configuration drawer.</div>
          ${extraStrip}
        </div>`;
    },

  });
})();
