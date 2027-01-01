(function () {
  "use strict";

  const metaBase = document.querySelector('meta[name="app-base"]');
  const BASE_PATH = metaBase ? String(metaBase.getAttribute("content") || "").replace(/\/+$/, "") : "";
  const params = new URLSearchParams(window.location.search || "");
  const TARGET_CONTAINER = (params.get("container") || "").trim();
  const TARGET_INSTANCE = (params.get("instance") || "").trim();
  const TARGET_SERVER = (params.get("server") || "local").trim() || "local";
  const INITIAL_CMD = params.get("cmd") || "";
  const INITIAL_WORKDIR = (params.get("workdir") || "").trim();

  const UI_TEXT = {
    "en-US": {
      connecting: "Connecting...",
      connected_pty: "LIVE PTY",
      connected_pipe: "LIVE STREAM",
      oneshot_ready: "ONE-SHOT BASH",
      disconnected: "Disconnected",
      exited: "Exited",
      reconnect: "Reconnect",
      ssh_cmd: "SSH Cmd",
      prefill_label: "Pre-fill (click to fill & edit):",
      saved_label: "Saved Presets:",
      keys_label: "Interactive Keys:",
      hint: "Enter: Send · Shift+Enter: Newline · ↑/↓: History · Ctrl+L: Clear",
      placeholder: "Type command or click a Pre-fill preset above, then press Enter...",
      send: "Send",
      save_preset: "+ Save",
      copy: "Copy",
      clear: "Clear",
      no_saved: "None yet — type a command and click + Save to keep reusable pre-fills.",
      saved_prompt: "Enter a short name for this pre-fill preset:",
      copied: "Copied to clipboard",
      prefilled: "Pre-filled into command box (edit or press Enter to run)",
      running: "Running...",
      session_closed: "[session exited with code ",
      unauthorized: "Session expired. Please sign in from the main Umbramux panel first. / 登录会话已失效，请先返回 Umbramux 主面板重新登录。",
    },
    "zh-TW": {
      connecting: "連線中...",
      connected_pty: "即時互動 PTY",
      connected_pipe: "即時串流",
      oneshot_ready: "單次 Bash 執行",
      disconnected: "已斷線",
      exited: "已結束",
      reconnect: "重新連線",
      ssh_cmd: "SSH 指令",
      prefill_label: "預填指令（點一下填入輸入框，改完參數再送出）：",
      saved_label: "我的預填範本：",
      keys_label: "互動快捷鍵：",
      hint: "Enter 送出 · Shift+Enter 換行 · ↑/↓ 歷史紀錄 · Ctrl+L 清屏",
      placeholder: "輸入指令或點上方預填範本（可自由編輯），按 Enter 送出...",
      send: "送出執行",
      save_preset: "+ 存為預填",
      copy: "複製輸出",
      clear: "清空",
      no_saved: "尚無自訂範本 — 輸入常用指令後點「+ 存為預填」即可永久保留。",
      saved_prompt: "請為這組預填指令輸入簡短名稱：",
      copied: "已複製到剪貼簿",
      prefilled: "已預填至指令框（可直接編輯或按 Enter 執行）",
      running: "執行中...",
      session_closed: "[終端工作階段已結束，退出碼 ",
      unauthorized: "登入工作階段已失效，請先在主面板重新登入。",
    },
  };

  const state = {
    locale: window.UMX_I18N ? window.UMX_I18N.normalizeLocale(localStorage.getItem("umx_ui_lang") || "en-US") : "en-US",
    theme: localStorage.getItem("umx_theme") || "system",
    mode: "pty",
    shell: "auto",
    container: TARGET_CONTAINER,
    instanceID: TARGET_INSTANCE,
    workdir: INITIAL_WORKDIR || "/workspace",
    info: null,
    sessionID: "",
    es: null,
    lastSeq: 0,
    busy: false,
    lines: [""],
    cursorCol: 0,
    history: [],
    historyIdx: -1,
    savedSnippets: [],
  };

  function tr(key) {
    const chain = window.UMX_I18N && window.UMX_I18N.fallbackChain
      ? window.UMX_I18N.fallbackChain(state.locale)
      : [state.locale, "en-US"];
    for (let i = 0; i < chain.length; i++) {
      const pack = UI_TEXT[chain[i]];
      if (pack && pack[key]) return pack[key];
    }
    return UI_TEXT["en-US"][key] || key;
  }

  function toast(msg) {
    const stack = document.getElementById("toast-stack");
    if (!stack) return;
    const el = document.createElement("div");
    el.className = "toast";
    el.textContent = msg;
    stack.appendChild(el);
    setTimeout(() => el.remove(), 3000);
  }

  function applyTheme(mode) {
    state.theme = mode || "system";
    try {
      localStorage.setItem("umx_theme", state.theme);
    } catch {}
    const root = document.documentElement;
    if (state.theme === "dark") root.setAttribute("data-theme", "dark");
    else if (state.theme === "light") root.setAttribute("data-theme", "light");
    else root.removeAttribute("data-theme");
    const btn = document.getElementById("con-theme-btn");
    if (btn) {
      const isZH = state.locale === "zh-TW" || state.locale === "zh-CN";
      const m = isZH
        ? { system: "主題：系統", dark: "主題：深色", light: "主題：淺色" }
        : { system: "Theme: System", dark: "Theme: Dark", light: "Theme: Light" };
      btn.textContent = m[state.theme] || m.system;
    }
  }

  function applyLocale(lang) {
    state.locale = window.UMX_I18N ? window.UMX_I18N.normalizeLocale(lang) : (String(lang || "").toLowerCase().startsWith("zh") ? "zh-TW" : "en-US");
    try {
      localStorage.setItem("umx_ui_lang", state.locale);
    } catch {}
    const htmlLang = state.locale === "zh-TW" ? "zh-Hant" : (state.locale === "zh-CN" ? "zh-Hans" : state.locale);
    document.documentElement.setAttribute("lang", htmlLang);
    document.documentElement.setAttribute("dir", (state.locale === "fa-IR" || state.locale === "ar-SA") ? "rtl" : "ltr");
    const setText = (id, k) => {
      const el = document.getElementById(id);
      if (el) el.textContent = tr(k);
    };
    setText("con-reconnect-btn", "reconnect");
    setText("con-ssh-toggle-btn", "ssh_cmd");
    setText("con-prefill-label", "prefill_label");
    setText("con-saved-label", "saved_label");
    setText("con-keys-label", "keys_label");
    setText("con-hint", "hint");
    setText("con-send-btn", "send");
    setText("con-save-preset-btn", "save_preset");
    setText("con-copy-out-btn", "copy");
    setText("con-clear-btn", "clear");
    const inp = document.getElementById("con-input");
    if (inp) inp.setAttribute("placeholder", tr("placeholder"));
    const lbtn = document.getElementById("con-lang-btn");
    if (lbtn) lbtn.textContent = state.locale === "zh-TW" ? "繁中 / EN" : "EN / 繁中";
    applyTheme(state.theme);
    renderSavedSnippets();
  }

  async function api(method, path, body) {
    const headers = {};
    if (TARGET_SERVER && TARGET_SERVER !== "local") {
      headers["X-Umbramux-Server"] = TARGET_SERVER;
    }
    if (body !== undefined) {
      headers["Content-Type"] = "application/json";
    }
    const res = await fetch(BASE_PATH + "/api/core" + path, {
      method,
      headers,
      credentials: "same-origin",
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
    const raw = await res.text();
    let data = {};
    try {
      data = raw ? JSON.parse(raw) : {};
    } catch {
      data = { raw };
    }
    if (res.status === 401) {
      throw new Error(tr("unauthorized"));
    }
    if (!res.ok) {
      const err = new Error(data.error || ("HTTP " + res.status));
      err.payload = data;
      throw err;
    }
    return data;
  }

  function setStatus(label, solid) {
    const el = document.getElementById("con-status-badge");
    if (!el) return;
    el.textContent = label;
    el.className = "badge " + (solid ? "badge-solid" : "badge-outline");
  }

  function updatePrompt() {
    const p = document.getElementById("con-prompt");
    if (p) {
      const shortName = (state.instanceID || state.container || "container").replace(/^umbramux-/, "");
      p.textContent = `root@${shortName}:${state.workdir || "/"}$`;
    }
  }

  function renderScreen() {
    const el = document.getElementById("con-screen");
    const vp = document.getElementById("con-viewport");
    if (!el) return;
    el.textContent = state.lines.join("\n");
    if (vp) vp.scrollTop = vp.scrollHeight;
  }

  function appendPlainLine(line) {
    if (state.lines.length === 1 && state.lines[0] === "") {
      state.lines[0] = line;
    } else {
      state.lines.push(line);
    }
    state.lines.push("");
    state.cursorCol = 0;
    if (state.lines.length > 2500) {
      state.lines = state.lines.slice(-2000);
    }
    renderScreen();
  }

  function stripControlAndApply(chunk) {
    let text = String(chunk || "");
    text = text.replace(/\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)/g, "");
    text = text.replace(/\x1b\[[0-9;?]*[A-Za-z]/g, (seq) => {
      if (seq.endsWith("J") && (seq.includes("2") || seq.includes("3"))) {
        state.lines = [""];
        state.cursorCol = 0;
      } else if (seq.endsWith("K")) {
        const cur = state.lines[state.lines.length - 1] || "";
        state.lines[state.lines.length - 1] = cur.slice(0, state.cursorCol);
      }
      return "";
    });
    text = text.replace(/\x1b[@-Z\\-_]/g, "");

    for (let i = 0; i < text.length; i++) {
      const ch = text[i];
      if (ch === "\r") {
        state.cursorCol = 0;
        continue;
      }
      if (ch === "\n") {
        state.lines.push("");
        state.cursorCol = 0;
        continue;
      }
      if (ch === "\b" || ch === "\x7f") {
        if (state.cursorCol > 0) {
          const cur = state.lines[state.lines.length - 1] || "";
          state.lines[state.lines.length - 1] = cur.slice(0, state.cursorCol - 1) + cur.slice(state.cursorCol);
          state.cursorCol--;
        }
        continue;
      }
      if (ch === "\x07") continue;
      const cur = state.lines[state.lines.length - 1] || "";
      if (state.cursorCol >= cur.length) {
        state.lines[state.lines.length - 1] = cur + ch;
      } else {
        state.lines[state.lines.length - 1] = cur.slice(0, state.cursorCol) + ch + cur.slice(state.cursorCol + 1);
      }
      state.cursorCol++;
    }
    if (state.lines.length > 2500) {
      state.lines = state.lines.slice(-2000);
    }
    renderScreen();
  }

  function clearScreen() {
    state.lines = [""];
    state.cursorCol = 0;
    renderScreen();
  }

  function fillCommand(cmd) {
    const inp = document.getElementById("con-input");
    if (!inp) return;
    inp.value = cmd || "";
    inp.focus();
    inp.setSelectionRange(inp.value.length, inp.value.length);
    toast(tr("prefilled"));
  }

  function loadHistory() {
    try {
      const key = "umx_con_hist_" + (state.container || "default");
      const arr = JSON.parse(sessionStorage.getItem(key) || "[]");
      state.history = Array.isArray(arr) ? arr : [];
    } catch {
      state.history = [];
    }
    state.historyIdx = state.history.length;
  }

  function pushHistory(cmd) {
    const clean = String(cmd || "").trim();
    if (!clean) return;
    if (state.history[state.history.length - 1] !== clean) {
      state.history.push(clean);
      if (state.history.length > 80) state.history = state.history.slice(-80);
      try {
        sessionStorage.setItem("umx_con_hist_" + (state.container || "default"), JSON.stringify(state.history));
      } catch {}
    }
    state.historyIdx = state.history.length;
  }

  function loadSavedSnippets() {
    try {
      const arr = JSON.parse(localStorage.getItem("umx_console_snippets") || "[]");
      state.savedSnippets = Array.isArray(arr) ? arr : [];
    } catch {
      state.savedSnippets = [];
    }
  }

  function persistSavedSnippets() {
    try {
      localStorage.setItem("umx_console_snippets", JSON.stringify(state.savedSnippets));
    } catch {}
  }

  function renderPresets() {
    const box = document.getElementById("con-preset-chips");
    if (!box) return;
    box.innerHTML = "";
    const list = [];
    if (state.info && Array.isArray(state.info.quick_commands)) {
      state.info.quick_commands.forEach((q) => list.push({ label: q.label, command: q.command }));
    }
    list.push(
      { label: "Network / DNS", command: "cat /etc/resolv.conf && curl -I -m 10 https://github.com" },
      { label: "Bash Script URL", command: "bash <(curl -fsSL https://raw.githubusercontent.com/OWNER/REPO/main/script.sh)" },
      { label: "Common Tools (apt)", command: "apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y curl ca-certificates sudo tar wget nano" }
    );
    list.forEach((item) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "btn btn-sm";
      btn.title = item.command;
      btn.textContent = item.label;
      btn.addEventListener("click", () => fillCommand(item.command));
      box.appendChild(btn);
    });
  }

  function renderSavedSnippets() {
    const box = document.getElementById("con-saved-chips");
    if (!box) return;
    box.innerHTML = "";
    if (!state.savedSnippets.length) {
      const hint = document.createElement("span");
      hint.className = "small muted";
      hint.textContent = tr("no_saved");
      box.appendChild(hint);
      return;
    }
    state.savedSnippets.forEach((sn, idx) => {
      const wrap = document.createElement("span");
      wrap.className = "console-saved-pill";
      const fillBtn = document.createElement("button");
      fillBtn.type = "button";
      fillBtn.className = "btn btn-sm";
      fillBtn.title = sn.command;
      fillBtn.textContent = sn.label;
      fillBtn.addEventListener("click", () => fillCommand(sn.command));
      const delBtn = document.createElement("button");
      delBtn.type = "button";
      delBtn.className = "btn btn-sm console-pill-del";
      delBtn.textContent = "\u00d7";
      delBtn.addEventListener("click", () => {
        state.savedSnippets.splice(idx, 1);
        persistSavedSnippets();
        renderSavedSnippets();
      });
      wrap.appendChild(fillBtn);
      wrap.appendChild(delBtn);
      box.appendChild(wrap);
    });
  }

  function closeSessionSync() {
    if (state.es) {
      try {
        state.es.close();
      } catch {}
      state.es = null;
    }
    if (state.sessionID) {
      const sid = state.sessionID;
      state.sessionID = "";
      const q = TARGET_SERVER && TARGET_SERVER !== "local" ? "?server=" + encodeURIComponent(TARGET_SERVER) : "";
      try {
        fetch(BASE_PATH + "/api/core/docker/shell/sessions/" + encodeURIComponent(sid) + q, {
          method: "DELETE",
          credentials: "same-origin",
          keepalive: true,
        });
      } catch {}
    }
  }

  function estimateColsRows() {
    const vp = document.getElementById("con-viewport");
    if (!vp) return { cols: 110, rows: 32 };
    const cols = Math.max(60, Math.min(240, Math.floor((vp.clientWidth - 28) / 7.8)));
    const rows = Math.max(16, Math.min(90, Math.floor((vp.clientHeight - 24) / 18.5)));
    return { cols, rows };
  }

  async function startLivePTY() {
    closeSessionSync();
    if (state.mode !== "pty") {
      setStatus(tr("oneshot_ready"), false);
      return;
    }
    setStatus(tr("connecting"), false);
    const dims = estimateColsRows();
    try {
      const info = await api("POST", "/docker/shell/sessions", {
        container: state.container,
        workdir: state.workdir,
        shell: state.shell,
        cols: dims.cols,
        rows: dims.rows,
      });
      state.sessionID = info.session_id;
      state.lastSeq = 0;
      setStatus(info.pty ? tr("connected_pty") : tr("connected_pipe"), true);

      const q = new URLSearchParams();
      if (TARGET_SERVER && TARGET_SERVER !== "local") q.set("server", TARGET_SERVER);
      const url = BASE_PATH + "/api/core/docker/shell/sessions/" + encodeURIComponent(state.sessionID) + "/stream" + (q.toString() ? "?" + q.toString() : "");
      const es = new EventSource(url);
      state.es = es;
      es.addEventListener("data", (ev) => {
        try {
          const payload = JSON.parse(ev.data);
          if (payload.seq) state.lastSeq = payload.seq;
          if (payload.chunk) stripControlAndApply(payload.chunk);
        } catch {}
      });
      es.addEventListener("exit", (ev) => {
        let code = 0;
        try {
          const payload = JSON.parse(ev.data);
          code = payload.exit_code;
        } catch {}
        setStatus(tr("exited") + " (" + code + ")", false);
        appendPlainLine(tr("session_closed") + code + "]");
        try {
          es.close();
        } catch {}
        state.es = null;
        state.sessionID = "";
      });
      es.onerror = () => {
        if (state.es === es && !state.sessionID) return;
        setStatus(tr("disconnected"), false);
      };
    } catch (err) {
      setStatus(tr("oneshot_ready"), false);
      appendPlainLine("[PTY unavailable: " + err.message + " — switched to One-Shot Bash mode]");
      state.mode = "oneshot";
      const modeSel = document.getElementById("con-mode");
      if (modeSel) modeSel.value = "oneshot";
    }
  }

  async function sendPTYRaw(data) {
    if (state.mode !== "pty" || !state.sessionID) {
      toast("PTY not connected");
      return;
    }
    try {
      await api("POST", "/docker/shell/sessions/" + encodeURIComponent(state.sessionID) + "/input", { data });
    } catch (err) {
      toast(err.message);
    }
  }

  async function runOneShot(rawCmd) {
    if (state.busy) {
      toast(tr("running"));
      return;
    }
    const trimmed = rawCmd.trim();
    if (!trimmed) return;
    if (trimmed === "clear") {
      clearScreen();
      return;
    }
    if (/^cd(\s+.*)?$/.test(trimmed)) {
      const targetDir = trimmed.replace(/^cd\s*/, "").trim() || "/root";
      state.busy = true;
      try {
        const res = await api("POST", "/docker/exec", {
          container: state.container,
          workdir: state.workdir,
          script: `cd ${targetDir} && pwd`,
          shell: state.shell,
        });
        if (res.ok && res.output) {
          state.workdir = res.output.trim().split("\n").pop().trim() || state.workdir;
          const wdInp = document.getElementById("con-workdir");
          if (wdInp) wdInp.value = state.workdir;
          updatePrompt();
          appendPlainLine(`[workdir -> ${state.workdir}]`);
        } else {
          appendPlainLine(res.output || res.error || "[cd failed]");
        }
      } catch (err) {
        appendPlainLine("[error] " + err.message);
      } finally {
        state.busy = false;
      }
      return;
    }

    state.busy = true;
    const t0 = performance.now();
    appendPlainLine(`${document.getElementById("con-prompt").textContent} ${trimmed}`);
    setStatus(tr("running"), false);
    try {
      const res = await api("POST", "/docker/exec", {
        container: state.container,
        workdir: state.workdir,
        script: trimmed,
        shell: state.shell,
      });
      const elapsed = ((performance.now() - t0) / 1000).toFixed(2) + "s";
      if (res.output) {
        stripControlAndApply(res.output + "\n");
      }
      const code = typeof res.exit_code === "number" ? res.exit_code : 0;
      appendPlainLine(`[exit ${code} · ${elapsed}]`);
      setStatus(tr("oneshot_ready"), code === 0);
    } catch (err) {
      const p = err.payload || {};
      if (p.output) stripControlAndApply(p.output + "\n");
      appendPlainLine(`[error] ${err.message}`);
      setStatus(tr("oneshot_ready"), false);
    } finally {
      state.busy = false;
    }
  }

  async function handleSend() {
    const inp = document.getElementById("con-input");
    if (!inp) return;
    const raw = inp.value;
    if (state.mode === "pty") {
      if (!state.sessionID) {
        await startLivePTY();
      }
      if (raw.trim()) pushHistory(raw);
      inp.value = "";
      await sendPTYRaw(raw + "\n");
      inp.focus();
      return;
    }
    if (!raw.trim()) return;
    pushHistory(raw);
    inp.value = "";
    await runOneShot(raw);
    inp.focus();
  }

  let resizeTimer = null;
  function scheduleResize() {
    if (state.mode !== "pty" || !state.sessionID) return;
    if (resizeTimer) clearTimeout(resizeTimer);
    resizeTimer = setTimeout(() => {
      const dims = estimateColsRows();
      api("POST", "/docker/shell/sessions/" + encodeURIComponent(state.sessionID) + "/resize", dims).catch(() => {});
    }, 200);
  }

  async function init() {
    applyLocale(state.locale);
    applyTheme(state.theme);
    loadSavedSnippets();
    renderSavedSnippets();

    const lookup = TARGET_INSTANCE || TARGET_CONTAINER;
    if (!lookup) {
      appendPlainLine("[error] Missing container parameter in URL.");
      setStatus(tr("disconnected"), false);
      return;
    }

    try {
      const info = await api("GET", "/docker/shell-info?container=" + encodeURIComponent(lookup));
      state.info = info;
      if (info.container) state.container = info.container;
      if (info.instance_id) state.instanceID = info.instance_id;
      if (!INITIAL_WORKDIR && info.default_workdir) state.workdir = info.default_workdir;
      if (info.default_shell === "sh") {
        state.shell = "sh";
        const shSel = document.getElementById("con-shell");
        if (shSel) shSel.value = "sh";
      }
    } catch (err) {
      appendPlainLine("[warn] shell-info: " + err.message);
    }

    document.title = `${state.container} — Umbramux Console`;
    const titleEl = document.getElementById("con-title");
    if (titleEl) titleEl.textContent = state.container;
    const osBadge = document.getElementById("con-os-badge");
    if (osBadge && state.info) {
      osBadge.textContent = state.info.os_name || state.info.image || "Linux Container";
    }
    const metaEl = document.getElementById("con-meta");
    if (metaEl) {
      const img = state.info && state.info.image ? ` · Image: ${state.info.image}` : "";
      metaEl.textContent = `VPS: ${TARGET_SERVER}${img}`;
    }
    const cliEl = document.getElementById("con-cli-cmd");
    if (cliEl && state.info && state.info.cli_command) cliEl.textContent = state.info.cli_command;
    const docEl = document.getElementById("con-docker-cmd");
    if (docEl && state.info && state.info.docker_command) docEl.textContent = state.info.docker_command;
    const wdInp = document.getElementById("con-workdir");
    if (wdInp) wdInp.value = state.workdir;

    updatePrompt();
    loadHistory();
    renderPresets();

    if (INITIAL_CMD) {
      const inp = document.getElementById("con-input");
      if (inp) inp.value = INITIAL_CMD;
    }

    document.getElementById("con-send-btn").addEventListener("click", handleSend);
    document.getElementById("con-clear-btn").addEventListener("click", clearScreen);
    document.getElementById("con-copy-out-btn").addEventListener("click", async () => {
      try {
        await navigator.clipboard.writeText(state.lines.join("\n"));
        toast(tr("copied"));
      } catch {}
    });
    document.getElementById("con-save-preset-btn").addEventListener("click", () => {
      const inp = document.getElementById("con-input");
      const cmd = (inp && inp.value || "").trim();
      if (!cmd) return;
      const label = prompt(tr("saved_prompt"), cmd.slice(0, 28));
      if (!label || !label.trim()) return;
      state.savedSnippets.push({ label: label.trim(), command: cmd });
      persistSavedSnippets();
      renderSavedSnippets();
    });
    document.getElementById("con-reconnect-btn").addEventListener("click", () => {
      state.workdir = (document.getElementById("con-workdir").value || "").trim();
      updatePrompt();
      startLivePTY();
    });
    document.getElementById("con-ssh-toggle-btn").addEventListener("click", () => {
      document.getElementById("con-ssh-bar").classList.toggle("hidden");
    });
    document.getElementById("con-copy-cli").addEventListener("click", async () => {
      try {
        await navigator.clipboard.writeText(document.getElementById("con-cli-cmd").textContent || "");
        toast(tr("copied"));
      } catch {}
    });
    document.getElementById("con-copy-docker").addEventListener("click", async () => {
      try {
        await navigator.clipboard.writeText(document.getElementById("con-docker-cmd").textContent || "");
        toast(tr("copied"));
      } catch {}
    });
    document.getElementById("con-lang-btn").addEventListener("click", () => {
      applyLocale(state.locale === "zh-TW" ? "en-US" : "zh-TW");
    });
    document.getElementById("con-theme-btn").addEventListener("click", () => {
      const order = ["system", "dark", "light"];
      applyTheme(order[(order.indexOf(state.theme) + 1) % order.length]);
    });
    document.getElementById("con-mode").addEventListener("change", (e) => {
      state.mode = e.target.value === "oneshot" ? "oneshot" : "pty";
      if (state.mode === "pty") {
        startLivePTY();
      } else {
        closeSessionSync();
        setStatus(tr("oneshot_ready"), false);
      }
    });
    document.getElementById("con-shell").addEventListener("change", (e) => {
      state.shell = e.target.value || "auto";
      if (state.mode === "pty") startLivePTY();
    });
    document.getElementById("con-workdir").addEventListener("change", (e) => {
      state.workdir = (e.target.value || "").trim();
      updatePrompt();
    });

    document.querySelectorAll("#con-quick-keys button[data-key]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const rawKey = btn.getAttribute("data-key") || "";
        const decoded = rawKey
          .replace(/\\n/g, "\n")
          .replace(/\\t/g, "\t")
          .replace(/\\u0003/g, "\u0003")
          .replace(/\\u0004/g, "\u0004");
        sendPTYRaw(decoded);
        document.getElementById("con-input").focus();
      });
    });

    const inp = document.getElementById("con-input");
    inp.addEventListener("keydown", (e) => {
      if (e.key === "Enter" && !e.shiftKey) {
        e.preventDefault();
        handleSend();
        return;
      }
      if (e.ctrlKey && (e.key === "l" || e.key === "L")) {
        e.preventDefault();
        clearScreen();
        return;
      }
      if (e.ctrlKey && (e.key === "c" || e.key === "C") && !inp.value) {
        e.preventDefault();
        sendPTYRaw("\u0003");
        return;
      }
      if (e.key === "ArrowUp" && !inp.value.includes("\n")) {
        if (state.history.length > 0 && state.historyIdx > 0) {
          e.preventDefault();
          state.historyIdx--;
          inp.value = state.history[state.historyIdx] || "";
        }
        return;
      }
      if (e.key === "ArrowDown" && !inp.value.includes("\n")) {
        if (state.historyIdx < state.history.length - 1) {
          e.preventDefault();
          state.historyIdx++;
          inp.value = state.history[state.historyIdx] || "";
        } else if (state.historyIdx === state.history.length - 1) {
          e.preventDefault();
          state.historyIdx = state.history.length;
          inp.value = "";
        }
      }
    });

    window.addEventListener("resize", scheduleResize);
    window.addEventListener("beforeunload", closeSessionSync);

    if (state.info && state.info.pty_available === false) {
      state.mode = "oneshot";
      document.getElementById("con-mode").value = "oneshot";
      setStatus(tr("oneshot_ready"), false);
    } else {
      await startLivePTY();
    }
    inp.focus();
  }

  document.addEventListener("DOMContentLoaded", init);
})();
