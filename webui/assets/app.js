(function () {
  "use strict";

  const UMX = (window.UMX = window.UMX || {});
  Object.assign(UMX, {
    async openIdentityDrawer(instanceID, page, search, status) {
      const targetInst = instanceID || "";
      const curPage = Math.max(1, Number(page) || 1);
      const curSearch = search !== undefined ? String(search) : "";
      const curStatus = status || "all";
      UMX._idDrawer = { instanceID: targetInst, page: curPage, search: curSearch, status: curStatus };

      let pageData = null;
      try {
        const qs = new URLSearchParams();
        if (targetInst) qs.set("instance_id", targetInst);
        qs.set("page", String(curPage));
        qs.set("page_size", "25");
        if (curSearch) qs.set("search", curSearch);
        if (curStatus && curStatus !== "all") qs.set("status", curStatus);
        pageData = await UMX.api("GET", `/identities/query?${qs.toString()}`);
      } catch (err) {
        UMX.toast("Failed to load identities: " + err.message);
        return;
      }

      const idents = (pageData && Array.isArray(pageData.items)) ? pageData.items : [];
      UMX._idLastItems = idents;
      const total = (pageData && pageData.total) || 0;
      const totalPages = (pageData && pageData.total_pages) || 1;
      const maxRev = (pageData && pageData.max_revision) || 0;

      const rows =
        idents.length === 0
          ? `<tr><td colspan="6" class="muted">No matching client identities. Create one below or adjust search/status filters.</td></tr>`
          : idents
              .map((it) => {
                const used = (it.up_bytes || 0) + (it.down_bytes || 0);
                const pct = it.quota_bytes > 0 ? Math.min(100, Math.round((used / it.quota_bytes) * 100)) : 0;
                const statusBadge = !it.enabled
                  ? `<span class="badge badge-dashed">${it.over_quota ? "Over Quota" : it.expired ? "Expired" : "Disabled"}</span>`
                  : it.over_quota
                  ? `<span class="badge badge-dashed">Quota Alert</span>`
                  : `<span class="badge badge-solid">Active</span>`;
                const tagHTML = (it.tags || []).map((t) => `<span class="badge badge-outline">${UMX.esc(t)}</span>`).join(" ");
                const bindCount = (it.protocol_bindings || []).length;
                return `
                  <tr>
                    <td>
                      <strong>${UMX.esc(it.name)}</strong> ${tagHTML}
                      <div class="mono small muted">${UMX.esc(it.email)}${it.external_id ? ` \u00b7 ext:${UMX.esc(it.external_id)}` : ""}</div>
                      <div class="mono small muted">${UMX.esc(it.instance_id)} \u00b7 ${UMX.esc(it.protocol)} \u00b7 ${UMX.esc((it.credential || "").slice(0, 14))}\u2026${bindCount ? ` (+${bindCount} bindings)` : ""}</div>
                    </td>
                    <td>${statusBadge}</td>
                    <td style="min-width:170px">
                      <div class="mono small">\u2191 ${UMX.fmtBytes(it.up_bytes)} / \u2193 ${UMX.fmtBytes(it.down_bytes)}</div>
                      <div class="bar-track" style="margin:4px 0"><div class="bar-fill" style="width:${pct}%"></div></div>
                      <div class="small muted">${it.quota_gb > 0 ? `Quota ${it.quota_gb} GB (${pct}%)` : "Unlimited"}</div>
                    </td>
                    <td class="mono small">Day ${it.reset_day || 1} monthly<div class="muted">${it.expiry_at ? "Exp " + UMX.fmtTime(it.expiry_at).split(" ")[0] : "No expiry"}</div></td>
                    <td class="small muted">${(it.history || []).length} archived<div class="mono">rev ${it.revision || 0}</div></td>
                    <td class="right">
                      <div class="row" style="justify-content:flex-end;flex-wrap:wrap;gap:4px">
                        <button class="btn btn-sm btn-primary" onclick="UMX.openIdentityQR(${UMX.jsArg(it.id)},${UMX.jsArg(it.name)})">QR / URI</button>
                        <button class="btn btn-sm" onclick="UMX.openEditIdentityModal(${UMX.jsArg(targetInst)},${UMX.jsArg(it.id)})">Edit</button>
                        <button class="btn btn-sm" onclick="UMX.toggleIdentity(${UMX.jsArg(targetInst)},${UMX.jsArg(it.id)},${!it.enabled})">${it.enabled ? "Disable" : "Enable"}</button>
                        <button class="btn btn-sm" onclick="UMX.resetIdentityTraffic(${UMX.jsArg(targetInst)},${UMX.jsArg(it.id)})">Reset</button>
                        <button class="btn btn-sm btn-danger" onclick="UMX.deleteIdentity(${UMX.jsArg(targetInst)},${UMX.jsArg(it.id)})">Delete</button>
                      </div>
                    </td>
                  </tr>`;
              })
              .join("");

      const filterBar = `
        <div class="row-between" style="flex-wrap:wrap;gap:8px">
          <div class="row" style="flex-wrap:wrap;gap:6px">
            <input id="id-search-input" class="btn ltr-tech" style="text-align:start;min-width:190px" value="${UMX.esc(curSearch)}" placeholder="Search name, email, ext ID, tag..." onkeydown="if(event.key==='Enter'){UMX.searchIdentityDrawer();}" />
            <button type="button" class="btn btn-sm" onclick="UMX.searchIdentityDrawer()">Search</button>
            <div class="seg-control">
              ${["all", "active", "over_quota", "expired", "disabled"].map((stKey) => {
                const labels = { all: "All", active: "Active", over_quota: "Over Quota", expired: "Expired", disabled: "Disabled" };
                return `<button type="button" class="seg-btn ${curStatus === stKey ? "active" : ""}" onclick="UMX.openIdentityDrawer(${UMX.jsArg(targetInst)},1,${UMX.jsArg(curSearch)},${UMX.jsArg(stKey)})">${labels[stKey]}</button>`;
              }).join("")}
            </div>
          </div>
          <div class="row" style="gap:6px">
            <span class="badge badge-outline mono">${total} total \u00b7 rev ${maxRev}</span>
            <button type="button" class="btn btn-sm" onclick="UMX.pollIdentitiesNow(${UMX.jsArg(targetInst)})">Poll Usage Now</button>
          </div>
        </div>`;

      const pagerHTML = totalPages > 1
        ? `<div class="row-between small">
             <span class="muted">Page ${curPage} of ${totalPages} (${total} identities)</span>
             <div class="row" style="gap:6px">
               <button type="button" class="btn btn-sm" ${curPage <= 1 ? "disabled" : ""} onclick="UMX.openIdentityDrawer(${UMX.jsArg(targetInst)},${curPage - 1},${UMX.jsArg(curSearch)},${UMX.jsArg(curStatus)})">&larr; Prev</button>
               <button type="button" class="btn btn-sm" ${curPage >= totalPages ? "disabled" : ""} onclick="UMX.openIdentityDrawer(${UMX.jsArg(targetInst)},${curPage + 1},${UMX.jsArg(curSearch)},${UMX.jsArg(curStatus)})">Next &rarr;</button>
             </div>
           </div>`
        : "";

      const createFormHTML = targetInst
        ? `<div class="card stack-sm">
            <div class="card-title">Create Client Identity</div>
            <div class="grid-4">
              <label class="field"><span>Name</span><input id="id-name" placeholder="e.g. alice / mobile" /></label>
              <label class="field"><span>Monthly Quota (GB, 0 = unlimited)</span><input id="id-quota" type="number" step="0.5" min="0" value="100" /></label>
              <label class="field"><span>Monthly Reset Day (1-28)</span><input id="id-reset-day" type="number" min="1" max="28" value="1" /></label>
              <label class="field"><span>Over-Quota Policy</span>
                <select id="id-exceed">
                  <option value="disable">Disable automatically (disable)</option>
                  <option value="alert">Flag alert only (alert)</option>
                </select>
              </label>
              <label class="field"><span>Custom UUID / Password (blank = auto)</span><input id="id-cred" placeholder="Auto-generated if blank" /></label>
              <label class="field"><span>Expiry Date (optional)</span><input id="id-expiry" type="date" /></label>
              <label class="field"><span>External Sync ID (optional)</span><input id="id-ext" class="ltr-tech" dir="ltr" placeholder="e.g. ext-uid-1001" /></label>
              <label class="field"><span>Tags (comma-separated)</span><input id="id-tags" class="ltr-tech" dir="ltr" placeholder="e.g. vip, edge" /></label>
            </div>
            <div class="row">
              <button class="btn btn-primary" onclick="UMX.createIdentity(${UMX.jsArg(targetInst)})">Create &amp; Sync Kernel Config</button>
            </div>
          </div>`
        : `<div class="card-dashed small muted">Viewing identities across all proxy instances. Open a specific instance's <strong>Identities &amp; Quota</strong> button to create new credentials bound to that kernel.</div>`;

      UMX.openModal(
        targetInst ? `Identities & Monthly Quota \u2014 ${targetInst}` : "Global Proxy Identities (Scale-Ready Repository)",
        "Indexed pagination, quota/expiry enforcement, multi-protocol bindings & delta-sync revisions",
        `<div class="stack-md">
          ${filterBar}
          <div class="table-wrap">
            <table>
              <thead><tr><th>Identity / Credential</th><th>Status</th><th>Monthly Usage / Quota</th><th>Reset Cycle</th><th>History</th><th class="right">Actions</th></tr></thead>
              <tbody>${rows}</tbody>
            </table>
          </div>
          ${pagerHTML}
          ${createFormHTML}
        </div>`,
        "",
        true
      );
    },

    searchIdentityDrawer() {
      const st = UMX._idDrawer || { instanceID: "", status: "all" };
      const el = document.getElementById("id-search-input");
      const q = el ? el.value.trim() : "";
      UMX.openIdentityDrawer(st.instanceID, 1, q, st.status);
    },

    openEditIdentityModal(instanceID, id) {
      const it = (UMX._idLastItems || []).find((x) => x.id === id);
      if (!it) return;
      const expStr = it.expiry_at ? String(it.expiry_at).slice(0, 10) : "";
      UMX.openModal(
        `Edit Identity: ${it.name}`,
        `ID: ${it.id} \u00b7 Instance: ${it.instance_id}`,
        `<div class="stack-sm">
          <div class="grid-3">
            <label class="field"><span>Name</span><input id="ide-name" value="${UMX.esc(it.name || "")}" /></label>
            <label class="field"><span>Monthly Quota (GB)</span><input id="ide-quota" type="number" step="0.5" min="0" value="${it.quota_gb || 0}" /></label>
            <label class="field"><span>Reset Day (1-28)</span><input id="ide-reset-day" type="number" min="1" max="28" value="${it.reset_day || 1}" /></label>
            <label class="field"><span>Expiry Date (blank keeps/clear)</span><input id="ide-expiry" type="date" value="${UMX.esc(expStr)}" /></label>
            <label class="field"><span>External Sync ID</span><input id="ide-ext" class="ltr-tech" dir="ltr" value="${UMX.esc(it.external_id || "")}" /></label>
            <label class="field"><span>Tags (comma-separated)</span><input id="ide-tags" class="ltr-tech" dir="ltr" value="${UMX.esc((it.tags || []).join(", "))}" /></label>
          </div>
          <label class="check-row small"><input type="checkbox" id="ide-clear-exp" /> Clear expiry date</label>
        </div>`,
        `<button type="button" class="btn" onclick="UMX.openIdentityDrawer(${UMX.jsArg(instanceID)})">Back</button>
         <button type="button" class="btn btn-primary" onclick="UMX.saveEditIdentity(${UMX.jsArg(instanceID)},${UMX.jsArg(id)})">Save Changes</button>`
      );
    },

    async saveEditIdentity(instanceID, id) {
      const name = document.getElementById("ide-name").value.trim();
      const quota_gb = parseFloat(document.getElementById("ide-quota").value || "0") || 0;
      const reset_day = parseInt(document.getElementById("ide-reset-day").value || "1", 10) || 1;
      const external_id = document.getElementById("ide-ext").value.trim();
      const tags = document.getElementById("ide-tags").value.split(",").map((s) => s.trim()).filter(Boolean);
      const expRaw = document.getElementById("ide-expiry").value;
      const clear_expiry = !!(document.getElementById("ide-clear-exp") && document.getElementById("ide-clear-exp").checked);
      const payload = { name, quota_gb, reset_day, external_id, tags, clear_expiry };
      if (!clear_expiry && expRaw) payload.expiry_at = new Date(expRaw + "T23:59:59Z").toISOString();
      try {
        await UMX.api("PUT", `/identities/${encodeURIComponent(id)}`, payload);
        UMX.toast("Identity updated");
        const st = UMX._idDrawer || { page: 1, search: "", status: "all" };
        await UMX.openIdentityDrawer(instanceID, st.page, st.search, st.status);
      } catch (err) {
        UMX.toast("Update failed: " + err.message);
      }
    },

    async createIdentity(instanceID) {
      const name = document.getElementById("id-name").value.trim();
      const quota_gb = parseFloat(document.getElementById("id-quota").value || "0") || 0;
      const reset_day = parseInt(document.getElementById("id-reset-day").value || "1", 10) || 1;
      const credential = document.getElementById("id-cred").value.trim();
      const expiryRaw = document.getElementById("id-expiry").value;
      const exceed_action = document.getElementById("id-exceed").value;
      const extEl = document.getElementById("id-ext");
      const tagsEl = document.getElementById("id-tags");
      const external_id = extEl ? extEl.value.trim() : "";
      const tags = tagsEl ? tagsEl.value.split(",").map((s) => s.trim()).filter(Boolean) : [];
      const payload = { instance_id: instanceID, name, quota_gb, reset_day, credential, exceed_action, external_id, tags };
      if (expiryRaw) payload.expiry_at = new Date(expiryRaw + "T23:59:59Z").toISOString();
      try {
        await UMX.api("POST", "/identities", payload);
        UMX.toast("Identity created and synced");
        await UMX.openIdentityDrawer(instanceID);
      } catch (err) {
        UMX.toast("Create failed: " + err.message);
      }
    },

    async toggleIdentity(instanceID, id, enabled) {
      try {
        const updated = await UMX.api("PUT", `/identities/${encodeURIComponent(id)}`, { enabled });
        if (enabled && updated && !updated.enabled) {
          const reason = updated.expired
            ? "identity has expired; extend expiry date first"
            : updated.over_quota
            ? "monthly quota exceeded; reset usage or raise quota first"
            : "identity remained disabled";
          UMX.toast("Cannot enable identity: " + reason);
        } else {
          UMX.toast(enabled ? "Identity enabled" : "Identity disabled");
        }
        await UMX.openIdentityDrawer(instanceID);
      } catch (err) {
        UMX.toast("Update failed: " + err.message);
      }
    },

    async resetIdentityTraffic(instanceID, id) {
      if (!confirm("Reset this identity's monthly counters (previous totals will be archived)?")) return;
      try {
        await UMX.api("POST", `/identities/${encodeURIComponent(id)}/reset`);
        UMX.toast("Monthly usage reset and archived");
        await UMX.openIdentityDrawer(instanceID);
      } catch (err) {
        UMX.toast("Reset failed: " + err.message);
      }
    },

    async deleteIdentity(instanceID, id) {
      if (!confirm("Delete this identity and remove it from the proxy kernel?")) return;
      try {
        await UMX.api("DELETE", `/identities/${encodeURIComponent(id)}`);
        UMX.toast("Identity deleted");
        await UMX.openIdentityDrawer(instanceID);
      } catch (err) {
        UMX.toast("Delete failed: " + err.message);
      }
    },

    async pollIdentitiesNow(instanceID) {
      try {
        const rep = await UMX.api("POST", "/identities/poll");
        UMX.toast(`Poll complete: scanned ${rep.polled_instances} instances, updated ${(rep.updated_identities || []).length} identities`);
        await UMX.openIdentityDrawer(instanceID);
      } catch (err) {
        UMX.toast("Poll failed: " + err.message);
      }
    },

    async openIdentityQR(id, label) {
      try {
        const res = await UMX.api("GET", `/identities/${encodeURIComponent(id)}/qr`);
        UMX.openQRModal(`Identity Share Link: ${label}`, res.uri, res.svg);
      } catch (err) {
        UMX.toast("Failed to generate share link: " + err.message);
      }
    },

    openQRModal(title, uri, svg) {
      UMX.openModal(
        title,
        "Scan QR code or copy URI to import into client",
        `<div class="stack-md" style="align-items:center">
          <div class="qr-frame">${svg || ""}</div>
          <div class="code-box" style="width:100%">${UMX.esc(uri || "")}</div>
          <button class="btn btn-primary" onclick="UMX.copyText(${UMX.jsArg(uri || "")})">Copy Share URI</button>
        </div>`
      );
    },

    async openEscapeDrawer(instanceID, initialTab) {
      const tab = initialTab || "files";
      let inst, files, env, snaps;
      try {
        [inst, files, env, snaps] = await Promise.all([
          UMX.api("GET", `/instances/${encodeURIComponent(instanceID)}`),
          UMX.api("GET", `/instances/${encodeURIComponent(instanceID)}/files`),
          UMX.api("GET", `/instances/${encodeURIComponent(instanceID)}/env`),
          UMX.api("GET", `/snapshots?instance_id=${encodeURIComponent(instanceID)}`),
        ]);
      } catch (err) {
        UMX.toast("Failed to open Escape Hatch: " + err.message);
        return;
      }

      const fileList = (files || []).filter((f) => !f.is_dir);
      const isUnlocked = inst.management_mode === "unlocked";
      const envText = Object.entries(env || {})
        .map(([k, v]) => `${k}=${v}`)
        .join("\n");

      UMX.openModal(
        `Escape Hatch \u2014 ${inst.id}`,
        `Source: ${inst.source_type || "module"} | Schema: ${inst.ui_schema || "standard"} | Mode: ${isUnlocked ? "Unlocked (Manual)" : "Managed (Auto)"}`,
        `<div class="stack-md">
          <div class="row-between">
            <div class="seg-control">
              <button class="seg-btn ${tab === "files" ? "active" : ""}" onclick="UMX.openEscapeDrawer(${UMX.jsArg(instanceID)},'files')">Files</button>
              <button class="seg-btn ${tab === "env" ? "active" : ""}" onclick="UMX.openEscapeDrawer(${UMX.jsArg(instanceID)},'env')">.env</button>
              <button class="seg-btn ${tab === "snaps" ? "active" : ""}" onclick="UMX.openEscapeDrawer(${UMX.jsArg(instanceID)},'snaps')">Snapshots (${(snaps || []).length})</button>
              <button class="seg-btn ${tab === "logs" ? "active" : ""}" onclick="UMX.openEscapeDrawer(${UMX.jsArg(instanceID)},'logs')">Live Logs (SSE)</button>
            </div>
            <div class="row">
              <button class="btn btn-sm" onclick="UMX.toggleLock(${UMX.jsArg(instanceID)},'${isUnlocked ? "managed" : "unlocked"}')">${isUnlocked ? "Lock to Managed" : "Unlock Manual Edit"}</button>
              ${inst.managed_drift || isUnlocked ? `<button class="btn btn-sm" onclick="UMX.restoreManagedInstance(${UMX.jsArg(instanceID)})">Restore Managed</button>` : ""}
              <button class="btn btn-sm" onclick="UMX.runInstanceAction(${UMX.jsArg(instanceID)},'validate')">Validate</button>
              <button class="btn btn-sm btn-primary" onclick="UMX.runInstanceAction(${UMX.jsArg(instanceID)},'restart')">Restart</button>
            </div>
          </div>

          ${
            tab === "files"
              ? `<div class="stack-sm">
                  <div class="row">
                    <select id="esc-file-select" class="btn" style="min-width:240px" onchange="UMX.loadEscapeFile(${UMX.jsArg(instanceID)})">
                      ${fileList.map((f) => `<option value="${UMX.esc(f.path)}">${UMX.esc(f.path)} (${f.size} B)</option>`).join("")}
                    </select>
                    <button class="btn btn-primary btn-sm" onclick="UMX.saveEscapeFile(${UMX.jsArg(instanceID)})">Save (Auto Snapshot)</button>
                    <button class="btn btn-sm" onclick="UMX.resetEscapeDefault(${UMX.jsArg(instanceID)})">Reset Default</button>
                  </div>
                  <label class="field">
                    <span>File Content ${isUnlocked ? "" : '(Managed mode: click "Unlock Manual Edit" first before saving)'}</span>
                    <textarea id="esc-file-content" rows="16" placeholder="Loading..."></textarea>
                  </label>
                  <pre id="esc-diff-box" class="code-box hidden"></pre>
                </div>`
              : tab === "env"
              ? `<div class="stack-sm">
                  <label class="field"><span>Environment Variables (KEY=VALUE per line)</span><textarea id="esc-env-text" rows="12">${UMX.esc(envText)}</textarea></label>
                  <div class="row"><button class="btn btn-primary" onclick="UMX.saveEscapeEnv(${UMX.jsArg(instanceID)})">Save .env</button></div>
                </div>`
              : tab === "snaps"
              ? `<div class="stack-sm">
                  <div class="row">
                    <input id="esc-snap-note" class="btn" style="text-align:start;min-width:260px" placeholder="Snapshot note (e.g. pre-edit backup)" />
                    <button class="btn btn-primary btn-sm" onclick="UMX.createSnap(${UMX.jsArg(instanceID)})">Create Snapshot</button>
                  </div>
                  <div class="table-wrap">
                    <table>
                      <thead><tr><th>Snapshot ID</th><th>Created</th><th>Note</th><th>Files</th><th class="right">Action</th></tr></thead>
                      <tbody>
                        ${(snaps || [])
                          .map(
                            (sn) => `<tr>
                              <td class="mono">${UMX.esc(sn.id)}</td>
                              <td class="small muted">${UMX.fmtTime(sn.created_at)}</td>
                              <td>${UMX.esc(sn.note)}</td>
                              <td class="mono">${Object.keys(sn.files || {}).length}</td>
                              <td class="right"><button class="btn btn-sm" onclick="UMX.rollbackSnap(${UMX.jsArg(instanceID)},${UMX.jsArg(sn.id)})">Rollback</button></td>
                            </tr>`
                          )
                          .join("") || `<tr><td colspan="5" class="muted">No snapshots yet</td></tr>`}
                      </tbody>
                    </table>
                  </div>
                </div>`
              : `<div class="stack-sm">
                  <div class="row-between">
                    <span class="small muted">Real-time container stdout/stderr stream (closes automatically when modal closes)</span>
                    <button class="btn btn-sm" onclick="UMX.startLogStream(${UMX.jsArg(instanceID)})">Reconnect Stream</button>
                  </div>
                  <pre id="esc-log-box" class="code-box" style="height:360px">Connecting to log stream...</pre>
                </div>`
          }
        </div>`,
        "",
        true
      );

      if (tab === "files" && fileList.length > 0) {
        await UMX.loadEscapeFile(instanceID);
      } else if (tab === "logs") {
        UMX.startLogStream(instanceID);
      }
    },

    async loadEscapeFile(instanceID) {
      const sel = document.getElementById("esc-file-select");
      if (!sel || !sel.value) return;
      try {
        const res = await UMX.api("GET", `/instances/${encodeURIComponent(instanceID)}/file?path=${encodeURIComponent(sel.value)}`);
        document.getElementById("esc-file-content").value = res.content || "";
      } catch (err) {
        UMX.toast("Failed to load file: " + err.message);
      }
    },

    async saveEscapeFile(instanceID) {
      const path = document.getElementById("esc-file-select").value;
      const content = document.getElementById("esc-file-content").value;
      try {
        const res = await UMX.api("PUT", `/instances/${encodeURIComponent(instanceID)}/file?path=${encodeURIComponent(path)}`, {
          content,
          note: "Web UI Escape Hatch edit: " + path,
          force: false,
        });
        UMX.toast("Saved and created pre-edit snapshot");
        const diffBox = document.getElementById("esc-diff-box");
        if (diffBox && res.diff) {
          diffBox.textContent = res.diff;
          diffBox.classList.remove("hidden");
        }
      } catch (err) {
        UMX.toast("Save failed: " + err.message);
      }
    },

    async restoreManagedInstance(instanceID) {
      if (!confirm(`Restore latest snapshot and return "${instanceID}" to schema-validated Managed mode?`)) return;
      try {
        await UMX.api("POST", `/instances/${encodeURIComponent(instanceID)}/restore-managed`, {});
        UMX.toast(`Restored ${instanceID} to Managed mode`);
        UMX.closeModal();
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Restore failed: " + err.message);
      }
    },

    async toggleLock(instanceID, mode) {
      try {
        await UMX.api("PUT", `/instances/${encodeURIComponent(instanceID)}/mode`, { mode });
        UMX.toast(mode === "unlocked" ? "Switched to manual unlocked mode" : "Switched back to managed mode");
        await UMX.openEscapeDrawer(instanceID, "files");
      } catch (err) {
        UMX.toast("Mode switch failed: " + err.message);
      }
    },

    async resetEscapeDefault(instanceID) {
      if (!confirm("Reset config files to module defaults (an automatic snapshot is taken first)?")) return;
      try {
        await UMX.api("POST", `/instances/${encodeURIComponent(instanceID)}/reset-default`);
        UMX.toast("Reset to default config");
        await UMX.openEscapeDrawer(instanceID, "files");
      } catch (err) {
        UMX.toast("Reset failed: " + err.message);
      }
    },

    async saveEscapeEnv(instanceID) {
      const lines = (document.getElementById("esc-env-text").value || "").split("\n");
      const env = {};
      for (const ln of lines) {
        const t = ln.trim();
        if (!t || t.startsWith("#")) continue;
        const idx = t.indexOf("=");
        if (idx > 0) env[t.slice(0, idx).trim()] = t.slice(idx + 1).trim();
      }
      try {
        await UMX.api("PUT", `/instances/${encodeURIComponent(instanceID)}/env`, env);
        UMX.toast("Saved .env variables");
      } catch (err) {
        UMX.toast("Save failed: " + err.message);
      }
    },

    async createSnap(instanceID) {
      const note = document.getElementById("esc-snap-note").value.trim() || "manual web snapshot";
      try {
        await UMX.api("POST", "/snapshots", { instance_id: instanceID, note });
        UMX.toast("Snapshot created");
        await UMX.openEscapeDrawer(instanceID, "snaps");
      } catch (err) {
        UMX.toast("Snapshot failed: " + err.message);
      }
    },

    async rollbackSnap(instanceID, snapID) {
      if (!confirm(`Roll back instance ${instanceID} to snapshot ${snapID}?`)) return;
      try {
        await UMX.api("POST", `/snapshots/${encodeURIComponent(snapID)}/rollback`);
        UMX.toast("Rolled back to snapshot " + snapID);
        await UMX.openEscapeDrawer(instanceID, "files");
      } catch (err) {
        UMX.toast("Rollback failed: " + err.message);
      }
    },

    async startLogStream(instanceID) {
      UMX.closeSSE();
      const box = document.getElementById("esc-log-box");
      if (!box) return;
      box.textContent = "";
      try {
        const snap = await UMX.api("GET", `/logs/${encodeURIComponent(instanceID)}?tail=80`);
        box.textContent = snap.logs || "(no historical logs)\n";
        box.scrollTop = box.scrollHeight;
      } catch (err) {
        box.textContent = "[log load failed] " + err.message + "\n";
      }
      const q = new URLSearchParams();
      if (UMX.activeServer && UMX.activeServer !== "local") q.set("server", UMX.activeServer);
      const qs = q.toString();
      const url = `${UMX.basePath}/api/core/logs/${encodeURIComponent(instanceID)}/stream${qs ? "?" + qs : ""}`;
      try {
        UMX._activeSSE = new EventSource(url);
        UMX._activeSSE.onmessage = (ev) => {
          box.textContent += ev.data + "\n";
          box.scrollTop = box.scrollHeight;
        };
        UMX._activeSSE.onerror = () => {
          UMX.closeSSE();
        };
      } catch {}
    },
  });

  document.addEventListener("DOMContentLoaded", async () => {
    const preLoginLocale = UMX.resolvePreLoginLocale ? UMX.resolvePreLoginLocale() : UMX.locale;
    if (window.UMX_I18N && window.UMX_I18N.ensureLocale) {
      await window.UMX_I18N.ensureLocale(preLoginLocale);
    }
    UMX.applyLocaleMeta(preLoginLocale, "ltr", {}, { isPreLogin: true, persistPreLoginCookie: false });
    UMX.applyTheme(UMX.theme);
    try {
      localStorage.removeItem("umb_api_token");
      localStorage.removeItem("umx_api_token");
    } catch {}

    window.addEventListener("popstate", () => {
      if (!document.getElementById("app-shell").classList.contains("hidden")) {
        const tab = UMX.resolveTabFromLocation();
        UMX.switchTab(tab, true);
      }
    });

    const passToggle = document.getElementById("login-pass-toggle");
    if (passToggle) {
      passToggle.addEventListener("click", () => {
        const passEl = document.getElementById("login-pass");
        if (!passEl) return;
        const show = passEl.type === "password";
        passEl.type = show ? "text" : "password";
        passToggle.textContent = show ? UMX.t("login.hide", "Hide") : UMX.t("login.show", "Show");
      });
    }

    const back2FA = document.getElementById("login-2fa-back");
    if (back2FA) {
      back2FA.addEventListener("click", () => {
        UMX.showLogin("", false);
      });
    }

    document.getElementById("login-form").addEventListener("submit", async (e) => {
      e.preventDefault();
      const in2FAStage = !!UMX._pendingChallengeToken;
      try {
        const endpoint = in2FAStage ? UMX.basePath + "/api/auth/verify-2fa" : UMX.basePath + "/api/auth/login";
        const body = in2FAStage
          ? {
              challenge_token: UMX._pendingChallengeToken,
              code: (document.getElementById("login-totp-code").value || "").trim(),
            }
          : {
              username: document.getElementById("login-user").value.trim(),
              password: document.getElementById("login-pass").value,
            };
        const res = await fetch(endpoint, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          credentials: "same-origin",
          body: JSON.stringify(body),
        });
        const raw = await res.text();
        let data = {};
        try {
          data = raw ? JSON.parse(raw) : {};
        } catch {}
        if (res.ok && !in2FAStage && data.requires_2fa && data.challenge_token) {
          UMX.enterLogin2FA(data.challenge_token);
          return;
        }
        if (!res.ok || !data.ok) {
          const retryAfter = res.headers.get("Retry-After") || data.retry_after || "";
          const msg = UMX.localizeLoginError(data.error, res.status, retryAfter, data.attempts_remaining, data.error_code);
          const keep2FA = in2FAStage && !data.challenge_expired && res.status !== 429;
          UMX.showLogin(msg, keep2FA);
          return;
        }
        UMX.resetLogin2FA();
        UMX.me = data;
        if (window.UMX_I18N && window.UMX_I18N.ensureLocale) {
          await window.UMX_I18N.ensureLocale(data.ui_language || data.language);
        }
        UMX.applyLocaleMeta(data.ui_language || data.language, data.dir);
        document.getElementById("sidebar-version").textContent = "v" + (data.version || "1.0.0");
        await UMX.showApp();
        if (UMX.checkAnnouncementOnBoot) UMX.checkAnnouncementOnBoot();
        if (data.recovery_code_used) {
          UMX.toast(`Signed in with recovery code (${data.totp_recovery_remaining || 0} remaining; regenerate in Settings).`);
        }
      } catch (err) {
        UMX.showLogin(err.message || "Network error. Please retry.", in2FAStage);
      }
    });

    const loginThemeBtn = document.getElementById("login-theme-btn");
    if (loginThemeBtn) loginThemeBtn.addEventListener("click", () => UMX.cycleTheme());
    const loginLangBtn = document.getElementById("login-lang-btn");
    if (loginLangBtn) loginLangBtn.addEventListener("click", () => UMX.openLanguageSwitcherModal("lang"));
    const langToggleBtn = document.getElementById("lang-toggle-btn");
    if (langToggleBtn) langToggleBtn.addEventListener("click", () => UMX.openLanguageSwitcherModal("lang"));
    const appearanceToggleBtn = document.getElementById("appearance-toggle-btn");
    if (appearanceToggleBtn) appearanceToggleBtn.addEventListener("click", () => UMX.openLanguageSwitcherModal("theme"));
    const themeToggleBtn = document.getElementById("theme-toggle-btn");
    if (themeToggleBtn) themeToggleBtn.addEventListener("click", () => UMX.cycleTheme());
    const verEl = document.getElementById("sidebar-version");
    if (verEl) {
      verEl.addEventListener("click", () => UMX.handleVersionEggTap());
      verEl.addEventListener("keydown", (e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          UMX.handleVersionEggTap();
        }
      });
    }
    const announcementBtn = document.getElementById("sidebar-announcement-btn");
    if (announcementBtn) announcementBtn.addEventListener("click", () => UMX.openAnnouncementModal(false));
    const devStatusBtn = document.getElementById("sidebar-devstatus-btn");
    if (devStatusBtn) devStatusBtn.addEventListener("click", () => UMX.openDevStatusModal());
    document.getElementById("refresh-btn").addEventListener("click", () => UMX.renderActiveTab());
    document.getElementById("vps-manage-btn").addEventListener("click", () => UMX.openVPSManager());
    const consoleOpenBtn = document.getElementById("console-open-btn");
    if (consoleOpenBtn) consoleOpenBtn.addEventListener("click", () => UMX.openControlConsole());
    document.addEventListener("keydown", (e) => {
      if ((e.ctrlKey || e.metaKey) && String(e.key || "").toLowerCase() === "k") {
        if (UMX.me) {
          e.preventDefault();
          UMX.openControlConsole();
        }
      }
    });
    document.getElementById("vps-select").addEventListener("change", (e) => UMX.switchServer(e.target.value));
    document.getElementById("logout-btn").addEventListener("click", async () => {
      try { await fetch(UMX.basePath + "/api/auth/logout", { method: "POST", credentials: "same-origin" }); } catch {}
      UMX.me = null;
      UMX.activeTab = "overview";
      UMX.activeServer = "local";
      try {
        localStorage.setItem("umx_active_server", "local");
        sessionStorage.removeItem("umx_return_tab");
      } catch {}
      ["login-user", "login-pass", "login-totp-code"].forEach((elId) => {
        const el = document.getElementById(elId);
        if (el) el.value = "";
      });
      UMX.showLogin("");
    });

    document.querySelectorAll("#main-nav .nav-item").forEach((el) => {
      el.addEventListener("click", () => UMX.switchTab(el.dataset.tab));
    });
    document.getElementById("sidebar-open").addEventListener("click", () => document.getElementById("sidebar").classList.add("open"));
    document.getElementById("sidebar-close").addEventListener("click", () => document.getElementById("sidebar").classList.remove("open"));
    document.getElementById("modal-close").addEventListener("click", () => UMX.closeModal());
    let backdropDown = false;
    const modalBackdrop = document.getElementById("modal-backdrop");
    modalBackdrop.addEventListener("mousedown", (e) => {
      backdropDown = e.target.id === "modal-backdrop";
    });
    modalBackdrop.addEventListener("mouseup", (e) => {
      if (backdropDown && e.target.id === "modal-backdrop" && !UMX._modalLocked) {
        UMX.closeModal();
      }
      backdropDown = false;
    });

    try {
      const me = await UMX.api("GET", "/auth/me", undefined, { localOnly: true, ignoreAuthRedirect: true });
      UMX.me = me;
      const targetLang = me.ui_language || me.language;
      if (targetLang && targetLang !== UMX.locale && window.UMX_I18N && window.UMX_I18N.ensureLocale) {
        await window.UMX_I18N.ensureLocale(targetLang);
      }
      UMX.applyLocaleMeta(targetLang, me.dir);
      document.getElementById("sidebar-version").textContent = "v" + (me.version || "1.0.0");
      await UMX.showApp();
      if (UMX.checkAnnouncementOnBoot) UMX.checkAnnouncementOnBoot();
    } catch {
      UMX.showLogin("");
    }
  });

  function renderNoticeInline(raw, allowedRepoSlug) {
    let s = UMX.esc(String(raw || ""));
    s = s.replace(/`([^`]+)`/g, "<code>$1</code>");
    s = s.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
    const slug = String(allowedRepoSlug || "").replace(/^\/+|\/+$/g, "");
    if (/^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/.test(slug)) {
      const escSlug = slug.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
      const re = new RegExp("\\[([^\\]]+)\\]\\((https:\\/\\/github\\.com\\/" + escSlug + "(?:\\/[A-Za-z0-9_./#-]*)?)\\)", "gi");
      s = s.replace(re, '<a href="$2" target="_blank" rel="noopener noreferrer">$1</a>');
    }
    return s;
  }

  function renderNoticeMarkdown(md, allowedRepoSlug) {
    const text = String(md || "").slice(0, 32768).replace(/\r\n/g, "\n").trim();
    if (!text) return "";
    const lines = text.split("\n").slice(0, 400);
    const out = [];
    let inCode = false;
    let codeBuf = [];
    let listTag = "";
    const closeList = () => {
      if (listTag) {
        out.push("</" + listTag + ">");
        listTag = "";
      }
    };
    for (let i = 0; i < lines.length; i++) {
      const line = lines[i];
      if (line.trim().startsWith("```")) {
        closeList();
        if (!inCode) {
          inCode = true;
          codeBuf = [];
        } else {
          out.push("<pre><code>" + UMX.esc(codeBuf.join("\n")) + "</code></pre>");
          inCode = false;
          codeBuf = [];
        }
        continue;
      }
      if (inCode) {
        codeBuf.push(line);
        continue;
      }
      const trimmed = line.trim();
      if (!trimmed) {
        closeList();
        continue;
      }
      if (/^[-*_]{3,}$/.test(trimmed)) {
        closeList();
        out.push("<hr />");
        continue;
      }
      const hMatch = trimmed.match(/^(#{1,3})\s+(.+)$/);
      if (hMatch) {
        closeList();
        const lvl = hMatch[1].length;
        out.push("<h" + lvl + ">" + renderNoticeInline(hMatch[2], allowedRepoSlug) + "</h" + lvl + ">");
        continue;
      }
      if (trimmed.startsWith("> ")) {
        closeList();
        out.push("<blockquote>" + renderNoticeInline(trimmed.slice(2), allowedRepoSlug) + "</blockquote>");
        continue;
      }
      const ulMatch = trimmed.match(/^[-*+]\s+(.+)$/);
      if (ulMatch) {
        if (listTag !== "ul") {
          closeList();
          listTag = "ul";
          out.push("<ul>");
        }
        out.push("<li>" + renderNoticeInline(ulMatch[1], allowedRepoSlug) + "</li>");
        continue;
      }
      const olMatch = trimmed.match(/^\d+\.\s+(.+)$/);
      if (olMatch) {
        if (listTag !== "ol") {
          closeList();
          listTag = "ol";
          out.push("<ol>");
        }
        out.push("<li>" + renderNoticeInline(olMatch[1], allowedRepoSlug) + "</li>");
        continue;
      }
      closeList();
      out.push("<p>" + renderNoticeInline(trimmed, allowedRepoSlug) + "</p>");
    }
    if (inCode) {
      out.push("<pre><code>" + UMX.esc(codeBuf.join("\n")) + "</code></pre>");
    }
    closeList();
    return '<div class="notice-md">' + out.join("") + "</div>";
  }

  function isZhLocale() {
    const loc = String(UMX.locale || "").toLowerCase();
    return loc.startsWith("zh");
  }

  UMX.openDevStatusModal = async function () {
    const zh = isZhLocale();
    const title = UMX.t("sidebar.dev_status", zh ? "開發狀態" : "Dev Status");
    UMX.openModal(
      title,
      zh ? "載入中..." : "Loading...",
      '<div class="muted" style="padding:12px 0;">' + (zh ? "正在讀取本版本開發狀態..." : "Loading release dev status...") + "</div>",
      '<button type="button" class="btn btn-sm" id="notice-close-btn">' + (zh ? "關閉" : "Close") + "</button>",
      false
    );
    const bindClose = () => {
      const btn = document.getElementById("notice-close-btn");
      if (btn) btn.addEventListener("click", () => UMX.closeModal());
    };
    bindClose();
    try {
      const data = await UMX.api("GET", "/notices/dev-status", undefined, { localOnly: true });
      const ver = data && data.version ? "v" + data.version : "";
      const sub = (ver ? ver + " · " : "") + (data && data.file ? data.file : "notices/dev-status.md");
      const rendered = renderNoticeMarkdown(data && data.markdown);
      const body = rendered || (
        '<div class="muted" style="padding:12px 0;">' +
        (zh ? "目前尚未填寫本版本的開發狀態說明。" : "No development status notes have been written for this release yet.") +
        "</div>"
      );
      UMX.openModal(
        title,
        sub,
        body,
        '<button type="button" class="btn btn-sm" id="notice-close-btn">' + (zh ? "關閉" : "Close") + "</button>",
        false
      );
      bindClose();
    } catch (err) {
      UMX.openModal(
        title,
        "",
        '<div class="muted" style="padding:12px 0;">' + UMX.esc(err && err.message ? err.message : String(err)) + "</div>",
        '<button type="button" class="btn btn-sm" id="notice-close-btn">' + (zh ? "關閉" : "Close") + "</button>",
        false
      );
      bindClose();
    }
  };

  UMX.updateAnnouncementBadge = function (data) {
    const btn = document.getElementById("sidebar-announcement-btn");
    if (!btn) return;
    const alert = data && data.alert ? data.alert : {};
    btn.classList.remove("notice-blink", "notice-blink-danger");
    if (data && data.enabled && alert.should_blink) {
      btn.classList.add(alert.emergency ? "notice-blink-danger" : "notice-blink");
    }
  };

  UMX.checkAnnouncementOnBoot = async function () {
    try {
      const data = await UMX.api("GET", "/notices/announcement", undefined, { localOnly: true, ignoreAuthRedirect: true });
      UMX.updateAnnouncementBadge(data);
      if (data && data.enabled && data.alert && data.alert.should_popup) {
        const meta = data.meta || {};
        const actID = data.alert.active_id || meta.id || "";
        const actTier = data.alert.active_tier || meta.tier || "general";
        try {
          await UMX.api("POST", "/notices/announcement/ack", { id: actID, tier: actTier, action: "shown" }, { localOnly: true, ignoreAuthRedirect: true });
        } catch {}
        UMX.openAnnouncementModal(false, data);
      }
    } catch {}
  };

  function popupLevelDesc(lvl, zh) {
    switch (Number(lvl)) {
      case 1: return zh ? "1 檔 · 不主動彈窗（僅底部圖標閃爍提醒）" : "Level 1 · No auto-popup (bottom icon blink only)";
      case 2: return zh ? "2 檔 · 僅緊急安全隱患與重大網路異常（模式 4）" : "Level 2 · Emergency security & severe network alerts only (Mode 4)";
      case 4: return zh ? "4 檔 · 全部活躍公告（含日常版本更新、模式 2～4）" : "Level 4 · All active notices incl. routine updates (Mode 2–4)";
      default: return zh ? "3 檔 · 標準預設（大版本、節慶與重要安全資訊、模式 3～4）" : "Level 3 · Standard default (major releases, holidays & security, Mode 3–4)";
    }
  }

  UMX.openAnnouncementModal = async function (force, preloadedData) {
    const zh = isZhLocale();
    const title = UMX.t("sidebar.announcements", zh ? "公告" : "Announcements");
    let selectedUnreadIdx = 0;

    const renderPayload = (data) => {
      UMX.updateAnnouncementBadge(data);
      const enabled = !!(data && data.enabled);
      const popupLevel = Number((data && data.popup_level) || 3);
      const cooldownHours = Number((data && data.cooldown_hours) || 24);
      const fetchedAt = data && data.fetched_at ? String(data.fetched_at) : "";
      const meta = (data && data.meta) || {};
      const alert = (data && data.alert) || {};
      const unread = Array.isArray(data && data.unread) ? data.unread : [];
      if (selectedUnreadIdx >= unread.length) selectedUnreadIdx = 0;

      const statusText = enabled
        ? (zh ? "第一層：接收公告（每 3～4 小時隨機檢查，底部圖標常駐未讀閃爍）" : "Layer 1: Receiving (random 3–4h check; bottom icon blinks on unread)")
        : (zh ? "第一層：不接收公告（預設關閉，無背景外網請求）" : "Layer 1: Off by default (zero background outbound requests)");
      const langScopeNote = zh
        ? "語言說明：官方公告優先提供簡體中文並附英文版本（不涵蓋其餘外置語言）；本機快取採加密混淆儲存，最多保留 3 條未讀公告。"
        : "Language Note: Official notices are authored in Simplified Chinese with English (other external locales not guaranteed); up to 3 unread notices are stored encrypted locally.";
      const metaLine = fetchedAt
        ? '<div class="muted" style="font-size:11px;margin-top:4px;">' + (zh ? "最後檢查：" : "Last checked: ") + UMX.esc(fetchedAt) + "</div>"
        : "";

      const cdOpts = [12, 24, 48, 72, 168].map((h) => {
        const lbl = h === 168 ? (zh ? "7 天" : "7 days") : (h === 24 ? (zh ? "24 小時（預設）" : "24 hours (Default)") : (h + (zh ? " 小時" : " hours")));
        return '<option value="' + h + '"' + (cooldownHours === h ? " selected" : "") + ">" + UMX.esc(lbl) + "</option>";
      }).join("");

      const prefBar =
        '<div class="notice-pref-bar">' +
          '<div class="notice-pref-info">' +
            '<div style="font-size:12px;">' + UMX.esc(statusText) + "</div>" +
            metaLine +
          "</div>" +
          '<div class="notice-pref-actions">' +
            '<button type="button" class="btn btn-xs ' + (enabled ? "btn-primary" : "") + '" id="notice-ann-enable">' + (zh ? "接收" : "Receive") + "</button>" +
            '<button type="button" class="btn btn-xs ' + (!enabled ? "btn-primary" : "") + '" id="notice-ann-disable">' + (zh ? "不接收" : "Do Not Receive") + "</button>" +
            '<button type="button" class="btn btn-xs" id="notice-ann-refresh">' + (zh ? "立即檢查" : "Check Now") + "</button>" +
          "</div>" +
        "</div>" +
        '<div class="notice-tier2-box' + (enabled ? "" : " is-disabled") + '">' +
          '<div class="notice-slider-row">' +
            '<div class="row-between" style="gap:8px;">' +
              '<label for="notice-popup-slider" style="font-size:12px;font-weight:600;">' + (zh ? "第二層 · 主動彈窗等級（4 檔）" : "Layer 2 · Auto-Popup Level (4 steps)") + "</label>" +
              '<span id="notice-popup-label" class="muted" style="font-size:11px;">' + UMX.esc(popupLevelDesc(popupLevel, zh)) + "</span>" +
            "</div>" +
            '<input type="range" id="notice-popup-slider" min="1" max="4" step="1" value="' + popupLevel + '"' + (enabled ? "" : " disabled") + " />" +
          "</div>" +
          '<div class="row-between" style="gap:8px;margin-top:8px;">' +
            '<label for="notice-cooldown-select" style="font-size:12px;">' + (zh ? "再次彈窗冷卻期（安全 / 一般兩道卡獨立計時）" : "Popup Cooldown (independent Security & General timers)") + "</label>" +
            '<select id="notice-cooldown-select" class="input input-xs" style="width:auto;"' + (enabled ? "" : " disabled") + ">" + cdOpts + "</select>" +
          "</div>" +
        "</div>" +
        '<div class="muted" style="font-size:11px;margin:8px 0 6px;">' + UMX.esc(langScopeNote) + "</div>";

      let content = "";
      if (data && data.error) {
        content += '<div class="muted" style="padding:6px 0;color:var(--danger,#e57373);">' + (zh ? "取得公告失敗：" : "Failed to fetch announcement: ") + UMX.esc(data.error) + "</div>";
      }
      if (alert.emergency && enabled) {
        content += '<div class="notice-emergency-banner">' + (zh ? "⚠ 緊急安全 / 重大異常警告（模式 4）" : "⚠ Emergency Security / Critical Network Advisory (Mode 4)") + "</div>";
      }
      if (unread.length > 0) {
        const tabs = unread.map((u, idx) => {
          const badge = (u.tier === "security" ? "🔒" : "📢") + " M" + u.mode + " " + (u.published || u.id);
          return '<button type="button" class="btn btn-xs ' + (idx === selectedUnreadIdx ? "btn-primary" : "") + '" data-unread-idx="' + idx + '">' + UMX.esc(badge) + "</button>";
        }).join("");
        content += '<div class="notice-unread-bar">' +
          '<span class="muted" style="font-size:11px;">' + (zh ? "未讀保留（" + unread.length + "/3）：" : "Unread (" + unread.length + "/3): ") + "</span>" +
          tabs +
          '<button type="button" class="btn btn-xs" id="notice-dismiss-one">' + (zh ? "標記本條已讀" : "Mark Read") + "</button>" +
          (unread.length > 1 ? '<button type="button" class="btn btn-xs" id="notice-dismiss-all">' + (zh ? "全部已讀" : "Clear All") + "</button>" : "") +
        "</div>";
      }

      const activeNotice = unread.length > 0 ? unread[selectedUnreadIdx] : null;
      const displayMd = activeNotice ? activeNotice.markdown : (data && data.markdown);
      const rendered = renderNoticeMarkdown(displayMd, data && data.repo_slug);
      if (rendered) {
        content += rendered;
      } else if (!enabled) {
        content += '<div class="muted" style="padding:10px 0;">' + (zh ? "目前為預設不接收狀態。您可點擊「立即檢查」手動查看一次，或切換為「接收」啟用自動更新。" : "Announcements are disabled by default. Click Check Now for a one-time check, or enable Receive for automatic updates.") + "</div>";
      } else {
        content += '<div class="muted" style="padding:10px 0;">' + (zh ? "目前官方倉庫尚無公告內容。" : "There are currently no announcements in the official repository.") + "</div>";
      }

      UMX.openModal(
        alert.emergency && enabled ? (zh ? "緊急安全公告" : "Emergency Security Advisory") : title,
        zh ? "官方現狀與重大安全通知" : "Official status & security advisories",
        prefBar + content,
        '<button type="button" class="btn btn-sm" id="notice-close-btn">' + (zh ? "關閉" : "Close") + "</button>",
        false
      );

      const closeBtn = document.getElementById("notice-close-btn");
      if (closeBtn) closeBtn.addEventListener("click", () => UMX.closeModal());

      const saveSettings = async (patch) => {
        try {
          const updated = await UMX.api("POST", "/notices/announcement/settings", patch, { localOnly: true });
          renderPayload(updated);
        } catch (e) {
          if (UMX.toast) UMX.toast(e.message || String(e), true);
        }
      };

      const enBtn = document.getElementById("notice-ann-enable");
      if (enBtn) enBtn.addEventListener("click", () => saveSettings({ enabled: true }));
      const disBtn = document.getElementById("notice-ann-disable");
      if (disBtn) disBtn.addEventListener("click", () => saveSettings({ enabled: false }));
      const refBtn = document.getElementById("notice-ann-refresh");
      if (refBtn) refBtn.addEventListener("click", () => UMX.openAnnouncementModal(true));

      const slider = document.getElementById("notice-popup-slider");
      if (slider) {
        slider.addEventListener("input", () => {
          const lbl = document.getElementById("notice-popup-label");
          if (lbl) lbl.textContent = popupLevelDesc(slider.value, zh);
        });
        slider.addEventListener("change", () => saveSettings({ popup_level: Number(slider.value) }));
      }
      const cdSel = document.getElementById("notice-cooldown-select");
      if (cdSel) {
        cdSel.addEventListener("change", () => saveSettings({ cooldown_hours: Number(cdSel.value) }));
      }
      document.querySelectorAll("[data-unread-idx]").forEach((b) => {
        b.addEventListener("click", () => {
          selectedUnreadIdx = Number(b.getAttribute("data-unread-idx")) || 0;
          renderPayload(data);
        });
      });
      const disOne = document.getElementById("notice-dismiss-one");
      if (disOne && activeNotice) {
        disOne.addEventListener("click", async () => {
          try {
            await UMX.api("POST", "/notices/announcement/ack", { id: activeNotice.id, tier: activeNotice.tier, action: "dismiss" }, { localOnly: true });
            const refreshed = await UMX.api("GET", "/notices/announcement", undefined, { localOnly: true });
            renderPayload(refreshed);
          } catch (e) {
            if (UMX.toast) UMX.toast(e.message || String(e), true);
          }
        });
      }
      const disAll = document.getElementById("notice-dismiss-all");
      if (disAll) {
        disAll.addEventListener("click", async () => {
          try {
            await UMX.api("POST", "/notices/announcement/ack", { action: "dismiss_all" }, { localOnly: true });
            const refreshed = await UMX.api("GET", "/notices/announcement", undefined, { localOnly: true });
            renderPayload(refreshed);
          } catch (e) {
            if (UMX.toast) UMX.toast(e.message || String(e), true);
          }
        });
      }
    };

    if (preloadedData) {
      renderPayload(preloadedData);
      return;
    }
    UMX.openModal(
      title,
      zh ? "載入中..." : "Loading...",
      '<div class="muted" style="padding:12px 0;">' + (zh ? "正在讀取公告設定..." : "Loading announcements...") + "</div>",
      '<button type="button" class="btn btn-sm" id="notice-close-btn">' + (zh ? "關閉" : "Close") + "</button>",
      false
    );
    const closeInit = document.getElementById("notice-close-btn");
    if (closeInit) closeInit.addEventListener("click", () => UMX.closeModal());
    try {
      const path = force ? "/notices/announcement?force=1" : "/notices/announcement";
      const data = await UMX.api("GET", path, undefined, { localOnly: true });
      renderPayload(data);
    } catch (err) {
      UMX.openModal(
        title,
        "",
        '<div class="muted" style="padding:12px 0;">' + UMX.esc(err && err.message ? err.message : String(err)) + "</div>",
        '<button type="button" class="btn btn-sm" id="notice-close-btn">' + (zh ? "關閉" : "Close") + "</button>",
        false
      );
      const cBtn = document.getElementById("notice-close-btn");
      if (cBtn) cBtn.addEventListener("click", () => UMX.closeModal());
    }
  };
})();
