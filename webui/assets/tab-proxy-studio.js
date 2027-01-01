(function () {
  "use strict";

  const GROUP_TITLES = {
    auth: "Authentication & Identity",
    transport: "Transport & Network",
    security: "Security, TLS & Camouflage",
    tuning: "Performance, QUIC & Sniffing",
    routing: "Routing & Egress ACL",
  };

  const QUICK_PRESETS = [
    { id: "vvr", kernel: "xray", protocol: "vless-reality", name: "VVR (VLESS + Vision + REALITY)", tag: "TCP :443 · Zero Cert", desc: "Fastest zero-cert stealth setup on Xray with X25519 REALITY and Chrome uTLS." },
    { id: "vvt", kernel: "xray", protocol: "vless-tls", name: "VVT (VLESS + Vision + TLS)", tag: "TCP :443 · Fallback", desc: "Real-domain TLS proxy paired with built-in camouflage fallback on 443." },
    { id: "hy2", kernel: "hysteria2", protocol: "hysteria2", name: "Hysteria 2 (QUIC :443)", tag: "UDP :443 · BBR/Brutal", desc: "High-throughput QUIC UDP proxy ideal for lossy or high-latency links." },
    { id: "hy2-hop", kernel: "hysteria2", protocol: "hysteria2", name: "Hysteria 2 (UDP Port Hopping)", tag: "UDP 20000-50000 → :443", desc: "Adds Linux NAT UDP port hopping rules to bypass single-port UDP throttling." },
    { id: "wireguard-vpn", kernel: "wireguard", protocol: "wireguard", name: "WireGuard (Native L3 VPN)", tag: "UDP :51820 · Mesh/VPN", desc: "Lightweight multi-peer WireGuard server with automatic peer QR generation." },
    { id: "naive-preset", kernel: "naiveproxy", protocol: "naive-https", name: "NaiveProxy (Chrome Stack H2/H3)", tag: "TCP+UDP :443 · Probe Resist", desc: "First-class Caddy ForwardProxy matching Chrome TLS fingerprint with camouflage & padding." },
  ];

  const Core = (window.UMXViewsCore = window.UMXViewsCore || {});
  Object.assign(Core, {
    _studioState: {
      mode: "custom",
      kernel: "xray",
      protocolId: "vless-reality",
      advancedOpen: false,
      showAllKernels: false,
      editingInstanceId: "",
      previewResult: null,
      draft: null,
    },

    async openCoreStudioModal(preselectedKernel, draft, modeOverride) {
      try {
        Core._proxyKernels = await UMX.api("GET", "/proxy/kernels?edition=full");
      } catch (err) {
        UMX.toast("Failed to load proxy kernel catalog: " + err.message);
        return;
      }
      const kernels = Core._proxyKernels || [];
      if (kernels.length === 0) {
        UMX.toast("No proxy kernels available");
        return;
      }
      Core._studioState.editingInstanceId = "";
      Core._studioState.mode = modeOverride === "preset" ? "preset" : "custom";
      const targetKernel =
        kernels.find((k) => k.id === preselectedKernel) ||
        kernels.find((k) => k.id === Core._studioState.kernel) ||
        kernels[0];
      Core._studioState.kernel = targetKernel.id;
      Core._studioState.showAllKernels = targetKernel.edition !== "standard";
      const curProto =
        (targetKernel.protocols || []).find((p) => p.id === (draft && draft.protocol_id)) ||
        (targetKernel.protocols || []).find((p) => p.id === Core._studioState.protocolId) ||
        (targetKernel.protocols || [])[0];
      Core._studioState.protocolId = curProto ? curProto.id : "";
      Core._studioState.previewResult = null;
      Core._studioState.draft = draft || null;
      Core.renderCoreStudioModal(draft);
    },

    async openEditProxyModal(instanceId) {
      try {
        const [kernels, draft] = await Promise.all([
          UMX.api("GET", "/proxy/kernels?edition=full"),
          UMX.api("GET", `/proxy/instances/${encodeURIComponent(instanceId)}/config`),
        ]);
        Core._proxyKernels = kernels || [];
        const targetKernel =
          Core._proxyKernels.find((k) => k.id === draft.kernel) ||
          Core._proxyKernels[0];
        if (!targetKernel) {
          UMX.toast("Adapter not found for kernel: " + draft.kernel);
          return;
        }
        Core._studioState.mode = "custom";
        Core._studioState.editingInstanceId = instanceId;
        Core._studioState.kernel = targetKernel.id;
        Core._studioState.showAllKernels = targetKernel.edition !== "standard";
        const curProto =
          (targetKernel.protocols || []).find((p) => p.id === draft.protocol_id) ||
          (targetKernel.protocols || [])[0];
        Core._studioState.protocolId = curProto ? curProto.id : "";
        Core._studioState.advancedOpen = true;
        Core._studioState.previewResult = null;
        Core._studioState.draft = draft;
        Core.renderCoreStudioModal(draft);
      } catch (err) {
        UMX.toast("Failed to load instance config: " + err.message);
      }
    },

    setStudioMode(mode) {
      Core._studioState.mode = mode === "preset" ? "preset" : "custom";
      Core._studioState.previewResult = null;
      Core.renderCoreStudioModal(Core._studioState.draft);
    },

    toggleStudioSecondaryKernels() {
      Core._studioState.showAllKernels = !Core._studioState.showAllKernels;
      Core.renderCoreStudioModal(Core._studioState.draft);
    },

    launchStudioPreset(presetId) {
      if (presetId === "naive-preset") {
        Core.openCoreStudioModal("naiveproxy", {
          kernel: "naiveproxy",
          protocol_id: "naive-https",
          port: 443,
          params: {
            transport_mode: "https",
            camouflage_mode: "file_server",
            hide_ip: true,
            hide_via: true,
            padding: true,
            enable_h3: true,
            tls_mode: "shared_cert",
          },
        }, "custom");
        return;
      }
      const meta = QUICK_PRESETS.find((x) => x.id === presetId);
      if (meta && Core.openDeployTemplateModal) {
        Core.openDeployTemplateModal(meta.id, meta.name);
      }
    },

    selectStudioKernel(kernelId) {
      if (Core._studioState.editingInstanceId) return;
      const kernels = Core._proxyKernels || [];
      const k = kernels.find((x) => x.id === kernelId);
      if (!k) return;
      Core._studioState.kernel = k.id;
      Core._studioState.protocolId = (k.protocols && k.protocols[0] && k.protocols[0].id) || "";
      Core._studioState.previewResult = null;
      Core._studioState.draft = null;
      Core.renderCoreStudioModal();
    },

    selectStudioProtocol(protocolId) {
      Core._studioState.protocolId = protocolId;
      Core._studioState.previewResult = null;
      Core._studioState.draft = null;
      Core.renderCoreStudioModal();
    },

    selectStudioTransport(netVal) {
      const draft = Core.collectCoreStudioPayload();
      draft.network = netVal;
      draft.params = Object.assign({}, draft.params || {}, { network: netVal });
      Core._studioState.draft = draft;
      Core._studioState.previewResult = null;
      Core.renderCoreStudioModal(draft);
    },

    toggleStudioAdvanced() {
      Core._studioState.advancedOpen = !Core._studioState.advancedOpen;
      const draft = Core.collectCoreStudioPayload();
      Core.renderCoreStudioModal(draft);
    },

    onStudioDynamicFieldChange() {
      const draft = Core.collectCoreStudioPayload();
      Core._studioState.previewResult = null;
      Core.renderCoreStudioModal(draft);
    },

    studioFieldValue(field, draft) {
      const k = field.key;
      if (draft && draft.params && draft.params[k] !== undefined && draft.params[k] !== null) {
        return draft.params[k];
      }
      if (draft && draft[k] !== undefined && draft[k] !== null && draft[k] !== "") {
        return draft[k];
      }
      if (field.type === "bool") {
        return String(field.default || "").toLowerCase() === "true";
      }
      return field.default !== undefined && field.default !== null ? String(field.default) : "";
    },

    studioFieldVisible(field, valuesMap) {
      const cond = field && field.visible_when;
      if (!cond || typeof cond !== "object") return true;
      for (const [depKey, allowed] of Object.entries(cond)) {
        const cur = String(valuesMap[depKey] !== undefined ? valuesMap[depKey] : "").toLowerCase();
        const ok = (allowed || []).some((v) => String(v).toLowerCase() === cur);
        if (!ok) return false;
      }
      return true;
    },

    renderStudioFieldHTML(field, val, isTrigger) {
      const id = `cs-f-${field.key}`;
      const onchangeAttr = isTrigger ? ` onchange="UMXViewsCore.onStudioDynamicFieldChange()"` : "";
      if (field.type === "bool") {
        const checked = val === true || String(val).toLowerCase() === "true";
        return `<label class="check-row cs-bool-field">
          <input type="checkbox" id="${UMX.esc(id)}" data-cs-key="${UMX.esc(field.key)}" data-cs-type="bool" ${checked ? "checked" : ""}${onchangeAttr} />
          <span>${UMX.esc(field.label)}</span>
        </label>`;
      }
      if (field.type === "select") {
        const opts = (field.options || [])
          .map((o) => `<option value="${UMX.esc(o.value)}" ${String(val) === String(o.value) ? "selected" : ""}>${UMX.esc(o.label || o.value)}</option>`)
          .join("");
        return `<label class="field">
          <span>${UMX.esc(field.label)}</span>
          <select id="${UMX.esc(id)}" data-cs-key="${UMX.esc(field.key)}" data-cs-type="select"${onchangeAttr}>${opts}</select>
        </label>`;
      }
      if (field.type === "number") {
        const minAttr = field.min !== undefined && field.min !== 0 ? ` min="${field.min}"` : "";
        const maxAttr = field.max !== undefined && field.max !== 0 ? ` max="${field.max}"` : "";
        return `<label class="field">
          <span>${UMX.esc(field.label)}</span>
          <input id="${UMX.esc(id)}" class="ltr-tech" dir="ltr" type="number" data-cs-key="${UMX.esc(field.key)}" data-cs-type="number" value="${UMX.esc(val)}" placeholder="${UMX.esc(field.placeholder || "")}"${minAttr}${maxAttr} />
        </label>`;
      }
      return `<label class="field">
        <span>${UMX.esc(field.label)}</span>
        <input id="${UMX.esc(id)}" class="ltr-tech" dir="ltr" type="text" data-cs-key="${UMX.esc(field.key)}" data-cs-type="${UMX.esc(field.type || "text")}" value="${UMX.esc(val)}" placeholder="${UMX.esc(field.placeholder || "")}" />
      </label>`;
    },

    renderCoreStudioModal(draft) {
      const kernels = Core._proxyKernels || [];
      const isEditing = !!Core._studioState.editingInstanceId;
      const mode = isEditing ? "custom" : (Core._studioState.mode === "preset" ? "preset" : "custom");

      const modeBarHTML = isEditing
        ? `<div class="card-dashed small"><strong>Editing Managed Instance: <span class="mono ltr-tech" dir="ltr">${UMX.esc(Core._studioState.editingInstanceId)}</span></strong> \u2014 Saving creates an automatic snapshot before updating the config and preserves existing secrets if left blank.</div>`
        : `<div class="row-between" style="flex-wrap:wrap;gap:8px">
             <div class="seg-control">
               <button type="button" class="seg-btn ${mode === "preset" ? "active" : ""}" onclick="UMXViewsCore.setStudioMode('preset')">Mode A: Preset Mode (6)</button>
               <button type="button" class="seg-btn ${mode === "custom" ? "active" : ""}" onclick="UMXViewsCore.setStudioMode('custom')">Mode B: Full Custom Mode</button>
             </div>
             <button type="button" class="btn btn-sm" onclick="UMX.closeModal();UMX.subTabs.proxyTab='tls';UMX.switchTab('proxy')">Proxy TLS &amp; Camouflage &rarr;</button>
           </div>`;

      if (mode === "preset") {
        const presetBody = `
          <div class="stack-md">
            ${modeBarHTML}
            <div class="card-dashed small">
              <strong>Mode A \u2014 Guided Preset Mode</strong> \u2014 One-click deployment presets covering VVR, VVT, Hysteria 2, Hy2-Hop, WireGuard, and first-class NaiveProxy. Switch to <strong>Full Custom Mode</strong> for orthogonal Kernel \u2192 Protocol \u2192 Transport \u2192 TLS/Camouflage \u2192 Routing controls.
            </div>
            <div class="grid-2">
              ${QUICK_PRESETS.map((pr, idx) => `<div class="card-strong stack-sm">
                <div class="row-between" style="gap:6px;flex-wrap:wrap">
                  <strong>${idx + 1}. ${UMX.esc(pr.name)}</strong>
                  <span class="badge ${pr.kernel === "naiveproxy" ? "badge-solid" : "badge-outline"}">${UMX.esc(pr.tag)}</span>
                </div>
                <div class="small muted">${UMX.esc(pr.desc)}</div>
                <div class="row">
                  <button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsCore.launchStudioPreset(${UMX.jsArg(pr.id)})">${pr.kernel === "naiveproxy" ? "Configure NaiveProxy" : "Configure & Deploy"}</button>
                  <button type="button" class="btn btn-sm" onclick="UMXViewsCore.openCoreStudioModal(${UMX.jsArg(pr.kernel)},null,'custom')">Customize in Mode B</button>
                </div>
              </div>`).join("")}
            </div>
          </div>`;

        UMX.openModal(
          "Core Studio \u2014 Dual-Mode Proxy Configurator",
          "Mode A: Preset Mode (6 curated presets incl. NaiveProxy)",
          presetBody,
          `<button class="btn" onclick="UMX.closeModal()">Close</button>
           <button class="btn btn-primary" onclick="UMXViewsCore.setStudioMode('custom')">Switch to Full Custom Mode</button>`,
          true
        );
        return;
      }

      const k = kernels.find((x) => x.id === Core._studioState.kernel) || kernels[0];
      if (!k) return;
      const protos = (k && k.protocols) || [];
      const p = protos.find((x) => x.id === Core._studioState.protocolId) || protos[0];
      const fields = (p && Array.isArray(p.fields)) ? p.fields : [];

      const stdKernels = kernels.filter((x) => x.edition === "standard");
      const extKernels = kernels.filter((x) => x.edition !== "standard");

      const triggerKeys = new Set();
      for (const f of fields) {
        if (f.visible_when && typeof f.visible_when === "object") {
          for (const dep of Object.keys(f.visible_when)) triggerKeys.add(dep);
        }
      }

      const valuesMap = {};
      for (const f of fields) {
        valuesMap[f.key] = Core.studioFieldValue(f, draft);
      }

      const netField = fields.find((f) => f.key === "network" && f.type === "select" && Array.isArray(f.options));
      const curNetVal = netField ? String(valuesMap.network || netField.default || "") : "";

      const visibleBasic = fields.filter((f) => f.tier !== "advanced" && Core.studioFieldVisible(f, valuesMap));
      const visibleAdv = fields.filter((f) => f.tier === "advanced" && Core.studioFieldVisible(f, valuesMap));

      const advGroups = {};
      for (const f of visibleAdv) {
        const g = f.group || "tuning";
        (advGroups[g] = advGroups[g] || []).push(f);
      }
      const advGroupKeys = Object.keys(advGroups);

      const selTag = (draft && draft.pinned_tag) || k.default_tag;
      const tagOptions = (k.available_tags || [k.default_tag])
        .map((t) => `<option value="${UMX.esc(t)}" ${t === selTag ? "selected" : ""}>${UMX.esc(t)}${t === k.default_tag ? " (default)" : ""}</option>`)
        .join("");

      const renderKernelCard = (item) => `<button type="button" class="pw-choice-card ${item.id === k.id ? "active" : ""}" onclick="UMXViewsCore.selectStudioKernel(${UMX.jsArg(item.id)})">
        <div class="row-between">
          <strong>${UMX.esc(item.id)}</strong>
          <span class="badge ${item.edition === "full" ? "badge-dashed" : "badge-outline"}">${UMX.esc(item.edition)}</span>
        </div>
        <div class="small muted">${UMX.esc(item.name)}</div>
      </button>`;

      const prev = Core._studioState.previewResult;
      const previewHTML = prev
        ? `<div class="cs-preview-pane stack-sm">
             <div class="row-between" style="flex-wrap:wrap;gap:6px">
               <strong>Live Config Preview: <code class="ltr-tech" dir="ltr">${UMX.esc(prev.config_file)}</code></strong>
               <button type="button" class="btn btn-sm" onclick="UMXViewsCore.clearStudioPreview()">Hide Preview</button>
             </div>
             ${(prev.warnings || []).map((w) => `<div class="alert-box small">${UMX.esc(w)}</div>`).join("")}
             <pre class="code-box ltr-tech" dir="ltr" style="max-height:220px;overflow:auto">${UMX.esc(prev.config_content || "")}</pre>
             ${prev.client_json ? `<div class="small"><span class="muted">Client Config JSON (NaiveProxy / Portable):</span><pre class="code-box ltr-tech" dir="ltr" style="max-height:140px;overflow:auto;margin-top:4px">${UMX.esc(prev.client_json)}</pre></div>` : ""}
             ${prev.share_uri ? `<div class="small"><span class="muted">Preview Share URI:</span><div class="code-box ltr-tech" dir="ltr" style="word-break:break-all;margin-top:4px">${UMX.esc(prev.share_uri)}</div></div>` : ""}
             ${(prev.notes || []).map((n) => `<div class="small muted">\u2022 ${UMX.esc(n)}</div>`).join("")}
           </div>`
        : "";

      const bodyHTML = `
        <div class="stack-md">
          ${modeBarHTML}

          <div>
            <div class="row-between" style="margin-bottom:6px;flex-wrap:wrap;gap:6px">
              <div class="pw-step-head" style="margin:0"><span class="pw-step-num">1</span><span>Kernel (${stdKernels.length} Primary${extKernels.length > 0 ? ` + ${extKernels.length} More/Legacy` : ""})</span></div>
              ${extKernels.length > 0 && !isEditing ? `<button type="button" class="btn btn-sm" onclick="UMXViewsCore.toggleStudioSecondaryKernels()">${Core._studioState.showAllKernels ? "Hide More & Legacy (8)" : `Show More & Legacy (${extKernels.length})`}</button>` : ""}
            </div>
            <div class="pw-choice-grid">
              ${
                isEditing
                  ? `<button type="button" class="pw-choice-card active" disabled>
                       <div class="row-between"><strong>${UMX.esc(k.id)}</strong><span class="badge badge-solid">Locked</span></div>
                       <div class="small muted">${UMX.esc(k.name)}</div>
                     </button>`
                  : stdKernels.map(renderKernelCard).join("")
              }
            </div>
            ${
              !isEditing && Core._studioState.showAllKernels && extKernels.length > 0
                ? `<div class="small muted" style="margin:8px 0 4px">Secondary &amp; Legacy Kernels (${extKernels.length})</div>
                   <div class="pw-choice-grid">${extKernels.map(renderKernelCard).join("")}</div>`
                : ""
            }
            <div class="grid-2" style="margin-top:8px">
              <div class="small muted" style="align-self:center">${UMX.esc(k.summary)}</div>
              <label class="field"><span>Pinned Image Tag</span><select id="cs-tag">${tagOptions}</select></label>
            </div>
          </div>

          <div>
            <div class="pw-step-head"><span class="pw-step-num">2</span><span>Inbound Protocol (${protos.length}) &amp; Transport</span></div>
            <div class="pw-choice-grid">
              ${protos
                .map(
                  (pr) => `<button type="button" class="pw-choice-card ${pr.id === p.id ? "active" : ""}" onclick="UMXViewsCore.selectStudioProtocol(${UMX.jsArg(pr.id)})">
                    <div class="row-between"><strong>${UMX.esc(pr.name)}</strong></div>
                    <div class="mono small muted ltr-tech" dir="ltr">${UMX.esc(pr.transport.toUpperCase())} \u00b7 :${pr.default_port} \u00b7 ${UMX.esc(pr.security)}</div>
                  </button>`
                )
                .join("")}
            </div>
            ${
              netField
                ? `<div class="row" style="margin-top:8px;flex-wrap:wrap;gap:6px">
                     <span class="small muted">Transport:</span>
                     ${netField.options.map((o) => `<button type="button" class="btn btn-sm ${curNetVal === o.value ? "btn-primary" : ""}" onclick="UMXViewsCore.selectStudioTransport(${UMX.jsArg(o.value)})">${UMX.esc(o.label || o.value)}</button>`).join("")}
                   </div>`
                : ""
            }
            ${p ? `<div class="small muted" style="margin-top:6px">${UMX.esc(p.summary)}</div>` : ""}
            <div class="grid-3" style="margin-top:8px">
              <label class="field"><span>Node / Instance Name (blank = auto)</span><input id="cs-name" class="ltr-tech" dir="ltr" value="${UMX.esc((draft && draft.node_name) || "")}" placeholder="e.g. edge-main" ${isEditing ? "disabled" : ""} /></label>
              <label class="field"><span>Server Domain or Public IP (blank = auto)</span><input id="cs-domain" class="ltr-tech" dir="ltr" value="${UMX.esc((draft && draft.domain) || "")}" placeholder="Auto-detect host IP if blank" /></label>
              <label class="field"><span>External Port</span><input id="cs-port" class="ltr-tech" dir="ltr" type="number" value="${(draft && draft.port) || (p ? p.default_port : 443)}" /></label>
            </div>
          </div>

          <div>
            <div class="row-between" style="margin-bottom:8px;flex-wrap:wrap;gap:8px">
              <div class="pw-step-head" style="margin:0"><span class="pw-step-num">3</span><span>TLS / REALITY / Camouflage, Routing &amp; Parameters</span></div>
              ${
                visibleAdv.length > 0
                  ? `<button type="button" class="btn btn-sm" onclick="UMXViewsCore.toggleStudioAdvanced()">${Core._studioState.advancedOpen ? "Hide Advanced Settings" : `Show Advanced Settings (${visibleAdv.length})`}</button>`
                  : ""
              }
            </div>
            <div class="card stack-sm">
              <div class="grid-2">
                ${visibleBasic.map((f) => Core.renderStudioFieldHTML(f, valuesMap[f.key], triggerKeys.has(f.key))).join("")}
              </div>

              ${
                Core._studioState.advancedOpen && advGroupKeys.length > 0
                  ? `<div class="cs-adv-box stack-sm">
                      ${advGroupKeys
                        .map(
                          (gKey) => `<div class="stack-xs">
                            <div class="cs-group-head">${UMX.esc(GROUP_TITLES[gKey] || gKey)}</div>
                            <div class="grid-2">
                              ${advGroups[gKey].map((f) => Core.renderStudioFieldHTML(f, valuesMap[f.key], triggerKeys.has(f.key))).join("")}
                            </div>
                          </div>`
                        )
                        .join("")}
                    </div>`
                  : ""
              }

              <div class="row" style="padding-top:4px;border-top:1px dashed var(--border)">
                <label class="check-row"><input type="checkbox" id="cs-autostart" ${!draft || draft.auto_start !== false ? "checked" : ""} /> ${isEditing ? "Reload container immediately after saving" : "Start container and bind port immediately"}</label>
              </div>
            </div>
          </div>

          ${previewHTML}
        </div>`;

      UMX.openModal(
        isEditing ? `Edit Proxy Config: ${Core._studioState.editingInstanceId}` : "Core Studio \u2014 Dual-Mode Proxy Configurator",
        `Kernel: ${k.id} \u2192 Protocol: ${p ? p.name : ""}`,
        bodyHTML,
        `<button class="btn" onclick="UMX.closeModal()">Cancel</button>
         <button class="btn" onclick="UMXViewsCore.previewCoreStudioBuild()">Preview Config</button>
         <button class="btn btn-primary" onclick="UMXViewsCore.submitCoreStudioBuild()">${isEditing ? "Save &amp; Update Config" : "Check Conflicts &amp; Build"}</button>`,
        true
      );
    },

    clearStudioPreview() {
      Core._studioState.previewResult = null;
      const draft = Core.collectCoreStudioPayload();
      Core.renderCoreStudioModal(draft);
    },

    collectCoreStudioPayload() {
      const val = (id) => {
        const el = document.getElementById(id);
        return el ? el.value.trim() : "";
      };
      const chk = (id, defVal) => {
        const el = document.getElementById(id);
        return el ? !!el.checked : !!defVal;
      };
      const params = Object.assign({}, (Core._studioState.draft && Core._studioState.draft.params) || {});
      document.querySelectorAll("[data-cs-key]").forEach((el) => {
        const key = el.getAttribute("data-cs-key");
        const typ = el.getAttribute("data-cs-type") || "text";
        if (!key) return;
        if (typ === "bool") {
          params[key] = !!el.checked;
        } else if (typ === "number") {
          params[key] = parseInt(el.value || "0", 10) || 0;
        } else {
          params[key] = el.value.trim();
        }
      });

      const payload = {
        kernel: Core._studioState.kernel,
        protocol_id: Core._studioState.protocolId,
        node_name: val("cs-name"),
        pinned_tag: val("cs-tag"),
        domain: val("cs-domain"),
        port: parseInt(val("cs-port") || "0", 10) || 0,
        network: typeof params.network === "string" ? params.network : "",
        path: typeof params.path === "string" ? params.path : "",
        sni: typeof params.sni === "string" ? params.sni : "",
        fingerprint: typeof params.fingerprint === "string" ? params.fingerprint : "",
        custom_uuid: typeof params.custom_uuid === "string" ? params.custom_uuid : "",
        custom_password: typeof params.custom_password === "string" ? params.custom_password : "",
        method: typeof params.method === "string" ? params.method : "",
        enable_obfs: !!params.enable_obfs,
        obfs_password: typeof params.obfs_password === "string" ? params.obfs_password : "",
        enable_hopping: !!params.enable_hopping,
        hop_start_port: Number(params.hop_start_port) || 0,
        hop_end_port: Number(params.hop_end_port) || 0,
        shared_cert_host: typeof params.shared_cert_host === "string" ? params.shared_cert_host : "",
        camouflage_site: typeof params.camouflage_site === "string" ? params.camouflage_site : (typeof params.masquerade_url === "string" ? params.masquerade_url : ""),
        block_cn: params.block_cn !== false,
        wireguard_peers: Number(params.wireguard_peers) || 3,
        auto_start: chk("cs-autostart", true),
        params,
      };
      Core._studioState.draft = payload;
      return payload;
    },

    async previewCoreStudioBuild() {
      const payload = Core.collectCoreStudioPayload();
      try {
        Core._studioState.previewResult = await UMX.api("POST", "/proxy/preview", payload);
        Core.renderCoreStudioModal(payload);
      } catch (err) {
        UMX.toast("Preview failed: " + err.message);
      }
    },

    async submitCoreStudioBuild(overridePayload) {
      const payload = overridePayload || Core.collectCoreStudioPayload();
      const editId = Core._studioState.editingInstanceId;
      if (editId) {
        try {
          await UMX.api("PUT", `/proxy/instances/${encodeURIComponent(editId)}/config`, Object.assign({}, payload, { auto_reload: !!payload.auto_start }));
          Core._studioState.editingInstanceId = "";
          Core._studioState.previewResult = null;
          Core._studioState.draft = null;
          UMX.closeModal();
          UMX.toast(`Updated config for ${editId}`);
          await UMX.renderActiveTab();
        } catch (err) {
          UMX.toast("Config update failed: " + err.message);
        }
        return;
      }
      if (!payload.overwrite_docker && !payload.overwrite_port) {
        try {
          const pre = await UMX.api("POST", "/proxy/preflight", payload);
          if (pre && pre.has_conflicts) {
            Core.openConflictOverwriteModal(
              pre,
              (owDocker, owPort) => {
                Core.submitCoreStudioBuild(Object.assign({}, payload, { overwrite_docker: owDocker, overwrite_port: owPort }));
              },
              () => Core.renderCoreStudioModal(payload)
            );
            return;
          }
        } catch {}
      }

      try {
        const res = await UMX.api("POST", "/proxy/build", payload);
        Core._studioState.previewResult = null;
        Core._studioState.draft = null;
        await Core.showDeployResultModal(`Build Complete: ${payload.kernel} / ${payload.protocol_id}`, res);
        await UMX.renderActiveTab();
      } catch (err) {
        if (err.status === 409 && err.code === "DEPLOY_CONFLICT" && err.payload && err.payload.conflicts) {
          UMX.toast(err.message || "Conflicts detected; confirm overwrite options");
          Core.openConflictOverwriteModal(
            err.payload.conflicts,
            (owDocker, owPort) => {
              Core.submitCoreStudioBuild(Object.assign({}, payload, { overwrite_docker: owDocker, overwrite_port: owPort }));
            },
            () => Core.renderCoreStudioModal(payload)
          );
          return;
        }
        UMX.toast("Build failed: " + err.message);
      }
    },
  });
})();
