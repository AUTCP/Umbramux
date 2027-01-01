(function () {
  "use strict";

  const Core = (window.UMXViewsCore = window.UMXViewsCore || {});
  Object.assign(Core, {
    renderProxyTLSSubTab(ctx) {
      const { builtinProxies, nodesByInst, certs, webTemplates, webFiles } = ctx;
      const certSectionHTML =
        window.UMXViewsOps && window.UMXViewsOps.renderCertCenterSection
          ? window.UMXViewsOps.renderCertCenterSection(
              certs || [],
              "proxy-cert-resolve-host",
              "proxy-cert-resolve-out",
              "Proxy TLS Certificates (Shared certs/ Store)",
              "Issue ACME certificates, inspect SAN/wildcard matches, or upload custom/IP certificates directly inside Tab 02 without opening Tab 03 or Tab 04. Single source of truth shared with outer port routing.",
              ""
            )
          : `<div class="card small muted">TLS certificate actions available via Tab 04.</div>`;

      return `
        <div class="stack-lg">
          ${certSectionHTML}

          <div>
            <div class="section-head">
              <div>
                <h3 style="margin:0">One-Step Proxy TLS &amp; Fallback Bindings (${builtinProxies.length})</h3>
                <div class="small muted">Bind any proxy inbound (VVT, NaiveProxy, Hysteria 2, Trojan) to a shared TLS certificate and built-in camouflage fallback site in one step. 1-to-1 domain locks are enforced globally.</div>
              </div>
              <button type="button" class="btn btn-sm" onclick="UMX.subTabs.ports='midnginx';UMX.switchTab('ports')">04 Mid-Nginx L7 Routes &rarr;</button>
            </div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Instance</th><th>Kernel</th><th>Security Mode</th><th>SNI / Cert Domain</th><th>Fallback Target</th><th class="right">Actions</th></tr></thead>
                <tbody>
                  ${
                    builtinProxies.length === 0
                      ? `<tr><td colspan="6" class="muted">No active proxy instances deployed yet</td></tr>`
                      : builtinProxies
                          .map((inst) => {
                            const pNode = (nodesByInst[inst.id] || [])[0] || null;
                            const secMode = (pNode && pNode.security) || (inst.tls_cert_domain ? "tls" : "none");
                            const certDom = inst.tls_cert_domain || (pNode && pNode.sni) || "";
                            const isSelf = pNode && pNode.extra && pNode.extra.insecure === "1";
                            return `<tr>
                              <td class="mono"><strong>${UMX.esc(inst.id)}</strong></td>
                              <td><span class="badge badge-outline">${UMX.esc(inst.module_id)}</span></td>
                              <td>
                                <span class="badge ${secMode === "reality" ? "badge-solid" : "badge-outline"}">${UMX.esc(secMode)}</span>
                                ${isSelf ? `<span class="badge badge-dashed">Self-Signed</span>` : ""}
                              </td>
                              <td class="mono small ltr-tech" dir="ltr">${UMX.esc(certDom || "\u2014")}</td>
                              <td class="mono small ltr-tech" dir="ltr">${UMX.esc(inst.fallback_target || "\u2014")}</td>
                              <td class="right">
                                <div class="row" style="justify-content:flex-end;gap:4px">
                                  ${
                                    secMode === "reality"
                                      ? `<span class="small muted">No cert needed</span>`
                                      : `<button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsCore.openProxyTLSBindModal(${UMX.jsArg(inst.id)},${UMX.jsArg(certDom)},${UMX.jsArg(inst.fallback_target || "")})">Bind TLS &amp; Fallback</button>
                                         ${certDom ? `<button type="button" class="btn btn-sm" onclick="UMXViewsOps.openACMEModal(${UMX.jsArg(certDom)})">Issue ACME</button>` : ""}`
                                  }
                                </div>
                              </td>
                            </tr>`;
                          })
                          .join("")
                  }
                </tbody>
              </table>
            </div>
          </div>

          <div class="stack-sm">
            <div class="section-head">
              <div>
                <h3 style="margin:0">Built-in Static Camouflage Site Templates (/srv/webroot)</h3>
                <div class="small muted">Decoupled from Tab 03 App Store \u2014 directly serves VVT fallback and NaiveProxy file_server camouflage.</div>
              </div>
              <button type="button" class="btn btn-sm" onclick="UMXViewsCore.openWebrootFileEditor('index.html','')">Edit /srv/webroot File</button>
            </div>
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
                    <button type="button" class="btn btn-sm" onclick="UMXViewsOps.applyWebTemplate(${UMX.jsArg(t.id)})">Apply as Camouflage Index</button>
                  </div>`
                )
                .join("")}
            </div>
          </div>

          <div class="card-strong stack-sm">
            <div class="row-between" style="flex-wrap:wrap;gap:8px">
              <div>
                <strong>Shared Camouflage Webroot Files (${(webFiles || []).length})</strong>
                <div class="small muted">Static HTML/CSS/JS assets served from <code class="ltr-tech" dir="ltr">/srv/webroot</code> across VVT fallback, mid-nginx, and NaiveProxy.</div>
              </div>
              <button type="button" class="btn btn-sm" onclick="UMXViewsCore.openWebrootFileEditor('index.html','')">+ Create / Edit File</button>
            </div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Path</th><th>Size</th><th class="right">Actions</th></tr></thead>
                <tbody>
                  ${
                    (webFiles || []).length === 0
                      ? `<tr><td colspan="3" class="muted">No files in /srv/webroot yet. Apply a template above or create index.html.</td></tr>`
                      : (webFiles || [])
                          .map(
                            (f) => `<tr>
                              <td class="mono small ltr-tech" dir="ltr">${UMX.esc(f.path)}${f.is_dir ? ` <span class="badge badge-outline">DIR</span>` : ""}</td>
                              <td class="mono small muted">${f.is_dir ? "\u2014" : UMX.fmtBytes(f.size || 0)}</td>
                              <td class="right">
                                ${
                                  f.is_dir
                                    ? `<span class="small muted">Directory</span>`
                                    : `<div class="row" style="justify-content:flex-end;gap:4px">
                                         <button type="button" class="btn btn-sm" onclick="UMXViewsCore.openWebrootFileEditor(${UMX.jsArg(f.path)})">Edit</button>
                                         <button type="button" class="btn btn-sm btn-danger" onclick="UMXViewsCore.deleteWebrootFile(${UMX.jsArg(f.path)})">Delete</button>
                                       </div>`
                                }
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
    },

    async openProxyTLSBindModal(instID, curDomain, curFallback) {
      let certs = [];
      let tpls = [];
      try {
        [certs, tpls] = await Promise.all([
          UMX.api("GET", "/certs").catch(() => []),
          UMX.api("GET", "/webroot/templates").catch(() => []),
        ]);
      } catch {}
      const certOpts = (certs || [])
        .map((c) => `<option value="${UMX.esc(c.domain)}" ${c.domain === curDomain ? "selected" : ""}>${UMX.esc(c.domain)} (${c.provider === "self-signed" ? "self-signed" : "CA trusted"})</option>`)
        .join("");
      const tplOpts = [`<option value="">(Keep current /srv/webroot unchanged)</option>`]
        .concat((tpls || []).map((t) => `<option value="${UMX.esc(t.id)}">${UMX.esc(t.name)}${t.id === "aether-1887" ? " [Demo Only]" : ""}</option>`))
        .join("");

      UMX.openModal(
        `Bind TLS & Fallback: ${instID}`,
        "One-step binding against shared certs/ and /srv/webroot (enforces 1-to-1 domain locks & self-signed guard)",
        `<div class="stack-sm">
          <div class="grid-2">
            <label class="field">
              <span>TLS Certificate Domain (from certs/)</span>
              <input id="ptls-cert" class="ltr-tech" dir="ltr" list="ptls-cert-list" value="${UMX.esc(curDomain || "")}" placeholder="e.g. edge.example.com" />
              <datalist id="ptls-cert-list">${certOpts}</datalist>
            </label>
            <label class="field">
              <span>SNI Hostname (blank = same as cert)</span>
              <input id="ptls-sni" class="ltr-tech" dir="ltr" value="${UMX.esc(curDomain || "")}" placeholder="e.g. edge.example.com" />
            </label>
          </div>
          <label class="field">
            <span>Fallback Target (for non-proxy probes)</span>
            <input id="ptls-fallback" class="ltr-tech" dir="ltr" value="${UMX.esc(curFallback || "umbramux-mid-nginx:80")}" placeholder="umbramux-mid-nginx:80 or /srv/webroot" />
          </label>
          <label class="field">
            <span>Optional: Apply Camouflage Site Template to /srv/webroot</span>
            <select id="ptls-tpl">${tplOpts}</select>
          </label>
          <label class="check-row small">
            <input type="checkbox" id="ptls-allow-self" />
            <span>Allow self-signed certificate for lab testing (not recommended for public 443)</span>
          </label>
        </div>`,
        `<button type="button" class="btn" onclick="UMX.closeModal()">Cancel</button>
         <button type="button" class="btn btn-primary" onclick="UMXViewsCore.submitProxyTLSBind(${UMX.jsArg(instID)})">Save Binding</button>`
      );
    },

    async submitProxyTLSBind(instID, allowSelfOverride) {
      const val = (id) => {
        const el = document.getElementById(id);
        return el ? el.value.trim() : "";
      };
      const allowSelf = allowSelfOverride !== undefined
        ? !!allowSelfOverride
        : !!(document.getElementById("ptls-allow-self") && document.getElementById("ptls-allow-self").checked);
      const payload = {
        cert_domain: val("ptls-cert"),
        sni: val("ptls-sni"),
        fallback_target: val("ptls-fallback"),
        apply_template: val("ptls-tpl"),
        allow_self_signed: allowSelf,
      };
      try {
        const res = await UMX.api("POST", `/proxy/instances/${encodeURIComponent(instID)}/tls-bind`, payload);
        UMX.closeModal();
        if (res && Array.isArray(res.warnings) && res.warnings.length > 0) {
          UMX.toast(res.warnings[0]);
        } else {
          UMX.toast(`Bound TLS & fallback for ${instID}`);
        }
        await UMX.renderActiveTab();
      } catch (err) {
        if (err && err.status === 422 && err.code === "SELF_SIGNED_CONFIRM_REQUIRED") {
          if (confirm(`${err.message}\n\nProceed with this self-signed certificate anyway?`)) {
            return Core.submitProxyTLSBind(instID, true);
          }
          return;
        }
        UMX.toast("TLS bind failed: " + err.message);
      }
    },

    async openWebrootFileEditor(filePath, initialContent) {
      let contentVal = initialContent;
      if (contentVal === undefined && filePath) {
        try {
          const data = await UMX.api("GET", `/webroot/file?path=${encodeURIComponent(filePath)}`);
          contentVal = (data && data.content) || "";
        } catch (err) {
          UMX.toast("Failed to load file content: " + err.message);
          contentVal = "";
        }
      }
      UMX.openModal(
        "Edit Camouflage Webroot File",
        "Saved directly into shared /srv/webroot",
        `<div class="stack-sm">
          <label class="field"><span>Relative File Path</span><input id="wr-path" class="ltr-tech" dir="ltr" value="${UMX.esc(filePath || "index.html")}" placeholder="index.html" /></label>
          <label class="field"><span>File Content</span><textarea id="wr-content" class="mono ltr-tech" dir="ltr" rows="10" placeholder="<!doctype html>...">${UMX.esc(contentVal || "")}</textarea></label>
        </div>`,
        `<button type="button" class="btn" onclick="UMX.closeModal()">Cancel</button>
         <button type="button" class="btn btn-primary" onclick="UMXViewsCore.saveWebrootFile()">Save File</button>`,
        true
      );
    },

    async saveWebrootFile() {
      const p = (document.getElementById("wr-path").value || "").trim();
      const content = document.getElementById("wr-content").value || "";
      if (!p) {
        UMX.toast("File path is required");
        return;
      }
      try {
        await UMX.api("PUT", `/webroot/file?path=${encodeURIComponent(p)}`, { path: p, content });
        UMX.closeModal();
        UMX.toast(`Saved /srv/webroot/${p}`);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Save failed: " + err.message);
      }
    },

    async deleteWebrootFile(filePath) {
      if (!confirm(`Delete /srv/webroot/${filePath}?`)) return;
      try {
        await UMX.api("DELETE", `/webroot/file?path=${encodeURIComponent(filePath)}`);
        UMX.toast(`Deleted /srv/webroot/${filePath}`);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Delete failed: " + err.message);
      }
    },
  });
})();
