(function () {
  "use strict";

  const Ops = (window.UMXViewsOps = window.UMXViewsOps || {});
  Object.assign(Ops, {
    openEditRuleModal(port, proto, ruleId) {
      const pol = (Ops._policies || []).find((p) => p.port === port && p.protocol === proto);
      const rules = (pol && pol.rules) || [];
      const idx = rules.findIndex((r) => r.id === ruleId);
      const r = idx >= 0 ? rules[idx] : null;
      if (!r) {
        UMX.toast("Route rule not found");
        return;
      }
      const targetOpts = (Ops._targets || [])
        .map((t) => {
          const val = `${t.instance_id}:${t.internal_port}`;
          const sel = r.target === val || r.target === t.instance_id ? "selected" : "";
          return `<option value="${UMX.esc(val)}" ${sel}>${UMX.esc(t.instance_id)} (${UMX.esc(t.address)} \u00b7 ${UMX.esc(t.ui_schema)})</option>`;
        })
        .join("");
      const curDom = r.sni || r.http_host || "";
      UMX.openModal(
        `Edit Route Rule: ${r.name || r.id}`,
        `${port}/${proto.toUpperCase()} \u00b7 Rule ID: ${r.id} (1-to-1 domain exclusivity enforced)`,
        `<div class="stack-sm">
          <div class="row-between">
            <label class="check-row"><input type="checkbox" id="er-enabled" ${r.enabled ? "checked" : ""} /> Enable rule</label>
            <div class="row">
              <button type="button" class="btn btn-sm" ${idx <= 0 ? "disabled" : ""} onclick="UMXViewsOps.moveRule(${port},${UMX.jsArg(proto)},${idx},-1);UMX.closeModal()">&uarr; Higher Priority</button>
              <button type="button" class="btn btn-sm" ${idx >= rules.length - 1 ? "disabled" : ""} onclick="UMXViewsOps.moveRule(${port},${UMX.jsArg(proto)},${idx},1);UMX.closeModal()">&darr; Lower Priority</button>
            </div>
          </div>
          <div class="grid-2">
            <label class="field"><span>Rule Name</span><input id="er-name" value="${UMX.esc(r.name || "")}" /></label>
            <label class="field"><span>Priority (lower matches first)</span><input id="er-prio" type="number" value="${r.priority || (idx + 1) * 10}" /></label>
            <label class="field"><span>Match Domain / SNI (*.single / **.multi)</span><input id="er-sni" value="${UMX.esc(curDom)}" /></label>
            <label class="field"><span>HTTP Path Prefix (optional)</span><input id="er-path" value="${UMX.esc(r.http_path || "")}" /></label>
          </div>
          <label class="field"><span>Target Type</span>
            <select id="er-ttype">
              <option value="instance" ${r.target_type === "instance" ? "selected" : ""}>instance \u2014 L4 raw SNI passthrough (proxy kernel)</option>
              <option value="mid_nginx" ${r.target_type === "mid_nginx" ? "selected" : ""}>mid_nginx \u2014 Standalone Mid-Nginx multi-domain site</option>
              <option value="https_proxy" ${r.target_type === "https_proxy" ? "selected" : ""}>https_proxy \u2014 443 L7 HTTPS reverse proxy</option>
              <option value="panel_backend" ${r.target_type === "panel_backend" ? "selected" : ""}>panel_backend \u2014 Forward to Umbramux Web panel</option>
              <option value="internal_http" ${r.target_type === "internal_http" ? "selected" : ""}>internal_http \u2014 Forward to internal HTTP service</option>
              <option value="external_site" ${r.target_type === "external_site" ? "selected" : ""}>external_site \u2014 Forward to external site</option>
              <option value="unix_socket" ${r.target_type === "unix_socket" ? "selected" : ""}>unix_socket \u2014 Forward to Unix .sock</option>
              <option value="drop" ${r.target_type === "drop" ? "selected" : ""}>drop \u2014 Silent drop</option>
            </select>
          </label>
          <div class="grid-2">
            <label class="field"><span>Pick umbramux-net Container</span>
              <select onchange="if(this.value) document.getElementById('er-target').value=this.value">
                <option value="">\u2014 Manual input or pick \u2014</option>
                ${targetOpts}
              </select>
            </label>
            <label class="field"><span>Target Address (e.g. vvr-xray-xx or my-app:8080)</span><input id="er-target" value="${UMX.esc(r.target || "")}" /></label>
          </div>
          <label class="field"><span>TLS Cert Domain (blank = match SNI)</span><input id="er-cert" value="${UMX.esc(r.cert_domain || "")}" /></label>
          <div class="grid-3">
            <label class="field"><span>ALPN Hint (optional, e.g. h2,http/1.1)</span><input id="er-alpn" value="${UMX.esc(r.alpn || "")}" placeholder="Any" /></label>
            <label class="field"><span>Allow Source CIDRs (comma-separated)</span><input id="er-allow-cidrs" value="${UMX.esc((r.source_cidrs || []).join(", "))}" placeholder="Any" /></label>
            <label class="field"><span>Deny Source CIDRs (comma-separated)</span><input id="er-deny-cidrs" value="${UMX.esc((r.deny_cidrs || []).join(", "))}" placeholder="None" /></label>
          </div>
        </div>`,
        `<button class="btn btn-danger" onclick="UMX.closeModal();UMXViewsOps.deleteRule(${port},${UMX.jsArg(proto)},${UMX.jsArg(r.id)})">Unlock &amp; Delete</button>
         <button class="btn" onclick="UMX.closeModal()">Cancel</button>
         <button class="btn btn-primary" onclick="UMXViewsOps.submitEditRule(${port},${UMX.jsArg(proto)},${UMX.jsArg(r.id)})">Save Changes</button>`,
        true
      );
    },

    async submitEditRule(port, proto, ruleId) {
      const sni = document.getElementById("er-sni").value.trim();
      const splitCSV = (id) => {
        const el = document.getElementById(id);
        const raw = el ? el.value.trim() : "";
        return raw ? raw.split(/[,\s]+/).map((x) => x.trim()).filter(Boolean) : [];
      };
      try {
        await UMX.api("PUT", `/ports/${port}/${encodeURIComponent(proto)}/rules/${encodeURIComponent(ruleId)}`, {
          id: ruleId,
          name: document.getElementById("er-name").value.trim() || sni || ruleId,
          enabled: !!document.getElementById("er-enabled").checked,
          priority: parseInt(document.getElementById("er-prio").value || "20", 10) || 20,
          sni,
          alpn: (document.getElementById("er-alpn") && document.getElementById("er-alpn").value.trim()) || "",
          http_host: sni,
          http_path: document.getElementById("er-path").value.trim(),
          cert_domain: document.getElementById("er-cert").value.trim(),
          target_type: document.getElementById("er-ttype").value,
          target: document.getElementById("er-target").value.trim(),
          source_cidrs: splitCSV("er-allow-cidrs"),
          deny_cidrs: splitCSV("er-deny-cidrs"),
        });
        UMX.closeModal();
        UMX.toast("Updated route rule and synced outer router");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Update rule failed: " + err.message);
      }
    },

    openDirectOwnerDrawer(port, proto, branchIdx) {
      const b = (Ops._portDetail && Ops._portDetail.branches && Ops._portDetail.branches[branchIdx]) || null;
      if (!b) return;
      if (b.kind === "panel") {
        UMX.openModal(
          `Panel Dedicated Port: ${port}/${proto.toUpperCase()}`,
          "Umbramux Web UI & Control API listener",
          `<div class="stack-sm">
            <div class="card small">This port serves the Umbramux control deck and API directly. To change port mode, 443 sync, or stealth paths, go to Tab 06 Settings.</div>
          </div>`,
          `<button class="btn" onclick="UMX.closeModal()">Close</button>
           <button class="btn btn-primary" onclick="UMX.closeModal();UMX.switchTab('settings')">Open Tab 06 Settings</button>`
        );
        return;
      }
      const instID = (b.target || "").split(":")[0];
      UMX.openModal(
        `Direct-Bound Container: ${instID}`,
        `${port}/${proto.toUpperCase()} is currently in direct passthrough mode`,
        `<div class="stack-sm">
          <div class="card small">
            <div><strong>Container Instance:</strong> <span class="mono">${UMX.esc(b.target_label)}</span> (state: <span class="mono">${UMX.esc(b.backend_status)}</span>)</div>
            <div style="margin-top:4px"><strong>Match:</strong> <span class="mono">${UMX.esc(b.match_label)}</span></div>
            <div style="margin-top:6px" class="muted">To co-host another proxy or website on ${port}/${UMX.esc(String(proto || "").toUpperCase())}, click "Promote to SNI Mux" below. Umbramux moves this container to internal loopback and adds its SNI rule without touching the kernel config.</div>
          </div>
        </div>`,
        `<button class="btn" onclick="UMX.closeModal();UMX.openEscapeDrawer(${UMX.jsArg(instID)},'logs')">Logs</button>
         <button class="btn" onclick="UMX.closeModal();UMX.openEscapeDrawer(${UMX.jsArg(instID)},'files')">Escape Hatch</button>
         <button class="btn btn-primary" onclick="UMX.closeModal();UMXViewsOps.promotePort(${port},${UMX.jsArg(proto)})">Promote to SNI Mux</button>`
      );
    },

    openBranchTLSDrawer(port, proto, branchIdx) {
      const b = (Ops._portDetail && Ops._portDetail.branches && Ops._portDetail.branches[branchIdx]) || null;
      if (!b) return;
      const dom = b.cert_domain || b.sni || "";
      let descHTML = "";
      if (b.tls_stage === "reality_passthrough") {
        descHTML = `<div class="card small"><strong>REALITY L4 Raw Passthrough (No X.509 Cert Required)</strong><div class="muted" style="margin-top:4px">The outer router peeks ClientHello SNI (<span class="mono">${UMX.esc(b.sni || "\u2014")}</span>) and forwards raw TCP bytes to the proxy kernel without terminating TLS.</div></div>`;
      } else if (b.tls_stage === "ca_cert" || b.tls_stage === "self_signed") {
        descHTML = `<div class="card stack-xs small">
          <div class="row-between"><strong>Bound Certificate: ${UMX.esc(b.cert_domain || dom)}</strong><span class="badge ${b.tls_stage === "ca_cert" ? "badge-solid" : "badge-dashed"}">${UMX.esc(b.cert_provider || b.tls_stage)}</span></div>
          <div class="mono muted">Days left: ${b.cert_days_left || 0} \u00b7 Status: ${UMX.esc(b.tls_label)}</div>
          ${b.tls_stage === "self_signed" ? `<div class="alert-box">Currently self-signed. For public websites or VVT nodes, upgrade to an ACME CA certificate.</div>` : ""}
        </div>`;
      } else {
        descHTML = `<div class="card stack-xs small">
          <strong>${UMX.esc(b.tls_label)}</strong>
          <div class="muted">${dom ? `No matching certificate found in the cert store for <span class="mono">${UMX.esc(dom)}</span>.` : "This branch does not terminate TLS independently."}</div>
        </div>`;
      }
      UMX.openModal(
        `TLS & Certificate Node \u2014 ${port}/${proto.toUpperCase()}`,
        b.match_label,
        `<div class="stack-sm">${descHTML}</div>`,
        `<button class="btn" onclick="UMX.closeModal();UMX.subTabs.ports='tls';UMX.renderActiveTab()">Open TLS Manager</button>
         ${b.tls_stage !== "reality_passthrough" ? `<button class="btn" onclick="UMX.closeModal();UMXViewsOps.openCertUploadModal()">Upload Custom Cert</button><button class="btn btn-primary" onclick="UMX.closeModal();UMXViewsOps.openACMEModal(${UMX.jsArg(dom)})">Issue ACME Cert</button>` : `<button class="btn btn-primary" onclick="UMX.closeModal()">OK</button>`}`
      );
    },

    openBranchTargetDrawer(port, proto, branchIdx) {
      const b = (Ops._portDetail && Ops._portDetail.branches && Ops._portDetail.branches[branchIdx]) || null;
      if (!b) return;
      const instID = (b.target || "").split(":")[0].replace(/^umbramux-/, "");
      const isContainer = b.target_type === "instance" && instID && b.backend_status !== "missing";
      const isMid = b.target_category === "mid_nginx" || b.target_type === "mid_nginx" || b.target_type === "https_proxy";
      let foot = `<button class="btn" onclick="UMX.closeModal()">Close</button>`;
      if (isContainer) {
        foot = `
          <button class="btn" onclick="UMX.closeModal();UMX.runInstanceAction(${UMX.jsArg(instID)},'reload')">Reload</button>
          <button class="btn" onclick="UMX.closeModal();UMX.openEscapeDrawer(${UMX.jsArg(instID)},'logs')">Live Logs</button>
          <button class="btn" onclick="UMX.closeModal();UMX.openEscapeDrawer(${UMX.jsArg(instID)},'files')">Escape Hatch</button>
          ${b.kind === "rule" ? `<button class="btn btn-primary" onclick="UMX.closeModal();UMXViewsOps.openEditRuleModal(${port},${UMX.jsArg(proto)},${UMX.jsArg(b.id)})">Edit Rule</button>` : ""}`;
      } else if (isMid) {
        foot = `
          <button class="btn" onclick="UMX.closeModal();UMXViewsOps.previewMidNginx()">Preview mid-nginx.conf</button>
          <button class="btn" onclick="UMX.closeModal();UMX.subTabs.ports='midnginx';UMX.renderActiveTab()">Manage Mid-Nginx</button>
          ${b.kind === "rule" ? `<button class="btn btn-primary" onclick="UMX.closeModal();UMXViewsOps.openEditRuleModal(${port},${UMX.jsArg(proto)},${UMX.jsArg(b.id)})">Edit Rule</button>` : ""}`;
      } else if (b.kind === "rule") {
        foot = `
          <button class="btn" onclick="UMX.closeModal()">Close</button>
          <button class="btn btn-primary" onclick="UMX.closeModal();UMXViewsOps.openEditRuleModal(${port},${UMX.jsArg(proto)},${UMX.jsArg(b.id)})">Edit Target</button>`;
      }
      UMX.openModal(
        `Backend Target: ${b.target_label}`,
        `Type: ${b.target_type} \u00b7 State: ${b.backend_status}`,
        `<div class="card stack-xs small">
          <div><strong>Target Address:</strong> <span class="mono">${UMX.esc(b.target || "\u2014")}</span></div>
          ${b.mid_target ? `<div><strong>Mid-Nginx Upstream:</strong> <span class="mono">${UMX.esc(b.mid_target)}</span></div>` : ""}
          ${b.fallback_target ? `<div><strong>Kernel Fallback:</strong> <span class="mono">${UMX.esc(b.fallback_target)}</span></div>` : ""}
          <div><strong>Matched By:</strong> <span class="mono">${UMX.esc(b.match_label)}</span></div>
        </div>`,
        foot
      );
    },

    openPortHoppingQuickDrawer(port, proto) {
      const hops = (Ops._portDetail && Ops._portDetail.hopping_rules) || [];
      UMX.openModal(
        `Kernel NAT Port Hopping \u2014 ${port}/${proto.toUpperCase()}`,
        "DNAT port range redirect into this target port (ideal for Hysteria 2)",
        `<div class="stack-sm">
          ${
            hops.length === 0
              ? `<div class="card small muted">No hopping rules targeting this port yet.</div>`
              : hops
                  .map(
                    (h) => `<div class="card row-between small">
                      <div>
                        <strong>${UMX.esc(h.name)}</strong>
                        <span class="mono">${h.start_port}-${h.end_port} \u2192 ${h.target_port}/${UMX.esc(h.protocol)}</span>
                        <span class="badge ${h.applied ? "badge-solid" : "badge-outline"}">${h.applied ? UMX.esc(h.backend || "applied") : "pending"}</span>
                      </div>
                      <button class="btn btn-sm btn-danger" onclick="UMX.closeModal();UMXViewsOps.deleteHopping(${UMX.jsArg(h.id)})">Delete</button>
                    </div>`
                  )
                  .join("")
          }
          <div class="card stack-xs">
            <div class="card-title" style="margin:0">Quick Add Hop Range to ${port}/${UMX.esc(String(proto || "").toUpperCase())}</div>
            <div class="grid-3">
              <label class="field"><span>Rule Name</span><input id="qhop-name" value="hop-${port}" /></label>
              <label class="field"><span>Start Port</span><input id="qhop-start" type="number" value="20000" /></label>
              <label class="field"><span>End Port</span><input id="qhop-end" type="number" value="50000" /></label>
            </div>
          </div>
        </div>`,
        `<button class="btn" onclick="UMX.closeModal();UMXViewsOps.applyHopping()">Apply Kernel NAT</button>
         <button class="btn btn-primary" onclick="UMXViewsOps.submitQuickHopping(${port},${UMX.jsArg(proto)})">Add &amp; Apply</button>`
      );
    },

    async submitQuickHopping(targetPort, proto) {
      let inferredInstID = "";
      if (Ops._portDetail && Ops._portDetail.branches) {
        const b = Ops._portDetail.branches.find((x) => x.enabled && x.target_type === "instance" && x.target);
        if (b) inferredInstID = String(b.target).split(":")[0].replace(/^umbramux-/, "");
      }
      try {
        await UMX.api("POST", "/ports/hopping", {
          name: document.getElementById("qhop-name").value.trim() || `hop-${targetPort}`,
          enabled: true,
          protocol: proto || "udp",
          start_port: parseInt(document.getElementById("qhop-start").value, 10),
          end_port: parseInt(document.getElementById("qhop-end").value, 10),
          target_port: targetPort,
          instance_id: inferredInstID,
        });
        await UMX.api("POST", "/ports/hopping/apply").catch(() => null);
        UMX.closeModal();
        UMX.toast("Port-hopping rule added");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Failed to add hopping rule: " + err.message);
      }
    },

    renderCertCenterSection(certs, resolveInputId, resolveOutId, title, desc, noticeText) {
      return `
        <div class="stack-md">
          <div class="card-dashed row-between">
            <div>
              <strong>${UMX.esc(title)} (${(certs || []).length})</strong>
              <div class="small muted">${UMX.esc(desc)}</div>
            </div>
            <div class="row">
              <button class="btn btn-primary btn-sm" onclick="UMXViewsOps.openACMEModal()">+ Issue ACME Cert</button>
              <button class="btn btn-sm" onclick="UMXViewsOps.openCertUploadModal()">+ Upload Custom / IP Cert</button>
              <button class="btn btn-sm" onclick="UMXViewsOps.renewCerts()">Check Renewals</button>
            </div>
          </div>
          ${noticeText ? `<div class="alert-box">${noticeText}</div>` : ""}
          <div class="card stack-sm">
            <div class="row">
              <input id="${UMX.esc(resolveInputId)}" class="btn ltr-tech" style="text-align:start;flex:1" placeholder="Test multi-domain / wildcard cert resolution (e.g. api.v2.example.com)" />
              <button class="btn btn-sm btn-primary" onclick="UMXViewsOps.testCertResolve(${UMX.jsArg(resolveInputId)},${UMX.jsArg(resolveOutId)})">Resolve Cert</button>
            </div>
            <pre id="${UMX.esc(resolveOutId)}" class="code-box hidden"></pre>
          </div>
          <div class="table-wrap">
            <table>
              <thead><tr><th>Domain / SAN / Wildcard</th><th>Provider</th><th>Bound Targets</th><th>Days Left</th><th>Expires</th><th class="right">Actions</th></tr></thead>
              <tbody>
                ${(certs || [])
                  .map(
                    (c) => `<tr>
                      <td class="mono">
                        <strong>${UMX.esc(c.domain)}</strong>
                        ${c.is_wildcard ? `<span class="badge badge-solid">WILDCARD</span>` : ""}
                        ${(c.sans || []).length > 1 ? `<div class="small muted">SAN: ${UMX.esc(c.sans.join(", "))}</div>` : ""}
                      </td>
                      <td><span class="badge ${c.provider === "self-signed" ? "badge-dashed" : "badge-solid"}">${UMX.esc(c.provider)}</span></td>
                      <td class="mono small">${(c.bound_to || []).length > 0 ? c.bound_to.map((b) => `<span class="badge badge-outline">${UMX.esc(b)}</span>`).join(" ") : `<span class="muted">Unbound</span>`}</td>
                      <td class="mono">${c.days_left}d</td>
                      <td class="small muted">${UMX.fmtTime(c.not_after).split(" ")[0]}</td>
                      <td class="right"><button class="btn btn-sm btn-danger" onclick="UMXViewsOps.deleteCert(${UMX.jsArg(c.id)})">Delete</button></td>
                    </tr>`
                  )
                  .join("") || `<tr><td colspan="6" class="muted">No TLS certificates registered yet</td></tr>`}
              </tbody>
            </table>
          </div>
        </div>`;
    },

    openPortModeModal(port, proto, curMode, curDef) {
      const existing = (Ops._policies || []).find((p) => p.port === port && p.protocol === proto) || {};
      const curBypass = existing.bypass_instance || "";
      const curDefTarget = existing.default_target || "";
      const curProbe = existing.probe_monitoring !== false;
      Ops._editingPortPrevSnippet = existing.custom_snippet || "";
      const normMode = curMode === "bypass" ? "direct" : curMode === "custom_config" ? "raw" : curMode === "full_takeover" || curMode === "scoped_domain" ? "mux" : (curMode || "direct");
      const targetOpts = (Ops._targets || [])
        .map((t) => `<option value="${UMX.esc(t.instance_id)}" ${curBypass === t.instance_id ? "selected" : ""}>${UMX.esc(t.instance_id)} (${UMX.esc(t.ui_schema)})</option>`)
        .join("");
      const defTargetPickOpts = (Ops._targets || [])
        .map((t) => `<option value="${UMX.esc(t.instance_id)}" ${curDefTarget === t.instance_id ? "selected" : ""}>${UMX.esc(t.instance_id)} (${UMX.esc(t.address)})</option>`)
        .join("");
      UMX.openModal(
        `Port Policy: ${port}/${proto.toUpperCase()}`,
        "3 physical modes: direct passthrough / mux SNI routing / raw expert config",
        `<div class="stack-sm">
          <div class="grid-2">
            <label class="field"><span>Port</span><input id="pm-port" type="number" value="${port}" /></label>
            <label class="field"><span>Protocol</span><select id="pm-proto"><option value="tcp" ${proto === "tcp" ? "selected" : ""}>TCP</option><option value="udp" ${proto === "udp" ? "selected" : ""}>UDP</option></select></label>
          </div>
          <label class="field"><span>Port Mode</span>
            <select id="pm-mode" onchange="UMXViewsOps.syncPortModeFields()">
              <option value="direct" ${normMode === "direct" ? "selected" : ""}>Mode 1: direct \u2014 Single container binds host port directly</option>
              <option value="mux" ${normMode === "mux" ? "selected" : ""}>Mode 2: mux \u2014 1-to-1 domain SNI/Host router + independent fallback</option>
              <option value="raw" ${normMode === "raw" ? "selected" : ""}>Mode 3: raw \u2014 Custom expert Nginx snippet</option>
            </select>
          </label>
          <div id="pm-bypass-wrap">
            <label class="field"><span>Direct Target Instance (Mode 1 only)</span>
              <select id="pm-bypass">
                <option value="">(None / self-bound by container)</option>
                ${targetOpts}
              </select>
            </label>
          </div>
          <div id="pm-fallback-wrap" class="stack-sm">
            <div class="grid-2">
              <label class="field"><span>Unmatched Fallback (mux / raw)</span>
                <select id="pm-def" onchange="UMXViewsOps.syncPortModeFields()">
                  <option value="default_backend" ${curDef === "default_backend" ? "selected" : ""}>Default backend passthrough (default_backend)</option>
                  <option value="mid_nginx" ${curDef === "mid_nginx" || curDef === "camouflage_static" || !curDef ? "selected" : ""}>Mid-Nginx camouflage site (mid_nginx)</option>
                  <option value="external_site" ${curDef === "external_site" ? "selected" : ""}>External site fallback (external_site)</option>
                  <option value="internal_http" ${curDef === "internal_http" ? "selected" : ""}>Internal HTTP fallback (internal_http)</option>
                  <option value="panel_backend" ${curDef === "panel_backend" ? "selected" : ""}>Local panel fallback (panel_backend)</option>
                  <option value="unix_socket" ${curDef === "unix_socket" ? "selected" : ""}>Unix socket fallback (unix_socket)</option>
                  <option value="drop" ${curDef === "drop" ? "selected" : ""}>Silent drop (drop)</option>
                </select>
              </label>
              <div id="pm-def-target-wrap">
                <label class="field"><span>Fallback Target (instance ID / host:port / sock)</span>
                  <input id="pm-def-target" value="${UMX.esc(curDefTarget)}" placeholder="e.g. vvr-xray-xxxx or example.com:443" />
                </label>
              </div>
            </div>
            <div id="pm-def-pick-wrap">
              <label class="field"><span>Quick Pick Instance for Fallback</span>
                <select onchange="if(this.value) document.getElementById('pm-def-target').value=this.value">
                  <option value="">\u2014 Manual input or pick \u2014</option>
                  ${defTargetPickOpts}
                </select>
              </label>
            </div>
          </div>
          <div id="pm-snippet-wrap">
            <label class="field"><span>Expert Nginx Snippet (Mode 3 raw only)</span><textarea id="pm-snippet" rows="4" placeholder="e.g. proxy_timeout 60s;">${UMX.esc(existing.custom_snippet || "")}</textarea></label>
          </div>
          <label class="check-row"><input type="checkbox" id="pm-probe" ${curProbe ? "checked" : ""} /> Enable active probe traffic monitoring log</label>
        </div>`,
        `<button class="btn" onclick="UMX.closeModal()">Cancel</button>
         <button class="btn btn-primary" onclick="UMXViewsOps.submitPortMode()">Save Port Policy</button>`
      );
      Ops.syncPortModeFields();
    },

    syncPortModeFields() {
      const modeEl = document.getElementById("pm-mode");
      if (!modeEl) return;
      const mode = modeEl.value;
      const defEl = document.getElementById("pm-def");
      const defAct = defEl ? defEl.value : "";
      const needsTarget = defAct === "default_backend" || defAct === "external_site" || defAct === "internal_http" || defAct === "unix_socket";
      const toggle = (id, show) => {
        const el = document.getElementById(id);
        if (el) el.classList.toggle("hidden", !show);
      };
      toggle("pm-bypass-wrap", mode === "direct");
      toggle("pm-fallback-wrap", mode !== "direct");
      toggle("pm-def-target-wrap", mode !== "direct" && needsTarget);
      toggle("pm-def-pick-wrap", mode !== "direct" && (defAct === "default_backend" || defAct === "internal_http"));
      toggle("pm-snippet-wrap", mode === "raw");
    },

    async submitPortMode() {
      const port = parseInt(document.getElementById("pm-port").value, 10);
      const protocol = document.getElementById("pm-proto").value;
      const mode = document.getElementById("pm-mode").value;
      const defAction = document.getElementById("pm-def").value;
      const defTarget = document.getElementById("pm-def-target").value.trim();
      const snippet = (document.getElementById("pm-snippet") && document.getElementById("pm-snippet").value) || "";
      if (mode !== "direct" && ["default_backend", "external_site", "internal_http", "unix_socket"].includes(defAction) && !defTarget) {
        UMX.toast("Selected fallback mode requires a target address or instance ID");
        return;
      }
      try {
        await UMX.api("PUT", "/ports/policy", {
          port,
          protocol,
          mode,
          bypass_instance: mode === "direct" ? document.getElementById("pm-bypass").value.trim() : "",
          default_action: mode === "direct" ? "" : defAction,
          default_target: mode === "direct" ? "" : defTarget,
          probe_monitoring: document.getElementById("pm-probe").checked,
        });
        if (mode === "raw") {
          await UMX.api("PUT", `/ports/${port}/${encodeURIComponent(protocol)}/snippet`, { snippet });
        } else if (Ops._editingPortPrevSnippet) {
          await UMX.api("PUT", `/ports/${port}/${encodeURIComponent(protocol)}/snippet`, { snippet: "" });
        }
        UMX.closeModal();
        UMX.toast('Port policy saved; click "Apply & Hot Reload" to activate');
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Update failed: " + err.message);
      }
    },

    openAddRuleModal(port, proto, presetTarget) {
      const targetOpts = (Ops._targets || [])
        .map((t) => {
          const val = `${t.instance_id}:${t.internal_port}`;
          const sel = presetTarget === val || presetTarget === t.instance_id ? "selected" : "";
          return `<option value="${UMX.esc(val)}" ${sel}>${UMX.esc(t.instance_id)} (${UMX.esc(t.address)} \u00b7 ${UMX.esc(t.ui_schema)})</option>`;
        })
        .join("");
      UMX.openModal(
        `Add Route Rule \u2014 ${port}/${proto.toUpperCase()}`,
        "Supports L4 SNI passthrough (instance), standalone Mid-Nginx sites, and wildcards (*.single / **.multi)",
        `<div class="stack-sm">
          <div class="grid-2">
            <label class="field"><span>Rule Name</span><input id="pr-name" placeholder="e.g. my-blog-https" /></label>
            <label class="field"><span>Priority (lower matches first)</span><input id="pr-prio" type="number" value="20" /></label>
            <label class="field"><span>Match Domain / SNI (*.single / **.multi)</span><input id="pr-sni" placeholder="e.g. blog.example.com or *.example.com" /></label>
            <label class="field"><span>HTTP Path Prefix (optional)</span><input id="pr-path" placeholder="e.g. / or /ws" /></label>
          </div>
          <label class="field"><span>Target Type</span>
            <select id="pr-ttype">
              <option value="instance" selected>instance \u2014 L4 raw SNI passthrough (Xray REALITY / VVT / Sing-box)</option>
              <option value="mid_nginx">mid_nginx \u2014 Standalone Mid-Nginx multi-domain HTTPS site</option>
              <option value="https_proxy">https_proxy \u2014 443 L7 HTTPS reverse proxy (expert Nginx mode)</option>
              <option value="panel_backend">panel_backend \u2014 Umbramux Web panel</option>
              <option value="internal_http">internal_http \u2014 Internal HTTP service</option>
              <option value="external_site">external_site \u2014 External site</option>
              <option value="unix_socket">unix_socket \u2014 Unix .sock</option>
              <option value="drop">drop \u2014 Silent drop</option>
            </select>
          </label>
          <div class="grid-2">
            <label class="field"><span>Pick umbramux-net Container</span>
              <select id="pr-target-pick" onchange="if(this.value) document.getElementById('pr-target').value=this.value">
                <option value="">\u2014 Manual input or pick \u2014</option>
                ${targetOpts}
              </select>
            </label>
            <label class="field"><span>Target Address (e.g. my-app:8080)</span><input id="pr-target" value="${UMX.esc(presetTarget || "")}" /></label>
          </div>
          <label class="field"><span>TLS Cert Domain (blank = match SNI)</span><input id="pr-cert" placeholder="Auto-match SNI certificate if blank" /></label>
        </div>`,
        `<button class="btn" onclick="UMX.closeModal()">Cancel</button>
         <button class="btn btn-primary" onclick="UMXViewsOps.submitAddRule(${port},${UMX.jsArg(proto)})">Add Rule</button>`,
        true
      );
    },

    async submitAddRule(port, proto) {
      const sni = document.getElementById("pr-sni").value.trim();
      try {
        await UMX.api("POST", `/ports/${port}/${proto}/rules`, {
          name: document.getElementById("pr-name").value.trim() || sni || "rule",
          enabled: true,
          priority: parseInt(document.getElementById("pr-prio").value || "20", 10) || 20,
          sni,
          http_host: sni,
          http_path: document.getElementById("pr-path").value.trim(),
          cert_domain: document.getElementById("pr-cert").value.trim(),
          target_type: document.getElementById("pr-ttype").value,
          target: document.getElementById("pr-target").value.trim(),
        });
        UMX.closeModal();
        UMX.toast("Ordered route rule added");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Add rule failed: " + err.message);
      }
    },

    async moveRule(port, proto, idx, dir) {
      const pol = (Ops._policies || []).find((p) => p.port === port && p.protocol === proto);
      if (!pol || !pol.rules) return;
      const ids = pol.rules.map((r) => r.id);
      const swap = idx + dir;
      if (swap < 0 || swap >= ids.length) return;
      [ids[idx], ids[swap]] = [ids[swap], ids[idx]];
      try {
        await UMX.api("PUT", `/ports/${port}/${proto}/rules/reorder`, { rule_ids: ids });
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Reorder failed: " + err.message);
      }
    },

    async deleteRule(port, proto, rid) {
      try {
        await UMX.api("DELETE", `/ports/${port}/${proto}/rules/${encodeURIComponent(rid)}`);
        UMX.toast("Rule deleted");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Delete failed: " + err.message);
      }
    },

    async deletePort(port, proto) {
      if (!confirm(`Delete policy for ${port}/${proto}?`)) return;
      try {
        await UMX.api("DELETE", `/ports/${port}/${proto}`);
        if (Ops._selectedPort && Ops._selectedPort.port === port && Ops._selectedPort.protocol === proto) {
          Ops._selectedPort = null;
        }
        UMX.toast("Port policy deleted");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Delete failed: " + err.message);
      }
    },

    async previewNginx() {
      try {
        const res = await UMX.api("GET", "/ports/preview");
        UMX.openModal("Compiled nginx.conf Preview", `Bindings: ${(res.bindings || []).map((b) => `${b.host_port}/${b.protocol}`).join(", ") || "none"}`, `<pre class="code-box">${UMX.esc(res.config)}</pre>`, "", true);
      } catch (err) {
        UMX.toast("Preview failed: " + err.message);
      }
    },

    async applyPortMgr() {
      const arb = confirm("If host port conflicts exist, auto-arbitrate (remove conflicting host port mappings to internal loopback without modifying kernel configs)?");
      try {
        const res = await UMX.api("POST", "/ports/apply", { auto_arbitrate: arb, reload: true });
        UMX.toast(`Applied! Engine=${res.engine || "host-go-l4"}, managed ${(res.managed_ports || []).length} port(s)`);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Apply failed: " + err.message);
      }
    },

    async promotePort(port, proto) {
      if (!confirm(`Promote ${port}/${proto.toUpperCase()} to host Go SNI multiplexing? Existing proxies are moved to internal loopback with SNI rules added, without touching kernel configs.`)) return;
      try {
        await UMX.api("POST", "/ports/promote", { port, protocol: proto, reload: true });
        UMX.toast(`Promoted ${port}/${proto.toUpperCase()} to SNI mux`);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Promote failed: " + err.message);
      }
    },

    async openMidRouteModal(presetTarget) {
      if (!Ops._targets || Ops._targets.length === 0) {
        try {
          Ops._targets = (await UMX.api("GET", "/docker/targets")) || [];
        } catch {}
      }
      const targetOpts = (Ops._targets || [])
        .map((t) => {
          const val = `${t.instance_id}:${t.internal_port}`;
          const sel = presetTarget === val || presetTarget === t.instance_id ? "selected" : "";
          return `<option value="${UMX.esc(val)}" ${sel}>${UMX.esc(t.instance_id)} (${UMX.esc(t.address)})</option>`;
        })
        .join("");
      UMX.openModal(
        "Add Mid-Nginx Multi-Domain HTTPS Site",
        "Automatically registers a 1-to-1 domain lock on outer 443/tcp pointing to mid-nginx, isolated from proxy nodes",
        `<div class="stack-sm">
          <div class="grid-2">
            <label class="field"><span>Domain (443 SNI Lock)</span><input id="mr-dom" placeholder="e.g. app.example.com" /></label>
            <label class="field"><span>HTTP Path Prefix</span><input id="mr-path" value="/" /></label>
          </div>
          <label class="field"><span>Target Type</span>
            <select id="mr-ttype">
              <option value="instance" ${presetTarget ? "selected" : ""}>instance \u2014 Local Docker container (umbramux-net)</option>
              <option value="external_site">external_site \u2014 Reverse proxy external HTTPS site</option>
              <option value="internal_http">internal_http \u2014 Internal HTTP upstream</option>
              <option value="webroot">webroot \u2014 Static HTML webroot (/srv/webroot)</option>
              <option value="panel_backend">panel_backend \u2014 Umbramux Web panel</option>
            </select>
          </label>
          <div class="grid-2">
            <label class="field"><span>Pick Internal Container</span>
              <select onchange="if(this.value) document.getElementById('mr-target').value=this.value">
                <option value="">\u2014 Manual input or pick \u2014</option>
                ${targetOpts}
              </select>
            </label>
            <label class="field"><span>Target Address (e.g. my-app:8080 or https://example.org)</span><input id="mr-target" value="${UMX.esc(presetTarget || "")}" /></label>
          </div>
          <label class="field"><span>TLS Cert Domain (blank = same as domain above)</span><input id="mr-cert" placeholder="Auto-match TLS Cert Manager" /></label>
          <label class="check-row"><input type="checkbox" id="mr-ws" checked /> Enable WebSocket / gRPC Upgrade headers</label>
        </div>`,
        `<button class="btn" onclick="UMX.closeModal()">Cancel</button>
         <button class="btn btn-primary" onclick="UMXViewsOps.submitMidRoute()">Lock Domain &amp; Apply</button>`,
        true
      );
    },

    async submitMidRoute() {
      try {
        await UMX.api("POST", "/mid-nginx/routes", {
          domain: document.getElementById("mr-dom").value.trim(),
          http_path: document.getElementById("mr-path").value.trim() || "/",
          target_type: document.getElementById("mr-ttype").value,
          target: document.getElementById("mr-target").value.trim(),
          cert_domain: document.getElementById("mr-cert").value.trim(),
          enable_ws: document.getElementById("mr-ws").checked,
          enabled: true,
          bind_outer_443: true,
          apply_now: true,
        });
        UMX.closeModal();
        UMX.toast("Mid-Nginx site created and bound to 443 SNI lock");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Create failed: " + err.message);
      }
    },

    async deleteMidRoute(id) {
      if (!confirm("Delete this Mid-Nginx site and release its 443 domain lock?")) return;
      try {
        await UMX.api("DELETE", `/mid-nginx/routes/${encodeURIComponent(id)}`);
        UMX.toast("Mid-Nginx site removed");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Delete failed: " + err.message);
      }
    },

    async applyMidNginx() {
      try {
        const res = await UMX.api("POST", "/mid-nginx/apply", { reload: true });
        UMX.toast(`mid-nginx applied (nginx -t=${res.validation && res.validation.valid})`);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Apply failed: " + err.message);
      }
    },

    async previewMidNginx() {
      try {
        const res = await UMX.api("GET", "/mid-nginx/preview");
        UMX.openModal("mid-nginx.conf Preview", "Internal L7 multi-domain HTTPS & VVT :80 fallback", `<pre class="code-box">${UMX.esc(res.config)}</pre>`, "", true);
      } catch (err) {
        UMX.toast("Preview failed: " + err.message);
      }
    },

    async saveGatewayConfig() {
      try {
        await UMX.api("PUT", "/ports/gateway", {
          mode: document.getElementById("gw-mode").value,
          global_stream_snippet: document.getElementById("gw-stream").value,
          global_http_snippet: document.getElementById("gw-http").value,
          raw_config: document.getElementById("gw-raw").value,
        });
        UMX.toast("Expert gateway settings saved");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Save failed: " + err.message);
      }
    },

    async addHopping() {
      try {
        await UMX.api("POST", "/ports/hopping", {
          name: document.getElementById("hop-name").value.trim(),
          enabled: true,
          protocol: document.getElementById("hop-proto").value,
          start_port: parseInt(document.getElementById("hop-start").value, 10),
          end_port: parseInt(document.getElementById("hop-end").value, 10),
          target_port: parseInt(document.getElementById("hop-target").value, 10),
          interface: document.getElementById("hop-iface").value.trim(),
        });
        UMX.toast("Hopping rule added");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Add failed: " + err.message);
      }
    },

    async deleteHopping(id) {
      try {
        await UMX.api("DELETE", `/ports/hopping/${encodeURIComponent(id)}?sync=true`);
        UMX.toast("Hopping rule deleted");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Delete failed: " + err.message);
      }
    },

    async applyHopping() {
      try {
        const res = await UMX.api("POST", "/ports/hopping/apply");
        UMX.toast(`Applied ${res.applied_rules} rule(s) (backend: ${res.backend})`);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Apply failed: " + err.message);
      }
    },

    async applyWebTemplate(tid) {
      const title = prompt("Enter camouflage page title (blank = default):", "") || "";
      try {
        await UMX.api("POST", "/webroot/apply-template", { template_id: tid, site_title: title });
        UMX.toast("Applied static camouflage template: " + tid);
      } catch (err) {
        UMX.toast("Apply failed: " + err.message);
      }
    },

  });
})();
