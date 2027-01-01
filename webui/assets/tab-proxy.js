(function () {
  "use strict";

  const PRIMARY_PROXY_KERNELS = new Set(["xray", "sing-box", "hysteria2", "wireguard", "naiveproxy"]);
  const FULL_STUDIO_KERNELS = new Set(["tuic", "shadowsocks-rust"]);
  const Core = (window.UMXViewsCore = window.UMXViewsCore || {});
  Object.assign(Core, {
    async renderProxyAndBuiltin(root) {
      const activeSub = ["nodes", "builder", "kernels", "tls"].includes(UMX.subTabs.proxyTab) ? UMX.subTabs.proxyTab : "nodes";
      const reqs = [
        UMX.api("GET", "/instances"),
        UMX.api("GET", "/modules?edition=full"),
        UMX.api("GET", "/nodes"),
        UMX.api("GET", "/identities"),
        UMX.api("GET", "/panel-config"),
        UMX.api("GET", "/runtime/supplement?domain=proxy").catch(() => null),
      ];
      if (activeSub === "tls") {
        reqs.push(UMX.api("GET", "/certs").catch(() => []));
        reqs.push(UMX.api("GET", "/webroot/templates").catch(() => []));
        reqs.push(UMX.api("GET", "/webroot/files").catch(() => []));
      }
      const [instances, modules, nodes, idents, pcfg, proxySup, certs, webTemplates, webFiles] = await Promise.all(reqs);

      const builtinProxies = (instances || []).filter((i) => UMX.isBuiltinProxy(i));
      const siteCount = (instances || []).filter((i) => !UMX.isBuiltinProxy(i) && !UMX.isExternalDocker(i)).length;
      const externalCount = (instances || []).filter((i) => UMX.isExternalDocker(i)).length;
      const proxyEd = (proxySup && proxySup.proxy_edition) || (pcfg && pcfg.proxy_edition) || (pcfg && pcfg.edition) || "standard";

      const supByID = {};
      if (proxySup && Array.isArray(proxySup.modules)) {
        for (const m of proxySup.modules) supByID[m.id] = m;
      }

      const identsByInst = {};
      for (const id of idents || []) {
        (identsByInst[id.instance_id] = identsByInst[id.instance_id] || []).push(id);
      }
      const nodesByInst = {};
      for (const n of nodes || []) {
        (nodesByInst[n.instance_id] = nodesByInst[n.instance_id] || []).push(n);
      }

      const stdProxyMods = (modules || []).filter((m) => m.category === "proxy" && PRIMARY_PROXY_KERNELS.has(m.id));
      const extraProxyMods = (modules || []).filter(
        (m) => (m.category === "proxy" && !PRIMARY_PROXY_KERNELS.has(m.id)) || m.category === "legacy"
      );

      const subBase = ((pcfg && pcfg.sub_base) || (UMX.me && UMX.me.sub_base) || window.location.origin).replace(/\/+$/, "");
      const subPath = (pcfg && pcfg.sub_path) || (UMX.me && UMX.me.sub_path) || "/s-feed";
      const subToken = (pcfg && pcfg.sub_token) || (UMX.me && UMX.me.sub_token) || "";

      const renderKernelManagerCard = (m, isPrimary) => {
        const sm = supByID[m.id];
        const isCached = !!(sm && sm.cached);
        const runCnt = (sm && sm.running_count) || 0;
        const canStudio = isPrimary || (proxyEd === "full" && FULL_STUDIO_KERNELS.has(m.id));
        const resolvedImg = (sm && sm.resolved_image) || `${m.default_image}:${m.default_tag}`;
        return `<div class="card stack-sm">
          <div class="row-between" style="gap:6px">
            <strong>${UMX.esc(m.name)}</strong>
            <div class="row" style="gap:4px">
              <span class="badge ${m.edition === "full" ? "badge-dashed" : "badge-outline"}">${UMX.esc(m.edition)}</span>
              ${isCached ? `<span class="badge badge-solid">Cached${sm.cached_size ? " \u00b7 " + UMX.esc(sm.cached_size) : ""}</span>` : `<span class="badge badge-outline">~${m.approx_size_mb || 35}MB</span>`}
              ${m.supports_legacy ? `<span class="badge badge-dashed">LEGACY</span>` : ""}
              ${runCnt > 0 ? `<span class="badge badge-solid">${runCnt} running</span>` : ""}
            </div>
          </div>
          <div class="small muted">${UMX.esc(m.description)}</div>
          <div class="mono small muted ltr-tech" dir="ltr" style="word-break:break-all">${UMX.esc(resolvedImg)}</div>
          <div class="row" style="flex-wrap:wrap;margin-top:auto">
            <button class="btn btn-sm" onclick="UMXViewsCore.pullSingleProxySupplement(${UMX.jsArg(m.id)})">${isCached ? "Refresh" : "Install"}</button>
            ${isCached ? `<button class="btn btn-sm btn-danger" onclick="UMXViewsCore.uninstallSupplementModule(${UMX.jsArg(m.id)},'proxy',false)">Uninstall</button>` : ""}
            ${
              canStudio
                ? `<button class="btn btn-primary btn-sm" onclick="UMXViewsCore.openCoreStudioModal(${UMX.jsArg(m.id)})">Build</button>`
                : proxyEd === "full"
                  ? `<button class="btn btn-sm" onclick="UMXViewsCore.openCreateBuiltinModal(${UMX.jsArg(m.id)},${UMX.jsArg(m.name)},${UMX.jsArg(m.default_tag)})">Create Slot</button>`
                  : `<button class="btn btn-sm" onclick="UMXViewsCore.setProxyEdition('full')">Unlock Full</button>`
            }
          </div>
        </div>`;
      };

      let subContentHTML = "";

      if (activeSub === "nodes") {
        subContentHTML = `
          <div class="stack-lg">
            <div>
              <div class="section-head">
                <h3>Active Proxy Instances (${builtinProxies.length})</h3>
                <div class="row" style="flex-wrap:wrap">
                  <button class="btn btn-primary btn-sm" onclick="UMX.subTabs.proxyTab='builder';UMX.renderActiveTab()">+ Open Proxy Configurator</button>
                  <button class="btn btn-sm" onclick="UMXViewsCore.openProxyTemplatesModal()">Quick Templates (5)</button>
                  <button class="btn btn-sm" onclick="UMX.subTabs.proxyTab='kernels';UMX.renderActiveTab()">Kernel Manager</button>
                </div>
              </div>
              ${
                builtinProxies.length === 0
                  ? `<div class="card stack-sm">
                      <div class="muted">No active proxy instances deployed yet. Open the dedicated <strong>Proxy Configurator</strong> sub-tab to build on any of the 5 modern primary kernels, or use <strong>Quick Templates (5)</strong>.</div>
                      <div class="row">
                        <button class="btn btn-primary btn-sm" onclick="UMX.subTabs.proxyTab='builder';UMX.renderActiveTab()">Go to Proxy Configurator</button>
                        <button class="btn btn-sm" onclick="UMXViewsCore.openCoreStudioModal()">Launch Core Studio Modal</button>
                        <button class="btn btn-sm" onclick="UMXViewsCore.openProxyTemplatesModal()">Open 5 Quick Templates</button>
                      </div>
                    </div>`
                  : `<div class="grid-2">
                      ${builtinProxies
                        .map((inst) => {
                          const myIdents = identsByInst[inst.id] || [];
                          const myNodes = nodesByInst[inst.id] || [];
                          const primaryNode = myNodes[0] || null;
                          const usedBytes = myIdents.reduce((s, x) => s + (x.up_bytes || 0) + (x.down_bytes || 0), 0);
                          const quotaBytes = myIdents.reduce((s, x) => s + (x.quota_bytes || 0), 0);
                          const pct = quotaBytes > 0 ? Math.min(100, Math.round((usedBytes / quotaBytes) * 100)) : 0;
                          const portSummary =
                            (inst.ports || []).map((p) => `${p.host_port}/${p.protocol}`).join(", ") ||
                            (inst.loopback_port ? `127.0.0.1:${inst.loopback_port} (outer router)` : "umbramux-net:" + (inst.internal_port || 8443));

                          let secBlock = "";
                          if (primaryNode && primaryNode.security === "reality") {
                            secBlock = `
                              <div class="card" style="padding:8px 12px">
                                <div class="row-between small">
                                  <strong>REALITY Parameters (No X.509 Cert Required)</strong>
                                  <span class="badge badge-outline">${UMX.esc(primaryNode.flow || primaryNode.network || "vision")}</span>
                                </div>
                                <div class="mono small muted ltr-tech" dir="ltr" style="margin-top:4px;word-break:break-all">
                                  SNI: ${UMX.esc(primaryNode.sni || "\u2014")} \u00b7 ShortID: ${UMX.esc(primaryNode.short_id || "\u2014")}<br/>
                                  PBK: ${UMX.esc((primaryNode.public_key || "").slice(0, 28))}${primaryNode.public_key && primaryNode.public_key.length > 28 ? "\u2026" : ""}
                                </div>
                              </div>`;
                          } else if (inst.tls_cert_domain || (primaryNode && primaryNode.security === "tls")) {
                            const certDom = inst.tls_cert_domain || (primaryNode && primaryNode.sni) || "\u2014";
                            const isSelf = primaryNode && primaryNode.extra && primaryNode.extra.insecure === "1";
                            secBlock = `
                              <div class="card" style="padding:8px 12px">
                                <div class="row-between small">
                                  <strong>TLS Certificate Binding: ${UMX.esc(certDom)}</strong>
                                  <span class="badge ${isSelf ? "badge-dashed" : "badge-solid"}">${isSelf ? "Self-Signed" : "CA Cert"}</span>
                                </div>
                                <div class="mono small muted" style="margin-top:4px">
                                  ${inst.fallback_target ? `Fallback: ${UMX.esc(inst.fallback_target)}` : "No fallback"} \u00b7 <a href="#" onclick="UMX.subTabs.proxyTab='tls';UMX.renderActiveTab();return false">Proxy TLS &amp; Camouflage</a>
                                </div>
                              </div>`;
                          }

                          return `
                            <div class="card-strong stack-sm">
                              <div class="row-between">
                                <div>
                                  <strong>${UMX.esc(inst.id)}</strong>
                                  <span class="badge badge-outline">${UMX.esc(inst.module_id)}</span>
                                  ${primaryNode ? `<span class="badge badge-outline">${UMX.esc(primaryNode.protocol)}</span>` : ""}
                                  ${inst.legacy_mode ? `<span class="badge badge-dashed">LEGACY</span>` : ""}
                                  ${inst.managed_drift ? `<span class="badge badge-dashed" title="${UMX.esc(inst.drift_note || "Native config modified outside Umbramux schema")}">DRIFT</span>` : ""}
                                  ${inst.management_mode === "unlocked" ? `<span class="badge badge-dashed">UNLOCKED</span>` : ""}
                                </div>
                                <span class="badge ${inst.status === "running" ? "badge-solid" : "badge-outline"}">${UMX.esc(inst.status)}</span>
                              </div>
                              <div class="mono small muted ltr-tech" dir="ltr">${UMX.esc(inst.image)}:${UMX.esc(inst.pinned_tag)} \u00b7 Port: ${UMX.esc(portSummary)}</div>
                              ${secBlock}
                              <div class="card" style="padding:10px 12px">
                                <div class="row-between small">
                                  <span>Identities: <strong>${myIdents.length}</strong></span>
                                  <span class="mono">Month used ${UMX.fmtBytes(usedBytes)}${quotaBytes > 0 ? " / " + UMX.fmtBytes(quotaBytes) : ""}</span>
                                </div>
                                ${quotaBytes > 0 ? `<div class="bar-track" style="margin-top:6px"><div class="bar-fill" style="width:${pct}%"></div></div>` : ""}
                              </div>
                              <div class="row">
                                <button class="btn btn-primary btn-sm" onclick="UMX.openIdentityDrawer(${UMX.jsArg(inst.id)})">Identities &amp; Quota (${myIdents.length})</button>
                                <button class="btn btn-sm" onclick="UMXViewsCore.openEditProxyModal(${UMX.jsArg(inst.id)})">Edit Config</button>
                                ${primaryNode && primaryNode.security === "tls" ? `<button class="btn btn-sm" onclick="UMXViewsCore.openProxyTLSBindModal(${UMX.jsArg(inst.id)},${UMX.jsArg(inst.tls_cert_domain || primaryNode.sni || "")},${UMX.jsArg(inst.fallback_target || "")})">TLS &amp; Fallback</button>` : ""}
                                <button class="btn btn-sm" onclick="UMX.runInstanceAction(${UMX.jsArg(inst.id)},'${inst.status === "running" ? "stop" : "start"}')">${inst.status === "running" ? "Stop" : "Start"}</button>
                                <button class="btn btn-sm" onclick="UMX.runInstanceAction(${UMX.jsArg(inst.id)},'validate')">Validate</button>
                                <button class="btn btn-sm" onclick="UMX.runInstanceAction(${UMX.jsArg(inst.id)},'reload')">Reload</button>
                                <button class="btn btn-sm" onclick="UMX.openEscapeDrawer(${UMX.jsArg(inst.id)},'logs')">Logs</button>
                                <button class="btn btn-sm" onclick="UMX.openEscapeDrawer(${UMX.jsArg(inst.id)},'files')">Escape Hatch</button>
                                ${inst.managed_drift || inst.management_mode === "unlocked" ? `<button class="btn btn-sm" onclick="UMX.restoreManagedInstance(${UMX.jsArg(inst.id)})">Restore Managed</button>` : ""}
                                <button class="btn btn-sm btn-danger" onclick="UMX.runInstanceAction(${UMX.jsArg(inst.id)},'delete')">Delete</button>
                              </div>
                            </div>`;
                        })
                        .join("")}
                    </div>`
              }
            </div>

            <div>
              <div class="section-head">
                <h3>Exported Nodes &amp; Multi-Client Subscriptions (${(nodes || []).length})</h3>
                <div class="row">
                  ${["v2rayn", "clash", "sing-box", "shadowrocket"]
                    .map((fmt) => {
                      const subURL = `${subBase}${subPath}/${encodeURIComponent(subToken)}/${fmt}`;
                      return `<button class="btn btn-sm" onclick="UMX.copyText(${UMX.jsArg(subURL)})">Copy ${fmt} Sub</button>`;
                    })
                    .join("")}
                </div>
              </div>
              <div class="table-wrap">
                <table>
                  <thead><tr><th>Node Tag</th><th>Protocol / Security</th><th>Address &amp; Port</th><th>SNI</th><th>Instance</th><th class="right">Export</th></tr></thead>
                  <tbody>
                    ${
                      (nodes || []).length === 0
                        ? `<tr><td colspan="6" class="muted">No exportable node records yet</td></tr>`
                        : nodes
                            .map(
                              (n) => `<tr>
                                <td><strong>${UMX.esc(n.tag)}</strong><div class="mono small muted">${UMX.esc(n.id)}</div></td>
                                <td><span class="badge badge-outline">${UMX.esc(n.protocol)}</span> <span class="small muted">${UMX.esc(n.security || "")}</span></td>
                                <td class="mono small ltr-tech" dir="ltr">${UMX.esc(n.address)}:${n.port}${n.extra && n.extra.mport ? `<div class="muted">Hop ${UMX.esc(n.extra.mport)}</div>` : ""}</td>
                                <td class="mono small ltr-tech" dir="ltr">${UMX.esc(n.sni || "\u2014")}</td>
                                <td class="mono small ltr-tech" dir="ltr">${UMX.esc(n.instance_id || "\u2014")}</td>
                                <td class="right">
                                  <div class="row" style="justify-content:flex-end">
                                    <button class="btn btn-sm btn-primary" onclick="UMXViewsCore.openNodeQR(${UMX.jsArg(n.id)},${UMX.jsArg(n.tag)})">QR / URI</button>
                                    <button class="btn btn-sm btn-danger" onclick="UMXViewsCore.deleteNode(${UMX.jsArg(n.id)})">Remove</button>
                                  </div>
                                </td>
                              </tr>`
                            )
                            .join("")
                    }
                  </tbody>
                </table>
              </div>
            </div>
          </div>`;
      } else if (activeSub === "builder") {
        const extraStudioMods = extraProxyMods.filter((m) => FULL_STUDIO_KERNELS.has(m.id));
        subContentHTML = `
          <div class="stack-lg">
            <div class="card-strong row-between" style="flex-wrap:wrap;gap:10px">
              <div>
                <h3 style="margin:0">Proxy Configurator (Core Studio &amp; Templates)</h3>
                <div class="small muted">Dedicated proxy build workspace separated from the active node list. Configure the 5 modern primary kernels, deploy 1-click templates, or migrate legacy nodes.</div>
              </div>
              <div class="row" style="flex-wrap:wrap">
                <button class="btn btn-primary btn-sm" onclick="UMXViewsCore.openCoreStudioModal(null,null,'custom')">+ Full Custom Mode</button>
                <button class="btn btn-sm" onclick="UMXViewsCore.openCoreStudioModal(null,null,'preset')">Preset Mode (6)</button>
                <button class="btn btn-sm" onclick="UMXViewsCore.openLegacyModal()">3x-ui / v2 Migration</button>
              </div>
            </div>

            <div>
              <div class="section-head">
                <h3>Primary Kernels (5 Modern Standard Cores)</h3>
                <button class="btn btn-sm" onclick="UMX.subTabs.proxyTab='kernels';UMX.renderActiveTab()">Manage Kernel Images &rarr;</button>
              </div>
              <div class="grid-3">
                ${stdProxyMods
                  .map((m) => {
                    const sm = supByID[m.id];
                    return `<div class="card stack-sm">
                      <div class="row-between">
                        <strong>${UMX.esc(m.name)}</strong>
                        <div class="row" style="gap:4px">
                          <span class="badge badge-outline">standard</span>
                          ${sm && sm.cached ? `<span class="badge badge-solid">Cached</span>` : `<span class="badge badge-outline">~${m.approx_size_mb || 35}MB</span>`}
                        </div>
                      </div>
                      <div class="small muted">${UMX.esc(m.description)}</div>
                      <div class="row" style="margin-top:auto">
                        <button class="btn btn-primary btn-sm" onclick="UMXViewsCore.openCoreStudioModal(${UMX.jsArg(m.id)})">Configure &amp; Build</button>
                        <button class="btn btn-sm" onclick="UMXViewsCore.pullSingleProxySupplement(${UMX.jsArg(m.id)})">${sm && sm.cached ? "Refresh" : "Pre-Pull"}</button>
                      </div>
                    </div>`;
                  })
                  .join("")}
              </div>
            </div>

            ${
              proxyEd === "full" && extraStudioMods.length > 0
                ? `<div>
                     <div class="section-head">
                       <h3>Proxy Full Studio Kernels (${extraStudioMods.length})</h3>
                       <button class="btn btn-sm" onclick="UMX.subTabs.proxyTab='kernels';UMX.subTabs.proxyMoreOpen=true;UMX.renderActiveTab()">All ${extraProxyMods.length} More &amp; Legacy Kernels &rarr;</button>
                     </div>
                     <div class="grid-2">
                       ${extraStudioMods
                         .map((m) => {
                           const sm = supByID[m.id];
                           return `<div class="card stack-sm">
                             <div class="row-between">
                               <strong>${UMX.esc(m.name)}</strong>
                               <span class="badge badge-dashed">full</span>
                             </div>
                             <div class="small muted">${UMX.esc(m.description)}</div>
                             <div class="row">
                               <button class="btn btn-primary btn-sm" onclick="UMXViewsCore.openCoreStudioModal(${UMX.jsArg(m.id)})">Configure &amp; Build</button>
                               <button class="btn btn-sm" onclick="UMXViewsCore.pullSingleProxySupplement(${UMX.jsArg(m.id)})">${sm && sm.cached ? "Refresh" : "Install"}</button>
                             </div>
                           </div>`;
                         })
                         .join("")}
                     </div>
                   </div>`
                : `<div class="card-dashed row-between" style="flex-wrap:wrap;gap:8px">
                     <div class="small muted">Need standalone or legacy cores (<code>mihomo</code>, <code>tuic</code>, <code>openvpn</code>, <code>shadowsocks-rust</code>, <code>xray-prepqc</code>, <code>xray-1x</code>, <code>v2ray-v4</code>, <code>v2ray-v5</code>)? Open the <strong>Level-2 More &amp; Legacy Kernels (8)</strong> menu inside Kernel Manager.</div>
                     <button class="btn btn-sm" onclick="UMX.subTabs.proxyTab='kernels';UMX.subTabs.proxyMoreOpen=true;UMX.renderActiveTab()">Open More &amp; Legacy Kernels (8)</button>
                   </div>`
            }

            <div class="grid-2">
              <div class="card stack-sm">
                <strong>Quick Single-Protocol Templates (5)</strong>
                <div class="small muted">One-click guided presets for VVR (REALITY), VVT (TLS Fallback), Hysteria 2 (:443), Hysteria 2 (UDP Port Hopping), and WireGuard with preflight conflict detection.</div>
                <div><button class="btn btn-sm" onclick="UMXViewsCore.openProxyTemplatesModal()">Open 5 Quick Templates</button></div>
              </div>
              <div class="card stack-sm">
                <strong>3x-ui / v2ray Legacy Migration</strong>
                <div class="small muted">Import nodes from an existing 3x-ui / x-ui SQLite database or convert JSON configs across v2ray-v4, Xray, and Sing-box.</div>
                <div><button class="btn btn-sm" onclick="UMXViewsCore.openLegacyModal()">Open Migration Tools</button></div>
              </div>
            </div>
          </div>`;
      } else if (activeSub === "kernels") {
        const stdTotal = (proxySup && proxySup.proxy_standard_total) || stdProxyMods.length || 5;
        const stdCached = (proxySup && proxySup.proxy_standard_cached) || 0;
        const fullTotal = (proxySup && proxySup.proxy_full_total) || extraProxyMods.length || 8;
        const fullCached = (proxySup && proxySup.proxy_full_cached) || 0;
        const stdPct = stdTotal ? Math.round((stdCached / stdTotal) * 100) : 0;
        const fullPct = fullTotal ? Math.round((fullCached / fullTotal) * 100) : 0;
        const moreOpen = !!UMX.subTabs.proxyMoreOpen;

        subContentHTML = `
          <div class="stack-lg">
            <div class="card-strong stack-md">
              <div class="row-between" style="flex-wrap:wrap;gap:8px">
                <div>
                  <h3 style="margin:0">Kernel Manager (Install / Uninstall)</h3>
                  <div class="small muted">Pull or remove local Docker images per proxy kernel. Uninstalling an image referenced by running instances is blocked unless force-confirmed, and never leaves orphan host port rules.</div>
                </div>
                <div class="row" style="flex-wrap:wrap">
                  ${
                    proxyEd !== "full"
                      ? `<button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsCore.setProxyEdition('full')">Unlock Proxy Full Edition</button>`
                      : `<button type="button" class="btn btn-sm" onclick="UMXViewsCore.setProxyEdition('standard')">Proxy Full Active (Switch to Std)</button>`
                  }
                  <button type="button" class="btn btn-sm" onclick="UMXViewsCore.openUnifiedCacheModal('proxy')">Unified Cache</button>
                </div>
              </div>

              <div class="grid-3">
                <div class="card">
                  <div class="metric-label">Proxy Edition &amp; Cache</div>
                  <div class="metric-val" style="font-size:18px">${proxyEd === "full" ? "Proxy Full" : "Proxy Standard"}</div>
                  <div class="mono small muted" style="margin-top:6px">Docker: ${proxySup && proxySup.docker_ok ? "ONLINE" : "OFFLINE"} \u00b7 Cached ${stdCached + fullCached}/${stdTotal + fullTotal}</div>
                </div>
                <div class="card">
                  <div class="metric-label">Primary Kernels (${stdCached} / ${stdTotal} cached)</div>
                  <div class="metric-val" style="font-size:18px">${stdPct}%</div>
                  <div class="bar-track" style="margin-top:6px"><div class="bar-fill" style="width:${stdPct}%"></div></div>
                  <div class="mono small muted" style="margin-top:4px">Uncached est: ~${(proxySup && proxySup.proxy_standard_missing_mb) || 0}MB</div>
                </div>
                <div class="card">
                  <div class="metric-label">More &amp; Legacy Kernels (${fullCached} / ${fullTotal} cached)</div>
                  <div class="metric-val" style="font-size:18px">${fullPct}%</div>
                  <div class="bar-track" style="margin-top:6px"><div class="bar-fill" style="width:${fullPct}%"></div></div>
                  <div class="mono small muted" style="margin-top:4px">Uncached est: ~${(proxySup && proxySup.proxy_full_missing_mb) || 0}MB</div>
                </div>
              </div>
            </div>

            <div>
              <div class="section-head">
                <h3>Primary Kernels (${stdProxyMods.length} Modern Standard Cores)</h3>
              </div>
              <div class="grid-3">${stdProxyMods.map((m) => renderKernelManagerCard(m, true)).join("")}</div>
            </div>

            <div class="card-strong stack-md">
              <div class="row-between" style="flex-wrap:wrap;gap:8px">
                <div>
                  <div class="row" style="gap:8px;flex-wrap:wrap">
                    <strong>More &amp; Legacy Kernels (${extraProxyMods.length})</strong>
                    <span class="badge ${proxyEd === "full" ? "badge-solid" : "badge-dashed"}">${proxyEd === "full" ? "Proxy Full Unlocked" : "Level-2 Submenu"}</span>
                  </div>
                  <div class="small muted">All 8 remaining registered cores (<span class="mono ltr-tech" dir="ltr">${extraProxyMods.map((m) => UMX.esc(m.id)).join(", ")}</span>) kept out of primary views to keep standard workflows clean.</div>
                </div>
                <button type="button" class="btn btn-sm" onclick="UMX.subTabs.proxyMoreOpen=!UMX.subTabs.proxyMoreOpen;UMX.renderActiveTab()">${moreOpen ? "\u25be Hide More & Legacy Kernels" : `\u25b8 Show More & Legacy Kernels (${extraProxyMods.length})`}</button>
              </div>
              ${
                moreOpen
                  ? `<div class="stack-md">
                       ${
                         proxyEd !== "full"
                           ? `<div class="card-dashed row-between" style="flex-wrap:wrap;gap:8px">
                                <div class="small muted">Proxy Standard is active. You can inspect, pre-pull, or uninstall cached images below, or unlock <strong>Proxy Full Edition</strong> independently to deploy these cores.</div>
                                <button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsCore.setProxyEdition('full')">Unlock Proxy Full Edition</button>
                              </div>`
                           : ""
                       }
                       <div class="grid-3">${extraProxyMods.map((m) => renderKernelManagerCard(m, false)).join("")}</div>
                     </div>`
                  : ""
              }
            </div>
          </div>`;
      } else {
        subContentHTML = Core.renderProxyTLSSubTab
          ? Core.renderProxyTLSSubTab({
              builtinProxies,
              nodesByInst,
              certs: certs || [],
              webTemplates: webTemplates || [],
              webFiles: webFiles || [],
            })
          : `<div class="card small muted">Proxy TLS module loading...</div>`;
      }

      root.innerHTML = `
        <div class="stack-lg">
          <div class="card-dashed row-between" style="flex-wrap:wrap;gap:10px">
            <div>
              <div class="row" style="gap:8px;flex-wrap:wrap">
                <strong>02 Proxy Manager (Core Studio &amp; Dedicated Proxy Kernels)</strong>
                <span class="badge ${proxyEd === "full" ? "badge-solid" : "badge-outline"}">${proxyEd === "full" ? "Proxy Full Edition" : "Proxy Standard (5 Primary)"}</span>
                ${proxySup ? `<span class="badge badge-outline">Proxy Cache ${proxySup.total_cached_count || 0}/${proxySup.total_module_count || 0}</span>` : ""}
              </div>
              <div class="small muted" style="margin-top:4px">Split workspace for Active Instances &amp; Nodes, Proxy Configurator, Kernel Install/Uninstall Manager, and Proxy TLS &amp; Camouflage. Web stacks (${siteCount}) live in Tab 03; external containers (${externalCount}) live in Tab 05.</div>
            </div>
            <div class="row" style="flex-wrap:wrap">
              <button class="btn btn-sm" onclick="UMX.openIdentityDrawer('')">Users &amp; Identities (${(idents || []).length})</button>
              <button class="btn btn-sm" onclick="UMXViewsCore.openUnifiedCacheModal('proxy')">Unified Cache</button>
              <button class="btn btn-sm" onclick="UMX.switchTab('sites')">03 App &amp; Runtime (${siteCount})</button>
              <button class="btn btn-sm" onclick="UMX.switchTab('docker')">05 Docker &amp; Sandbox (${externalCount})</button>
            </div>
          </div>

          <div class="row-between" style="flex-wrap:wrap;gap:8px">
            <div class="seg-control">
              <button class="seg-btn ${activeSub === "nodes" ? "active" : ""}" onclick="UMX.subTabs.proxyTab='nodes';UMX.renderActiveTab()">Active Instances &amp; Nodes (${builtinProxies.length})</button>
              <button class="seg-btn ${activeSub === "builder" ? "active" : ""}" onclick="UMX.subTabs.proxyTab='builder';UMX.renderActiveTab()">Proxy Configurator</button>
              <button class="seg-btn ${activeSub === "kernels" ? "active" : ""}" onclick="UMX.subTabs.proxyTab='kernels';UMX.renderActiveTab()">Kernel Manager (${proxySup ? `${proxySup.total_cached_count || 0}/${proxySup.total_module_count || 13}` : "13"})</button>
              <button class="seg-btn ${activeSub === "tls" ? "active" : ""}" onclick="UMX.subTabs.proxyTab='tls';UMX.renderActiveTab()">Proxy TLS &amp; Camouflage</button>
            </div>
          </div>

          ${subContentHTML}
        </div>`;
    },

    async setProxyEdition(targetEd) {
      const toFull = targetEd === "full";
      const msg = toFull
        ? "Unlock Proxy Full Edition (independent from Tab 03 App & Runtime Edition)? Images remain lazy-pulled on demand."
        : "Switch back to Proxy Standard Edition (5 modern primary kernels only)? Existing running containers are not deleted.";
      if (!confirm(msg)) return;
      try {
        await UMX.api("POST", "/runtime/supplement/pull", {
          domain: "proxy",
          module_ids: [],
          upgrade_to_full: toFull,
          downgrade_to_standard: !toFull,
        });
        Core._proxyKernels = null;
        UMX.toast(toFull ? "Proxy Full Edition unlocked" : "Switched to Proxy Standard Edition");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Proxy edition update failed: " + err.message);
      }
    },

    async pullSingleProxySupplement(modID) {
      UMX.toast(`Pulling proxy kernel ${modID}...`);
      try {
        const rep = await UMX.api("POST", "/runtime/supplement/pull", {
          domain: "proxy",
          module_ids: [modID],
          upgrade_to_full: false,
        });
        if (Core.openSupplementPullResultModal) {
          Core.openSupplementPullResultModal(rep);
        }
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Pull failed: " + err.message);
      }
    },

    async openProxyTemplatesModal() {
      let templates = [];
      try {
        templates = await UMX.api("GET", "/templates");
      } catch (err) {
        UMX.toast("Failed to load quick templates: " + err.message);
        return;
      }

      const bodyHTML = `
        <div class="stack-md">
          <div class="card-dashed small">
            <strong>5 Minimal Single-Protocol Templates</strong> \u2014 Strictly VVR, VVT, Hysteria 2 (Standard 443), Hysteria 2 (UDP Port Hopping), and WireGuard. Re-deploying onto an occupied port opens an explicit Docker / Port overwrite prompt and never blindly deletes containers.
          </div>
          <div class="grid-2">
            ${(templates || [])
              .map(
                (bp, idx) => `<div class="card-strong stack-sm">
                  <div class="row-between">
                    <strong>${idx + 1}. ${UMX.esc(bp.name)}</strong>
                    <div class="row" style="gap:4px">
                      <span class="badge badge-solid">${UMX.esc(bp.id)}</span>
                      ${bp.creates_port_rules ? `<span class="badge badge-outline">Port Sync</span>` : ""}
                      ${bp.creates_hopping ? `<span class="badge badge-outline">NAT Hop</span>` : ""}
                    </div>
                  </div>
                  <div class="small muted">${UMX.esc(bp.summary)}</div>
                  <div class="stack-xs">
                    ${(bp.steps_summary || []).map((st, sIdx) => `<div class="mono small muted">${sIdx + 1}. ${UMX.esc(st)}</div>`).join("")}
                  </div>
                  <div class="row" style="margin-top:4px">
                    <button class="btn btn-primary btn-sm" onclick="UMXViewsCore.openDeployTemplateModal(${UMX.jsArg(bp.id)},${UMX.jsArg(bp.name)})">Configure &amp; Deploy</button>
                  </div>
                </div>`
              )
              .join("")}
          </div>
        </div>`;

      UMX.openModal(
        "Quick Proxy Templates (5 Single-Protocol)",
        "2nd-level modal \u00b7 Deployed nodes appear in Tab 02 with full identity and quota controls",
        bodyHTML,
        `<button class="btn" onclick="UMX.closeModal()">Close</button>
         <button class="btn btn-primary" onclick="UMXViewsCore.openCoreStudioModal()">Open Core Studio</button>`,
        true
      );
    },

    openDeployTemplateModal(id, name, draft) {
      const showSNI = id === "vvr" || id === "vvt" || id === "hy2" || id === "hy2-hop";
      const showUUID = id === "vvr" || id === "vvt";
      const showHy2 = id === "hy2" || id === "hy2-hop";
      const showHop = id === "hy2-hop";

      UMX.openModal(
        `Deploy Template: ${name}`,
        `Template ID: ${id}`,
        `<div class="stack-sm">
          ${id === "vvt" ? `<div class="alert-box">VVT (VLESS + Vision + TLS) works best with a real domain and an ACME certificate from Tab 04. It automatically wires standalone <code>umbramux-mid-nginx:80</code> fallback and coexists with VVR on port 443.</div>` : ""}
          <div class="grid-3">
            <label class="field"><span>Node Name (blank = auto)</span><input id="bp-name" value="${UMX.esc((draft && draft.node_name) || "")}" placeholder="e.g. ${UMX.esc(id)}-edge" /></label>
            <label class="field"><span>Server Domain or IP (blank = auto)</span><input id="bp-domain" value="${UMX.esc((draft && draft.domain) || "")}" placeholder="Auto-detect host IP" /></label>
            <label class="field"><span>External Port (blank = default)</span><input id="bp-port" type="number" value="${(draft && draft.port) || ""}" placeholder="${id === "wireguard-vpn" ? "51820" : "443"}" /></label>
          </div>
          ${showSNI ? `<label class="field"><span>Camouflage / TLS SNI Domain</span><input id="bp-sni" value="${UMX.esc(draft && draft.sni !== undefined ? draft.sni : id === "vvr" ? "www.microsoft.com" : "")}" placeholder="${id === "vvr" ? "www.microsoft.com" : "Uses domain above or defaults to www.bing.com"}" /></label>` : ""}
          ${showUUID ? `<label class="field"><span>Custom UUID (blank = auto)</span><input id="bp-uuid" value="${UMX.esc((draft && draft.custom_uuid) || "")}" placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx" /></label>` : ""}
          ${showHy2 ? `
            <div class="grid-2">
              <label class="field"><span>Hysteria 2 Password (blank = auto)</span><input id="bp-pass" value="${UMX.esc((draft && draft.custom_password) || "")}" /></label>
              <label class="field"><span>Salamander Obfs Password (optional)</span><input id="bp-obfs-pass" value="${UMX.esc((draft && draft.obfs_password) || "")}" placeholder="Auto-generated if blank" /></label>
            </div>
            <label class="check-row"><input type="checkbox" id="bp-obfs" ${draft && draft.enable_obfs ? "checked" : ""} /> Enable Hysteria 2 Salamander obfuscation (obfs)</label>` : ""}
          ${showHop ? `
            <div class="grid-2">
              <label class="field"><span>UDP Hop Start Port</span><input id="bp-hop-start" type="number" value="${(draft && draft.hop_start_port) || 20000}" /></label>
              <label class="field"><span>UDP Hop End Port</span><input id="bp-hop-end" type="number" value="${(draft && draft.hop_end_port) || 50000}" /></label>
            </div>` : ""}
          <label class="check-row"><input type="checkbox" id="bp-autostart" ${!draft || draft.auto_start !== false ? "checked" : ""} /> Start container and apply port / hopping rules immediately</label>
        </div>`,
        `<button class="btn" onclick="UMXViewsCore.openProxyTemplatesModal()">&larr; Back to 5 Templates</button>
         <button class="btn btn-primary" onclick="UMXViewsCore.submitDeployTemplate(${UMX.jsArg(id)},${UMX.jsArg(name)})">Check Conflicts &amp; Deploy</button>`,
        true
      );
    },

    async submitDeployTemplate(id, name, overridePayload) {
      const val = (elId) => {
        const el = document.getElementById(elId);
        return el ? el.value.trim() : "";
      };
      const payload = overridePayload || {
        recipe_id: id,
        node_name: val("bp-name"),
        domain: val("bp-domain"),
        port: parseInt(val("bp-port") || "0", 10) || 0,
        sni: val("bp-sni"),
        custom_uuid: val("bp-uuid"),
        custom_password: val("bp-pass"),
        enable_obfs: !!(document.getElementById("bp-obfs") && document.getElementById("bp-obfs").checked),
        obfs_password: val("bp-obfs-pass"),
        hop_start_port: parseInt(val("bp-hop-start") || "0", 10) || 0,
        hop_end_port: parseInt(val("bp-hop-end") || "0", 10) || 0,
        auto_start: !!(document.getElementById("bp-autostart") && document.getElementById("bp-autostart").checked),
      };

      if (!payload.overwrite_docker && !payload.overwrite_port) {
        try {
          const pre = await UMX.api("POST", "/templates/preflight", payload);
          if (pre && pre.has_conflicts) {
            Core.openConflictOverwriteModal(
              pre,
              (owDocker, owPort) => {
                Core.submitDeployTemplate(id, name, Object.assign({}, payload, { overwrite_docker: owDocker, overwrite_port: owPort }));
              },
              () => Core.openDeployTemplateModal(id, name || id, payload)
            );
            return;
          }
        } catch {}
      }

      try {
        const res = await UMX.api("POST", "/templates/deploy", payload);
        await Core.showDeployResultModal("Template Deployed: " + id, res);
        await UMX.renderActiveTab();
      } catch (err) {
        if (err.status === 409 && err.code === "DEPLOY_CONFLICT" && err.payload && err.payload.conflicts) {
          UMX.toast(err.message || "Conflicts detected; confirm overwrite options");
          Core.openConflictOverwriteModal(
            err.payload.conflicts,
            (owDocker, owPort) => {
              Core.submitDeployTemplate(id, name, Object.assign({}, payload, { overwrite_docker: owDocker, overwrite_port: owPort }));
            },
            () => Core.openDeployTemplateModal(id, name || id, payload)
          );
          return;
        }
        UMX.toast("Deploy failed: " + err.message);
      }
    },

    openConflictOverwriteModal(report, onConfirm, onBack) {
      Core._pendingConflictReport = report || {};
      Core._pendingConflictConfirm = onConfirm;
      Core._pendingConflictBack = onBack || null;

      const dList = (report && report.docker_conflicts) || [];
      const pList = (report && report.port_conflicts) || [];
      const mustOverwriteDocker = dList.some((x) => x.reason === "instance_name_exists");
      const mustOverwritePort = pList.some((x) => x.reason === "sni_domain_locked" || x.reason === "udp_port_rule_exists" || x.reason === "port_hopping_overlap" || x.reason === "tcp_port_policy_exists" || x.reason === "udp_port_policy_exists");

      const bodyHTML = `
        <div class="stack-md">
          <div class="conflict-box stack-xs">
            <strong>Port or Container Conflict Detected (${report.target_port || "\u2014"}/${UMX.esc((report.target_protocol || "").toUpperCase())}${report.target_sni ? " \u00b7 SNI: " + UMX.esc(report.target_sni) : ""})</strong>
            <div class="small muted">${UMX.esc(report.summary || "The target port or a matching container is already in use. Explicitly choose your overwrite policy or go back to change port/SNI.")}</div>
          </div>

          ${
            dList.length > 0
              ? `<div class="card stack-xs">
                   <div class="card-title" style="margin:0">Conflicting Docker Containers / Instances (${dList.length})</div>
                   ${dList
                     .map(
                       (d) => `<div class="row-between small">
                         <span><strong class="mono">${UMX.esc(d.instance_id)}</strong> <span class="badge badge-outline">${UMX.esc(d.module_id || "\u2014")}</span></span>
                         <span class="muted">${UMX.esc(d.detail)}</span>
                       </div>`
                     )
                     .join("")}
                 </div>`
              : ""
          }

          ${
            pList.length > 0
              ? `<div class="card stack-xs">
                   <div class="card-title" style="margin:0">Conflicting Port / SNI / Hopping Rules (${pList.length})</div>
                   ${pList
                     .map(
                       (p) => `<div class="row-between small">
                         <span class="mono"><strong>${p.port}/${UMX.esc(p.protocol)}</strong> ${p.rule_id ? `(${UMX.esc(p.rule_id)})` : ""}</span>
                         <span class="muted">${UMX.esc(p.detail)}</span>
                       </div>`
                     )
                     .join("")}
                 </div>`
              : ""
          }

          <div class="card-strong stack-sm">
            <div class="card-title" style="margin:0">Select Overwrite Actions</div>
            <label class="check-row">
              <input type="checkbox" id="cf-overwrite-docker" ${mustOverwriteDocker ? "checked" : ""} />
              <span><strong>Option 1: Overwrite &amp; remove conflicting Docker container/instance</strong> (leave unchecked to preserve existing containers and files on disk)</span>
            </label>
            <label class="check-row">
              <input type="checkbox" id="cf-overwrite-port" ${mustOverwritePort || pList.length > 0 ? "checked" : ""} />
              <span><strong>Option 2: Overwrite existing port/SNI/hopping rules (port ${report.target_port || 443})</strong> (select this alone to reassign the port while keeping old containers)</span>
            </label>
          </div>
        </div>`;

      UMX.openModal(
        "Conflict Confirmation & Dual Overwrite",
        "Umbramux never deletes containers or overwrites port 443 rules without explicit consent",
        bodyHTML,
        `<button class="btn" onclick="UMXViewsCore.cancelConflictOverwrite()">Back to Parameters</button>
         <button class="btn btn-primary" onclick="UMXViewsCore.confirmConflictOverwrite()">Confirm Overwrite &amp; Deploy</button>`,
        true
      );
    },

    cancelConflictOverwrite() {
      const back = Core._pendingConflictBack;
      Core._pendingConflictConfirm = null;
      Core._pendingConflictBack = null;
      if (typeof back === "function") back();
      else UMX.closeModal();
    },

    confirmConflictOverwrite() {
      const owDocker = !!(document.getElementById("cf-overwrite-docker") && document.getElementById("cf-overwrite-docker").checked);
      const owPort = !!(document.getElementById("cf-overwrite-port") && document.getElementById("cf-overwrite-port").checked);
      const rep = Core._pendingConflictReport || {};
      const mustDocker = (rep.docker_conflicts || []).some((x) => x.reason === "instance_name_exists");
      const mustPort = (rep.port_conflicts || []).some((x) => x.reason === "sni_domain_locked" || x.reason === "udp_port_rule_exists" || x.reason === "port_hopping_overlap" || x.reason === "tcp_port_policy_exists" || x.reason === "udp_port_policy_exists");
      if (!owDocker && !owPort) {
        UMX.toast("Select at least one overwrite option, or go back to change port/SNI");
        return;
      }
      if (mustDocker && !owDocker) {
        UMX.toast("Instance name already exists; enable Docker overwrite or rename the instance");
        return;
      }
      if (mustPort && !owPort) {
        UMX.toast("Port/SNI/hopping conflict exists; enable Port rule overwrite or change port/SNI");
        return;
      }
      const fn = Core._pendingConflictConfirm;
      Core._pendingConflictConfirm = null;
      Core._pendingConflictBack = null;
      if (typeof fn === "function") fn(owDocker, owPort);
    },

    async showDeployResultModal(title, res) {
      UMX.toast("Deployment complete");
      const stagesHTML = (res.stages || [])
        .map((s) => `<div class="mono small">[${UMX.esc(s.status)}] ${UMX.esc(s.stage)}: ${UMX.esc(s.message)}</div>`)
        .join("");
      let qrHTML = "";
      if ((res.nodes || []).length > 0) {
        const first = res.nodes[0];
        try {
          const qr = await UMX.api("GET", `/nodes/${encodeURIComponent(first.id)}/qr`);
          qrHTML = `<div class="stack-sm" style="align-items:center;margin-top:12px">
            <div class="qr-frame">${qr.svg}</div>
            <div class="code-box ltr-tech" dir="ltr" style="width:100%">${UMX.esc(qr.uri)}</div>
            <button class="btn btn-primary btn-sm" onclick="UMX.copyText(${UMX.jsArg(qr.uri)})">Copy Share URI</button>
          </div>`;
        } catch {}
      }
      UMX.openModal(
        title,
        `Created ${(res.instances || []).length} instance(s), ${(res.nodes || []).length} exportable node(s)`,
        `<div class="stack-sm">${stagesHTML}${qrHTML}</div>`,
        `<button class="btn btn-primary" onclick="UMX.closeModal()">Done</button>`
      );
    },

    async openNodeQR(id, tag) {
      try {
        const res = await UMX.api("GET", `/nodes/${encodeURIComponent(id)}/qr`);
        UMX.openQRModal(`Node Export: ${tag}`, res.uri, res.svg);
      } catch (err) {
        UMX.toast("Failed to generate QR: " + err.message);
      }
    },

    async deleteNode(id) {
      if (!confirm("Delete this node record?")) return;
      try {
        await UMX.api("DELETE", `/nodes/${encodeURIComponent(id)}`);
        UMX.toast("Node removed");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Delete failed: " + err.message);
      }
    },

    openLegacyModal() {
      UMX.openModal(
        "Legacy Protocol Converter & 3x-ui / v2 Migration",
        "Convert v2ray-v4 <-> xray <-> sing-box configs or import SQLite databases",
        `<div class="stack-md">
          <div class="card stack-sm">
            <div class="card-title">1. Import 3x-ui / x-ui SQLite Database</div>
            <div class="grid-2">
              <label class="field"><span>Host .db Path</span><input id="leg-db-path" value="/etc/x-ui/x-ui.db" /></label>
              <label class="field"><span>Default Server IP (optional)</span><input id="leg-db-addr" placeholder="Auto-filled if blank" /></label>
            </div>
            <button class="btn btn-primary btn-sm" onclick="UMXViewsCore.runSQLiteImport()">Parse &amp; Import Nodes</button>
          </div>
          <div class="card stack-sm">
            <div class="card-title">2. Cross-Kernel JSON Converter</div>
            <div class="grid-2">
              <label class="field"><span>Source Kernel</span><select id="leg-from"><option>v2ray-v4</option><option>xray</option><option>sing-box</option></select></label>
              <label class="field"><span>Target Kernel</span><select id="leg-to"><option>sing-box</option><option>xray</option><option>v2ray-v4</option></select></label>
            </div>
            <label class="field"><span>Paste Source JSON</span><textarea id="leg-json" rows="6" placeholder="{ ... }"></textarea></label>
            <button class="btn btn-sm" onclick="UMXViewsCore.runLegacyConvert()">Convert</button>
            <pre id="leg-out" class="code-box hidden"></pre>
          </div>
        </div>`,
        "",
        true
      );
    },

    async runSQLiteImport() {
      try {
        const res = await UMX.api("POST", "/legacy/import-sqlite", {
          db_path: document.getElementById("leg-db-path").value.trim(),
          default_address: document.getElementById("leg-db-addr").value.trim(),
          save_nodes: true,
        });
        UMX.toast(`Imported ${(res.nodes || []).length} node(s)`);
        UMX.closeModal();
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("SQLite import failed: " + err.message);
      }
    },

    async runLegacyConvert() {
      try {
        const res = await UMX.api("POST", "/legacy/convert", {
          from_core: document.getElementById("leg-from").value,
          to_core: document.getElementById("leg-to").value,
          config: document.getElementById("leg-json").value,
        });
        const pre = document.getElementById("leg-out");
        pre.textContent = res.converted_config || JSON.stringify(res, null, 2);
        pre.classList.remove("hidden");
      } catch (err) {
        UMX.toast("Convert failed: " + err.message);
      }
    },
  });
})();
