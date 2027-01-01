(function () {
  "use strict";

  const Ops = (window.UMXViewsOps = window.UMXViewsOps || {});
  Object.assign(Ops, {
    async renderSettingsAndDiag(root) {
      const sub = UMX.subTabs.settings || "panel";
      const tabsBar = `
        <div class="seg-control">
          <button class="seg-btn ${sub === "panel" ? "active" : ""}" onclick="UMX.subTabs.settings='panel';UMX.renderActiveTab()">Panel &amp; Cert Center</button>
          <button class="seg-btn ${sub === "security" ? "active" : ""}" onclick="UMX.subTabs.settings='security';UMX.renderActiveTab()">Security Audit &amp; BBR</button>
          <button class="seg-btn ${sub === "diag" ? "active" : ""}" onclick="UMX.subTabs.settings='diag';UMX.renderActiveTab()">VPS Diagnostics [80]</button>
          <button class="seg-btn ${sub === "rescue" ? "active" : ""}" onclick="UMX.subTabs.settings='rescue';UMX.renderActiveTab()">Rescue, Doctor &amp; Spec</button>
        </div>`;

      let content = "";

      if (sub === "panel") {
        const [pcfg, secPol, certs, langMeta] = await Promise.all([
          UMX.api("GET", "/panel-config"),
          UMX.api("GET", "/admin/security-policy", undefined, { localOnly: true }),
          UMX.api("GET", "/certs"),
          UMX.api("GET", "/languages", undefined, { localOnly: true }).catch(() => null),
        ]);
        const curUILang = window.UMX_I18N ? window.UMX_I18N.normalizeLocale(pcfg.ui_language || pcfg.language || "en-US") : "en-US";
        const curCLILang = window.UMX_I18N ? window.UMX_I18N.normalizeLocale(pcfg.cli_language || pcfg.language || "en-US") : "en-US";
        const localeSlots = (langMeta && Array.isArray(langMeta.languages) && langMeta.languages.length > 0)
          ? langMeta.languages
          : [
              { index: 1, code: "en-US", name: "English (United States)", supported: true },
              { index: 2, code: "zh-CN", name: "简体中文（中国）", supported: true },
              { index: 3, code: "zh-TW", name: "繁體中文（台灣）", supported: true },
              { index: 19, code: "hbo", name: "עברית מקראית (Biblical Hebrew) [RTL]", dir: "rtl", supported: true },
              { index: 20, code: "custom", name: "Custom Language Library (custom.json / custom/*.json)", supported: true, custom_menu: true },
            ];
        if (langMeta) UMX.langMeta = langMeta;
        const customCat = (langMeta && langMeta.custom_catalog) || pcfg.custom_catalog || null;
        const normalizeSelectVal = (code) => {
          if (!code || code === "en-US") return "en";
          return code;
        };
        const buildLangOptions = (selectedCode) => {
          const isCustomActive = selectedCode === "custom" || String(selectedCode || "").startsWith("custom:");
          return localeSlots.map((slot) => {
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
        content = `
          <div class="stack-lg">
            <div class="card stack-md">
              <div class="card-title">Panel Exposure Mode, Edition &amp; Locale</div>
              <div class="grid-2">
                <label class="field"><span>Panel Mode</span>
                  <select id="cfg-pmode">
                    <option value="random_high_port" ${pcfg.panel_mode === "random_high_port" ? "selected" : ""}>Random High Port (HTTPS enforced)</option>
                    <option value="port_443_sync" ${pcfg.panel_mode === "port_443_sync" ? "selected" : ""}>(In Development) Port 443 Sync (panel.sock)</option>
                    <option value="localhost_only" ${pcfg.panel_mode === "localhost_only" ? "selected" : ""}>Localhost Only (127.0.0.1)</option>
                    <option value="headless_cli" ${pcfg.panel_mode === "headless_cli" ? "selected" : ""}>Headless CLI (Web UI disabled)</option>
                  </select>
                </label>
                <label class="field"><span>Panel TLS Certificate Tier</span>
                  <select id="cfg-tls-tier">
                    <option value="none" ${pcfg.panel_tls_tier === "none" ? "selected" : ""}>0. No External TLS (localhost / CLI only)</option>
                    <option value="domain_acme" ${pcfg.panel_tls_tier === "domain_acme" ? "selected" : ""}>1. Domain ACME Certificate</option>
                    <option value="self_signed" ${pcfg.panel_tls_tier === "self_signed" ? "selected" : ""}>2. Self-Signed ECDSA (not for VVT)</option>
                    <option value="ip_cert" ${pcfg.panel_tls_tier === "ip_cert" ? "selected" : ""}>3. CA-Issued IP Certificate</option>
                  </select>
                </label>
                <label class="field"><span>Panel HTTPS Domain (required for 443 sync or ACME)</span>
                  <input id="cfg-tls-domain" value="${UMX.esc(pcfg.panel_tls_domain || "")}" placeholder="e.g. panel.example.com" />
                </label>
                <label class="field"><span>Interface Theme (Appearance)</span>
                  <div class="row" style="gap:8px">
                    <span class="badge badge-outline ltr-tech" style="padding:6px 10px">${UMX.esc((window.UMXTheme && UMXTheme.current && UMXTheme.current.preset) || "system")}</span>
                    <button type="button" class="btn btn-sm btn-primary" onclick="UMX.openLanguageSwitcherModal('theme')">Appearance Studio</button>
                    <button type="button" class="btn btn-sm" onclick="UMXTheme.resetServerTheme()">Reset</button>
                  </div>
                </label>
                <label class="field"><span>Proxy Kernels Edition (Tab 02)</span>
                  <select id="cfg-proxy-edition">
                    <option value="standard" ${(pcfg.proxy_edition || pcfg.edition) !== "full" ? "selected" : ""}>Proxy Standard (5 Modern Primary)</option>
                    <option value="full" ${(pcfg.proxy_edition || pcfg.edition) === "full" ? "selected" : ""}>Proxy Full (Includes Standalone &amp; Legacy)</option>
                  </select>
                </label>
                <label class="field"><span>App &amp; Runtime Edition (Tab 03)</span>
                  <select id="cfg-runtime-edition">
                    <option value="standard" ${(pcfg.runtime_edition || pcfg.edition) !== "full" ? "selected" : ""}>App &amp; Runtime Standard</option>
                    <option value="full" ${(pcfg.runtime_edition || pcfg.edition) === "full" ? "selected" : ""}>App &amp; Runtime Full (Compilers &amp; Full DBs)</option>
                  </select>
                </label>
              </div>
              ${Ops.renderLocaleMechanismGuideHTML ? Ops.renderLocaleMechanismGuideHTML() : ""}
              <div class="grid-2">
                <label class="field"><span>Web UI Language (ui_language)</span>
                  <select id="cfg-ui-lang" dir="ltr" data-i18n-skip data-prev="${UMX.esc(normalizeSelectVal(curUILang))}" onchange="UMXViewsOps.handleLocaleSelectChange('ui', this)">${buildLangOptions(curUILang)}</select>
                </label>
                <label class="field"><span>SSH CLI Language (cli_language)</span>
                  <select id="cfg-cli-lang" dir="ltr" data-i18n-skip data-prev="${UMX.esc(normalizeSelectVal(curCLILang))}" onchange="UMXViewsOps.handleLocaleSelectChange('cli', this)">${buildLangOptions(curCLILang)}</select>
                </label>
                <label class="field"><span>Node Role (node_role)</span>
                  <select id="cfg-node-role">
                    <option value="standalone" ${!pcfg.node_role || pcfg.node_role === "standalone" ? "selected" : ""}>Standalone (standalone)</option>
                    <option value="master" ${pcfg.node_role === "master" ? "selected" : ""}>Controller Master (master)</option>
                    <option value="agent" ${pcfg.node_role === "agent" ? "selected" : ""}>Managed Agent (agent)</option>
                  </select>
                </label>
                <label class="field"><span>Node Region Tag (optional)</span>
                  <input id="cfg-node-region" value="${UMX.esc(pcfg.node_region || "")}" placeholder="e.g. Region-A" />
                </label>
                <label class="field"><span>Master Endpoint (optional for agents)</span>
                  <input id="cfg-master-endpoint" value="${UMX.esc(pcfg.master_endpoint || "")}" placeholder="e.g. https://master.example.com:56034" />
                </label>
                <label class="field"><span>Repository Source (GitHub owner/repo)</span>
                  <input id="cfg-repo-slug" class="ltr-tech" dir="ltr" value="${UMX.esc(pcfg.repo_slug || "")}" placeholder="${UMX.esc(pcfg.default_repo_slug || "AUTCP/Umbramux")}" />
                </label>
              </div>
              <div class="mono small muted ltr-tech">Node ID: ${UMX.esc(pcfg.node_id || "local")} \u00b7 Locale (UI/CLI): ${UMX.esc(pcfg.ui_language || pcfg.language || "en-US")} / ${UMX.esc(pcfg.cli_language || pcfg.language || "en-US")} \u00b7 Listen: ${UMX.esc(pcfg.effective_listen || "disabled")} \u00b7 TLS: ${UMX.esc(pcfg.panel_tls_tier)}</div>
              ${pcfg.custom_locale ? `<div class="mono small muted ltr-tech">Custom Locale Library (${UMX.esc((customCat && customCat.custom_dir) || "/opt/umbramux/locales/custom")}): ${customCat ? `${customCat.total_files_found || 0}/${(customCat.max_items || 99) - 1} user pack(s) · template=${UMX.esc(pcfg.custom_locale.status || "not_loaded")}` : (pcfg.custom_locale.loaded ? `Loaded (${pcfg.custom_locale.key_count || 0} keys)` : "Not loaded")}</div>` : ""}
              ${(() => {
                const gs = window.UMX_I18N && window.UMX_I18N.getPackStats ? window.UMX_I18N.getPackStats(curUILang) : null;
                const extSt = langMeta && langMeta.external_status;
                const isExternalUnloaded = curUILang !== "en-US" && curUILang !== "zh-CN" && curUILang !== "zh-TW" && (!extSt || !extSt.loaded);
                const issues = [];
                if (gs && gs.trippedSurfaces && gs.trippedSurfaces.length) issues.push("surfaces=" + gs.trippedSurfaces.join(","));
                if (gs && gs.trippedScopes && gs.trippedScopes.length) issues.push("scopes=" + gs.trippedScopes.join(","));
                if (gs && gs.driftBlockedKeys > 0) issues.push("drift_blocked=" + gs.driftBlockedKeys);
                let guardLine = gs
                  ? `<div class="small muted"><span>5-Level Locale Guard</span> (<span class="mono ltr-tech" dir="ltr">${UMX.esc(gs.code)}</span>): ${
                      issues.length
                        ? `<span>Guarded</span> (<span class="mono ltr-tech" dir="ltr">${UMX.esc(issues.join(" · "))}</span>)`
                        : `<span>All scopes healthy</span>`
                    } \u00b7 <span class="mono ltr-tech" dir="ltr">keys=${gs.keyCount || 0}</span></div>`
                  : "";
                if (isExternalUnloaded) {
                  guardLine += `<div class="alert-box small"><strong>External Locale Pack Not Installed (${UMX.esc(curUILang)}) / 外置语言包尚未安装：</strong>Safe fallback chain is active. Click <strong>Download External Pack</strong> below to fetch it on demand, or reset to default <code>en-US</code>. / 当前已自动启用安全回退链，可点击下方「按需下载外置语言包」拉取或重置为默认语言。</div>`;
                } else if (issues.length > 0) {
                  guardLine += `<div class="alert-box small"><strong>5-Level Locale Guard Active / 5 级防崩溃语言保护已触发：</strong>Affected scopes or drifted keys safely fell back (${UMX.esc(issues.join(" · "))}). Click <strong>Download External Pack</strong> to refresh or reset to <code>en-US</code>. / 异常模块或过时词条已自动安全回退，可重新下载匹配版本语言包或重置为默认英文。</div>`;
                }
                return guardLine;
              })()}
              <div class="row">
                <button class="btn btn-primary btn-sm" onclick="UMXViewsOps.savePanelConfig()">Save Panel Config (restart umbramux-portd / umbramux-core if listener changes)</button>
                <button class="btn btn-sm" onclick="UMXViewsOps.openCustomLocaleLibraryModal('both')">Custom Language Library [20]</button>
                <button class="btn btn-sm" onclick="UMXViewsOps.downloadExternalLocalePack()">Download External Pack</button>
                <button class="btn btn-sm" onclick="UMX.reloadCustomLocale()">Reload Custom Locale</button>
              </div>
            </div>

            <div class="card stack-md">
              <div class="card-title">Stealth Paths, Anti-Leak Controls &amp; Isolated Credentials</div>
              ${UMX.activeServer !== "local" ? `<div class="alert-box">You are currently viewing remote VPS (<code>${UMX.esc(UMX.activeServer)}</code>). Stealth paths, Root API Key, subscription token, and admin credentials below always operate strictly on the <strong>local panel</strong>.</div>` : ""}
              <div class="grid-2">
                <label class="field"><span>Panel Entry Path (panel_path)</span>
                  <input id="sec-panel-path" value="${UMX.esc(secPol.panel_path || "")}" placeholder="/p-xxxxxxxx" />
                </label>
                <label class="field"><span>Independent Subscription Path (sub_path)</span>
                  <input id="sec-sub-path" value="${UMX.esc(secPol.sub_path || "")}" placeholder="/s-xxxxxxxx" />
                </label>
                <label class="field"><span>Allowed Host Whitelist (comma-separated, blank = any)</span>
                  <input id="sec-allowed-hosts" value="${UMX.esc((secPol.allowed_hosts || []).join(", "))}" placeholder="panel.example.com" />
                </label>
                <label class="field"><span>${UMX.locale === "zh-TW" ? "根路徑與反指紋偽裝模式 (decoy_mode)" : "Root Path & Anti-Fingerprint Decoy Mode (decoy_mode)"}</span>
                  <select id="sec-decoy-mode" onchange="UMXViewsOps.onDecoyModeChange()">
                    ${(() => {
                      const rawMode = String(secPol.decoy_mode || "mimic").toLowerCase();
                      const normMode = rawMode === "404" ? "mimic" : rawMode === "html" ? "custom_html" : rawMode;
                      const zh = UMX.locale === "zh-TW";
                      return `
                        <option value="close" ${normMode === "close" ? "selected" : ""}>${zh ? "直接斷開連線（靜默關閉，不回傳內容）" : "Direct Connection Drop (Silent Close)"}</option>
                        <option value="mimic" ${normMode === "mimic" ? "selected" : ""}>${zh ? "模仿標準伺服器（Nginx / Caddy / Go）" : "Standard Server Mimicry (Nginx / Caddy / Go)"}</option>
                        <option value="proxy" ${normMode === "proxy" ? "selected" : ""}>${zh ? "反向代理目標網站" : "Reverse Proxy Target Website"}</option>
                        <option value="custom_html" ${normMode === "custom_html" ? "selected" : ""}>${zh ? "自訂 HTML 偽裝頁（未完成 / 研發中）" : "Custom HTML Decoy (Not Finished / In Development)"}</option>
                      `;
                    })()}
                  </select>
                </label>
              </div>
              ${(() => {
                const rawMode = String(secPol.decoy_mode || "mimic").toLowerCase();
                const normMode = rawMode === "404" ? "mimic" : rawMode === "html" ? "custom_html" : rawMode;
                const mimicProf = String(secPol.decoy_mimic_profile || "mixed").toLowerCase();
                const proxyMode = String(secPol.decoy_proxy_mode || "live").toLowerCase();
                const zh = UMX.locale === "zh-TW";
                const snapInfo = secPol.decoy_snapshot_cached
                  ? (zh ? `已儲存本地快照（抓取時間：${UMX.esc(secPol.decoy_snapshot_fetched_at || "-")}）` : `Local snapshot cached (captured: ${UMX.esc(secPol.decoy_snapshot_fetched_at || "-")})`)
                  : (zh ? "尚未建立本地快照（首次訪問或手動重新抓取時建立，之後不會自動更新）" : "No local snapshot yet (captured once on first hit or manual refresh; never auto-updates)");
                return `
                  <div id="sec-decoy-mimic-box" class="grid-2 ${normMode === "mimic" ? "" : "hidden"}">
                    <label class="field"><span>${zh ? "模仿伺服器指紋（二級選項）" : "Server Mimicry Profile (Sub-option)"}</span>
                      <select id="sec-decoy-mimic-profile">
                        <option value="mixed" ${mimicProf === "mixed" ? "selected" : ""}>${zh ? "適當隨機混用（推薦：Nginx / Caddy / Go）" : "Controlled Random Mix (Recommended: Nginx / Caddy / Go)"}</option>
                        <option value="nginx" ${mimicProf === "nginx" ? "selected" : ""}>${zh ? "Nginx 標準 404" : "Nginx Default 404"}</option>
                        <option value="caddy" ${mimicProf === "caddy" ? "selected" : ""}>${zh ? "Caddy 標準空白 404" : "Caddy Minimal 404"}</option>
                        <option value="go" ${mimicProf === "go" ? "selected" : ""}>${zh ? "Go 標準純文字 404" : "Go Plain-Text 404"}</option>
                      </select>
                    </label>
                    <div class="small muted" style="align-self:end;padding-bottom:6px">
                      ${zh ? "「適當隨機混用」會在合法的 Nginx / Caddy / Go 404 格式間隨機微擾，避免固定 HTML 雜湊指紋與格式出錯。" : "Controlled Random Mix rotates across valid Nginx / Caddy / Go 404 responses to prevent static HTML hash fingerprinting without malformed responses."}
                    </div>
                  </div>
                  <div id="sec-decoy-proxy-box" class="stack-sm ${normMode === "proxy" ? "" : "hidden"}">
                    <div class="grid-2">
                      <label class="field"><span>${zh ? "反向代理運作模式（二級選項）" : "Reverse Proxy Mode (Sub-option)"}</span>
                        <select id="sec-decoy-proxy-mode">
                          <option value="live" ${proxyMode === "live" ? "selected" : ""}>${zh ? "即時轉發（透明即時反代）" : "Live Forwarding (Real-Time Proxy)"}</option>
                          <option value="snapshot" ${proxyMode === "snapshot" ? "selected" : ""}>${zh ? "抓取並儲存本地快照（不自動更新）" : "Local Snapshot (Capture Once, No Auto-Update)"}</option>
                          <option value="hybrid" ${proxyMode === "hybrid" ? "selected" : ""}>${zh ? "混合模式（首頁本地快照 + 子路徑即時轉發）" : "Hybrid Mode (Local Root Snapshot + Live Subpaths)"}</option>
                        </select>
                      </label>
                      <label class="field"><span>${zh ? "反代目標網址 (decoy_proxy_target)" : "Reverse Proxy Target URL (decoy_proxy_target)"}</span>
                        <input id="sec-decoy-proxy-target" value="${UMX.esc(secPol.decoy_proxy_target || "")}" placeholder="https://example.com" />
                      </label>
                    </div>
                    <div class="row-between">
                      <span class="small muted">${snapInfo}</span>
                      <button class="btn btn-sm" type="button" onclick="UMXViewsOps.saveSecurityPolicy(true)">${zh ? "手動抓取 / 更新本地快照" : "Capture / Refresh Local Snapshot"}</button>
                    </div>
                  </div>
                  <div id="sec-decoy-custom-box" class="alert-box small ${normMode === "custom_html" ? "" : "hidden"}">
                    <strong>${zh ? "尚未完成（研發中）" : "Not Finished (In Development)"}:</strong>
                    ${zh ? "自訂 HTML 偽裝頁目前僅保留設定介面，詳細編輯與檔案管理將於後續版本完成；目前會安全回退至標準 404，不再輸出舊版固定偽裝頁。" : "Custom HTML decoy currently exposes the interface placeholder only and will be completed in a later release. It safely falls back to a standard 404 without serving the legacy static card."}
                  </div>
                  <label class="row" style="gap:8px;align-items:center;cursor:pointer">
                    <input id="sec-strict-sni" type="checkbox" ${secPol.strict_sni ? "checked" : ""} />
                    <span><strong>${zh ? "嚴格 SNI 過濾 (strict_sni)" : "Strict TLS SNI Filter (strict_sni)"}</strong> — <span class="small muted">${zh ? "僅限已綁定網域時生效；直接掃 IP 或帶錯誤 SNI 連線將在 TLS 握手階段直接拒絕（連憑證都不回傳）。純 IP 憑證環境請勿依賴此項。" : "Active only when a domain is bound; rejects raw IP probes or mismatched SNI at TLS handshake before sending the certificate."}</span></span>
                  </label>
                `;
              })()}
              <div class="row"><button class="btn btn-primary btn-sm" onclick="UMXViewsOps.saveSecurityPolicy(false)">Save Stealth &amp; Anti-Leak Policy</button></div>

              <div class="grid-2">
                <div class="card stack-sm">
                  <div class="row-between">
                    <strong>Two-Factor Auth 2FA (TOTP)</strong>
                    <span class="badge ${secPol.totp_enabled ? "badge-solid" : "badge-outline"}">${secPol.totp_enabled ? "Enabled" : "Disabled"}</span>
                  </div>
                  <div class="mono small muted">
                    ${secPol.totp_enabled ? `Unused recovery codes remaining: ${secPol.totp_recovery_remaining || 0}` : "RFC 6238 compatible with Google / Microsoft Authenticator, 1Password, and Apple Passwords"}
                  </div>
                  <div class="small muted">Requires password + 6-digit TOTP code on sign-in. If locked out, use a recovery code or run <code>umbramux sys setting 2fa disable</code> via SSH.</div>
                  <div class="row">
                    ${
                      secPol.totp_enabled
                        ? `<button class="btn btn-sm" onclick="UMXViewsOps.openEnable2FAModal(true)">Rebind 2FA</button>
                           <button class="btn btn-sm" onclick="UMXViewsOps.openRegen2FARecoveryModal()">Regenerate Codes</button>
                           <button class="btn btn-sm btn-danger" onclick="UMXViewsOps.openDisable2FAModal()">Disable 2FA</button>`
                        : `<button class="btn btn-sm btn-primary" onclick="UMXViewsOps.openEnable2FAModal(false)">Enable 2FA</button>`
                    }
                  </div>
                </div>
                <div class="card stack-sm">
                  <div class="row-between">
                    <strong>Administrator Credentials</strong>
                    <span class="mono small muted">${UMX.esc(secPol.username || (UMX.me && UMX.me.username) || "")}</span>
                  </div>
                  <input id="sec-cur-pass" type="password" placeholder="Current password" />
                  <input id="sec-new-pass" type="password" placeholder="New password (min 6 chars)" />
                  <div class="row">
                    <button class="btn btn-sm btn-primary" onclick="UMXViewsOps.changePassword()">Update Password</button>
                    <button class="btn btn-sm" onclick="UMXViewsOps.openChangeUsernameModal()">Change Username</button>
                    <button class="btn btn-sm" onclick="UMXViewsOps.unlockLoginLimiter()">Clear 429 Lock</button>
                  </div>
                </div>
                <div class="card stack-sm">
                  <strong>Root API Key (Shown Once)</strong>
                  <div class="mono small muted">Current mask: ${UMX.esc(secPol.api_key_mask || "unset")}</div>
                  <div class="small muted">Used exclusively for Multi-VPS and CLI automation. Stored hashed on disk (never paste into the Web login password field).</div>
                  <div class="row"><button class="btn btn-sm btn-primary" onclick="UMXViewsOps.openRotateAPIKeyModal()">Rotate &amp; Reveal Once</button></div>
                </div>
                <div class="card stack-sm">
                  <strong>Subscription Token (sub_token)</strong>
                  <div class="mono small muted" style="word-break:break-all">${UMX.esc(secPol.sub_token || "")}</div>
                  <div class="small muted">Strictly isolated from the Root API Key; rotating it does not affect panel login or API access.</div>
                  <div class="row"><button class="btn btn-sm" onclick="UMXViewsOps.rotateSubToken()">Rotate Sub Token</button></div>
                </div>
              </div>
            </div>

            ${Ops.renderCertCenterSection(
              certs,
              "settings-cert-resolve-host",
              "settings-cert-resolve-out",
              "Shared Certificate Center",
              "Centralized ACME certificates, SAN/wildcard certs, and custom IP certificates shared across VVT, Hysteria 2, Mid-Nginx sites, and the Web panel.",
              "Certificate Policy: prefer domain ACME CA certificates (shared cleanly across VVT / Hysteria 2 / 443 sites); self-signed certificates carry MITM risk and are <strong>not suitable for VVT camouflage sites</strong>."
            )}
          </div>`;
      } else if (sub === "security") {
        const [rprx, bbr] = await Promise.all([
          UMX.api("GET", "/security/exposure-score?offline=false").catch((err) => ({ _missing: err.status === 501, _error: err.status !== 501, error: err.message })),
          UMX.api("GET", "/security/bbr").catch((err) => ({ _missing: err.status === 501, _error: err.status !== 501, error: err.message })),
        ]);
        if (rprx._missing || bbr._missing) {
          content = `
            <div class="card-dashed stack-sm">
              <div class="card-title">Optional Component umbramux-features Not Installed</div>
              <div class="small muted">6-dimension exposure risk scoring (inspired by RPRX &amp; the XTLS community), TCP BBR tuning, and SNI probing belong to the optional <code>umbramux-features</code> component. <code>umbramux-core</code> operates independently without it.</div>
              <div class="mono small muted">${UMX.esc(rprx.error || bbr.error || "")}</div>
            </div>`;
        } else if (rprx._error || bbr._error) {
          content = `
            <div class="card-dashed stack-sm">
              <div class="card-title">umbramux-features Execution Error</div>
              <div class="small muted">Run <code>umbramux verify</code> or <code>journalctl -u umbramux-core</code> to inspect details.</div>
              <div class="mono small muted">${UMX.esc(rprx.error || bbr.error || "")}</div>
            </div>`;
        } else {
          const rprxScore = Number(rprx.total_score || 0);
          const rprxVerdict =
            rprxScore <= 20
              ? { cls: "verdict-good", badge: "Low Risk", title: "Exposure profile is low and safe for steady operation", sub: "Protocol camouflage and panel isolation metrics are within safe thresholds." }
              : rprxScore <= 60
              ? { cls: "verdict-warn", badge: "Moderate Risk", title: "Moderate exposure penalties detected; hardening recommended", sub: "Address flagged +score items below (egress filtering, HTTPS panel, or localhost lock)." }
              : { cls: "verdict-bad", badge: "High Risk", title: "High cumulative exposure score detected", sub: "Apply hardening actions below immediately and avoid plaintext panel exposure." };
          Ops._lastRPRXRaw = rprx;
          content = `
          <div class="stack-lg">
            <div class="verdict-banner ${rprxVerdict.cls}">
              <div class="row-between">
                <div class="row">
                  <span class="badge ${rprxScore <= 20 ? "badge-solid" : "badge-dashed"}">${rprxVerdict.badge}</span>
                  <span class="verdict-title">${rprxVerdict.title}</span>
                </div>
                <div class="metric-val">${rprx.total_score} <span class="small muted">/ ${rprx.max_possible} pts</span></div>
              </div>
              <div class="small muted">${rprxVerdict.sub} (${UMX.esc(rprx.threshold_note || "")})</div>
            </div>

            <div class="card-strong stack-sm">
              <div class="row-between">
                <div>
                  <div class="card-title" style="margin:0">6-Dimension Exposure Risk Breakdown (Lower Is Safer)</div>
                  <div class="small muted">Trigger status and remediation advice for each check</div>
                  <div class="small muted">Scoring methodology inspired by RPRX &amp; the XTLS community.</div>
                </div>
                <div class="row">
                  <button class="btn btn-sm" onclick="UMXViewsOps.toggleRawBox('rprx-raw-json', this)">Show Raw JSON</button>
                  <button class="btn btn-sm" onclick="UMX.copyText(JSON.stringify(UMXViewsOps._lastRPRXRaw || {}, null, 2))">Copy JSON</button>
                </div>
              </div>
              <div class="table-wrap">
                <table>
                  <thead><tr><th>Dimension</th><th>Status</th><th>Penalty</th><th>Explanation &amp; Remediation</th></tr></thead>
                  <tbody>
                    ${(rprx.items || [])
                      .map(
                        (it) => `<tr>
                          <td><strong>${UMX.esc(it.name)}</strong><div class="small muted">${UMX.esc(it.category)}</div></td>
                          <td>${it.triggered ? `<span class="badge badge-dashed">Action Needed</span>` : `<span class="badge badge-solid">Pass</span>`}</td>
                          <td class="mono">${it.triggered ? `<strong>+${it.score}</strong>` : `<span class="muted">0</span>`}</td>
                          <td class="small">${UMX.esc(it.detail)}${it.remediation ? `<div class="muted">Recommendation: ${UMX.esc(it.remediation)}</div>` : ""}</td>
                        </tr>`
                      )
                      .join("")}
                  </tbody>
                </table>
              </div>
              <div class="row">
                <button class="btn btn-primary btn-sm" onclick="UMXViewsOps.harden('ban-cn')">Inject Egress Block (-40)</button>
                <button class="btn btn-sm" onclick="UMXViewsOps.harden('panel-localhost')">Lock Panel to Localhost (-50)</button>
                <button class="btn btn-sm" onclick="UMXViewsOps.harden('panel-https')">Enable Self-Signed HTTPS (-50)</button>
              </div>
              <pre id="rprx-raw-json" class="code-box hidden">${UMX.esc(JSON.stringify(rprx, null, 2))}</pre>
            </div>

            <div class="grid-2">
              <div class="card stack-sm">
                <div class="card-title">TCP BBR Congestion Control</div>
                <div class="mono small">OS: ${UMX.esc(bbr.os)} | Kernel: ${UMX.esc(bbr.kernel)}</div>
                <div class="mono small">Algorithm: <strong>${UMX.esc(bbr.current_congestion)}</strong> | qdisc: ${UMX.esc(bbr.default_qdisc)}</div>
                <div class="small muted">${bbr.bbr_enabled ? "BBR is active and TCP congestion tuning is applied." : "BBR is not yet active; enable BBR + fq to improve high-latency throughput."}</div>
                <button class="btn btn-primary btn-sm" onclick="UMXViewsOps.enableBBR()">${bbr.bbr_enabled ? "BBR Active (Re-apply Tuning)" : "Enable TCP BBR + fq"}</button>
              </div>
              <div class="card stack-sm">
                <div class="card-title">REALITY SNI Target Inspector (TLS 1.3 + H2)</div>
                <div class="row">
                  <input id="sni-probe-dom" class="btn ltr-tech" style="text-align:left;flex:1" value="www.microsoft.com" />
                  <button class="btn btn-primary btn-sm" id="sni-probe-btn" onclick="UMXViewsOps.probeSNI()">Probe SNI</button>
                </div>
                <div id="sni-probe-summary" class="hidden"></div>
                <pre id="sni-probe-out" class="code-box hidden"></pre>
              </div>
            </div>
          </div>`;
        }
      } else if (sub === "diag") {
        const [disc, catalog] = await Promise.all([
          UMX.api("GET", "/diagnostics/disclaimer").catch((err) => ({ _missing: err.status === 501, _error: err.status !== 501, error: err.message })),
          UMX.api("GET", "/probe/catalog").catch(() => []),
        ]);
        if (disc._missing) {
          content = `
            <div class="card-dashed stack-sm">
              <div class="card-title">Optional Component umbramux-features Not Installed</div>
              <div class="small muted">VPS Network Diagnostics [80] (IP quality, streaming unlocks, global probes, speedtests) belongs to the optional <code>umbramux-features</code> component.</div>
              <div class="mono small muted">${UMX.esc(disc.error || "")}</div>
            </div>`;
        } else if (disc._error) {
          content = `
            <div class="card-dashed stack-sm">
              <div class="card-title">Diagnostics Component Error</div>
              <div class="small muted">Run <code>umbramux verify</code> to verify <code>umbramux-features</code> integrity.</div>
              <div class="mono small muted">${UMX.esc(disc.error || "")}</div>
            </div>`;
        } else {
          const diagMode = Ops._diagMode || "overview";
          content = `
          <div class="stack-md">
            <div class="alert-box">
              <strong>[Free Auxiliary Diagnostics Notice]</strong><br/>${UMX.esc(disc.disclaimer || "")}
            </div>

            <div class="row-between" style="flex-wrap:wrap;gap:10px">
              <div class="seg-control">
                <button class="seg-btn ${diagMode === "overview" ? "active" : ""}" onclick="UMXViewsOps.setDiagMode('overview')">Overview (One-Click Check)</button>
                <button class="seg-btn ${diagMode === "detail" ? "active" : ""}" onclick="UMXViewsOps.setDiagMode('detail')">Detailed Tests (Individual Probes)</button>
              </div>
              <label class="check-row small">
                <input type="checkbox" id="diag-raw-default-chk" ${Ops._diagRawOpen ? "checked" : ""} onchange="UMXViewsOps.setDiagRawDefault(this.checked)" />
                Auto-expand raw JSON output after tests
              </label>
            </div>

            ${
              diagMode === "overview"
                ? `<div class="card-strong stack-sm">
                    <div class="row-between">
                      <div>
                        <div class="card-title" style="margin:0">One-Click VPS Health Overview (Pass / Fail Summary)</div>
                        <div class="small muted">Runs 3 safe checks sequentially: <strong>1. IP Quality &amp; Risk</strong> \u2192 <strong>2. Global 8-Region Probe (TW/HK/JP/SG/KR/US/DE/GB)</strong> \u2192 <strong>3. 10-Service Streaming &amp; AI Unlocks</strong>.<br/>Never triggers high-risk CN probes or heavy bandwidth speedtests automatically.</div>
                      </div>
                      <div class="row">
                        <input id="diag-ip-input" class="btn ltr-tech" style="text-align:left;min-width:170px" placeholder="Blank = local host IP" />
                        <button class="btn btn-primary diag-action-btn" onclick="UMXViewsOps.runDiagOverview()">Run Overview (~12-25s)</button>
                      </div>
                    </div>
                  </div>`
                : `<div class="stack-md">
                    <div class="grid-2">
                      <div class="card stack-sm">
                        <div class="card-title">1. IP Quality (Native/Broadcast + BGP + Risk)</div>
                        <div class="small muted">Est. ~3-6s (uses 24h local cache unless refreshed)</div>
                        <div class="row">
                          <input id="diag-ip-input" class="btn ltr-tech" style="text-align:left;flex:1" placeholder="Blank = local VPS public IP" />
                          <button class="btn btn-primary btn-sm diag-action-btn" onclick="UMXViewsOps.runIPQuality(false)">Check (Cached)</button>
                          <button class="btn btn-sm diag-action-btn" onclick="UMXViewsOps.runIPQuality(true)">Force Refresh</button>
                        </div>
                      </div>
                      <div class="card stack-sm">
                        <div class="card-title">2. Global 8-Region External Probe (APAC + US/EU)</div>
                        <div class="small muted">Covers TW / HK / JP / SG / KR / US / DE / GB (~8-18s)</div>
                        <div class="row">
                          <select id="diag-ext-type" class="btn btn-sm">
                            <option value="ping">ICMP Ping (RTT + Loss)</option>
                            <option value="tcp">TCPing 443 (Port Reachability)</option>
                            <option value="mtr">MTR Route Trace</option>
                          </select>
                          <button class="btn btn-primary btn-sm diag-action-btn" onclick="UMXViewsOps.runExternalProbe(false)">Run Global Probe</button>
                        </div>
                      </div>
                    </div>

                    <div class="card stack-sm">
                      <div class="row-between">
                        <div>
                          <div class="card-title" style="margin:0">3. Streaming &amp; AI Service Unlock Check (Local Direct)</div>
                          <div class="small muted">Est. ~5-10s</div>
                        </div>
                        <button class="btn btn-primary btn-sm diag-action-btn" onclick="UMXViewsOps.runUnlocks()">Run Selected Checks</button>
                      </div>
                      <div class="row">
                        ${(catalog || [])
                          .filter((p) => p.category !== "cn_risky")
                          .map((p) => `<label class="check-row"><input type="checkbox" class="unlock-chk" value="${UMX.esc(p.id)}" checked /> ${UMX.esc(p.name)}</label>`)
                          .join("")}
                      </div>
                    </div>

                    <div class="grid-2">
                      <div class="card stack-sm">
                        <div class="card-title">4. International Speedtest (High Traffic Usage)</div>
                        <div class="small muted">${UMX.esc(disc.speedtest_warning || "")} (~15-30s)</div>
                        <div class="row">
                          <button class="btn btn-sm diag-action-btn" onclick="UMXViewsOps.runCFSpeed()">Cloudflare Single/Multi Speedtest</button>
                          <button class="btn btn-sm diag-action-btn" onclick="UMXViewsOps.runOoklaSpeed()">Ookla Speedtest</button>
                        </div>
                      </div>
                      <div class="card-dashed stack-sm">
                        <div class="card-title">5. High-Risk: China 3-Carrier Unicast Probes</div>
                        <div class="small muted">Uses non-Anycast unicast targets (CT/CU/CM); requires explicit risk confirmation before execution (~5-25s).</div>
                        <div class="row">
                          <button class="btn btn-sm btn-danger diag-action-btn" onclick="UMXViewsOps.runNextTrace()">3-Carrier Return Trace (Traceroute/ASN)</button>
                          <button class="btn btn-sm btn-danger diag-action-btn" onclick="UMXViewsOps.runCNPing()">3-Carrier Active Ping (Risky)</button>
                        </div>
                      </div>
                    </div>
                  </div>`
            }

            <div id="diag-progress-card" class="diag-progress hidden">
              <div class="row-between">
                <div class="row">
                  <span class="pulse-dot"></span>
                  <strong id="diag-prog-title">Running diagnostic...</strong>
                  <span class="badge badge-solid" id="diag-prog-status">Running</span>
                </div>
                <div class="mono small">
                  <span id="diag-prog-eta">Est: ~10s</span> \u00b7 <strong id="diag-prog-elapsed">Elapsed 0s</strong>
                </div>
              </div>
              <div class="bar-track"><div id="diag-prog-bar" class="bar-fill" style="width:15%"></div></div>
              <div class="small muted" id="diag-prog-stage">Stage 1/1: Initializing probe request...</div>
            </div>

            <div id="diag-result-host" class="stack-md"></div>
          </div>`;
        }
      } else {
        const [doctor, rescue, mf, compVerify] = await Promise.all([
          UMX.api("GET", "/security/doctor").catch((err) => ({ _missing: err.status === 501, _error: err.status !== 501, error: err.message })),
          UMX.api("GET", "/rescue/paths"),
          UMX.api("GET", "/version"),
          UMX.api("GET", "/components").catch(() => null),
        ]);
        const healthById = {};
        if (compVerify && Array.isArray(compVerify.components)) {
          compVerify.components.forEach((c) => { healthById[c.id] = c; });
        }
        content = `
          <div class="stack-lg">
            <div class="grid-2">
              <div class="card stack-sm">
                <div class="row-between">
                  <div class="card-title" style="margin:0">System Config Doctor</div>
                  ${doctor._missing
                    ? `<span class="badge badge-outline">Not Installed</span>`
                    : doctor._error
                    ? `<span class="badge badge-dashed">Error</span>`
                    : `<span class="badge ${doctor.healthy ? "badge-solid" : "badge-dashed"}">${doctor.healthy ? "HEALTHY" : (doctor.issues || []).length + " item(s)"}</span>`}
                </div>
                ${doctor._missing
                  ? `<div class="small muted">Config Doctor belongs to optional <code>umbramux-features</code>. You can still export core backups or inspect the zero-dependency file map on the right.</div>`
                  : doctor._error
                  ? `<div class="small muted">Doctor error: ${UMX.esc(doctor.error || "unknown error")}</div>`
                  : (doctor.issues || []).map((is) => `<div class="small">\u2022 [${UMX.esc(is.severity)}] ${UMX.esc(is.message)}</div>`).join("") || `<div class="small muted">All configs, certificates, and container links are healthy.</div>`}
                <div class="row" style="flex-wrap:wrap;gap:6px">
                  ${doctor._missing || doctor._error ? "" : `<button class="btn btn-primary btn-sm" onclick="UMXViewsOps.runDoctorFix()">Run Safe Auto-Fix</button>`}
                  <a class="btn btn-sm" href="${UMX.esc(UMX.basePath)}/api/admin/backup/export${UMX.activeServer !== "local" ? "?server=" + encodeURIComponent(UMX.activeServer) : ""}">Download Full .tar.gz Backup</a>
                  <button class="btn btn-sm" onclick="UMXViewsOps.downloadAIBundle()">Redacted AI Bundle</button>
                  <button class="btn btn-sm" onclick="UMXViewsOps.openAIGuideModal()">AI Guide</button>
                  <button class="btn btn-sm" onclick="UMXViewsOps.openScopedTokensModal()">Scoped Tokens</button>
                </div>
              </div>
              <div class="card stack-sm">
                <div class="card-title">Zero-Dep File Path Map (umbramux rescue)</div>
                <div class="mono small">DataDir: ${UMX.esc(rescue.data_dir)}</div>
                <div class="mono small">config.json: ${rescue.config_valid_json ? "OK" : "ERROR"} \u00b7 state.json: ${rescue.state_valid_json ? "OK" : "ERROR"}</div>
                <div class="mono small">Certs: ${UMX.esc(rescue.certs_dir)} (${(rescue.cert_domains || []).length} dirs)</div>
                ${rescue.custom_locale ? `<div class="mono small">Locales: ${UMX.esc(rescue.custom_locale.path || "")} [${UMX.esc(rescue.custom_locale.status || "not_loaded")}]</div>` : ""}
                <div class="mono small">Stacks: ${(rescue.stacks || []).map((s) => UMX.esc(s.id)).join(", ") || "(none)"}</div>
                <pre class="code-box" style="max-height:140px">${UMX.esc((rescue.manual_commands || []).join("\n"))}</pre>
              </div>
            </div>

            <div class="card stack-sm">
              <div class="row-between">
                <div class="card-title" style="margin:0">Declarative Core Spec (core/v1)</div>
                <div class="row">
                  <button class="btn btn-sm" onclick="UMXViewsOps.exportCoreSpec()">Export Current</button>
                  <button class="btn btn-sm" onclick="UMXViewsOps.showCoreSpecSchema()">View Schema</button>
                  <button class="btn btn-sm" onclick="UMXViewsOps.validateCoreSpec(false)">Validate</button>
                  <button class="btn btn-sm" onclick="UMXViewsOps.validateCoreSpec(true)">Strict Validate</button>
                  <button class="btn btn-sm" onclick="UMXViewsOps.diffCoreSpec()">Preview Diff</button>
                  <button class="btn btn-sm" onclick="UMXViewsOps.openSpecHistory()">Snapshots &amp; Rollback</button>
                  <button class="btn btn-primary btn-sm" onclick="UMXViewsOps.applyCoreSpec()">Transactional Apply</button>
                </div>
              </div>
              <div class="row" style="flex-wrap:wrap;gap:12px">
                <label class="check-row small"><input type="checkbox" id="spec-opt-strict" /> Strict validation (strict)</label>
                <label class="check-row small"><input type="checkbox" id="spec-opt-dryrun" /> Dry run only (dry_run)</label>
                <label class="check-row small"><input type="checkbox" id="spec-opt-prune-ports" /> Prune unlisted ports (prune_ports)</label>
                <label class="check-row small"><input type="checkbox" id="spec-opt-prune-domains" /> Prune unlisted domains (prune_domains)</label>
                <label class="check-row small"><input type="checkbox" id="spec-opt-reconcile-wl" /> Reconcile workloads (reconcile_workloads)</label>
              </div>
              <textarea id="core-spec-editor" rows="10" placeholder='Click "Export Current" or paste a core/v1 JSON spec...'></textarea>
              <pre id="core-spec-out" class="code-box hidden"></pre>
            </div>

            <div class="table-wrap">
              <table>
                <thead><tr><th>Component ID</th><th>Component Name</th><th>Version / Build</th><th>Package Status</th><th>Scope</th></tr></thead>
                <tbody>
                  ${(mf.components || [])
                    .map((c) => {
                      const ch = healthById[c.id];
                      const pkgBadge = ch
                        ? `<span class="badge ${ch.status === "installed" ? "badge-solid" : ch.status === "missing" ? "badge-outline" : "badge-dashed"}">${UMX.esc(ch.status)}</span>`
                        : `<span class="badge badge-outline">${UMX.esc(c.stage)}</span>`;
                      return `<tr>
                        <td class="mono"><strong>${UMX.esc(c.id)}</strong></td>
                        <td>${UMX.esc(c.name || c.id)}</td>
                        <td class="mono">v${UMX.esc(c.version)} <span class="muted">(${UMX.esc(c.build_date || mf.build_date || "")})</span></td>
                        <td>${pkgBadge}</td>
                        <td class="small muted">${UMX.esc(c.scope)}</td>
                      </tr>`;
                    })
                    .join("")}
                </tbody>
              </table>
            </div>
          </div>`;
      }

      root.innerHTML = `<div class="stack-md">${tabsBar}${content}</div>`;
      if (sub === "diag") {
        if (Ops._diagBusy && Ops._diagProgressState) {
          document.querySelectorAll(".diag-action-btn").forEach((el) => { el.disabled = true; });
          const card = document.getElementById("diag-progress-card");
          if (card) card.classList.remove("hidden");
          const ps = Ops._diagProgressState;
          Ops.updateDiagProgress(ps.title, ps.etaLabel, ps.stageText, ps.pct);
          const el = document.getElementById("diag-prog-elapsed");
          if (el && Ops._diagStartMs) {
            el.textContent = `Elapsed ${Math.max(0, Math.floor((Date.now() - Ops._diagStartMs) / 1000))}s`;
          }
        }
        if (Ops._lastDiagRender) {
          Ops.renderDiagResult(Ops._lastDiagRender.title, Ops._lastDiagRender.visualHTML, Ops._lastDiagRender.rawObj);
        }
      }
    },
  });
})();
