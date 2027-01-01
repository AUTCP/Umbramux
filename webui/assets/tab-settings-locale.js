(function () {
  "use strict";

  const Ops = (window.UMXViewsOps = window.UMXViewsOps || {});
  Object.assign(Ops, {
    renderLocaleMechanismGuideHTML() {
      const bi = (enKey, zhCN, enHTML) => UMX.bilingualHTML(enKey, zhCN, { enHTML: enHTML });
      return `
        <div class="locale-guide-box" data-i18n-skip>
          ${UMX.bilingualHTML("Locale Engine & Dual-Track Guide", "多语言运行与回退机制说明", {
            enHTML: "<strong>Locale Engine &amp; Dual-Track Guide</strong>",
          })}
          <div class="locale-guide-item">
            ${bi(
              "1. Missing-Pack Fallback: If an external pack is missing or corrupted, Umbramux falls back automatically without blank screens or crashes.",
              "1. 无语言缺包退格：外置包缺失或损坏时自动安全退回，绝不白屏或崩溃。",
              "<strong>1. Missing-Pack Fallback:</strong> If an external pack is missing or corrupted, Umbramux falls back automatically without blank screens or crashes."
            )}
          </div>
          <div class="locale-guide-item">
            ${bi(
              "2. 5-Level Guard: Isolated across File -> Surface (CLI/UI) -> 18 Module Scopes -> Per-Key/Regex -> FNV-1a src_hash Drift Check; an updated module falls back only within itself.",
              "2. 5 级防崩溃退格：单一模块升级或词条改义仅该区退回英文，其余界面保持原翻译。",
              "<strong>2. 5-Level Guard:</strong> Isolated across <em>File → Surface (CLI/UI) → 18 Module Scopes → Per-Key/Regex → FNV-1a src_hash Drift Check</em>; an updated module falls back only within itself."
            )}
          </div>
          <div class="locale-guide-item">
            ${bi(
              "3. Chinese Fallback Chain: zh-TW falls back to built-in latest zh-CN first before en-US (and ms-MY -> id-ID -> en-US).",
              "3. 中文专属退格链：繁体中文缺漏优先回退至最新内置简体中文，其次回退英文（ms-MY → id-ID → en-US）。",
              "<strong>3. Chinese Fallback Chain:</strong> <code>zh-TW</code> falls back to built-in latest <code>zh-CN</code> first before <code>en-US</code> (and <code>ms-MY → id-ID → en-US</code>)."
            )}
          </div>
          <div class="locale-guide-item">
            ${bi(
              "4. Dual-Track System & Version Tags: Root Language (en-US) is the native master; Plugin Follow · Latest (zh-CN / zh-TW) syncs incrementally every release; Stagnate · compatible (Track 2) stays frozen between major syncs and guarded automatically.",
              "4. 双轨运行机制与版本标签：Root Language（en-US）为原生根主档；Plugin Follow · Latest（zh-CN / zh-TW）随小版本增量同步；Stagnate · compatible（外置 16 语系）大版本间冻结并由 5 级守卫兼容运行。",
              "<strong>4. Dual-Track System &amp; Version Tags:</strong> <strong><code>Root Language</code></strong> (<code>en-US</code>) is the native master; <strong><code>Plugin Follow · Latest</code></strong> (<code>zh-CN</code> / <code>zh-TW</code>) syncs incrementally every release; <strong><code>Stagnate · compatible</code></strong> (Track 2) stays frozen between major syncs and guarded automatically."
            )}
          </div>
        </div>`;
    },

    async openLanguageHubModal() {
      let data = UMX.langMeta;
      try {
        data = await UMX.api("GET", "/languages", undefined, { localOnly: true });
        UMX.langMeta = data;
      } catch {}
      const curUILang = window.UMX_I18N ? window.UMX_I18N.normalizeLocale((data && (data.ui_language || data.current)) || UMX.locale || "en-US") : "en-US";
      const curCLILang = window.UMX_I18N ? window.UMX_I18N.normalizeLocale((data && (data.cli_language || data.current)) || "en-US") : "en-US";
      const slots = (data && Array.isArray(data.languages) && data.languages.length > 0)
        ? data.languages
        : [
            { index: 1, code: "en-US", name: "English (United States)", supported: true, builtin: true },
            { index: 2, code: "zh-CN", name: "简体中文（中国）", supported: true, builtin: true },
            { index: 3, code: "zh-TW", name: "繁體中文（台灣）", supported: true, builtin: true },
            { index: 19, code: "hbo", name: "עברית מקראית (Biblical Hebrew) [RTL]", dir: "rtl", supported: true },
            { index: 20, code: "custom", name: "Custom Language Library (custom.json / custom/*.json)", supported: true, custom_menu: true },
          ];
      const normSel = (code) => (!code || code === "en-US" ? "en" : code);
      const buildOpts = (selectedCode) => {
        const isCustomActive = selectedCode === "custom" || String(selectedCode || "").startsWith("custom:");
        return slots.map((slot) => {
          if (slot.hidden) return "";
          const val = slot.code === "en-US" ? "en" : slot.code;
          const isSel = slot.custom_menu ? isCustomActive : (slot.code === selectedCode);
          const baseName = String(slot.name || "").replace(/\s*\(External pack\)\s*$/i, "").trim();
          const statusTag = slot.status_label ? ` ${slot.status_label}` : "";
          const label = slot.custom_menu && isCustomActive
            ? `${slot.index}. ${baseName} [${selectedCode}]`
            : `${slot.index}. ${baseName}${statusTag}`;
          const dis = (!slot.supported && !slot.installed && !slot.custom_menu) ? "disabled" : "";
          return `<option value="${UMX.esc(val)}" ${isSel ? "selected" : ""} ${dis}>${UMX.esc(label)}</option>`;
        }).join("");
      };

      UMX.openModal(
        UMX.bilingualTitle("Language & Appearance", "语言与外观中心"),
        `Current UI: ${curUILang} · SSH CLI: ${curCLILang}`,
        `<div class="stack-md">
          ${window.UMXTheme && window.UMXTheme.renderHubTabsBar ? window.UMXTheme.renderHubTabsBar("lang") : ""}
          <div class="card row-between" style="padding:10px 12px" data-i18n-skip>
            <div class="small stack-xs">
              ${UMX.bilingualHTML("Quick English Channel", "快速英语通道", {
                enHTML: "<strong>Quick English Channel</strong>",
              })}
              ${UMX.bilingualHTML(
                "Switch Web UI immediately to default en-US if a language is unreadable.",
                "若切换后界面难以辨识，可一键切回默认英文。",
                { enHTML: "Switch Web UI immediately to default <code>en-US</code> if a language is unreadable." }
              )}
            </div>
            <button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsOps.quickSwitchEnglish()">Quick English (en-US)</button>
          </div>

          ${Ops.renderLocaleMechanismGuideHTML()}

          <div class="grid-2">
            <label class="field"><span>Web UI Language (ui_language)</span>
              <select id="lm-ui-lang" dir="ltr" data-i18n-skip data-prev="${UMX.esc(normSel(curUILang))}" onchange="UMXViewsOps.handleLocaleSelectChange('ui', this)">${buildOpts(curUILang)}</select>
            </label>
            <label class="field"><span>SSH CLI Language (cli_language)</span>
              <select id="lm-cli-lang" dir="ltr" data-i18n-skip data-prev="${UMX.esc(normSel(curCLILang))}" onchange="UMXViewsOps.handleLocaleSelectChange('cli', this)">${buildOpts(curCLILang)}</select>
            </label>
          </div>

          <div class="row" style="gap:8px">
            <button type="button" class="btn btn-sm" onclick="UMXViewsOps.openCustomLocaleLibraryModal('both')">Custom Language Library [20]</button>
            <button type="button" class="btn btn-sm" onclick="UMX.reloadCustomLocale()">Reload Custom Locale</button>
          </div>
        </div>`,
        `<button type="button" class="btn btn-sm" onclick="UMX.closeModal()">Close</button>
         <button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsOps.applyLanguageHubSelection()">Apply Languages</button>`,
        true
      );
    },

    async quickSwitchEnglish() {
      try {
        await UMX.api("PUT", "/panel-config", { ui_language: "en" }, { localOnly: true });
        await UMX.loadLocalePack();
        UMX.closeModal();
        UMX.toast("Switched Web UI to English (en-US)");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Switch failed: " + err.message);
      }
    },

    async applyLanguageHubSelection() {
      const uiEl = document.getElementById("lm-ui-lang");
      const cliEl = document.getElementById("lm-cli-lang");
      const payload = {};
      if (uiEl && uiEl.value && uiEl.value !== "custom") payload.ui_language = uiEl.value;
      if (cliEl && cliEl.value && cliEl.value !== "custom") payload.cli_language = cliEl.value;
      try {
        await UMX.api("PUT", "/panel-config", payload, { localOnly: true });
        await UMX.loadLocalePack();
        UMX.closeModal();
        const isHBO = payload.ui_language === "hbo" || payload.cli_language === "hbo";
        const greeting = (UMX.langMeta && UMX.langMeta.hebrew_greeting) || "שלום, זרע אברהם";
        UMX.toast(isHBO ? greeting : UMX.t("toast.lang_switched", "Interface language updated"));
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Update failed: " + err.message);
      }
    },

    handleLocaleSelectChange(scope, selectEl) {
      if (!selectEl) return;
      const val = String(selectEl.value || "");
      const prev = selectEl.getAttribute("data-prev") || "en";
      if (val === "hbo") {
        const greeting = (UMX.langMeta && UMX.langMeta.hebrew_greeting) || "שלום, זרע אברהם";
        UMX.toast(greeting);
      }
      if (val === "custom") {
        selectEl.value = prev;
        Ops.openCustomLocaleLibraryModal(scope || "both");
        return;
      }
      selectEl.setAttribute("data-prev", val);
    },

    openAetherEasterEggModal() {
      const poem = (UMX.langMeta && UMX.langMeta.aether_poem) ||
        "ESSAY NO. 1887 · VACUUM & LIGHT\nOn Vacuum, Light, and the Missing Medium\n\n\"We assumed we were sailing across a boundless, stationary sea until we raised an instrument to measure the wind and found no surface at all.\"";
      UMX.openModal(
        "Aether — Essay No. 1887",
        "Hidden Easter Egg (7-Tap Version Trigger)",
        `<div class="stack-md">
          <pre class="code-box ltr-tech" style="white-space:pre-wrap;line-height:1.55">${UMX.esc(poem)}</pre>
        </div>`,
        `<button class="btn btn-primary" onclick="UMX.closeModal()">Close</button>`,
        true
      );
    },

    async openCustomLocaleLibraryModal(targetScope) {
      const scope = targetScope || "both";
      try {
        const data = await UMX.api("GET", "/languages", undefined, { localOnly: true });
        UMX.langMeta = data;
        const cat = (data && data.custom_catalog) || {
          template_path: "/opt/umbramux/locales/custom.json",
          custom_dir: "/opt/umbramux/locales/custom",
          has_user_files: false,
          total_files_found: 0,
          overflow_count: 0,
          max_items: 99,
          entries: [],
        };
        const entries = Array.isArray(cat.entries) ? cat.entries : [];
        const tplURL = (UMX.basePath || "") + "/api/admin/languages/template";

        const emptyGuide = !cat.has_user_files
          ? `<div class="alert-box stack-xs">
              <strong>No user custom locale files detected yet. / 尚未检测到用户自定义语言文件。</strong>
              <div class="small">1. Use <code>01</code> (<span class="mono ltr-tech">${UMX.esc(cat.template_path)}</span>) as the built-in <strong>en-US reference template</strong>, or download it below. / 可先下载 01 号英文参考模板 <code>custom.json</code>。</div>
              <div class="small">2. Drop up to <strong>${(cat.max_items || 99) - 1}</strong> translated <code>.json</code> files into <span class="mono ltr-tech">${UMX.esc(cat.custom_dir)}/</span> (auto-sorted A–Z, numbered <code>02</code>–<code>99</code>). / 将翻译好的 <code>.json</code> 放入此目录（按 A–Z 排序，最多 98 份）。</div>
              <div class="small">3. Set <code>meta.name</code> (and set <code>"_umbramux_custom_locale": true</code> or omit it), then click <strong>Rescan Folder</strong>. / 设置 <code>meta.name</code> 后点击重新扫描即可启用。</div>
            </div>`
          : "";

        const overflowWarn = cat.overflow_count > 0
          ? `<div class="alert-box"><strong>Overflow Warning:</strong> ${cat.overflow_count} additional .json file(s) exceeded the ${cat.max_items || 99}-item cap and were skipped.</div>`
          : "";

        const rows = entries.map((e) => {
          const numStr = String(e.index).padStart(2, "0");
          const statusBadge = e.loaded
            ? `<span class="badge badge-solid">Loaded · ${e.key_count || 0} keys · ${UMX.esc((e.dir || "ltr").toUpperCase())}</span>`
            : e.status === "invalid"
              ? `<span class="badge badge-dashed">Invalid JSON</span>`
              : e.status === "missing"
                ? `<span class="badge badge-outline">Missing</span>`
                : `<span class="badge badge-outline">Template / Inactive</span>`;
          const applyBtns = e.loaded
            ? `<div class="row" style="gap:6px">
                <button class="btn btn-sm btn-primary" onclick="UMXViewsOps.applyCustomLocalePack(${UMX.jsArg(e.id)}, 'ui')">Web UI</button>
                <button class="btn btn-sm" onclick="UMXViewsOps.applyCustomLocalePack(${UMX.jsArg(e.id)}, 'cli')">CLI</button>
                <button class="btn btn-sm" onclick="UMXViewsOps.applyCustomLocalePack(${UMX.jsArg(e.id)}, 'both')">Both</button>
              </div>`
            : `<span class="small muted">${e.error ? UMX.esc(e.error) : (e.is_template ? "Reference template (edit & enable to activate)" : "Not enabled or empty")}</span>`;
          return `
            <tr>
              <td class="mono">${numStr}</td>
              <td>
                <strong>${UMX.esc(e.display_name || e.name)}</strong>
                <div class="mono small muted ltr-tech">${UMX.esc(e.file_name)} · fallback=${UMX.esc(e.fallback || "en-US")}</div>
              </td>
              <td>${statusBadge}</td>
              <td class="right">${applyBtns}</td>
            </tr>
          `;
        }).join("");

        UMX.openModal(
          "Custom Language Library [Level 2]",
          `Slot 01 System Reference Template + Slots 02–99 A–Z User Packs (max ${cat.max_items || 99})`,
          `<div class="stack-md">
            <div class="mono small muted ltr-tech">Template: ${UMX.esc(cat.template_path)} · Folder: ${UMX.esc(cat.custom_dir)}/ · Found: ${cat.total_files_found || 0}</div>
            ${emptyGuide}
            ${overflowWarn}
            <div class="row" style="gap:8px">
              <a class="btn btn-sm" href="${UMX.esc(tplURL)}" download="custom.json">Download en-US Reference Template</a>
              <button class="btn btn-sm" onclick="UMXViewsOps.resetServerCustomTemplate(${UMX.jsArg(scope)})">Generate / Reset Server Template</button>
              <button class="btn btn-sm" onclick="UMXViewsOps.openCustomLocaleLibraryModal(${UMX.jsArg(scope)})">Rescan Folder</button>
            </div>
            <div class="table-wrap">
              <table>
                <thead>
                  <tr><th>#</th><th>Language Pack (A–Z)</th><th>Status</th><th class="right">Apply</th></tr>
                </thead>
                <tbody>${rows || `<tr><td colspan="4" class="muted">No entries found.</td></tr>`}</tbody>
              </table>
            </div>
          </div>`,
          `<button class="btn btn-danger btn-sm" onclick="UMXViewsOps.resetLocaleToDefault()">Reset to Default (en-US) / 重置为默认语言</button>
           <button class="btn btn-sm" onclick="UMX.closeModal()">Close</button>`,
          true
        );
      } catch (err) {
        UMX.toast("Failed to load custom language library: " + err.message);
      }
    },

    async resetServerCustomTemplate(scope) {
      try {
        await UMX.api("POST", "/languages/template/reset", {}, { localOnly: true });
        UMX.toast("System en-US reference template written to custom.json");
        await Ops.openCustomLocaleLibraryModal(scope || "both");
      } catch (err) {
        UMX.toast("Template reset failed: " + err.message);
      }
    },

    async applyCustomLocalePack(customID, scope) {
      try {
        const payload = {};
        if (scope === "ui") payload.ui_language = customID;
        else if (scope === "cli") payload.cli_language = customID;
        else {
          payload.language = customID;
          payload.ui_language = customID;
          payload.cli_language = customID;
        }
        await UMX.api("PUT", "/panel-config", payload, { localOnly: true });
        await UMX.loadLocalePack();
        UMX.closeModal();
        UMX.toast("Applied custom language: " + customID);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Failed to apply custom language: " + err.message);
      }
    },

    async resetLocaleToDefault() {
      try {
        await UMX.api("PUT", "/panel-config", { language: "en", ui_language: "clear", cli_language: "clear" }, { localOnly: true });
        await UMX.loadLocalePack();
        UMX.closeModal();
        UMX.toast("Reset to default language: English (en-US)");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Reset failed: " + err.message);
      }
    },

    async downloadExternalLocalePack(codeArg) {
      const sel = document.getElementById("cfg-ui-lang");
      const pendingSel = sel ? String(sel.value || "").trim() : "";
      const target = String(codeArg || pendingSel || UMX.locale || "").trim();
      if (!target || target === "en" || target === "en-US" || target === "zh-CN" || target === "zh-TW" || target === "custom") {
        const picked = prompt("Enter external locale code to download on demand (e.g. ja-JP, ko-KR, ru-RU, fa-IR, ar-SA, tr-TR, vi-VN, th-TH, id-ID, ms-MY, hi-IN, es-419, pt-BR, de-DE, fr-FR):", "ja-JP");
        if (!picked || !picked.trim()) return;
        return Ops.downloadExternalLocalePack(picked.trim());
      }
      try {
        UMX.toast("Downloading external language pack...");
        const res = await UMX.api("POST", "/languages/download", { code: target }, { localOnly: true });
        await UMX.loadLocalePack();
        const needsSave = res && res.code && UMX.locale !== res.code;
        UMX.toast(
          needsSave
            ? `External language pack downloaded: ${res.code} (${(res.guard_status && res.guard_status.key_count) || 0} keys). Click Save Panel Config to apply.`
            : `External language pack downloaded: ${res.code} (${(res.guard_status && res.guard_status.key_count) || 0} keys)`
        );
        await UMX.renderActiveTab();
        if (needsSave && pendingSel === res.code) {
          const nextSel = document.getElementById("cfg-ui-lang");
          if (nextSel) {
            nextSel.value = pendingSel;
            nextSel.setAttribute("data-prev", pendingSel);
          }
        }
      } catch (err) {
        UMX.toast("Download failed: " + err.message);
      }
    },

    async savePanelConfig() {
      try {
        const uiLangEl = document.getElementById("cfg-ui-lang");
        const cliLangEl = document.getElementById("cfg-cli-lang");
        const pxEdEl = document.getElementById("cfg-proxy-edition");
        const rtEdEl = document.getElementById("cfg-runtime-edition");
        const repoSlugEl = document.getElementById("cfg-repo-slug");
        const payload = {
          panel_mode: document.getElementById("cfg-pmode").value,
          panel_tls_tier: document.getElementById("cfg-tls-tier").value,
          panel_tls_domain: document.getElementById("cfg-tls-domain").value.trim(),
          proxy_edition: pxEdEl ? pxEdEl.value : "standard",
          runtime_edition: rtEdEl ? rtEdEl.value : "standard",
          node_role: document.getElementById("cfg-node-role").value,
          node_region: document.getElementById("cfg-node-region").value.trim(),
          master_endpoint: document.getElementById("cfg-master-endpoint").value.trim(),
        };
        if (repoSlugEl) payload.repo_slug = repoSlugEl.value.trim();
        if (uiLangEl && uiLangEl.value && uiLangEl.value !== "custom") payload.ui_language = uiLangEl.value;
        if (cliLangEl && cliLangEl.value && cliLangEl.value !== "custom") payload.cli_language = cliLangEl.value;
        const res = await UMX.api("PUT", "/panel-config", payload);
        if (res && res.repo_url) {
          document.querySelectorAll(".sidebar-gh-link").forEach((el) => { el.href = res.repo_url; });
        }
        if (UMX.activeServer === "local") {
          try {
            UMX.me = await UMX.api("GET", "/auth/me", undefined, { localOnly: true, ignoreAuthRedirect: true });
          } catch {}
          if (res && res.ui_language) {
            UMX.applyLocaleMeta(res.ui_language, res.dir);
          }
          await UMX.loadLocalePack();
        }
        const isHBO = payload.ui_language === "hbo" || payload.cli_language === "hbo";
        const greeting = (UMX.langMeta && UMX.langMeta.hebrew_greeting) || "שלום, זרע אברהם";
        UMX.toast(
          isHBO
            ? greeting
            : res && res.restart_required
              ? (UMX.locale === "zh-TW" ? "面板設定已儲存（監聽埠已變更，請重啟 umbramux-portd / umbramux-core）" : "Panel config saved (run systemctl restart umbramux-portd umbramux-core to apply listener changes)")
              : (UMX.locale === "zh-TW" ? "面板設定已儲存" : "Panel config saved")
        );
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast((UMX.locale === "zh-TW" ? "儲存失敗：" : "Save failed: ") + err.message);
      }
    },

    onDecoyModeChange() {
      const modeEl = document.getElementById("sec-decoy-mode");
      if (!modeEl) return;
      const m = modeEl.value;
      const mimicBox = document.getElementById("sec-decoy-mimic-box");
      const proxyBox = document.getElementById("sec-decoy-proxy-box");
      const customBox = document.getElementById("sec-decoy-custom-box");
      if (mimicBox) mimicBox.classList.toggle("hidden", m !== "mimic");
      if (proxyBox) proxyBox.classList.toggle("hidden", m !== "proxy");
      if (customBox) customBox.classList.toggle("hidden", m !== "custom_html");
    },

    async saveSecurityPolicy(refreshSnapshot) {
      const panel_path = document.getElementById("sec-panel-path").value.trim();
      const sub_path = document.getElementById("sec-sub-path").value.trim();
      const hostsRaw = document.getElementById("sec-allowed-hosts").value.trim();
      const allowed_hosts = hostsRaw ? hostsRaw.split(",").map((s) => s.trim()).filter(Boolean) : [];
      const decoy_mode = document.getElementById("sec-decoy-mode").value;
      const mimicEl = document.getElementById("sec-decoy-mimic-profile");
      const proxyModeEl = document.getElementById("sec-decoy-proxy-mode");
      const proxyTargetEl = document.getElementById("sec-decoy-proxy-target");
      const strictSNIEl = document.getElementById("sec-strict-sni");
      const payload = {
        panel_path,
        sub_path,
        allowed_hosts,
        decoy_mode,
        decoy_mimic_profile: mimicEl ? mimicEl.value : "mixed",
        decoy_proxy_mode: proxyModeEl ? proxyModeEl.value : "live",
        decoy_proxy_target: proxyTargetEl ? proxyTargetEl.value.trim() : "",
        strict_sni: strictSNIEl ? Boolean(strictSNIEl.checked) : false,
        refresh_decoy_snapshot: Boolean(refreshSnapshot),
      };
      try {
        const res = await UMX.api("PUT", "/admin/security-policy", payload, { localOnly: true });
        if (UMX.me) {
          UMX.me.panel_path = res.panel_path;
          UMX.me.sub_path = res.sub_path;
          UMX.me.allowed_hosts = res.allowed_hosts;
          UMX.me.decoy_mode = res.decoy_mode;
        }
        const zh = UMX.locale === "zh-TW";
        if (res.snapshot_error) {
          UMX.toast((zh ? "政策已儲存，但快照抓取失敗：" : "Policy saved, snapshot capture failed: ") + res.snapshot_error);
        } else if (res.snapshot_refreshed) {
          UMX.toast(zh ? "反指紋政策已儲存，本地快照已更新" : "Stealth policy saved & local snapshot refreshed");
        } else {
          UMX.toast(zh ? "隱匿路徑與反指紋偽裝政策已更新" : "Stealth path and anti-fingerprint policy updated");
        }
        if (res.panel_path && res.panel_path !== UMX.basePath) {
          window.location.href = res.panel_path + "/settings";
          return;
        }
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast((UMX.locale === "zh-TW" ? "更新失敗：" : "Update failed: ") + err.message);
      }
    },

    openRotateAPIKeyModal() {
      UMX.openModal(
        "Rotate & Reveal Root API Key (Once)",
        "Enter your current administrator password to confirm. The new key is displayed only once.",
        `<div class="stack-sm">
          <label class="field"><span>Administrator Password</span><input id="rot-key-pass" type="password" placeholder="Enter current password" /></label>
          <div id="rot-key-result" class="hidden stack-sm"></div>
        </div>`,
        `<button class="btn" onclick="UMX.closeModal()">Close</button>
         <button class="btn btn-primary" id="rot-key-submit" onclick="UMXViewsOps.submitRotateAPIKey()">Confirm Rotation</button>`
      );
    },

    async submitRotateAPIKey() {
      const password = document.getElementById("rot-key-pass").value;
      if (!password) {
        UMX.toast("Please enter administrator password");
        return;
      }
      try {
        const res = await UMX.api("POST", "/admin/rotate-api-key", { password }, { localOnly: true, ignoreAuthRedirect: true });
        if (UMX.me && res.api_key_mask) {
          UMX.me.api_key_mask = res.api_key_mask;
        }
        const box = document.getElementById("rot-key-result");
        box.innerHTML = `
          <div class="alert-box">Copy and store this Root API Key now. It will never be displayed again after closing this window.</div>
          <pre class="code-box">${UMX.esc(res.api_key)}</pre>
          <button class="btn btn-primary btn-sm" onclick="UMX.copyText(${UMX.jsArg(res.api_key)})">Copy Root API Key</button>`;
        box.classList.remove("hidden");
        const btn = document.getElementById("rot-key-submit");
        if (btn) btn.classList.add("hidden");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Rotation failed: " + err.message);
      }
    },

    async rotateSubToken() {
      if (!confirm("Rotate the subscription token? Existing subscription URLs will stop working immediately; panel login and Root API Key are unaffected.")) return;
      try {
        const res = await UMX.api("POST", "/admin/rotate-sub-token", {}, { localOnly: true });
        if (UMX.me) {
          UMX.me.sub_token = res.sub_token;
          UMX.me.sub_path = res.sub_path;
        }
        UMX.toast("Subscription token rotated");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Rotation failed: " + err.message);
      }
    },

    async changePassword() {
      const current_password = document.getElementById("sec-cur-pass").value;
      const new_password = document.getElementById("sec-new-pass").value;
      if (!current_password || new_password.length < 6) {
        UMX.toast("Enter current password and a new password of at least 6 characters");
        return;
      }
      try {
        await UMX.api("POST", "/admin/change-password", { current_password, new_password }, { localOnly: true, ignoreAuthRedirect: true });
        UMX.toast("Password updated; other sessions signed out");
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Password update failed: " + err.message);
      }
    },

    openChangeUsernameModal() {
      const curUser = (UMX.me && UMX.me.username) || "";
      UMX.openModal(
        "Change Administrator Username",
        "Updates username only (password, 2FA, and Root API Key are preserved; other sessions will sign out).",
        `<div class="stack-sm">
          <label class="field"><span>Current Administrator Password</span><input id="chg-user-pass" type="password" placeholder="Enter current password" /></label>
          <label class="field"><span>New Username (3-32 chars: letters, digits, . _ -)</span><input id="chg-user-new" value="${UMX.esc(curUser)}" placeholder="e.g. admin_new" /></label>
        </div>`,
        `<button class="btn" onclick="UMX.closeModal()">Cancel</button>
         <button class="btn btn-primary" onclick="UMXViewsOps.submitChangeUsername()">Confirm Change</button>`
      );
    },

    async submitChangeUsername() {
      const current_password = (document.getElementById("chg-user-pass").value || "");
      const new_username = (document.getElementById("chg-user-new").value || "").trim();
      if (!current_password || new_username.length < 3) {
        UMX.toast("Enter current password and a new username of at least 3 characters");
        return;
      }
      try {
        const res = await UMX.api("POST", "/admin/change-username", { current_password, new_username }, { localOnly: true, ignoreAuthRedirect: true });
        if (UMX.me && res.username) UMX.me.username = res.username;
        UMX.closeModal();
        UMX.toast("Username updated to: " + (res.username || new_username));
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Username update failed: " + err.message);
      }
    },

    async unlockLoginLimiter() {
      try {
        await UMX.api("POST", "/admin/unlock-login", {}, { localOnly: true });
        UMX.toast("Cleared all Web UI 429 login lockout counters");
      } catch (err) {
        UMX.toast("Unlock failed: " + err.message);
      }
    },

    renderRecoveryCodesBlock(codes) {
      const list = Array.isArray(codes) ? codes : [];
      const joined = list.join("\n");
      return `
        <div class="alert-box">Save these 8 one-time recovery codes now. They are shown only once (each code works once).</div>
        <div class="recovery-grid">
          ${list.map((c) => `<div class="recovery-item">${UMX.esc(c)}</div>`).join("")}
        </div>
        <div class="row">
          <button class="btn btn-primary btn-sm" onclick="UMX.copyText(${UMX.jsArg(joined)})">Copy All 8 Recovery Codes</button>
        </div>`;
    },

    openEnable2FAModal(isRebind) {
      Ops._totpSetupToken = "";
      Ops._totpIsRebind = !!isRebind;
      UMX.openModal(
        isRebind ? "Rebind 2FA (TOTP)" : "Enable 2FA (TOTP)",
        "Standard RFC 6238 (Google Authenticator / 1Password / Microsoft Authenticator)",
        `<div class="stack-md">
          <div id="totp-step-1" class="stack-sm">
            <label class="field"><span>Step 1: Verify Current Administrator Password</span><input id="totp-setup-pass" type="password" placeholder="Enter current web login password" /></label>
            ${
              isRebind
                ? `<label class="field"><span>Current 6-Digit Code or Recovery Code</span><input id="totp-setup-cur-code" class="totp-code-input" type="text" placeholder="000000 or XXXX-XXXX" /></label>`
                : ""
            }
            <div class="row"><button class="btn btn-primary" onclick="UMXViewsOps.start2FASetup()">Generate QR Code &amp; Secret</button></div>
          </div>
          <div id="totp-step-2" class="stack-md hidden"></div>
          <div id="totp-step-3" class="stack-md hidden"></div>
        </div>`,
        `<button class="btn" onclick="UMX.closeModal()">Close</button>`
      );
    },

    async start2FASetup() {
      const password = (document.getElementById("totp-setup-pass").value || "");
      const curCodeEl = document.getElementById("totp-setup-cur-code");
      const current_code = curCodeEl ? curCodeEl.value.trim() : "";
      if (!password) {
        UMX.toast("Enter current administrator password");
        return;
      }
      if (Ops._totpIsRebind && !current_code) {
        UMX.toast("Rebinding 2FA requires your current 6-digit code or a recovery code");
        return;
      }
      try {
        const payload = Ops._totpIsRebind ? { password, current_code } : { password };
        const res = await UMX.api("POST", "/admin/2fa/setup", payload, { localOnly: true, ignoreAuthRedirect: true });
        Ops._totpSetupToken = res.setup_token || "";
        document.getElementById("totp-step-1").classList.add("hidden");
        const step2 = document.getElementById("totp-step-2");
        step2.innerHTML = `
          <div class="small muted">Step 2: Scan the QR code with your authenticator app (or enter the Base32 secret manually), then enter the 6-digit code below.</div>
          <div class="row" style="align-items:flex-start;gap:18px">
            <div class="qr-frame">${res.qr_svg || ""}</div>
            <div class="stack-sm" style="flex:1;min-width:220px">
              <div class="field">
                <span>Manual Secret (Base32)</span>
                <pre class="code-box" style="margin:0">${UMX.esc(res.secret || "")}</pre>
              </div>
              <div class="row">
                <button class="btn btn-sm" onclick="UMX.copyText(${UMX.jsArg(res.secret || "")})">Copy Secret</button>
                <button class="btn btn-sm" onclick="UMX.copyText(${UMX.jsArg(res.otpauth_uri || "")})">Copy otpauth URI</button>
              </div>
              <label class="field">
                <span>Enter 6-Digit Code from App</span>
                <input id="totp-enable-code" class="totp-code-input" type="text" inputmode="numeric" maxlength="8" placeholder="000000" />
              </label>
              <button class="btn btn-primary" onclick="UMXViewsOps.confirmEnable2FA()">Verify &amp; Enable 2FA</button>
            </div>
          </div>`;
        step2.classList.remove("hidden");
        const codeEl = document.getElementById("totp-enable-code");
        if (codeEl) setTimeout(() => codeEl.focus(), 30);
      } catch (err) {
        UMX.toast("2FA setup failed: " + err.message);
      }
    },

    async confirmEnable2FA() {
      const code = (document.getElementById("totp-enable-code").value || "").trim();
      if (!code) {
        UMX.toast("Enter the 6-digit code");
        return;
      }
      try {
        const res = await UMX.api("POST", "/admin/2fa/enable", { setup_token: Ops._totpSetupToken, code }, { localOnly: true, ignoreAuthRedirect: true });
        Ops._totpSetupToken = "";
        if (UMX.me) {
          UMX.me.totp_enabled = true;
          UMX.me.totp_recovery_remaining = res.recovery_remaining || (res.recovery_codes || []).length;
        }
        document.getElementById("totp-step-2").classList.add("hidden");
        const step3 = document.getElementById("totp-step-3");
        step3.innerHTML = Ops.renderRecoveryCodesBlock(res.recovery_codes);
        step3.classList.remove("hidden");
        UMX.toast("2FA enabled successfully");
        await UMX.renderActiveTab();
      } catch (err) {
        if (err.payload && err.payload.setup_expired) {
          Ops._totpSetupToken = "";
          UMX.toast("Too many attempts or setup expired; generate a fresh QR code");
          UMX.closeModal();
          return;
        }
        UMX.toast("Verification failed: " + err.message);
      }
    },

    openDisable2FAModal() {
      UMX.openModal(
        "Disable 2FA",
        "Enter your administrator password and a current 6-digit or recovery code to confirm.",
        `<div class="stack-sm">
          <label class="field"><span>Administrator Password</span><input id="totp-dis-pass" type="password" placeholder="Enter current password" /></label>
          <label class="field"><span>6-Digit Code or Recovery Code</span><input id="totp-dis-code" class="totp-code-input" type="text" placeholder="000000 or XXXX-XXXX" /></label>
        </div>`,
        `<button class="btn" onclick="UMX.closeModal()">Cancel</button>
         <button class="btn btn-danger" onclick="UMXViewsOps.submitDisable2FA()">Confirm Disable</button>`
      );
    },

    async submitDisable2FA() {
      const password = (document.getElementById("totp-dis-pass").value || "");
      const code = (document.getElementById("totp-dis-code").value || "").trim();
      if (!password || !code) { UMX.toast("Enter password and verification code"); return; }
      try {
        await UMX.api("POST", "/admin/2fa/disable", { password, code }, { localOnly: true, ignoreAuthRedirect: true });
        if (UMX.me) { UMX.me.totp_enabled = false; UMX.me.totp_recovery_remaining = 0; }
        UMX.closeModal();
        UMX.toast("2FA disabled");
        await UMX.renderActiveTab();
      } catch (err) { UMX.toast("Disable failed: " + err.message); }
    },
    openRegen2FARecoveryModal() {
      UMX.openModal(
        "Regenerate 8 Recovery Codes",
        "Previously unused recovery codes will be invalidated immediately.",
        `<div class="stack-sm">
          <div id="totp-regen-form" class="stack-sm">
            <label class="field"><span>Administrator Password</span><input id="totp-regen-pass" type="password" placeholder="Enter current password" /></label>
            <label class="field"><span>6-Digit TOTP Code</span><input id="totp-regen-code" class="totp-code-input" type="text" placeholder="000000" /></label>
            <div class="row"><button class="btn btn-primary" onclick="UMXViewsOps.submitRegen2FARecovery()">Regenerate Codes</button></div>
          </div>
          <div id="totp-regen-out" class="stack-sm hidden"></div>
        </div>`,
        `<button class="btn" onclick="UMX.closeModal()">Close</button>`
      );
    },
    async submitRegen2FARecovery() {
      const password = (document.getElementById("totp-regen-pass").value || "");
      const code = (document.getElementById("totp-regen-code").value || "").trim();
      if (!password || !code) { UMX.toast("Enter password and current 6-digit code"); return; }
      try {
        const res = await UMX.api("POST", "/admin/2fa/recovery-codes", { password, code }, { localOnly: true, ignoreAuthRedirect: true });
        if (UMX.me) UMX.me.totp_recovery_remaining = res.recovery_remaining || 8;
        document.getElementById("totp-regen-form").classList.add("hidden");
        const out = document.getElementById("totp-regen-out");
        out.innerHTML = Ops.renderRecoveryCodesBlock(res.recovery_codes);
        out.classList.remove("hidden");
        UMX.toast("Regenerated 8 recovery codes");
        await UMX.renderActiveTab();
      } catch (err) { UMX.toast("Regeneration failed: " + err.message); }
    },
    openACMEModal(presetDomain) {
      UMX.openModal(
        "Issue Let's Encrypt / ZeroSSL ACME Certificate",
        "Supports domains, wildcards (*.example.com via DNS), and public IP addresses (Let's Encrypt shortlived HTTP-01 on port 80)",
        `<div class="stack-sm">
          <label class="field"><span>Primary Domain or Public IP (e.g. example.com or 203.0.113.10)</span><input id="acme-dom" value="${UMX.esc(presetDomain || "")}" placeholder="example.com or 203.0.113.10" /></label>
          <label class="field"><span>Additional Domains / Wildcard or IP SANs (comma-separated, optional)</span><input id="acme-alt" placeholder="*.example.com, 2001:db8::1" /></label>
          <label class="field"><span>Contact Email (optional)</span><input id="acme-email" placeholder="admin@example.com" /></label>
          <label class="field"><span>Challenge Mode (IP certs require standalone or webroot on port 80)</span>
            <select id="acme-chal">
              <option value="standalone">standalone (temporary port 80 listener - recommended for fresh VPS / IP certs)</option>
              <option value="webroot">webroot (port 80 static directory)</option>
              <option value="dns">dns (DNS API challenge - domains &amp; wildcards only)</option>
            </select>
          </label>
          <label class="field"><span>DNS Provider Code (dns mode only, e.g. dns_cf)</span><input id="acme-dns" placeholder="dns_cf" /></label>
          <label class="field"><span>DNS API Env Vars (KEY=VALUE per line, dns mode only)</span><textarea id="acme-env" rows="3" placeholder="CF_Token=your_api_token"></textarea></label>
        </div>`,
        `<button class="btn" onclick="UMX.closeModal()">Cancel</button>
         <button class="btn btn-primary" onclick="UMXViewsOps.submitACME()">Issue Certificate</button>`
      );
    },
    async submitACME() {
      const env = {};
      const envRaw = (document.getElementById("acme-env") && document.getElementById("acme-env").value) || "";
      for (const ln of envRaw.split("\n")) {
        const t = ln.trim();
        if (!t || t.startsWith("#")) continue;
        const idx = t.indexOf("=");
        if (idx > 0) env[t.slice(0, idx).trim()] = t.slice(idx + 1).trim();
      }
      const altRaw = (document.getElementById("acme-alt") && document.getElementById("acme-alt").value) || "";
      const alt_domains = altRaw ? altRaw.split(",").map((s) => s.trim()).filter(Boolean) : [];
      UMX.toast("Issuing ACME certificate...");
      try {
        await UMX.api("POST", "/certs/acme", {
          domain: document.getElementById("acme-dom").value.trim(), alt_domains,
          email: document.getElementById("acme-email").value.trim(), challenge: document.getElementById("acme-chal").value,
          dns_provider: document.getElementById("acme-dns").value.trim(), env,
        });
        UMX.closeModal();
        UMX.toast("ACME certificate issued");
        await UMX.renderActiveTab();
      } catch (err) { UMX.toast("ACME issuance failed: " + err.message); }
    },
    async testCertResolve(inputId, outId) {
      const inEl = document.getElementById(inputId || "cert-resolve-host");
      const outEl = document.getElementById(outId || "cert-resolve-out");
      const host = (inEl && inEl.value.trim()) || "";
      if (!host || !outEl) return;
      try {
        const res = await UMX.api("GET", `/certs/resolve?host=${encodeURIComponent(host)}`);
        outEl.textContent = JSON.stringify(res, null, 2);
        outEl.classList.remove("hidden");
      } catch (err) { UMX.toast("Resolve failed: " + err.message); }
    },
  });
})();
