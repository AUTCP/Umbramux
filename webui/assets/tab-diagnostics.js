(function () {
  "use strict";

  const Ops = (window.UMXViewsOps = window.UMXViewsOps || {});
  Object.assign(Ops, {
    async exportCoreSpec() {
      try {
        const doc = await UMX.api("GET", "/spec/export");
        document.getElementById("core-spec-editor").value = JSON.stringify(doc, null, 2);
        UMX.toast("Exported core/v1 spec");
      } catch (err) {
        UMX.toast("Export failed: " + err.message);
      }
    },

    async showCoreSpecSchema() {
      try {
        const schema = await UMX.api("GET", "/spec/schema");
        const box = document.getElementById("core-spec-out");
        box.textContent = JSON.stringify(schema, null, 2);
        box.classList.remove("hidden");
      } catch (err) {
        UMX.toast("Schema load failed: " + err.message);
      }
    },

    async validateCoreSpec(strict) {
      try {
        const doc = JSON.parse(document.getElementById("core-spec-editor").value || "{}");
        const rep = await UMX.api("POST", "/spec/validate" + (strict ? "?strict=true" : ""), doc);
        const box = document.getElementById("core-spec-out");
        box.textContent = JSON.stringify(rep, null, 2);
        box.classList.remove("hidden");
        UMX.toast(rep.valid ? "Spec validation passed" : "Spec validation failed; see details below");
      } catch (err) {
        UMX.toast("Validation failed: " + err.message);
      }
    },

    async diffCoreSpec() {
      try {
        const doc = JSON.parse(document.getElementById("core-spec-editor").value || "{}");
        const rep = await UMX.api("POST", "/spec/diff", { document: doc });
        const box = document.getElementById("core-spec-out");
        box.textContent = JSON.stringify(rep, null, 2);
        box.classList.remove("hidden");
      } catch (err) {
        UMX.toast("Diff failed: " + err.message);
      }
    },

    async openSpecHistory() {
      try {
        const list = await UMX.api("GET", "/spec/history");
        const rows = (list || [])
          .map(
            (s) => `<tr>
              <td class="mono small">${UMX.esc(s.id)}</td>
              <td class="small muted">${UMX.fmtTime(s.created_at)}</td>
              <td class="small">${UMX.esc(s.note)}</td>
              <td class="mono small">P:${s.ports} D:${s.domains} W:${s.workloads}</td>
              <td class="right"><button class="btn btn-sm btn-primary" onclick="UMXViewsOps.rollbackSpec(${UMX.jsArg(s.id)})">Rollback</button></td>
            </tr>`
          )
          .join("") || `<tr><td colspan="5" class="muted">No spec snapshots yet</td></tr>`;
        UMX.openModal("Core Spec Snapshots (core/v1)", "Automatic snapshot saved prior to every apply for atomic rollback", `<div class="table-wrap"><table><thead><tr><th>Snapshot ID</th><th>Created</th><th>Note</th><th>Size</th><th class="right">Action</th></tr></thead><tbody>${rows}</tbody></table></div>`, "", true);
      } catch (err) {
        UMX.toast("Failed to load snapshots: " + err.message);
      }
    },

    async rollbackSpec(snapshotID) {
      if (!confirm("Roll back to snapshot " + snapshotID + " and hot-reload port manager?")) return;
      try {
        await UMX.api("POST", "/spec/rollback", { snapshot_id: snapshotID, reload: true });
        UMX.closeModal();
        UMX.toast("Rolled back to snapshot " + snapshotID);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Rollback failed: " + err.message);
      }
    },

    async applyCoreSpec() {
      const dryRun = !!(document.getElementById("spec-opt-dryrun") && document.getElementById("spec-opt-dryrun").checked);
      const strict = !!(document.getElementById("spec-opt-strict") && document.getElementById("spec-opt-strict").checked);
      const prunePorts = !!(document.getElementById("spec-opt-prune-ports") && document.getElementById("spec-opt-prune-ports").checked);
      const pruneDomains = !!(document.getElementById("spec-opt-prune-domains") && document.getElementById("spec-opt-prune-domains").checked);
      const reconcileWL = !!(document.getElementById("spec-opt-reconcile-wl") && document.getElementById("spec-opt-reconcile-wl").checked);
      if (!dryRun && !confirm("Apply this core/v1 spec? (An automatic rollback snapshot is created first.)")) return;
      try {
        const doc = JSON.parse(document.getElementById("core-spec-editor").value || "{}");
        const rep = await UMX.api("POST", "/spec/apply", {
          document: doc,
          dry_run: dryRun,
          strict,
          prune_ports: prunePorts,
          prune_domains: pruneDomains,
          reconcile_workloads: reconcileWL,
          reload: !dryRun,
        });
        const box = document.getElementById("core-spec-out");
        box.textContent = JSON.stringify(rep, null, 2);
        box.classList.remove("hidden");
        if (dryRun) {
          UMX.toast("Dry-run complete (no changes written)");
          return;
        }
        UMX.toast(
          rep && rep.restart_required
            ? "Spec applied (restart umbramux-portd / umbramux-core to apply listener changes; snapshot: " + (rep.snapshot_id || "OK") + ")"
            : "Spec applied (snapshot: " + (rep.snapshot_id || "OK") + ")"
        );
        if (UMX.activeServer === "local") {
          const newPath = doc && doc.panel && doc.panel.panel_path;
          if (newPath && newPath !== UMX.basePath) {
            window.location.href = newPath + "/settings";
            return;
          }
          try {
            UMX.me = await UMX.api("GET", "/auth/me", undefined, { localOnly: true, ignoreAuthRedirect: true });
          } catch {}
        }
      } catch (err) {
        UMX.toast("Apply failed: " + err.message);
      }
    },

    openCertUploadModal() {
      UMX.openModal(
        "Upload Custom Domain or IP Certificate",
        "Keypair matching is verified and stored under /opt/umbramux/certs/<domain-or-ip>/",
        `<div class="stack-sm">
          <label class="field"><span>Domain or Public IP</span><input id="up-dom" placeholder="example.com or 203.0.113.10" /></label>
          <label class="field"><span>Certificate Chain PEM (fullchain.pem)</span><textarea id="up-cert" rows="5" placeholder="-----BEGIN CERTIFICATE-----"></textarea></label>
          <label class="field"><span>Private Key PEM (privkey.pem)</span><textarea id="up-key" rows="5" placeholder="-----BEGIN PRIVATE KEY-----"></textarea></label>
        </div>`,
        `<button class="btn" onclick="UMX.closeModal()">Cancel</button>
         <button class="btn btn-primary" onclick="UMXViewsOps.submitCertUpload()">Validate &amp; Save</button>`
      );
    },

    async submitCertUpload() {
      try {
        await UMX.api("POST", "/certs/upload", {
          domain: document.getElementById("up-dom").value.trim(),
          cert_pem: document.getElementById("up-cert").value,
          key_pem: document.getElementById("up-key").value,
        });
        UMX.closeModal();
        UMX.toast("Certificate imported into shared store");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Import failed: " + err.message);
      }
    },

    async renewCerts() {
      try {
        const rep = await UMX.api("POST", "/certs/renew");
        UMX.toast(`Renewal check done: checked ${rep.checked}, renewed ${(rep.renewed || []).length}`);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Renewal failed: " + err.message);
      }
    },

    async deleteCert(id) {
      if (!confirm("Remove this certificate record from the cert store?")) return;
      try {
        await UMX.api("DELETE", `/certs/${encodeURIComponent(id)}`);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Delete failed: " + err.message);
      }
    },

    async harden(action) {
      try {
        await UMX.api("POST", `/security/harden/${action}`);
        if (action === "panel-localhost" || action === "panel-https") {
          UMX.toast("Panel hardening applied; restart umbramux-portd / umbramux-core to apply new listener");
        } else if (action === "ban-cn") {
          UMX.toast("Egress filter injected; restart affected proxy containers to apply");
        } else {
          UMX.toast("Hardening applied: " + action);
        }
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Hardening failed: " + err.message);
      }
    },

    async enableBBR() {
      try {
        await UMX.api("POST", "/security/bbr/enable");
        UMX.toast("TCP BBR + fq tuning applied");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Enable BBR failed: " + err.message);
      }
    },

    toggleRawBox(id, btnEl) {
      const box = document.getElementById(id);
      if (!box) return;
      const nowHidden = box.classList.toggle("hidden");
      if (btnEl) {
        btnEl.textContent = nowHidden ? "Show Raw Output" : "Hide Raw Output";
      }
    },

    setDiagMode(mode) {
      if (Ops._diagBusy) {
        UMX.toast("A diagnostic test is currently running; please wait");
        return;
      }
      Ops._diagMode = mode === "detail" ? "detail" : "overview";
      UMX.renderActiveTab();
    },

    setDiagRawDefault(open) {
      Ops._diagRawOpen = !!open;
      const rawBox = document.getElementById("diag-raw-output");
      const btn = document.getElementById("diag-raw-toggle-btn");
      if (rawBox) {
        rawBox.classList.toggle("hidden", !Ops._diagRawOpen);
      }
      if (btn) {
        btn.textContent = Ops._diagRawOpen ? "Hide Raw Output" : "Show Raw Output";
      }
    },

    async probeSNI() {
      const dom = document.getElementById("sni-probe-dom").value.trim();
      if (!dom) return;
      const btn = document.getElementById("sni-probe-btn");
      const sumEl = document.getElementById("sni-probe-summary");
      const out = document.getElementById("sni-probe-out");
      if (btn) {
        btn.disabled = true;
        btn.textContent = "Probing...";
      }
      try {
        const res = await UMX.api("GET", `/security/probe-sni?domain=${encodeURIComponent(dom)}`);
        const ok = !!(res && res.suitable);
        if (sumEl) {
          sumEl.innerHTML = `
            <div class="verdict-banner ${ok ? "verdict-good" : "verdict-bad"}" style="padding:10px 12px">
              <div class="row-between">
                <div class="row">
                  <span class="badge ${ok ? "badge-solid" : "badge-dashed"}">${ok ? "Suitable" : "Not Recommended"}</span>
                  <strong>${UMX.esc(res.domain || dom)}</strong>
                </div>
                <button class="btn btn-sm" onclick="UMXViewsOps.toggleRawBox('sni-probe-out', this)">Show Raw JSON</button>
              </div>
              <div class="small muted">TLS: ${UMX.esc(res.tls_version || "\u2014")} \u00b7 ALPN: ${UMX.esc(res.alpn || "\u2014")} \u00b7 Latency: ${res.latency_ms || 0} ms${res.reason ? " \u00b7 " + UMX.esc(res.reason) : ""}</div>
            </div>`;
          sumEl.classList.remove("hidden");
        }
        if (out) {
          out.textContent = JSON.stringify(res, null, 2);
          out.classList.add("hidden");
        }
      } catch (err) {
        UMX.toast("Probe failed: " + err.message);
      } finally {
        if (btn) {
          btn.disabled = false;
          btn.textContent = "Probe SNI";
        }
      }
    },

    beginDiagTask(title, etaLabel, initialStage) {
      if (Ops._diagBusy) {
        UMX.toast("A diagnostic test is already running");
        return false;
      }
      Ops._diagBusy = true;
      Ops._diagStartMs = Date.now();
      document.querySelectorAll(".diag-action-btn").forEach((el) => { el.disabled = true; });
      const card = document.getElementById("diag-progress-card");
      if (card) card.classList.remove("hidden");
      Ops.updateDiagProgress(title, etaLabel, initialStage, 12);
      if (Ops._diagTimer) clearInterval(Ops._diagTimer);
      Ops._diagTimer = setInterval(() => {
        const el = document.getElementById("diag-prog-elapsed");
        if (el) {
          const sec = Math.max(0, Math.floor((Date.now() - Ops._diagStartMs) / 1000));
          el.textContent = `Elapsed ${sec}s`;
        }
      }, 500);
      return true;
    },

    updateDiagProgress(title, etaLabel, stageText, pct) {
      Ops._diagProgressState = { title, etaLabel, stageText, pct };
      const tEl = document.getElementById("diag-prog-title");
      const etaEl = document.getElementById("diag-prog-eta");
      const stEl = document.getElementById("diag-prog-stage");
      const barEl = document.getElementById("diag-prog-bar");
      if (tEl && title) tEl.textContent = title;
      if (etaEl && etaLabel) etaEl.textContent = "Est: " + etaLabel;
      if (stEl && stageText) stEl.textContent = stageText;
      if (barEl && typeof pct === "number") barEl.style.width = Math.max(8, Math.min(98, pct)) + "%";
    },

    endDiagTask() {
      Ops._diagBusy = false;
      Ops._diagProgressState = null;
      if (Ops._diagTimer) {
        clearInterval(Ops._diagTimer);
        Ops._diagTimer = null;
      }
      document.querySelectorAll(".diag-action-btn").forEach((el) => { el.disabled = false; });
      const card = document.getElementById("diag-progress-card");
      if (card) card.classList.add("hidden");
    },

    renderDiagResult(title, visualHTML, rawObj) {
      Ops._lastDiagRender = { title, visualHTML, rawObj };
      const host = document.getElementById("diag-result-host");
      if (!host) return;
      const rawText = typeof rawObj === "string" ? rawObj : JSON.stringify(rawObj, null, 2);
      const showRaw = !!Ops._diagRawOpen;
      host.innerHTML = `
        <div class="stack-md">
          ${visualHTML}
          <div class="card stack-sm">
            <div class="raw-toggle-bar" style="padding-top:0;border-top:none">
              <div>
                <strong>Raw Output (${UMX.esc(title)})</strong>
                <span class="small muted"> \u00b7 Full unmodified JSON payload for troubleshooting</span>
              </div>
              <div class="row">
                <button type="button" class="btn btn-sm" id="diag-raw-toggle-btn" onclick="UMXViewsOps.toggleRawBox('diag-raw-output', this)">${showRaw ? "Hide Raw Output" : "Show Raw Output"}</button>
                <button type="button" class="btn btn-sm" onclick="UMX.copyText(document.getElementById('diag-raw-output').textContent)">Copy Raw JSON</button>
              </div>
            </div>
            <pre id="diag-raw-output" class="code-box ${showRaw ? "" : "hidden"}">${UMX.esc(rawText)}</pre>
          </div>
        </div>`;
    },

    buildIPQualityVisual(r) {
      const originMap = { native: "Native IP (RIR == Usage)", broadcast: "Broadcast IP (Cross-Region)", unknown: "Unknown Origin" };
      const ispMap = { dual_isp: "Dual ISP (Residential-grade)", single_isp: "Single ISP (Commercial/ISP)", hosting: "Datacenter (Hosting)", unknown: "Unknown Type" };
      const riskScore = typeof r.risk_score === "number" && r.risk_score >= 0 ? r.risk_score : -1;
      let vCls = "verdict-good", vBadge = "Good", vTitle = "Low IP risk score; suitable for daily use";
      if (r.is_abuser || riskScore > 60) {
        vCls = "verdict-bad"; vBadge = "High Risk"; vTitle = "Elevated risk score or abuse history; expect captchas or blocks on strict sites";
      } else if (r.is_datacenter || r.ip_origin_type === "broadcast" || riskScore > 25) {
        vCls = "verdict-warn"; vBadge = "Standard DC"; vTitle = "Standard datacenter/broadcast IP; works for proxying, strict services may challenge";
      }
      const providers = (r.providers || []).map((p) => `<span class="badge ${p.ok ? "badge-solid" : "badge-dashed"}" title="${UMX.esc(p.detail)}">${UMX.esc(p.provider)} ${p.ok ? "\u2713" : "\u2715"}</span>`).join(" ");
      return `
        <div class="verdict-banner ${vCls}">
          <div class="row-between">
            <div class="row">
              <span class="badge ${vCls === "verdict-good" ? "badge-solid" : "badge-dashed"}">${vBadge}</span>
              <span class="verdict-title">${vTitle}</span>
            </div>
            <span class="mono small muted">${UMX.esc(r.ip || "\u2014")} ${r.cached ? "(24h cache)" : "(live)"}</span>
          </div>
          <div class="grid-4">
            <div class="card" style="padding:10px">
              <div class="metric-label">Location &amp; Origin</div>
              <div><strong>${UMX.esc(r.usage_country || "\u2014")} ${UMX.esc(r.usage_city || "")}</strong></div>
              <div class="small muted">${UMX.esc(originMap[r.ip_origin_type] || r.ip_origin_type || "\u2014")} (Reg: ${UMX.esc(r.registered_country || "\u2014")})</div>
            </div>
            <div class="card" style="padding:10px">
              <div class="metric-label">ISP / Hosting Type</div>
              <div><strong>${UMX.esc(ispMap[r.isp_classification] || r.isp_classification || "\u2014")}</strong></div>
              <div class="small muted">${UMX.esc(r.organization || "\u2014")}</div>
            </div>
            <div class="card" style="padding:10px">
              <div class="metric-label">Composite Risk Score</div>
              <div class="metric-val" style="font-size:20px">${riskScore >= 0 ? riskScore + " / 100" : "\u2014"}</div>
              <div class="bar-track" style="margin-top:6px"><div class="bar-fill" style="width:${riskScore >= 0 ? Math.min(100, riskScore) : 0}%"></div></div>
            </div>
            <div class="card" style="padding:10px">
              <div class="metric-label">BGP Route &amp; ASN</div>
              <div class="mono"><strong>${UMX.esc(r.asn || "\u2014")}</strong></div>
              <div class="mono small muted">${UMX.esc((r.bgp && r.bgp.prefix) || "\u2014")} (${UMX.esc(r.rir || "\u2014")})</div>
            </div>
          </div>
          <div class="row small">
            <span class="muted">Sources:</span>${providers || '<span class="muted">\u2014</span>'}
          </div>
        </div>`;
    },

    buildExternalProbeVisual(r) {
      const nodes = Array.isArray(r.nodes) ? r.nodes : [];
      const maxRTT = Math.max(100, ...nodes.map((n) => Number(n.avg_rtt_ms || 0)));
      const vCls = r.error ? "verdict-bad" : r.verdict === "good" ? "verdict-good" : r.verdict === "bad" ? "verdict-bad" : "verdict-warn";
      const vBadge = r.error ? "Probe Error" : r.verdict === "good" ? "Healthy" : r.verdict === "bad" ? "Unreachable" : "Partial";
      const rows = nodes
        .map((n) => {
          const rtt = Number(n.avg_rtt_ms || 0);
          const pct = n.reachable ? Math.max(4, Math.min(100, Math.round((rtt / maxRTT) * 100))) : 0;
          return `
            <div class="diag-bar-row">
              <div>
                <strong>${UMX.esc(n.country || "??")} ${UMX.esc(n.city || "")}</strong>
                <div class="small muted">${UMX.esc(n.network || "")}</div>
              </div>
              <div class="bar-track"><div class="bar-fill" style="width:${pct}%"></div></div>
              <div class="right mono">
                ${n.reachable ? `<strong>${rtt.toFixed(1)} ms</strong> <span class="muted small">(${Number(n.loss_pct || 0).toFixed(0)}% loss)</span>` : `<span class="badge badge-dashed">Unreachable</span>`}
              </div>
            </div>`;
        })
        .join("");

      return `
        <div class="verdict-banner ${vCls}">
          <div class="row-between">
            <div class="row">
              <span class="badge ${r.verdict === "good" ? "badge-solid" : "badge-dashed"}">${vBadge}</span>
              <span class="verdict-title">${UMX.esc(r.verdict_label || r.error || "Probe complete")}</span>
            </div>
            <span class="mono small muted">${UMX.esc(r.provider || "")}${r.fallback_used ? " (fallback)" : ""} \u00b7 ${UMX.esc(String(r.type || "ping").toUpperCase())}${r.type === "tcp" ? ":" + UMX.esc(String(r.port || 443)) : ""}</span>
          </div>
          <div class="grid-4">
            <div class="card" style="padding:10px"><div class="metric-label">Reachable Probes</div><div class="metric-val" style="font-size:20px">${r.reachable_nodes || 0} / ${r.total_nodes || 0}</div></div>
            <div class="card" style="padding:10px"><div class="metric-label">Fastest Region</div><div class="mono"><strong>${UMX.esc(r.fastest_node || "\u2014")}</strong></div></div>
            <div class="card" style="padding:10px"><div class="metric-label">Average RTT</div><div class="metric-val" style="font-size:20px">${r.avg_rtt_ms ? Number(r.avg_rtt_ms).toFixed(1) + " ms" : "\u2014"}</div></div>
            <div class="card" style="padding:10px"><div class="metric-label">Average Loss</div><div class="metric-val" style="font-size:20px">${Number(r.avg_loss_pct || 0).toFixed(1)}%</div></div>
          </div>
          <div class="card" style="padding:10px 14px">
            <div class="small muted" style="margin-bottom:6px">Regional Latency Chart (sorted fastest to slowest):</div>
            ${rows || '<div class="small muted">No probe data returned</div>'}
          </div>
        </div>`;
    },

    buildUnlocksVisual(list) {
      const items = Array.isArray(list) ? list : [];
      const unlocked = items.filter((x) => x.status === "unlocked").length;
      const partial = items.filter((x) => x.status === "originals_only" || x.status === "login_required").length;
      const blocked = items.length - unlocked - partial;
      let vCls = "verdict-good", vBadge = "Good Unlocks", vTitle = `${unlocked}/${items.length} platforms fully unlocked`;
      if (unlocked === 0) {
        vCls = "verdict-bad"; vBadge = "Restricted"; vTitle = `0/${items.length} platforms unlocked; IP appears restricted or offline`;
      } else if (blocked >= Math.ceil(items.length / 2)) {
        vCls = "verdict-warn"; vBadge = "Partial"; vTitle = `${unlocked}/${items.length} unlocked, ${partial} partial/login, ${blocked} restricted`;
      }
      const statusLabel = {
        unlocked: { text: "Unlocked", solid: true },
        originals_only: { text: "Originals Only", solid: false },
        login_required: { text: "Login Req", solid: false },
        challenged_or_blocked: { text: "WAF / Block", solid: false },
        blocked: { text: "Blocked", solid: false },
        error: { text: "Error", solid: false },
      };
      return `
        <div class="verdict-banner ${vCls}">
          <div class="row-between">
            <div class="row">
              <span class="badge ${vCls === "verdict-good" ? "badge-solid" : "badge-dashed"}">${vBadge}</span>
              <span class="verdict-title">${vTitle}</span>
            </div>
            <span class="mono small muted">Unlocked ${unlocked} \u00b7 Partial ${partial} \u00b7 Restricted ${blocked}</span>
          </div>
          <div class="unlock-grid">
            ${items
              .map((it) => {
                const st = statusLabel[it.status] || { text: it.status, solid: false };
                return `
                  <div class="unlock-item">
                    <div class="row-between">
                      <strong>${UMX.esc(it.name || it.id)}</strong>
                      <div class="row" style="gap:6px">
                        ${it.region ? `<span class="badge badge-outline">${UMX.esc(it.region)}</span>` : ""}
                        <span class="badge ${st.solid ? "badge-solid" : "badge-dashed"}">${UMX.esc(st.text)}</span>
                      </div>
                    </div>
                    <div class="small muted">${UMX.esc(it.note || "")} ${it.latency_ms ? `<span class="mono">(${it.latency_ms} ms)</span>` : ""}</div>
                  </div>`;
              })
              .join("")}
          </div>
        </div>`;
    },

    buildNextTraceVisual(r) {
      const routes = Array.isArray(r.routes) ? r.routes : [];
      const vCls = !r.success ? "verdict-bad" : r.verdict === "good" ? "verdict-good" : "verdict-warn";
      const vBadge = !r.success ? "Trace Failed" : r.verdict === "good" ? "Premium Route" : "Standard Backbone";
      return `
        <div class="verdict-banner ${vCls}">
          <div class="row-between">
            <div class="row">
              <span class="badge ${r.success && r.verdict === "good" ? "badge-solid" : "badge-dashed"}">${vBadge}</span>
              <span class="verdict-title">${UMX.esc(r.verdict_label || r.error || "Return trace complete")}</span>
            </div>
            <span class="mono small muted">Tool: ${UMX.esc(r.tool || "\u2014")}</span>
          </div>
          <div class="table-wrap">
            <table>
              <thead><tr><th>Carrier (Unicast Target)</th><th>Status</th><th>Backbone Classification</th><th>Hops / RTT</th><th>Detected ASNs / Key Hops</th></tr></thead>
              <tbody>
                ${routes
                  .map(
                    (rt) => `<tr>
                      <td><strong>${UMX.esc(rt.carrier)}</strong><div class="mono small muted">${UMX.esc(rt.city || "")} ${UMX.esc(rt.reference_ip)}</div></td>
                      <td><span class="badge ${rt.success ? "badge-solid" : "badge-dashed"}">${rt.success ? "OK" : "Fail"}</span></td>
                      <td><strong>${UMX.esc(rt.backbone_class || "\u2014")}</strong>${rt.error ? `<div class="small muted">${UMX.esc(rt.error)}</div>` : ""}</td>
                      <td class="mono small">${rt.hop_count || 0} hops${rt.avg_rtt_ms ? ` \u00b7 ${Number(rt.avg_rtt_ms).toFixed(1)} ms` : ""}</td>
                      <td class="mono small">${(rt.detected_asns || []).length ? UMX.esc(rt.detected_asns.join(", ")) + "<br/>" : ""}<span class="muted">${UMX.esc((rt.key_hops || []).slice(0, 4).join(" \u2192 ") || "\u2014")}</span></td>
                    </tr>`
                  )
                  .join("")}
              </tbody>
            </table>
          </div>
        </div>`;
    },

    buildCNPingVisual(r) {
      const targets = Array.isArray(r.targets) ? r.targets : [];
      const okCnt = targets.filter((t) => t.reachable).length;
      const maxRTT = Math.max(150, ...targets.map((t) => Number(t.avg_rtt_ms || 0)));
      const vCls = okCnt === targets.length && okCnt > 0 ? "verdict-good" : okCnt > 0 ? "verdict-warn" : "verdict-bad";
      const vBadge = okCnt === targets.length && okCnt > 0 ? "All Reachable" : okCnt > 0 ? "Partial" : "Unreachable";
      return `
        <div class="verdict-banner ${vCls}">
          <div class="row-between">
            <div class="row">
              <span class="badge ${vCls === "verdict-good" ? "badge-solid" : "badge-dashed"}">${vBadge}</span>
              <span class="verdict-title">CN 3-Carrier Unicast Ping: ${okCnt}/${targets.length || 3} reachable${r.latency_ms ? ` (avg ${r.latency_ms} ms)` : ""}</span>
            </div>
            <span class="small muted">Uses non-Anycast targets (avoids 223.5.5.5 edge illusion)</span>
          </div>
          <div class="card" style="padding:10px 14px">
            ${targets
              .map((t) => {
                const rtt = Number(t.avg_rtt_ms || 0);
                const pct = t.reachable ? Math.max(5, Math.min(100, Math.round((rtt / maxRTT) * 100))) : 0;
                return `
                  <div class="diag-bar-row">
                    <div>
                      <strong>${UMX.esc(t.carrier)} \u00b7 ${UMX.esc(t.city)}</strong>
                      <div class="mono small muted">${UMX.esc(t.ip)} (${UMX.esc(t.method)})</div>
                    </div>
                    <div class="bar-track"><div class="bar-fill" style="width:${pct}%"></div></div>
                    <div class="right mono">
                      ${t.reachable ? `<strong>${rtt.toFixed(1)} ms</strong> <span class="small muted">(${Number(t.loss_pct || 0).toFixed(0)}% loss)</span>` : `<span class="badge badge-dashed">Unreachable</span>`}
                    </div>
                  </div>`;
              })
              .join("") || `<div class="small muted">${UMX.esc(r.note || "")}</div>`}
          </div>
        </div>`;
    },

    buildSpeedVisual(r, kind) {
      const ok = !!(r && r.success);
      if (kind === "cf") {
        const down = Number(r.multi_down_mbps || r.single_down_mbps || 0);
        const vCls = !ok ? "verdict-bad" : down >= 200 ? "verdict-good" : "verdict-warn";
        const vBadge = !ok ? "Failed" : down >= 200 ? "Fast" : "Moderate";
        const maxM = Math.max(100, Number(r.single_down_mbps || 0), Number(r.multi_down_mbps || 0), Number(r.single_up_mbps || 0));
        return `
          <div class="verdict-banner ${vCls}">
            <div class="row-between">
              <div class="row">
                <span class="badge ${vCls === "verdict-good" ? "badge-solid" : "badge-dashed"}">${vBadge}</span>
                <span class="verdict-title">${ok ? `Cloudflare Speedtest: Multi Down ${Number(r.multi_down_mbps || 0).toFixed(1)} Mbps / Up ${Number(r.single_up_mbps || 0).toFixed(1)} Mbps` : "Speedtest failed: " + UMX.esc(r.error || "unknown error")}</span>
              </div>
              <span class="mono small muted">Latency ${r.latency_ms || 0} ms \u00b7 Used ${Number(r.total_transfer_mb || 0).toFixed(1)} MB</span>
            </div>
            <div class="card" style="padding:10px 14px">
              <div class="diag-bar-row"><div><strong>Single-Thread Down</strong></div><div class="bar-track"><div class="bar-fill" style="width:${Math.round((Number(r.single_down_mbps || 0) / maxM) * 100)}%"></div></div><div class="right mono"><strong>${Number(r.single_down_mbps || 0).toFixed(1)} Mbps</strong></div></div>
              <div class="diag-bar-row"><div><strong>Multi-Thread Down (4x)</strong></div><div class="bar-track"><div class="bar-fill" style="width:${Math.round((Number(r.multi_down_mbps || 0) / maxM) * 100)}%"></div></div><div class="right mono"><strong>${Number(r.multi_down_mbps || 0).toFixed(1)} Mbps</strong></div></div>
              <div class="diag-bar-row"><div><strong>Single-Thread Up</strong></div><div class="bar-track"><div class="bar-fill" style="width:${Math.round((Number(r.single_up_mbps || 0) / maxM) * 100)}%"></div></div><div class="right mono"><strong>${Number(r.single_up_mbps || 0).toFixed(1)} Mbps</strong></div></div>
            </div>
          </div>`;
      }
      return `
        <div class="verdict-banner ${ok ? "verdict-good" : "verdict-bad"}">
          <div class="row-between">
            <div class="row">
              <span class="badge ${ok ? "badge-solid" : "badge-dashed"}">${ok ? "Complete" : "Failed"}</span>
              <span class="verdict-title">Ookla Speedtest (${UMX.esc(r.tool || "")})</span>
            </div>
          </div>
          <pre class="code-box" style="margin:0">${UMX.esc(r.output || "(no output)")}</pre>
        </div>`;
    },

    async runDiagOverview() {
      if (!Ops.beginDiagTask("One-Click VPS Overview (3 Safe Checks)", "~12-25s", "Stage 1/3: Checking IP quality, native/broadcast origin, and BGP route...")) return;
      const ipInput = document.getElementById("diag-ip-input");
      const ip = ipInput ? ipInput.value.trim() : "";
      try {
        const ipRes = await UMX.api("GET", `/diagnostics/ip-quality?ip=${encodeURIComponent(ip)}&refresh=false`);
        Ops.updateDiagProgress("One-Click VPS Overview (3 Safe Checks)", "~12-25s", "Stage 2/3: Running Global 8-region ping probes (TW/HK/JP/SG/KR/US/DE/GB)...", 45);
        const extRes = await UMX.api("POST", "/diagnostics/external", {
          target: ip || ipRes.ip || "",
          type: "ping",
          port: 443,
          include_china: false,
          confirm_risk: false,
        });
        Ops.updateDiagProgress("One-Click VPS Overview (3 Safe Checks)", "~12-25s", "Stage 3/3: Probing 10 streaming & AI service unlocks...", 78);
        const unlockRes = await UMX.api("POST", "/probe/unlock", { targets: [] });

        const unlockedCnt = (unlockRes || []).filter((x) => x.status === "unlocked").length;
        const extOK = extRes && extRes.verdict === "good";
        const ipHighRisk = ipRes && (ipRes.is_abuser || (ipRes.risk_score >= 0 && ipRes.risk_score > 60));
        let ovCls = "verdict-good", ovBadge = "Recommended", ovTitle = "Healthy network and unlock profile; ready for primary workloads";
        if ((extRes && extRes.verdict === "bad") || unlockedCnt === 0) {
          ovCls = "verdict-bad"; ovBadge = "Degraded"; ovTitle = "External connectivity or broad unlock failures detected; inspect firewall and IP status";
        } else if (!extOK || ipHighRisk || unlockedCnt < 5) {
          ovCls = "verdict-warn"; ovBadge = "Usable (Partial)"; ovTitle = "Core connectivity works, though IP risk is elevated or some services are restricted";
        }
        const ovHTML = `
          <div class="verdict-banner ${ovCls}">
            <div class="row-between">
              <div class="row">
                <span class="badge ${ovCls === "verdict-good" ? "badge-solid" : "badge-dashed"}">${ovBadge}</span>
                <span class="verdict-title">${ovTitle}</span>
              </div>
              <span class="mono small muted">Target IP: ${UMX.esc(ipRes.ip || extRes.target || "\u2014")}</span>
            </div>
            <div class="small muted">Summary of 3 safe diagnostic checks; full JSON payload is available below.</div>
          </div>
          ${Ops.buildIPQualityVisual(ipRes)}
          ${Ops.buildExternalProbeVisual(extRes)}
          ${Ops.buildUnlocksVisual(unlockRes)}`;
        Ops.renderDiagResult("One-Click VPS Overview", ovHTML, { ip_quality: ipRes, global_ping: extRes, unlocks: unlockRes });
        UMX.toast("Overview diagnostic complete");
      } catch (err) {
        UMX.toast("Overview diagnostic failed: " + err.message);
      } finally {
        Ops.endDiagTask();
      }
    },

    async runIPQuality(refresh) {
      if (!Ops.beginDiagTask("1. IP Quality & BGP Check", refresh ? "~4-8s" : "~2-5s", "Stage 1/1: Aggregating RDAP, RIPE Stat BGP, and public GeoIP data...")) return;
      const ipInput = document.getElementById("diag-ip-input");
      const ip = ipInput ? ipInput.value.trim() : "";
      try {
        const res = await UMX.api("GET", `/diagnostics/ip-quality?ip=${encodeURIComponent(ip)}&refresh=${refresh}`);
        Ops.renderDiagResult("IP Quality Check", Ops.buildIPQualityVisual(res), res);
      } catch (err) {
        UMX.toast("Check failed: " + err.message);
      } finally {
        Ops.endDiagTask();
      }
    },

    async runExternalProbe(includeCN) {
      const kindEl = document.getElementById("diag-ext-type");
      const kind = kindEl ? kindEl.value : "ping";
      const ipInput = document.getElementById("diag-ip-input");
      const target = ipInput ? ipInput.value.trim() : "";
      if (!Ops.beginDiagTask(`2. Global 8-Region Probe (${kind.toUpperCase()})`, "~8-18s", "Stage 1/2: Submitting measurement to Globalping (auto-fallback to check-host)...")) return;
      const stageTimer = setTimeout(() => {
        if (Ops._diagBusy) Ops.updateDiagProgress(`2. Global 8-Region Probe (${kind.toUpperCase()})`, "~8-18s", "Stage 2/2: Waiting for regional probes and computing average latency...", 68);
      }, 3500);
      try {
        const res = await UMX.api("POST", "/diagnostics/external", {
          target,
          type: kind,
          port: 443,
          include_china: !!includeCN,
          confirm_risk: !!includeCN,
        });
        Ops.renderDiagResult("Global External Probe", Ops.buildExternalProbeVisual(res), res);
      } catch (err) {
        UMX.toast("External probe failed: " + err.message);
      } finally {
        clearTimeout(stageTimer);
        Ops.endDiagTask();
      }
    },

    async runUnlocks() {
      const targets = Array.from(document.querySelectorAll(".unlock-chk:checked")).map((el) => el.value);
      if (!Ops.beginDiagTask("3. Streaming & AI Unlock Check", "~5-10s", `Stage 1/1: Probing ${targets.length || 10} platforms concurrently...`)) return;
      try {
        const res = await UMX.api("POST", "/probe/unlock", { targets });
        Ops.renderDiagResult("Streaming & AI Unlock Check", Ops.buildUnlocksVisual(res), res);
      } catch (err) {
        UMX.toast("Unlock check failed: " + err.message);
      } finally {
        Ops.endDiagTask();
      }
    },

    async runCFSpeed() {
      if (!confirm("Run Cloudflare international speedtest? Free endpoints have bandwidth ceilings and consume ~90MB+ of VPS data.")) return;
      if (!Ops.beginDiagTask("4. Cloudflare Speedtest", "~15-30s", "Stage 1/3: Measuring latency and single-thread download...")) return;
      const t1 = setTimeout(() => { if (Ops._diagBusy) Ops.updateDiagProgress("4. Cloudflare Speedtest", "~15-30s", "Stage 2/3: Running 4-thread parallel download...", 52); }, 4500);
      const t2 = setTimeout(() => { if (Ops._diagBusy) Ops.updateDiagProgress("4. Cloudflare Speedtest", "~15-30s", "Stage 3/3: Measuring single-thread upload...", 80); }, 11000);
      try {
        const res = await UMX.api("POST", "/diagnostics/cf-speedtest");
        Ops.renderDiagResult("Cloudflare Speedtest", Ops.buildSpeedVisual(res, "cf"), res);
      } catch (err) {
        UMX.toast("Speedtest failed: " + err.message);
      } finally {
        clearTimeout(t1); clearTimeout(t2);
        Ops.endDiagTask();
      }
    },

    async runOoklaSpeed() {
      if (!confirm("Run Ookla international speedtest? This consumes significant VPS data.")) return;
      if (!Ops.beginDiagTask("4. Ookla Speedtest", "~20-40s", "Stage 1/2: Selecting nearest Speedtest node...")) return;
      const t1 = setTimeout(() => { if (Ops._diagBusy) Ops.updateDiagProgress("4. Ookla Speedtest", "~20-40s", "Stage 2/2: Measuring download and upload speeds...", 65); }, 7000);
      try {
        const res = await UMX.api("POST", "/probe/speedtest");
        Ops.renderDiagResult("Ookla Speedtest", Ops.buildSpeedVisual(res, "ookla"), res);
      } catch (err) {
        UMX.toast("Speedtest failed: " + err.message);
      } finally {
        clearTimeout(t1);
        Ops.endDiagTask();
      }
    },

    async runNextTrace() {
      if (!confirm("Risk Warning: Return route tracing sends active TTL probes from this VPS to China 3-carrier unicast targets. Proceed?")) return;
      if (!Ops.beginDiagTask("5. CN 3-Carrier Return Trace (High Risk)", "~10-25s", "Stage 1/2: Tracing CT / CU / CM unicast return paths...")) return;
      const t1 = setTimeout(() => { if (Ops._diagBusy) Ops.updateDiagProgress("5. CN 3-Carrier Return Trace (High Risk)", "~10-25s", "Stage 2/2: Matching hop IPs against ASN backbone database...", 68); }, 5000);
      try {
        const res = await UMX.api("POST", "/diagnostics/nexttrace", { confirm_risk: true });
        Ops.renderDiagResult("CN 3-Carrier Return Trace", Ops.buildNextTraceVisual(res), res);
      } catch (err) {
        UMX.toast("Trace failed: " + err.message);
      } finally {
        clearTimeout(t1);
        Ops.endDiagTask();
      }
    },

    async runCNPing() {
      if (!confirm("High-Risk Warning: Active probing from an overseas proxy VPS to China targets may increase exposure risk. Proceed?")) return;
      if (!Ops.beginDiagTask("5. CN 3-Carrier Unicast Ping (High Risk)", "~4-10s", "Stage 1/1: Probing CT / CU / CM unicast latency...")) return;
      try {
        const res = await UMX.api("POST", "/probe/cn-ping", { confirm_risk: true });
        Ops.renderDiagResult("CN 3-Carrier Unicast Ping", Ops.buildCNPingVisual(res), res);
      } catch (err) {
        UMX.toast("Ping failed: " + err.message);
      } finally {
        Ops.endDiagTask();
      }
    },

    async runDoctorFix() {
      try {
        const res = await UMX.api("POST", "/security/doctor/fix");
        UMX.toast(`Auto-fix complete (${(res.actions || []).length} fix(es) applied)`);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Auto-fix failed: " + err.message);
      }
    },

    async downloadAIBundle() {
      try {
        const res = await UMX.api("GET", "/ai/bundle?redact=1");
        const txt = JSON.stringify(res, null, 2);
        const blob = new Blob([txt], { type: "application/json" });
        const url = URL.createObjectURL(blob);
        const a = document.createElement("a");
        a.href = url;
        a.download = "umbramux-ai-bundle-redacted.json";
        document.body.appendChild(a);
        a.click();
        a.remove();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
        UMX.openModal("Redacted AI Diagnostic Bundle", "RFC 5737 / RFC 2606 aliased export — safe to share with web AI chats", `
          <div class="stack-sm">
            <pre class="code-box" style="max-height:360px">${UMX.esc(txt)}</pre>
            <div class="row-end">
              <button class="btn btn-sm" onclick="UMX.copyText(document.querySelector('#modal-body pre').textContent,'Redacted AI bundle copied')">Copy JSON</button>
              <button class="btn btn-primary btn-sm" onclick="UMX.closeModal()">Close</button>
            </div>
          </div>`, "", true);
      } catch (err) {
        UMX.toast("AI bundle export failed: " + err.message);
      }
    },

    async openAIGuideModal() {
      try {
        const res = await UMX.api("GET", "/ai/guide");
        const txt = String((res && res.guide) || "");
        UMX.openModal("AI Control Manual (AI_GUIDE.md)", "Scoped tokens, --json CLI envelope & schema safety boundaries", `
          <div class="stack-sm">
            <pre class="code-box" style="max-height:420px;white-space:pre-wrap">${UMX.esc(txt)}</pre>
            <div class="row-end">
              <button class="btn btn-sm" onclick="UMX.copyText(document.querySelector('#modal-body pre').textContent,'AI Guide copied')">Copy Manual</button>
              <button class="btn btn-primary btn-sm" onclick="UMX.closeModal()">Close</button>
            </div>
          </div>`, "", true);
      } catch (err) {
        UMX.toast("Failed to load AI Guide: " + err.message);
      }
    },

    async openScopedTokensModal() {
      try {
        const list = await UMX.api("GET", "/admin/tokens");
        const rows = (Array.isArray(list) ? list : []).map((t) => {
          const revoked = !!t.revoked;
          return `<tr>
            <td class="mono small">${UMX.esc(t.name || t.id)}</td>
            <td><span class="badge ${t.scope === "readonly" ? "badge-outline" : t.scope === "spec-only" ? "badge-solid" : "badge-dashed"}">${UMX.esc(t.scope)}</span></td>
            <td class="mono small">${UMX.esc(t.mask || "****")}</td>
            <td class="small">${revoked ? `<span class="badge badge-dashed">Revoked</span>` : `<span class="badge badge-solid">Active</span>`}</td>
            <td>${revoked ? "-" : `<button class="btn btn-sm btn-danger" onclick="UMXViewsOps.revokeScopedToken(${UMX.jsArg(t.id)})">Revoke</button>`}</td>
          </tr>`;
        }).join("") || `<tr><td colspan="5" class="small muted">No scoped tokens created yet.</td></tr>`;

        UMX.openModal("Least-Privilege Scoped Tokens (AI & Automation)", "Hashed at rest, shown once. readonly = diagnostics/dry-run; spec-only = managed spec/proxy only.", `
          <div class="stack-md">
            <div class="grid-2" style="gap:10px">
              <div class="field"><label>Token Label</label><input type="text" id="scoped-tok-name" placeholder="e.g. antigravity-diag" value="ai-assistant" /></div>
              <div class="field"><label>Permission Scope</label>
                <select id="scoped-tok-scope">
                  <option value="readonly">readonly (Diagnostics &amp; Dry-Run Only)</option>
                  <option value="spec-only">spec-only (Managed Spec &amp; Proxy Only)</option>
                  <option value="full">full (Full RootKey Equivalent)</option>
                </select>
              </div>
            </div>
            <div class="row-end"><button class="btn btn-primary btn-sm" onclick="UMXViewsOps.createScopedToken()">Issue Scoped Token</button></div>
            <div id="scoped-tok-secret-box" class="hidden"></div>
            <div class="table-wrap"><table><thead><tr><th>Name</th><th>Scope</th><th>Mask</th><th>Status</th><th>Action</th></tr></thead><tbody>${rows}</tbody></table></div>
          </div>`, "", true);
      } catch (err) {
        UMX.toast("Failed to load scoped tokens: " + err.message);
      }
    },

    async createScopedToken() {
      const name = (document.getElementById("scoped-tok-name")?.value || "").trim() || "ai-token";
      const scope = document.getElementById("scoped-tok-scope")?.value || "readonly";
      try {
        const res = await UMX.api("POST", "/admin/tokens", { name, scope });
        const secret = String((res && res.secret) || "");
        await Ops.openScopedTokensModal();
        const box = document.getElementById("scoped-tok-secret-box");
        if (box && secret) {
          box.classList.remove("hidden");
          box.innerHTML = `<div class="card stack-sm" style="border-style:dashed">
            <div class="small"><strong>Copy Token Now (Shown Once):</strong></div>
            <pre class="code-box">${UMX.esc(secret)}</pre>
            <div class="row-end"><button class="btn btn-sm" onclick="UMX.copyText(${UMX.jsArg(secret)},'Scoped token copied')">Copy Secret</button></div>
          </div>`;
        }
        UMX.toast("Scoped token issued (" + scope + ")");
      } catch (err) {
        UMX.toast("Token creation failed: " + err.message);
      }
    },

    async revokeScopedToken(id) {
      if (!confirm("Revoke this scoped token immediately?")) return;
      try {
        await UMX.api("DELETE", "/admin/tokens/" + encodeURIComponent(id));
        UMX.toast("Scoped token revoked");
        await Ops.openScopedTokensModal();
      } catch (err) {
        UMX.toast("Revoke failed: " + err.message);
      }
    },
  });
})();
