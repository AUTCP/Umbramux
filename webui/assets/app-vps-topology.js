(function () {
  "use strict";

  const UMX = (window.UMX = window.UMX || {});

  function parseTagList(raw) {
    return String(raw || "")
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
  }

  function renderLayerBlock(title, subtitle, nodes, activeID) {
    if (!nodes.length) return "";
    const cards = nodes
      .map((n) => {
        const isActive = n.id === activeID;
        const roleBadge = n.is_local
          ? `<span class="badge badge-solid">LOCAL</span>`
          : `<span class="badge badge-outline">${UMX.esc(String(n.role || "child").toUpperCase())}</span>`;
        const healthBadge = `<span class="badge ${n.healthy ? "badge-solid" : "badge-dashed"}">${n.healthy ? "ONLINE" : "OFFLINE"}</span>`;
        const tagsHTML = (n.tags || []).map((t) => `<span class="badge badge-outline">#${UMX.esc(t)}</span>`).join(" ");
        const policyLine = n.is_local || n.discovered
          ? ""
          : `<div class="small muted">Disclosure: <strong>${UMX.esc(n.disclosure_level || "none")}</strong> \u00b7 Reverse: <strong>${UMX.esc(n.reverse_control_scope || "none")}</strong></div>`;
        const switchBtn = n.switchable
          ? `<button type="button" class="btn btn-sm ${isActive ? "btn-primary" : ""}" onclick="UMX.jumpToTopologyNode(${UMX.jsArg(n.id)})">${isActive ? "Active Target" : "Switch Control"}</button>`
          : `<span class="small muted">Discovered (${UMX.esc(n.parent_id || "")})</span>`;
        const policyBtn = !n.is_local && !n.discovered
          ? `<button type="button" class="btn btn-sm" onclick="UMX.openPeerPolicyEditor(${UMX.jsArg(n.id)})">Policy</button>`
          : "";
        return `
          <div class="card stack-sm" style="min-width:220px;flex:1 1 240px;${isActive ? "border-width:2px" : ""}">
            <div class="row-between">
              <div>
                <strong>${UMX.esc(n.name || n.id)}</strong>
                <div class="mono small muted">${UMX.esc(n.id)}${n.region ? " \u00b7 " + UMX.esc(n.region) : ""}${n.latency_ms ? " \u00b7 " + n.latency_ms + "ms" : ""}</div>
              </div>
              <div class="row" style="gap:4px">${roleBadge}${healthBadge}</div>
            </div>
            ${tagsHTML ? `<div class="row" style="flex-wrap:wrap;gap:4px">${tagsHTML}</div>` : ""}
            ${policyLine}
            <div class="row-between" style="margin-top:4px;gap:6px">
              ${switchBtn}
              ${policyBtn}
            </div>
          </div>`;
      })
      .join("");
    return `
      <div class="card stack-sm">
        <div class="row-between">
          <div class="card-title" style="margin:0">${UMX.esc(title)}</div>
          <span class="small muted">${UMX.esc(subtitle)}</span>
        </div>
        <div class="row" style="flex-wrap:wrap;gap:10px;align-items:stretch">${cards}</div>
      </div>`;
  }

  Object.assign(UMX, {
    _vpsTab: "topology",
    _lastTopology: null,

    async openVPSManager(tab) {
      if (tab && ["topology", "servers", "sub", "ops"].includes(tab)) UMX._vpsTab = tab;
      const activeTab = ["topology", "servers", "sub", "ops"].includes(UMX._vpsTab) ? UMX._vpsTab : "topology";
      await UMX.loadServers();

      const tabsBar = `
        <div class="seg-control" style="flex-wrap:wrap">
          <button type="button" class="seg-btn ${activeTab === "topology" ? "active" : ""}" onclick="UMX.openVPSManager('topology')">Interactive Topology</button>
          <button type="button" class="seg-btn ${activeTab === "servers" ? "active" : ""}" onclick="UMX.openVPSManager('servers')">Servers &amp; Hierarchy</button>
          <button type="button" class="seg-btn ${activeTab === "sub" ? "active" : ""}" onclick="UMX.openVPSManager('sub')">Fleet Subscriptions</button>
          <button type="button" class="seg-btn ${activeTab === "ops" ? "active" : ""}" onclick="UMX.openVPSManager('ops')">Cert Push &amp; Batch Apply</button>
        </div>`;

      let bodyHTML = "";
      if (activeTab === "topology") {
        let topo = null;
        try {
          topo = await UMX.api("GET", "/servers/topology?discover=1", undefined, { localOnly: true });
        } catch {
          topo = { local_id: "local", local_peer_id: "local", nodes: [], edges: [], tags: [] };
        }
        UMX._lastTopology = topo;
        const nodes = Array.isArray(topo.nodes) ? topo.nodes : [];
        const l0 = nodes.filter((n) => n.layer === 0);
        const l1 = nodes.filter((n) => n.layer === 1);
        const l2 = nodes.filter((n) => n.layer === 2);
        const l3 = nodes.filter((n) => n.layer === 3);
        const arrow = `<div class="small muted mono" style="text-align:center">\u2195 vertical control link (master policy governs reverse access)</div>`;
        bodyHTML = `
          <div class="stack-sm">
            <div class="row-between small muted">
              <span>Click any node across layers to switch control target (child \u2192 master requires explicit master grant). Local Peer ID: <code class="ltr-tech">${UMX.esc(topo.local_peer_id || "local")}</code></span>
              <button type="button" class="btn btn-sm" onclick="UMX.openVPSManager('topology')">Refresh Graph</button>
            </div>
            ${l0.length ? renderLayerBlock("Layer 0 \u2014 Upstream Masters", "Click to jump upward when authorized", l0, UMX.activeServer) + arrow : ""}
            ${renderLayerBlock("Layer 1 \u2014 Local Control Node", "Current browser session host", l1, UMX.activeServer)}
            ${l2.length ? arrow + renderLayerBlock("Layer 2 \u2014 Managed Children & Peers", "Direct downstream nodes & tag groups", l2, UMX.activeServer) : `<div class="card-dashed small muted">No remote servers registered yet. Switch to <strong>Servers &amp; Hierarchy</strong> to add upstream masters or child nodes.</div>`}
            ${l3.length ? arrow + renderLayerBlock("Layer 3 \u2014 Discovered Sub-Nodes", "Reported by peers with full disclosure", l3, UMX.activeServer) : ""}
            <div id="vps-policy-editor-host"></div>
          </div>`;
      } else if (activeTab === "servers") {
        const rows = UMX.servers
          .map(
            (s) => `
            <tr>
              <td>
                <strong>${UMX.esc(s.name)}</strong>
                <div class="mono small muted">${UMX.esc(s.id)} ${s.is_local ? "[local]" : `[${UMX.esc(s.role || "child")}]`}</div>
                ${(s.tags || []).length ? `<div class="row" style="gap:4px;margin-top:2px">${s.tags.map((t) => `<span class="badge badge-outline">#${UMX.esc(t)}</span>`).join("")}</div>` : ""}
              </td>
              <td class="mono small">${UMX.esc(s.is_local ? "localhost (local daemon)" : s.api_url || s.host)}</td>
              <td class="small">
                ${s.is_local ? `<span class="muted">local</span>` : `<div>Disc: <strong>${UMX.esc(s.disclosure_level || "none")}</strong></div><div>Rev: <strong>${UMX.esc(s.reverse_control_scope || "none")}</strong></div>`}
              </td>
              <td>
                <span class="badge ${s.healthy ? "badge-solid" : "badge-dashed"}">${s.healthy ? "ONLINE" : "OFFLINE"}</span>
                ${s.latency_ms ? `<span class="mono small muted">${s.latency_ms}ms</span>` : ""}
                ${s.version ? `<span class="badge badge-outline">v${UMX.esc(s.version)}</span>` : ""}
              </td>
              <td class="right">
                <div class="row" style="justify-content:flex-end;flex-wrap:wrap;gap:4px">
                  <button class="btn btn-sm" onclick="UMX.pingServer(${UMX.jsArg(s.id)})">Ping</button>
                  <button class="btn btn-sm btn-primary" onclick="UMX.jumpToTopologyNode(${UMX.jsArg(s.id)})">Switch</button>
                  ${!s.is_local ? `<button class="btn btn-sm" onclick="UMX.editRemoteServer(${UMX.jsArg(s.id)})">Edit</button><button class="btn btn-sm btn-danger" onclick="UMX.deleteServer(${UMX.jsArg(s.id)})">Delete</button>` : ""}
                </div>
              </td>
            </tr>`
          )
          .join("");
        bodyHTML = `
          <div class="stack-md">
            <div class="table-wrap">
              <table>
                <thead><tr><th>Server &amp; Role</th><th>Remote API URL</th><th>Vertical Policy</th><th>Status</th><th class="right">Actions</th></tr></thead>
                <tbody>${rows}</tbody>
              </table>
            </div>
            <div class="card stack-sm">
              <div class="card-title" id="vps-form-title">Add Remote Umbramux Server</div>
              <input type="hidden" id="vps-edit-id" value="" />
              <div class="grid-3">
                <label class="field"><span>Display Name</span><input id="vps-add-name" placeholder="e.g. Edge-Node-02" /></label>
                <label class="field"><span>Hierarchy Role</span>
                  <select id="vps-add-role">
                    <option value="child">Child (Managed Node)</option>
                    <option value="master">Master (Upstream Controller)</option>
                    <option value="peer">Peer (Sibling Node)</option>
                  </select>
                </label>
                <label class="field"><span>Tags (comma-separated)</span><input id="vps-add-tags" class="ltr-tech" placeholder="e.g. prod, apac" /></label>
                <label class="field"><span>Remote Panel URL (omit /p-xxx)</span><input id="vps-add-url" class="ltr-tech" placeholder="https://198.51.100.10:56034" /></label>
                <label class="field"><span>Scoped or Root API Token</span><input id="vps-add-token" type="password" placeholder="umx_ro_* / umx_sp_* / RootKey" /></label>
                <label class="field"><span>Region Note (optional)</span><input id="vps-add-region" placeholder="e.g. Region-A" /></label>
                <label class="field"><span>Peer Caller ID (for reverse policy)</span><input id="vps-add-peerid" class="ltr-tech" placeholder="Optional remote node_id" /></label>
                <label class="field"><span>Disclosure to Peer</span>
                  <select id="vps-add-disclosure">
                    <option value="none">none (Hidden)</option>
                    <option value="summary">summary (Health &amp; Counts)</option>
                    <option value="full">full (Topology &amp; Instances)</option>
                  </select>
                </label>
                <label class="field"><span>Reverse Control Scope</span>
                  <select id="vps-add-reverse">
                    <option value="none">none (Blocked by Default)</option>
                    <option value="readonly">readonly (Telemetry Only)</option>
                    <option value="spec-only">spec-only (Managed Spec Only)</option>
                    <option value="full">full (Full Control)</option>
                  </select>
                </label>
              </div>
              <label class="check-row"><input type="checkbox" id="vps-add-insecure" checked /> Allow remote self-signed HTTPS certificate</label>
              <div class="row">
                <button class="btn btn-primary" onclick="UMX.saveRemoteServer()">Save &amp; Verify Connection</button>
                <button class="btn hidden" id="vps-cancel-edit" onclick="UMX.resetRemoteServerForm()">Cancel Edit</button>
              </div>
            </div>
          </div>`;
      } else if (activeTab === "sub") {
        const tagSet = new Set();
        UMX.servers.forEach((s) => (s.tags || []).forEach((t) => tagSet.add(t)));
        const tagBtns = Array.from(tagSet)
          .map((t) => `<button type="button" class="btn btn-sm" onclick="document.getElementById('fleet-sub-targets').value=${UMX.jsArg("tag:" + t)}">tag:${UMX.esc(t)}</button>`)
          .join("");
        bodyHTML = `
          <div class="card stack-sm">
            <div class="card-title">Consolidated Multi-VPS Node Subscription</div>
            <div class="small muted">Aggregate nodes from local + remote VPS hosts into one unified client subscription file.</div>
            <div class="grid-2">
              <label class="field"><span>Target Selector (all, tag:name, or comma IDs)</span><input id="fleet-sub-targets" class="ltr-tech" value="all" /></label>
              <label class="field"><span>Client Format</span>
                <select id="fleet-sub-format">
                  <option value="v2rayn">V2RayN / Base64</option>
                  <option value="clash">Clash / Mihomo YAML</option>
                  <option value="sing-box">Sing-box JSON</option>
                  <option value="shadowrocket">Shadowrocket</option>
                  <option value="raw">Raw URIs</option>
                </select>
              </label>
            </div>
            <div class="row" style="flex-wrap:wrap;gap:6px">
              <button type="button" class="btn btn-sm" onclick="document.getElementById('fleet-sub-targets').value='all'">all</button>
              <button type="button" class="btn btn-sm" onclick="document.getElementById('fleet-sub-targets').value='local'">local</button>
              ${tagBtns}
            </div>
            <div class="row">
              <button type="button" class="btn btn-primary btn-sm" onclick="UMX.fetchFleetSubscription()">Aggregate &amp; Preview</button>
              <button type="button" class="btn btn-sm" onclick="UMX.copyFleetSubscription()">Copy Output</button>
              <button type="button" class="btn btn-sm" onclick="UMX.downloadFleetSubscription()">Download File</button>
            </div>
            <div id="fleet-sub-meta" class="small muted"></div>
            <pre id="fleet-sub-out" class="code-box hidden" style="max-height:280px"></pre>
          </div>`;
      } else {
        let certs = [];
        try {
          const cRes = await UMX.api("GET", "/certs", undefined, { localOnly: true });
          certs = Array.isArray(cRes) ? cRes : [];
        } catch {}
        const certOpts = certs.map((c) => `<option value="${UMX.esc(c.domain)}">${UMX.esc(c.domain)} (${c.days_left || 0}d left)</option>`).join("") || `<option value="">No local certificates</option>`;
        bodyHTML = `
          <div class="stack-md">
            <div class="card stack-sm">
              <div class="card-title">Distribute Shared / Wildcard TLS Certificate</div>
              <div class="small muted">Push a local certificate + private key to target VPS hosts over HTTPS and trigger automatic remote TLS consumer reload.</div>
              <div class="grid-2">
                <label class="field"><span>Local Certificate</span><select id="fleet-cert-domain">${certOpts}</select></label>
                <label class="field"><span>Target Selector (all, tag:name, or comma IDs)</span><input id="fleet-cert-targets" class="ltr-tech" value="all" /></label>
              </div>
              <div class="row">
                <button type="button" class="btn btn-primary btn-sm" onclick="UMX.distributeFleetCert()">Push Certificate &amp; Reload Fleet</button>
              </div>
              <pre id="fleet-cert-out" class="code-box hidden" style="max-height:180px"></pre>
            </div>
            <div class="card stack-sm">
              <div class="card-title">Fleet Batch core/v1 Provisioning (Auto-Rollback on Partial Failure)</div>
              <div class="small muted">Runs preflight validation across all targets first, then snapshots and applies sequentially; any apply failure automatically rolls back earlier hosts.</div>
              <div class="grid-2">
                <label class="field"><span>Target Selector</span><input id="fleet-apply-targets" class="ltr-tech" value="all" /></label>
                <div class="row" style="align-items:flex-end;gap:6px">
                  <button type="button" class="btn btn-sm" onclick="UMX.loadLocalSpecIntoFleet()">Load Local core/v1</button>
                  <button type="button" class="btn btn-sm" onclick="UMX.runFleetBatchApply(true)">Fleet Dry-Run</button>
                  <button type="button" class="btn btn-primary btn-sm" onclick="UMX.runFleetBatchApply(false)">Apply Across Fleet</button>
                </div>
              </div>
              <textarea id="fleet-apply-spec" rows="7" placeholder="Click Load Local core/v1 or paste a core/v1 JSON spec..."></textarea>
              <pre id="fleet-apply-out" class="code-box hidden" style="max-height:220px"></pre>
            </div>
          </div>`;
      }

      UMX.openModal(
        "Multi-VPS Vertical Control & Fleet Topology",
        "Layered peer control, least-privilege reverse policies, unified subscriptions & certificate distribution",
        `<div class="stack-md">${tabsBar}${bodyHTML}</div>`,
        "",
        true
      );
    },

    async jumpToTopologyNode(id) {
      UMX.closeModal();
      await UMX.switchServer(id);
    },

    openPeerPolicyEditor(id) {
      const s = UMX.servers.find((x) => x.id === id);
      const host = document.getElementById("vps-policy-editor-host");
      if (!s || !host) return;
      host.innerHTML = `
        <div class="card stack-sm" style="border-style:dashed">
          <div class="row-between">
            <div class="card-title" style="margin:0">Edit Vertical Policy \u2014 ${UMX.esc(s.name)} (${UMX.esc(s.id)})</div>
            <button type="button" class="btn btn-sm" onclick="document.getElementById('vps-policy-editor-host').innerHTML=''">Close</button>
          </div>
          <div class="grid-4">
            <label class="field"><span>Role</span>
              <select id="pol-role">
                <option value="child" ${s.role === "child" || !s.role ? "selected" : ""}>child</option>
                <option value="master" ${s.role === "master" ? "selected" : ""}>master</option>
                <option value="peer" ${s.role === "peer" ? "selected" : ""}>peer</option>
              </select>
            </label>
            <label class="field"><span>Disclosure Level</span>
              <select id="pol-disc">
                <option value="none" ${(s.disclosure_level || "none") === "none" ? "selected" : ""}>none</option>
                <option value="summary" ${s.disclosure_level === "summary" ? "selected" : ""}>summary</option>
                <option value="full" ${s.disclosure_level === "full" ? "selected" : ""}>full</option>
              </select>
            </label>
            <label class="field"><span>Reverse Control Scope</span>
              <select id="pol-rev">
                <option value="none" ${(s.reverse_control_scope || "none") === "none" ? "selected" : ""}>none (blocked)</option>
                <option value="readonly" ${s.reverse_control_scope === "readonly" ? "selected" : ""}>readonly</option>
                <option value="spec-only" ${s.reverse_control_scope === "spec-only" ? "selected" : ""}>spec-only</option>
                <option value="full" ${s.reverse_control_scope === "full" ? "selected" : ""}>full</option>
              </select>
            </label>
            <label class="field"><span>Tags</span><input id="pol-tags" class="ltr-tech" value="${UMX.esc((s.tags || []).join(", "))}" /></label>
          </div>
          <div class="row-end">
            <button type="button" class="btn btn-primary btn-sm" onclick="UMX.savePeerPolicy(${UMX.jsArg(s.id)})">Save Policy</button>
          </div>
        </div>`;
    },

    async savePeerPolicy(id) {
      const payload = {
        role: document.getElementById("pol-role")?.value || "child",
        disclosure_level: document.getElementById("pol-disc")?.value || "none",
        reverse_control_scope: document.getElementById("pol-rev")?.value || "none",
        tags: parseTagList(document.getElementById("pol-tags")?.value || ""),
        has_tags: true,
      };
      try {
        await UMX.api("PUT", `/servers/${encodeURIComponent(id)}/policy`, payload, { localOnly: true });
        UMX.toast("Peer policy updated");
        await UMX.openVPSManager("topology");
      } catch (err) {
        UMX.toast("Policy update failed: " + err.message);
      }
    },

    resetRemoteServerForm() {
      const set = (id, v) => { const el = document.getElementById(id); if (el) el.value = v; };
      set("vps-edit-id", "");
      const titleEl = document.getElementById("vps-form-title");
      if (titleEl) titleEl.textContent = "Add Remote Umbramux Server";
      set("vps-add-name", "");
      set("vps-add-role", "child");
      set("vps-add-tags", "");
      set("vps-add-region", "");
      set("vps-add-url", "");
      set("vps-add-token", "");
      set("vps-add-peerid", "");
      set("vps-add-disclosure", "none");
      set("vps-add-reverse", "none");
      const insEl = document.getElementById("vps-add-insecure");
      if (insEl) insEl.checked = true;
      const cancelBtn = document.getElementById("vps-cancel-edit");
      if (cancelBtn) cancelBtn.classList.add("hidden");
    },

    editRemoteServer(id) {
      const s = UMX.servers.find((x) => x.id === id);
      if (!s) return;
      const set = (elId, v) => { const el = document.getElementById(elId); if (el) el.value = v; };
      set("vps-edit-id", s.id);
      const titleEl = document.getElementById("vps-form-title");
      if (titleEl) titleEl.textContent = "Edit Remote Server: " + s.name + " (" + s.id + ")";
      set("vps-add-name", s.name || "");
      set("vps-add-role", s.role || "child");
      set("vps-add-tags", (s.tags || []).join(", "));
      set("vps-add-region", s.region || "");
      set("vps-add-url", s.api_url || "");
      set("vps-add-token", "");
      set("vps-add-peerid", s.peer_id || "");
      set("vps-add-disclosure", s.disclosure_level || "none");
      set("vps-add-reverse", s.reverse_control_scope || "none");
      const insEl = document.getElementById("vps-add-insecure");
      if (insEl) insEl.checked = !!s.insecure_skip_verify;
      const cancelBtn = document.getElementById("vps-cancel-edit");
      if (cancelBtn) cancelBtn.classList.remove("hidden");
    },

    async saveRemoteServer() {
      const id = (document.getElementById("vps-edit-id")?.value || "").trim();
      const name = (document.getElementById("vps-add-name")?.value || "").trim();
      const role = document.getElementById("vps-add-role")?.value || "child";
      const tags = parseTagList(document.getElementById("vps-add-tags")?.value || "");
      const region = (document.getElementById("vps-add-region")?.value || "").trim();
      const api_url = (document.getElementById("vps-add-url")?.value || "").trim();
      const api_token = (document.getElementById("vps-add-token")?.value || "").trim();
      const peer_id = (document.getElementById("vps-add-peerid")?.value || "").trim();
      const disclosure_level = document.getElementById("vps-add-disclosure")?.value || "none";
      const reverse_control_scope = document.getElementById("vps-add-reverse")?.value || "none";
      const insecure_skip_verify = !!document.getElementById("vps-add-insecure")?.checked;
      if (!name || !api_url || (!id && !api_token)) {
        UMX.toast("Please enter server name, remote URL, and API token.");
        return;
      }
      try {
        const payload = { name, role, tags, region, api_url, peer_id, disclosure_level, reverse_control_scope, insecure_skip_verify };
        if (id) payload.id = id;
        if (api_token) payload.api_token = api_token;
        const saved = await UMX.api("POST", "/servers", payload, { localOnly: true });
        const ping = await UMX.api("POST", `/servers/${encodeURIComponent(saved.id)}/ping`, undefined, { localOnly: true });
        UMX.toast(ping.healthy ? `Saved and verified (${ping.latency_ms}ms \u00b7 v${ping.version || "?"})` : `Saved, but verification reported: ${ping.error || "unreachable"}`);
        await UMX.openVPSManager("servers");
      } catch (err) {
        UMX.toast("Save failed: " + err.message);
      }
    },

    async pingServer(id) {
      try {
        const res = await UMX.api("POST", `/servers/${encodeURIComponent(id)}/ping`, undefined, { localOnly: true });
        UMX.toast(res.healthy ? `Connection & token verified (${res.latency_ms}ms \u00b7 v${res.version || "?"})` : `Ping issue: ${res.error || "unreachable"}`);
        await UMX.openVPSManager(UMX._vpsTab || "servers");
      } catch (err) {
        UMX.toast("Ping failed: " + err.message);
      }
    },

    async deleteServer(id) {
      if (!confirm("Delete this remote server registration?")) return;
      try {
        await UMX.api("DELETE", `/servers/${encodeURIComponent(id)}`, undefined, { localOnly: true });
        const wasActive = UMX.activeServer === id;
        if (wasActive) {
          UMX.activeServer = "local";
          localStorage.setItem("umx_active_server", "local");
        }
        UMX.toast("Server removed");
        await UMX.openVPSManager("servers");
        if (wasActive) await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Delete failed: " + err.message);
      }
    },

    async fetchFleetSubscription() {
      const targets = (document.getElementById("fleet-sub-targets")?.value || "all").trim();
      const fmt = document.getElementById("fleet-sub-format")?.value || "v2rayn";
      try {
        const res = await UMX.api("GET", `/fleet/sub/${encodeURIComponent(fmt)}?json=1&targets=${encodeURIComponent(targets)}`, undefined, { localOnly: true });
        UMX._lastFleetSub = res;
        const meta = document.getElementById("fleet-sub-meta");
        const out = document.getElementById("fleet-sub-out");
        const errCount = Object.keys(res.errors || {}).length;
        if (meta) meta.textContent = `Aggregated ${res.total_nodes || 0} node(s) across ${(res.targets || []).length} host(s)${errCount ? ` (${errCount} unreachable)` : ""}.`;
        if (out) {
          out.textContent = String(res.body || "");
          out.classList.remove("hidden");
        }
      } catch (err) {
        UMX.toast("Subscription aggregation failed: " + err.message);
      }
    },

    copyFleetSubscription() {
      const body = UMX._lastFleetSub && UMX._lastFleetSub.body;
      if (!body) { UMX.toast("Run Aggregate & Preview first."); return; }
      UMX.copyText(body, "Consolidated fleet subscription copied");
    },

    downloadFleetSubscription() {
      const sub = UMX._lastFleetSub;
      if (!sub || !sub.body) { UMX.toast("Run Aggregate & Preview first."); return; }
      const ext = sub.format === "clash" ? "yaml" : sub.format === "sing-box" ? "json" : "txt";
      const blob = new Blob([sub.body], { type: sub.content_type || "text/plain" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `umbramux-fleet-${sub.format}.${ext}`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    },

    async distributeFleetCert() {
      const domain = document.getElementById("fleet-cert-domain")?.value || "";
      const targets = (document.getElementById("fleet-cert-targets")?.value || "all").trim();
      if (!domain) { UMX.toast("Select a local certificate first."); return; }
      const out = document.getElementById("fleet-cert-out");
      try {
        const res = await UMX.api("POST", "/fleet/certs/distribute", { domain, targets }, { localOnly: true });
        if (out) { out.textContent = JSON.stringify(res, null, 2); out.classList.remove("hidden"); }
        UMX.toast(`Distributed ${domain}: ${res.pushed_count || 0} pushed, ${res.failed_count || 0} failed`);
      } catch (err) {
        if (out) { out.textContent = err.message; out.classList.remove("hidden"); }
        UMX.toast("Cert distribution failed: " + err.message);
      }
    },

    async loadLocalSpecIntoFleet() {
      try {
        const doc = await UMX.api("GET", "/spec/export", undefined, { localOnly: true });
        const el = document.getElementById("fleet-apply-spec");
        if (el) el.value = JSON.stringify(doc, null, 2);
      } catch (err) {
        UMX.toast("Export failed: " + err.message);
      }
    },

    async runFleetBatchApply(dryRun) {
      const targets = (document.getElementById("fleet-apply-targets")?.value || "all").trim();
      const raw = (document.getElementById("fleet-apply-spec")?.value || "").trim();
      if (!raw) { UMX.toast("Load or paste a core/v1 JSON spec first."); return; }
      let doc;
      try { doc = JSON.parse(raw); } catch (err) { UMX.toast("Invalid JSON: " + err.message); return; }
      if (!dryRun && !confirm(`Apply core/v1 spec across targets "${targets}"? Earlier hosts auto-rollback if any host fails.`)) return;
      const out = document.getElementById("fleet-apply-out");
      try {
        const res = await UMX.api("POST", "/fleet/batch-apply", { targets, document: doc, dry_run: !!dryRun, strict: true, rollback_on_error: true }, { localOnly: true });
        if (out) { out.textContent = JSON.stringify(res, null, 2); out.classList.remove("hidden"); }
        UMX.toast(dryRun ? "Fleet dry-run passed across all targets" : "Fleet apply succeeded");
      } catch (err) {
        if (out) { out.textContent = err.message; out.classList.remove("hidden"); }
        UMX.toast("Fleet apply halted: " + err.message);
      }
    },
  });
})();
