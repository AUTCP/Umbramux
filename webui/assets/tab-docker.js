(function () {
  "use strict";

  const Ops = (window.UMXViewsOps = window.UMXViewsOps || {});
  Object.assign(Ops, {
    async renderDockerManager(root) {
      const [instances, containers, images, targets] = await Promise.all([
        UMX.api("GET", "/instances"),
        UMX.api("GET", "/docker/containers").catch(() => []),
        UMX.api("GET", "/docker/images").catch(() => []),
        UMX.api("GET", "/docker/targets"),
      ]);
      Ops._targets = targets || [];

      const externalApps = (instances || []).filter((i) => UMX.isExternalDocker(i));
      const containerByInst = new Map();
      for (const c of containers || []) {
        if (c.instance_id) containerByInst.set(c.instance_id, c);
        if (c.name) containerByInst.set(c.name, c);
      }
      const sandboxCount = externalApps.filter((a) => String(a.blueprint_id || "").startsWith("sandbox:")).length;
      const appStoreCount = externalApps.filter((a) => String(a.blueprint_id || "").startsWith("appstore:")).length;

      root.innerHTML = `
        <div class="stack-lg">
          <div>
            <div class="section-head">
              <div>
                <h3>External Imports, App Store &amp; Blank Linux Sandboxes (Total ${externalApps.length} \u00b7 Sandboxes ${sandboxCount} \u00b7 App Store ${appStoreCount})</h3>
                <div class="small muted">Strictly separated from built-in proxies: spin up blank Debian / Ubuntu / Alpine sandboxes (zero <span class="mono">sshd</span>; attach via <span class="mono">umbramux app shell</span> or the pop-out console), or inspect imported &amp; App Store containers attached to <span class="mono">umbramux-net</span>.</div>
              </div>
              <div class="row">
                <button class="btn btn-primary btn-sm" onclick="UMXViewsOps.openCreateSandboxModal()">+ Blank Linux Sandbox</button>
                <button class="btn btn-sm" onclick="UMXViewsOps.openImportImageModal()">+ Import Image</button>
                <button class="btn btn-sm" onclick="UMXViewsOps.openImportComposeModal()">+ Paste docker-compose.yml</button>
              </div>
            </div>
            ${
              externalApps.length === 0
                ? `<div class="card muted">No blank sandboxes or external containers yet. Create a clean Debian/Ubuntu/Alpine sandbox for script-based projects, or import third-party Docker images/compose stacks and share port 443 safely.</div>`
                : `<div class="grid-2">
                    ${externalApps
                      .map((app) => {
                        const bp = String(app.blueprint_id || "");
                        const isSandbox = bp.startsWith("sandbox:");
                        const isWebstack = bp.startsWith("webstack:");
                        const isBuiltinApp = bp.startsWith("appstore:builtin:");
                        const isThirdPartyApp = bp.startsWith("appstore:thirdparty:");
                        const isAppStore = isBuiltinApp || isThirdPartyApp;
                        const sandboxDistro = isSandbox ? bp.slice("sandbox:".length) : "";
                        const liveC = containerByInst.get(app.id) || containerByInst.get("umbramux-" + app.id) || null;
                        const execTarget = liveC ? liveC.name : app.source_type === "custom_compose" ? app.id : "umbramux-" + app.id;
                        const shellCmd = `umbramux app shell ${app.id}`;
                        const sandboxOSLabel =
                          sandboxDistro === "ubuntu"
                            ? "Ubuntu 24.04 LTS (apt · bash)"
                            : sandboxDistro === "debian"
                              ? "Debian 12 Slim (apt · bash)"
                              : sandboxDistro === "alpine"
                                ? "Alpine 3.21 (apk · sh)"
                                : sandboxDistro.toUpperCase();
                        const typeBadge = isSandbox
                          ? `<span class="badge badge-solid">OS: ${UMX.esc(sandboxOSLabel)}</span>`
                          : isBuiltinApp
                            ? `<span class="badge badge-solid">App Store \u00b7 Built-in</span>`
                            : isThirdPartyApp
                              ? `<span class="badge badge-dashed">App Store \u00b7 3rd-Party</span>`
                              : isWebstack
                                ? `<span class="badge badge-dashed">WebStack</span>`
                                : `<span class="badge badge-dashed">External \u00b7 ${UMX.esc(app.source_type)}</span>`;
                        const liveMetrics = liveC
                          ? `<div class="mono small muted">Live: CPU ${UMX.esc(liveC.cpu_percent || "\u2014")} \u00b7 Mem ${UMX.esc(liveC.mem_usage || "\u2014")}${liveC.net_io ? ` \u00b7 NetIO ${UMX.esc(liveC.net_io)}` : ""}</div>`
                          : "";
                        const appAccessURL = UMX.safeExternalURL(app.web_ui_url || (app.bound_domain ? `https://${app.bound_domain}${app.web_ui_path && app.web_ui_path !== "/" ? app.web_ui_path : ""}` : ""));
                        return `<div class="card-strong ${isSandbox ? "sb-sandbox-card" : ""} stack-sm">
                          <div class="row-between">
                            <div class="row" style="gap:6px;flex-wrap:wrap">
                              <strong class="ltr-tech" dir="ltr">${UMX.esc(app.id)}</strong>
                              ${typeBadge}
                            </div>
                            <span class="badge ${app.status === "running" ? "badge-solid" : "badge-outline"}">${UMX.esc(app.status)}</span>
                          </div>
                          ${app.description ? `<div class="small muted">${UMX.esc(app.description)}</div>` : ""}
                          <div class="mono small muted ltr-tech" dir="ltr">
                            Base Image: ${UMX.esc(app.image)}:${UMX.esc(app.pinned_tag)} \u00b7 umbramux-net:${app.internal_port || 80}${app.loopback_port ? ` \u00b7 127.0.0.1:${app.loopback_port}` : ""}${isSandbox ? " \u00b7 persistent /workspace + /root" : ""}
                          </div>
                          ${liveMetrics}
                          <div class="sb-shell-strip">
                            <span class="mono small ltr-tech" dir="ltr">Zero-sshd Shell: <strong>${UMX.esc(shellCmd)}</strong></span>
                            <button class="btn btn-sm" onclick="UMX.copyText(${UMX.jsArg(shellCmd)})">Copy Cmd</button>
                          </div>
                          <div class="row">
                            ${appAccessURL ? `<a class="btn btn-primary btn-sm" href="${UMX.esc(appAccessURL)}" target="_blank" rel="noopener noreferrer">Open Web UI \u2197</a>` : ""}
                            ${isAppStore ? `<button class="btn btn-sm" onclick="UMX.subTabs.sites=${UMX.jsArg(isBuiltinApp ? "templates" : "thirdparty")};UMX.switchTab('sites')">Open in Tab 03</button>` : ""}
                            <button class="btn ${appAccessURL ? "" : "btn-primary "}btn-sm" onclick="UMXViewsOps.openConsoleWindow(${UMX.jsArg(execTarget)},${UMX.jsArg(app.id)})">Console Window \u2197</button>
                            <button class="btn btn-sm" onclick="UMXViewsOps.openExecModal(${UMX.jsArg(execTarget)},${UMX.jsArg(app.id)})">Inline Exec</button>
                            <button class="btn btn-sm" onclick="UMXViewsOps.exposeExternalOn443(${UMX.jsArg(app.id)},${app.internal_port || 80})">Bind 443 HTTPS</button>
                            <button class="btn btn-sm" onclick="UMX.runInstanceAction(${UMX.jsArg(app.id)},'${app.status === "running" ? "stop" : "start"}')">${app.status === "running" ? "Stop" : "Start"}</button>
                            <button class="btn btn-sm" onclick="UMX.runInstanceAction(${UMX.jsArg(app.id)},'restart')">Restart</button>
                            <button class="btn btn-sm" onclick="UMX.openEscapeDrawer(${UMX.jsArg(app.id)},'files')">Files / Logs</button>
                            <button class="btn btn-sm btn-danger" onclick="UMX.runInstanceAction(${UMX.jsArg(app.id)},'delete')">Delete</button>
                          </div>
                        </div>`;
                      })
                      .join("")}
                  </div>`
            }
          </div>

          <div>
            <div class="section-head">
              <div>
                <h3>All Host Docker Containers (${(containers || []).length})</h3>
                <div class="small muted">Native zero-<span class="mono">sshd</span> <span class="mono">docker exec</span> console, lifecycle control, and live resource metrics.</div>
              </div>
              <button class="btn btn-sm" onclick="UMXViewsOps.showDockerDF()">Disk Usage (system df)</button>
            </div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Container</th><th>Owner</th><th>Base OS / Image</th><th>State</th><th>CPU / Mem / NetIO</th><th class="right">Actions</th></tr></thead>
                <tbody>
                  ${(containers || [])
                    .map(
                      (c) => `<tr>
                        <td class="mono"><strong>${UMX.esc(c.name)}</strong><div class="small muted">${UMX.esc(c.ports || "internal")}</div></td>
                        <td><span class="badge ${c.managed ? "badge-solid" : "badge-outline"}">${c.managed ? "Umbramux" : "External"}</span></td>
                        <td class="mono small">${UMX.esc(c.image)}</td>
                        <td class="small">${UMX.esc(c.state)} \u00b7 ${UMX.esc(c.status_text)}</td>
                        <td class="mono small">${UMX.esc(c.cpu_percent || "\u2014")} \u00b7 ${UMX.esc(c.mem_usage || "\u2014")}<div class="muted">${UMX.esc(c.net_io || "")}</div></td>
                        <td class="right">
                          <div class="row" style="justify-content:flex-end">
                            <button class="btn btn-sm" onclick="UMXViewsOps.containerAction(${UMX.jsArg(c.name)},${UMX.jsArg(c.state === "running" ? "stop" : "start")},${UMX.jsArg(c.instance_id || "")})">${c.state === "running" ? "Stop" : "Start"}</button>
                            <button class="btn btn-sm" onclick="UMXViewsOps.containerAction(${UMX.jsArg(c.name)},'restart',${UMX.jsArg(c.instance_id || "")})">Restart</button>
                            <button class="btn btn-sm" onclick="UMXViewsOps.openConsoleWindow(${UMX.jsArg(c.name)},${UMX.jsArg(c.instance_id || "")})">Console \u2197</button>
                            ${c.instance_id ? `<button class="btn btn-sm" onclick="UMX.openEscapeDrawer(${UMX.jsArg(c.instance_id)},'logs')">Logs</button>` : ""}
                            <button class="btn btn-sm btn-danger" onclick="UMXViewsOps.removeContainer(${UMX.jsArg(c.name)},${UMX.jsArg(c.instance_id || "")})">Force Remove</button>
                          </div>
                        </td>
                      </tr>`
                    )
                    .join("") || `<tr><td colspan="6" class="muted">No Docker containers found on host</td></tr>`}
                </tbody>
              </table>
            </div>
          </div>

          <div>
            <div class="section-head">
              <h3>Local Docker Images (${(images || []).length})</h3>
              <div class="row">
                <button class="btn btn-sm" onclick="UMXViewsOps.pullImagePrompt()">Pull Image</button>
                <button class="btn btn-sm btn-danger" onclick="UMXViewsOps.pruneImages()">Prune Unused</button>
              </div>
            </div>
            <div class="table-wrap">
              <table>
                <thead><tr><th>Repository</th><th>Tag</th><th>Size</th><th>Created</th><th class="right">Actions</th></tr></thead>
                <tbody>
                  ${(images || [])
                    .map((im) => {
                      const imgRef =
                        im.repository && im.repository !== "<none>" && im.tag && im.tag !== "<none>"
                          ? `${im.repository}:${im.tag}`
                          : im.id;
                      return `<tr>
                        <td class="mono">${UMX.esc(im.repository)}</td>
                        <td class="mono"><span class="badge badge-outline">${UMX.esc(im.tag)}</span></td>
                        <td class="mono small">${UMX.esc(im.size)}</td>
                        <td class="small muted">${UMX.esc(im.created)}</td>
                        <td class="right">
                          <div class="row" style="justify-content:flex-end">
                            <button class="btn btn-sm btn-danger" onclick="UMXViewsOps.removeImage(${UMX.jsArg(imgRef)},false)">Delete</button>
                            <button class="btn btn-sm btn-danger" onclick="UMXViewsOps.removeImage(${UMX.jsArg(imgRef)},true)">Force (-f)</button>
                          </div>
                        </td>
                      </tr>`;
                    })
                    .join("") || `<tr><td colspan="5" class="muted">No local images found</td></tr>`}
                </tbody>
              </table>
            </div>
          </div>
        </div>`;
    },

    renderSandboxPkgPresetsHTML(distroID) {
      const catalog = Ops._sandboxCatalog || [];
      const spec = catalog.find((d) => d.id === distroID) || catalog[0];
      const presets = (spec && spec.package_presets) || [];
      return presets
        .map((p) => {
          const isFull = String(p.edition || "").toLowerCase() === "full";
          const edBadge = isFull
            ? `<span class="badge badge-dashed">Full</span>`
            : `<span class="badge badge-outline">Standard</span>`;
          return `<label class="sb-pkg-card ${isFull ? "sb-pkg-full" : ""}">
            <input type="checkbox" class="sb-pkg-preset-cb" data-pkgs="${UMX.esc((p.packages || []).join(" "))}" ${p.default_checked ? "checked" : ""} onchange="UMXViewsOps.syncSandboxPresetPackages()" />
            <div class="stack-xs" style="gap:3px;flex:1;min-width:0">
              <div class="row-between" style="gap:6px">
                <strong class="small">${UMX.esc(p.label)}</strong>
                ${edBadge}
              </div>
              <span class="mono small muted ltr-tech" dir="ltr">${UMX.esc(p.description || (p.packages || []).join(", "))}</span>
            </div>
          </label>`;
        })
        .join("");
    },

    syncSandboxPresetPackages() {
      const inp = document.getElementById("sb-pkgs");
      if (!inp) return;
      const seen = new Set();
      const merged = [];
      document.querySelectorAll(".sb-pkg-preset-cb:checked").forEach((cb) => {
        String(cb.getAttribute("data-pkgs") || "")
          .split(/[\s,]+/)
          .map((s) => s.trim())
          .filter(Boolean)
          .forEach((pkg) => {
            if (!seen.has(pkg)) {
              seen.add(pkg);
              merged.push(pkg);
            }
          });
      });
      inp.value = merged.join(" ");
    },

    async openCreateSandboxModal() {
      if (!Ops._sandboxCatalog) {
        try {
          Ops._sandboxCatalog = await UMX.api("GET", "/docker/sandboxes/catalog");
        } catch (err) {
          UMX.toast("Failed to load sandbox catalog: " + err.message);
          return;
        }
      }
      const catalog = Ops._sandboxCatalog || [];
      if (!Ops._sandboxDistro && catalog.length > 0) {
        Ops._sandboxDistro = catalog[0].id;
      }
      const cardsHTML = catalog
        .map(
          (d) => `<button type="button" class="sb-distro-card ${Ops._sandboxDistro === d.id ? "active" : ""}" data-sb-distro="${UMX.esc(d.id)}" onclick="UMXViewsOps.selectSandboxDistro(${UMX.jsArg(d.id)})">
            <div class="row-between">
              <strong>${UMX.esc(d.name)}</strong>
              <span class="badge ${d.recommended ? "badge-solid" : "badge-outline"}">${d.recommended ? "Recommended" : `~${d.approx_size_mb}MB`}</span>
            </div>
            <div class="mono small muted">${UMX.esc(d.image)}:${UMX.esc(d.tag)} \u00b7 ${UMX.esc(d.pkg_manager)} \u00b7 ${UMX.esc(d.default_shell)}</div>
            <div class="small muted">${UMX.esc(d.summary)}</div>
          </button>`
        )
        .join("");
      const pkgPresetsHTML = Ops.renderSandboxPkgPresetsHTML(Ops._sandboxDistro);

      UMX.openModal(
        "Create Blank Linux Sandbox (Zero-sshd Script Container)",
        "Isolated Debian/Ubuntu/Alpine workspace with persistent /workspace & /root mounts, pre-selected components, and zero exposed host ports.",
        `<div class="stack-sm">
          <div>
            <div class="small" style="font-weight:700;margin-bottom:6px">1. Choose Base Linux Distribution (OS &amp; Package Manager)</div>
            <div class="sb-distro-grid">${cardsHTML}</div>
          </div>
          <div>
            <div class="small" style="font-weight:700;margin-bottom:6px">2. Select Pre-Installed Components (auto-filled below; freely editable)</div>
            <div id="sb-pkg-presets" class="sb-pkg-grid">${pkgPresetsHTML}</div>
          </div>
          <div class="grid-2">
            <label class="field"><span>Sandbox Name (blank = auto)</span><input id="sb-name" placeholder="e.g. test-box" /></label>
            <label class="field"><span>Internal Service Port (for Tab 04 443 binding, default 8080)</span><input id="sb-port" type="number" value="8080" /></label>
          </div>
          <label class="field"><span>Initial Packages (pre-filled from components above; add or remove freely)</span><input id="sb-pkgs" placeholder="curl ca-certificates wget tar gzip unzip sudo nano procps iproute2" /></label>
          <label class="field"><span>Description (optional)</span><input id="sb-desc" placeholder="e.g. Ubuntu script sandbox / custom tool container" /></label>
          <label class="field"><span>First-Boot Init Script /workspace/init.sh (optional, runs once)</span><textarea id="sb-bootstrap" rows="2" placeholder="# Optional: leave blank and open Pop-out Console or umbramux app shell <id>"></textarea></label>
          <label class="check-row"><input type="checkbox" id="sb-start" checked /> Start sandbox immediately after creation</label>
          <div class="card small muted">
            <strong>Security Note:</strong> Sandboxes do <strong>not</strong> install OpenSSH (<code>sshd</code>) or expose SSH ports. Use <strong>Console Window</strong> (live PTY) or <span class="mono">umbramux app shell &lt;id&gt;</span>.
          </div>
        </div>`,
        `<button class="btn" onclick="UMX.closeModal()">Cancel</button>
         <button class="btn btn-primary" onclick="UMXViewsOps.submitCreateSandbox()">Create Blank Sandbox</button>`,
        true
      );
      Ops.syncSandboxPresetPackages();
    },

    selectSandboxDistro(distroID) {
      Ops._sandboxDistro = distroID;
      document.querySelectorAll("[data-sb-distro]").forEach((el) => {
        el.classList.toggle("active", el.getAttribute("data-sb-distro") === distroID);
      });
      const box = document.getElementById("sb-pkg-presets");
      if (box) {
        box.innerHTML = Ops.renderSandboxPkgPresetsHTML(distroID);
        Ops.syncSandboxPresetPackages();
      }
    },

    async submitCreateSandbox() {
      const pkgsRaw = (document.getElementById("sb-pkgs").value || "").trim();
      const pkgs = pkgsRaw
        ? pkgsRaw
            .split(/[\s,]+/)
            .map((s) => s.trim())
            .filter(Boolean)
        : [];
      const autoStart = !!document.getElementById("sb-start").checked;
      try {
        const res = await UMX.api("POST", "/docker/sandbox", {
          name: document.getElementById("sb-name").value.trim(),
          distro: Ops._sandboxDistro || "debian",
          internal_port: parseInt(document.getElementById("sb-port").value || "8080", 10) || 8080,
          description: document.getElementById("sb-desc").value.trim(),
          init_packages: pkgs,
          bootstrap_script: document.getElementById("sb-bootstrap").value,
          auto_start: autoStart,
        });
        const inst = res.instance || res;
        UMX.closeModal();
        if (res.start_error) {
          UMX.toast(`Sandbox ${inst.id} created, start warning: ${res.start_error}`);
        } else {
          UMX.toast(`Sandbox ${inst.id} created (shell: umbramux app shell ${inst.id})`);
        }
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Create sandbox failed: " + err.message);
      }
    },

    openImportImageModal() {
      UMX.openModal(
        "Import External Docker Image",
        "Attaches only to internal umbramux-net with no direct public ports (bind 443 later via Tab 04)",
        `<div class="stack-sm">
          <div class="grid-2">
            <label class="field"><span>Project Name</span><input id="ext-img-name" placeholder="e.g. my-app" /></label>
            <label class="field"><span>Docker Image (image:tag)</span><input id="ext-img-ref" placeholder="e.g. ghcr.io/org/app:latest" /></label>
            <label class="field"><span>Internal Container Port (umbramux-net)</span><input id="ext-img-port" type="number" value="8080" /></label>
            <label class="field"><span>Description (optional)</span><input id="ext-img-desc" placeholder="File server / blog" /></label>
          </div>
          <label class="field"><span>Custom Command (optional, space-separated)</span><input id="ext-img-cmd" placeholder="Blank uses image default ENTRYPOINT/CMD" /></label>
          <label class="field"><span>Environment Variables (KEY=VALUE per line, optional)</span><textarea id="ext-img-env" rows="4" placeholder="TZ=UTC"></textarea></label>
          <label class="check-row"><input type="checkbox" id="ext-img-start" checked /> Start container immediately</label>
        </div>`,
        `<button class="btn" onclick="UMX.closeModal()">Cancel</button>
         <button class="btn btn-primary" onclick="UMXViewsOps.submitImportImage()">Create External App</button>`,
        true
      );
    },

    async submitImportImage() {
      const env = {};
      for (const ln of (document.getElementById("ext-img-env").value || "").split("\n")) {
        const trimmed = ln.trim();
        if (!trimmed || trimmed.startsWith("#")) continue;
        const idx = trimmed.indexOf("=");
        if (idx > 0) env[trimmed.slice(0, idx).trim()] = trimmed.slice(idx + 1).trim();
      }
      const cmdRaw = document.getElementById("ext-img-cmd").value.trim();
      let inst = null;
      try {
        inst = await UMX.api("POST", "/docker/custom-image", {
          name: document.getElementById("ext-img-name").value.trim(),
          image: document.getElementById("ext-img-ref").value.trim(),
          internal_port: parseInt(document.getElementById("ext-img-port").value || "80", 10) || 80,
          description: document.getElementById("ext-img-desc").value.trim(),
          command: cmdRaw ? cmdRaw.split(/\s+/) : [],
          env,
        });
      } catch (err) {
        UMX.toast("Import failed: " + err.message);
        return;
      }
      if (document.getElementById("ext-img-start").checked) {
        try {
          await UMX.api("POST", `/instances/${encodeURIComponent(inst.id)}/start`);
          UMX.toast("Imported and started external app: " + inst.id);
        } catch (err) {
          UMX.toast(`Created ${inst.id}, start failed: ${err.message}`);
        }
      } else {
        UMX.toast("Imported external app: " + inst.id);
      }
      UMX.closeModal();
      await UMX.renderActiveTab();
    },

    openImportComposeModal() {
      UMX.openModal(
        "Manage External docker-compose.yml",
        "Preserves your YAML untouched and attaches umbramux-net via non-invasive docker-compose.override.yml",
        `<div class="stack-sm">
          <div class="grid-2">
            <label class="field"><span>Project Name</span><input id="ext-comp-name" placeholder="e.g. my-ghost-blog" /></label>
            <label class="field"><span>Primary Internal Port</span><input id="ext-comp-port" type="number" value="80" /></label>
          </div>
          <label class="field"><span>Paste Full docker-compose.yml</span><textarea id="ext-comp-yaml" rows="12" placeholder="services:\n  web:\n    image: ghost:5-alpine\n    restart: unless-stopped"></textarea></label>
          <label class="check-row"><input type="checkbox" id="ext-comp-start" checked /> Start Compose stack immediately</label>
        </div>`,
        `<button class="btn" onclick="UMX.closeModal()">Cancel</button>
         <button class="btn btn-primary" onclick="UMXViewsOps.submitImportCompose()">Import Compose Stack</button>`,
        true
      );
    },

    async submitImportCompose() {
      let inst = null;
      try {
        inst = await UMX.api("POST", "/docker/custom-compose", {
          name: document.getElementById("ext-comp-name").value.trim(),
          internal_port: parseInt(document.getElementById("ext-comp-port").value || "80", 10) || 80,
          compose_yaml: document.getElementById("ext-comp-yaml").value,
        });
      } catch (err) {
        UMX.toast("Import failed: " + err.message);
        return;
      }
      if (document.getElementById("ext-comp-start").checked) {
        try {
          await UMX.api("POST", `/instances/${encodeURIComponent(inst.id)}/start`);
          UMX.toast("Imported and started Compose stack: " + inst.id);
        } catch (err) {
          UMX.toast(`Created ${inst.id}, start failed: ${err.message}`);
        }
      } else {
        UMX.toast("Imported Compose stack: " + inst.id);
      }
      UMX.closeModal();
      await UMX.renderActiveTab();
    },

    async exposeExternalOn443(appID, port) {
      UMX.subTabs.ports = "midnginx";
      await UMX.switchTab("ports");
      Ops.openMidRouteModal(`${appID}:${port}`);
    },

    async containerAction(name, action, instanceID) {
      if (instanceID) {
        return UMX.runInstanceAction(instanceID, action);
      }
      try {
        await UMX.api("POST", `/docker/containers/${encodeURIComponent(name)}/${action}`);
        UMX.toast(`Container ${name}: ${action} complete`);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Container action failed: " + err.message);
      }
    },

    async removeContainer(name, instanceID) {
      if (!confirm(`Force remove container ${name}?${instanceID ? " (Also removes its instance record.)" : ""}`)) return;
      try {
        if (instanceID) {
          await UMX.api("DELETE", `/instances/${encodeURIComponent(instanceID)}?purge=true`);
        } else {
          await UMX.api("DELETE", `/docker/containers/${encodeURIComponent(name)}?force=true`);
        }
        UMX.toast("Removed container: " + name);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Remove failed: " + err.message);
      }
    },

    openConsoleWindow(container, instanceID, prefillCmd) {
      const q = new URLSearchParams();
      q.set("container", container || "");
      if (instanceID) q.set("instance", instanceID);
      if (UMX.activeServer && UMX.activeServer !== "local") q.set("server", UMX.activeServer);
      if (prefillCmd) q.set("cmd", prefillCmd);
      const url = `${UMX.basePath || ""}/console.html?${q.toString()}`;
      const winName = "umx_console_" + String(container || instanceID || "box").replace(/[^a-zA-Z0-9_]/g, "_");
      const popup = window.open(url, winName, "width=1120,height=760,resizable=yes,scrollbars=yes");
      if (popup) {
        try {
          popup.focus();
        } catch {}
        return;
      }
      UMX.toast(UMX.locale === "zh-TW" ? "瀏覽器封鎖了彈出視窗，已改為開啟鎖定頁內控制台" : "Pop-up blocked by browser; opened locked inline console instead");
      Ops.openExecModal(container, instanceID);
    },

    async openExecModal(container, instanceID) {
      const lookup = instanceID || container;
      let info = {
        container,
        instance_id: instanceID || "",
        default_workdir: "",
        cli_command: `umbramux app shell ${lookup}`,
        docker_command: `docker exec -it ${container} sh -c 'if command -v bash >/dev/null 2>&1; then exec bash -l; else exec sh; fi'`,
        zero_ssh_note: "Zero-sshd: attaches directly via native docker exec without running an SSH server inside the container.",
        quick_commands: [
          { label: "System Info", command: "uname -a && cat /etc/os-release 2>/dev/null | head -n 6" },
          { label: "Listening Ports", command: "ss -tulpn 2>/dev/null || netstat -tulpn 2>/dev/null || echo 'ss/netstat not installed'" },
          { label: "Processes", command: "ps aux 2>/dev/null || ps" },
          { label: "Disk Usage", command: "df -h" },
        ],
      };
      try {
        const fetched = await UMX.api("GET", `/docker/shell-info?container=${encodeURIComponent(lookup)}`);
        if (fetched && fetched.container) {
          info = fetched;
          if (container && instanceID && info.container === instanceID && container !== instanceID) {
            info.container = container;
          }
        }
      } catch {}

      const chipsHTML = (info.quick_commands || [])
        .map(
          (q) => `<button type="button" class="btn btn-sm" title="${UMX.esc(q.description || q.command)}" onclick="UMXViewsOps.runExecPreset(${UMX.jsArg(info.container)},${UMX.jsArg(q.command)},true)">${UMX.esc(q.label)}</button>`
        )
        .join("");

      UMX.openModal(
        `Zero-sshd Container Console: ${info.container}`,
        (info.os_name || info.image ? `${info.os_name || info.image} · ` : "") + (info.zero_ssh_note || "Native docker exec single-container console"),
        `<div class="stack-sm">
          <div class="row-between card">
            <span class="small muted">Prefer a dedicated full-screen interactive terminal (live PTY, no accidental close)?</span>
            <button type="button" class="btn btn-primary btn-sm" onclick="UMXViewsOps.openConsoleWindow(${UMX.jsArg(info.container)},${UMX.jsArg(info.instance_id || instanceID || "")})">Open Pop-out Console Window \u2197</button>
          </div>
          <div class="card stack-xs">
            <div class="small" style="font-weight:700">Full Interactive PTY via SSH (zero sshd; ideal for apt / nano / interactive scripts)</div>
            <div class="sb-shell-strip">
              <span class="mono small"><strong>${UMX.esc(info.cli_command)}</strong></span>
              <button class="btn btn-sm" onclick="UMX.copyText(${UMX.jsArg(info.cli_command)})">Copy CLI</button>
            </div>
            <div class="sb-shell-strip">
              <span class="mono small muted" style="word-break:break-all">${UMX.esc(info.docker_command)}</span>
              <button class="btn btn-sm" onclick="UMX.copyText(${UMX.jsArg(info.docker_command)})">Copy Docker</button>
            </div>
          </div>

          <div class="sb-quick-chips">${chipsHTML}</div>

          <div class="grid-2">
            <label class="field"><span>Shell Command (Bash-first; Enter executes)</span><input id="exec-cmd" value="uname -a && ls -la" onkeydown="if(event.key==='Enter'){event.preventDefault();UMXViewsOps.runExec(${UMX.jsArg(info.container)});}" /></label>
            <label class="field"><span>Working Directory (optional)</span><input id="exec-workdir" value="${UMX.esc(info.default_workdir || "")}" placeholder="/workspace" /></label>
          </div>

          <pre id="exec-out" class="code-box sb-term-box">$ Ready: click a preset chip to pre-fill, or type a command and press Enter...</pre>
        </div>`,
        `<button class="btn" onclick="UMXViewsOps.clearExecOutput()">Clear</button>
         <button class="btn" onclick="UMX.closeModal()">Close</button>
         <button class="btn btn-primary" onclick="UMXViewsOps.runExec(${UMX.jsArg(info.container)})">Execute</button>`,
        true,
        true
      );
    },

    runExecPreset(container, cmdText, fillOnly) {
      const inp = document.getElementById("exec-cmd");
      if (inp) {
        inp.value = cmdText;
        inp.focus();
      }
      if (fillOnly) return;
      return Ops.runExec(container);
    },

    clearExecOutput() {
      const box = document.getElementById("exec-out");
      if (box) box.textContent = "$ (output cleared)";
    },

    async runExec(container) {
      if (Ops._execBusy) {
        UMX.toast("Previous command is still running...");
        return;
      }
      const inp = document.getElementById("exec-cmd");
      const wdInp = document.getElementById("exec-workdir");
      const box = document.getElementById("exec-out");
      const raw = inp ? inp.value.trim() : "";
      const workdir = wdInp ? wdInp.value.trim() : "";
      if (!raw) return;
      Ops._execBusy = true;
      const t0 = performance.now();
      const prefix = workdir ? `[${workdir}]$ ` : "$ ";
      if (box) {
        if (box.textContent.startsWith("$ Ready:") || box.textContent === "$ (output cleared)") {
          box.textContent = "";
        }
        box.textContent += (box.textContent ? "\n" : "") + prefix + raw + "\n...";
        box.scrollTop = box.scrollHeight;
      }
      try {
        const res = await UMX.api("POST", "/docker/exec", {
          container,
          workdir,
          script: raw,
          shell: "auto",
        });
        const elapsed = ((performance.now() - t0) / 1000).toFixed(2) + "s";
        const code = typeof res.exit_code === "number" ? res.exit_code : 0;
        const body = res.output ? res.output + "\n" : "";
        const outText = body + `[exit ${code} · ${elapsed}]`;
        if (box) {
          box.textContent = box.textContent.replace(/\.\.\.$/, () => outText);
          box.scrollTop = box.scrollHeight;
        }
        if (code !== 0) {
          UMX.toast(`Command exited with code ${code}`);
        }
      } catch (err) {
        const p = err.payload || {};
        const body = p.output ? p.output + "\n" : "";
        const errLine = body + "[error] " + err.message;
        if (box) {
          box.textContent = box.textContent.replace(/\.\.\.$/, () => errLine);
          box.scrollTop = box.scrollHeight;
        }
        UMX.toast("Execution failed: " + err.message);
      } finally {
        Ops._execBusy = false;
      }
    },

    async showDockerDF() {
      try {
        const res = await UMX.api("GET", "/docker/df");
        UMX.openModal("Docker Disk Usage (system df)", "", `<pre class="code-box">${UMX.esc(res.output)}</pre>`);
      } catch (err) {
        UMX.toast("Query failed: " + err.message);
      }
    },

    async pullImagePrompt() {
      const img = prompt("Enter image to pull (e.g. ghcr.io/xtls/xray-core:latest):");
      if (!img) return;
      UMX.toast("Pulling image...");
      try {
        await UMX.api("POST", "/docker/images/pull", { image: img.trim() });
        UMX.toast("Image pulled: " + img);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Pull failed: " + err.message);
      }
    },

    async removeImage(ref, force) {
      if (!confirm(`${force ? "Force remove (-f) " : "Remove "}image ${ref}?`)) return;
      try {
        await UMX.api("DELETE", `/docker/images?ref=${encodeURIComponent(ref)}&force=${force ? "true" : "false"}`);
        UMX.toast("Image removed: " + ref);
        await UMX.renderActiveTab();
      } catch (err) {
        if (!force && confirm(`Remove failed:\n${err.message}\n\nRetry with force (-f)?`)) {
          return Ops.removeImage(ref, true);
        }
        UMX.toast("Remove failed: " + err.message);
      }
    },

    async pruneImages() {
      if (!confirm("Prune all unused dangling Docker images?")) return;
      try {
        const res = await UMX.api("POST", "/docker/images/prune");
        UMX.toast("Prune complete");
        UMX.openModal("Prune Result", "", `<pre class="code-box">${UMX.esc(res.output)}</pre>`);
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Prune failed: " + err.message);
      }
    },

  });
})();
