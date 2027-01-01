(function () {
  "use strict";

  const metaBase = document.querySelector('meta[name="app-base"]');
  const ASSET_BASE = metaBase ? String(metaBase.getAttribute("content") || "").replace(/\/+$/, "") : "";

  const ACTIVE_SCOPE_VERSIONS = {
    cli_1x: 1,
    cli_2x: 1,
    cli_3x: 1,
    cli_4x: 1,
    cli_5x: 1,
    cli_6x: 1,
    cli_7x: 1,
    cli_8x: 1,
    cli_9x: 1,
    cli_core: 1,
    ui_chrome: 1,
    tab_overview: 1,
    tab_proxy: 1,
    tab_apps: 1,
    tab_ports: 1,
    tab_docker: 1,
    tab_settings: 1,
    console: 1,
  };

  function setActiveScopes(map) {
    if (!map || typeof map !== "object") return;
    Object.keys(map).forEach((k) => {
      const n = Number(map[k]);
      if (Number.isInteger(n) && n > 0) {
        ACTIVE_SCOPE_VERSIONS[k] = n;
      }
    });
  }

  function encodeUTF8Bytes(str) {
    if (typeof TextEncoder !== "undefined") {
      return new TextEncoder().encode(str);
    }
    const encoded = unescape(encodeURIComponent(str));
    const out = new Uint8Array(encoded.length);
    for (let i = 0; i < encoded.length; i++) out[i] = encoded.charCodeAt(i);
    return out;
  }

  function sourceTextHash(str) {
    const collapsed = String(str || "").replace(/\s+/g, " ").trim();
    const bytes = encodeUTF8Bytes(collapsed);
    let h = 0x811c9dc5;
    for (let i = 0; i < bytes.length; i++) {
      h ^= bytes[i];
      h = Math.imul(h, 0x01000193) >>> 0;
    }
    return (h >>> 0).toString(16).padStart(8, "0");
  }

  function stripHebrewNiqqud(s) {
    return String(s || "").replace(/[\u0591-\u05C7]/g, "");
  }

  function isHiddenHebrewTrigger(raw) {
    const cleaned = stripHebrewNiqqud(raw).trim().toLowerCase();
    return (
      cleaned === "\u05e2\u05d1\u05e8\u05d9\u05ea" ||
      cleaned === "hbo" ||
      cleaned === "he" ||
      cleaned === "he-il" ||
      cleaned === "hebrew" ||
      cleaned === "ancient-hebrew" ||
      cleaned === "biblical-hebrew"
    );
  }

  function normalizeLocale(raw) {
    const trimmed = String(raw || "en-US").trim();
    if (!trimmed) return "en-US";
    if (isHiddenHebrewTrigger(trimmed)) return "hbo";
    const low = trimmed.toLowerCase();
    if (low === "custom") return "custom";
    if (low.startsWith("custom:")) {
      const slug = trimmed.slice("custom:".length).trim();
      if (/^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$/.test(slug) && !slug.includes("..")) {
        return "custom:" + slug;
      }
      return "en-US";
    }
    if (low === "zh" || low === "zh-cn" || low === "zh-hans" || low === "cn") return "zh-CN";
    if (low === "zh-tw" || low === "zh-hant" || low === "tw") return "zh-TW";
    if (low === "ru" || low === "ru-ru") return "ru-RU";
    if (low === "fa" || low === "fa-ir") return "fa-IR";
    if (low === "ar" || low === "ar-sa") return "ar-SA";
    if (low === "tr" || low === "tr-tr") return "tr-TR";
    if (low === "ja" || low === "ja-jp") return "ja-JP";
    if (low === "ko" || low === "ko-kr") return "ko-KR";
    if (low === "vi" || low === "vi-vn") return "vi-VN";
    if (low === "th" || low === "th-th") return "th-TH";
    if (low === "id" || low === "id-id") return "id-ID";
    if (low === "ms" || low === "ms-my") return "ms-MY";
    if (low === "hi" || low === "hi-in") return "hi-IN";
    if (low === "es" || low === "es-419") return "es-419";
    if (low === "pt" || low === "pt-br") return "pt-BR";
    if (low === "de" || low === "de-de") return "de-DE";
    if (low === "fr" || low === "fr-fr") return "fr-FR";
    return "en-US";
  }

  function isRTL(raw) {
    const code = normalizeLocale(raw);
    if (code === "fa-IR" || code === "ar-SA" || code === "hbo") return true;
    const pack = loadedPacks[code];
    return !!(pack && pack.dir === "rtl");
  }

  function fallbackChain(raw, customFallback) {
    const code = normalizeLocale(raw);
    if (code === "en-US") return ["en-US"];
    if (code === "zh-CN") return ["zh-CN", "en-US"];
    if (code === "zh-TW") return ["zh-TW", "zh-CN", "en-US"];
    if (code === "ms-MY") return ["ms-MY", "id-ID", "en-US"];
    if (code === "hbo") return ["hbo", "en-US"];
    if (code === "custom" || code.startsWith("custom:")) {
      const fb = customFallback ? normalizeLocale(customFallback) : "en-US";
      const rest = (fb !== code && !fb.startsWith("custom")) ? fallbackChain(fb) : ["en-US"];
      return [code].concat(rest.filter((x) => x !== code));
    }
    return [code, "en-US"];
  }

  function extractPlaceholders(s) {
    const str = String(s || "");
    const out = [];
    const printfRe = /%(?:%|(?:\[\d+\])?[+#\- 0]*(?:\d+|\*)?(?:\.(?:\d+|\*))?[vTtbcdoOqxXUeEfFgGsp])/g;
    const braceRe = /\{[a-zA-Z0-9_.-]+\}/g;
    const dollarRe = /\$\d+/g;
    let m;
    while ((m = printfRe.exec(str)) !== null) {
      if (m[0] !== "%%") out.push(m[0]);
    }
    while ((m = braceRe.exec(str)) !== null) out.push(m[0]);
    while ((m = dollarRe.exec(str)) !== null) out.push(m[0]);
    out.sort();
    return out;
  }

  function placeholdersMatch(base, cand) {
    if (!base) return true;
    const a = extractPlaceholders(base);
    const b = extractPlaceholders(cand);
    if (a.length !== b.length) return false;
    for (let i = 0; i < a.length; i++) {
      if (a[i] !== b[i]) return false;
    }
    return true;
  }

  function extractEntry(val) {
    if (typeof val === "string") {
      return { text: val, hash: "" };
    }
    if (val && typeof val === "object") {
      const text = typeof val.t === "string" ? val.t : (typeof val.text === "string" ? val.text : "");
      const hash = typeof val.h === "string" ? val.h.trim().toLowerCase() : (typeof val.hash === "string" ? val.hash.trim().toLowerCase() : "");
      return { text, hash };
    }
    return { text: "", hash: "" };
  }

  const FALLBACK_CHROME = {
    "en-US": {
      "brand.sub": "Modular Proxy, Port & Container Control Deck",
      "login.username": "Administrator Username",
      "login.username_ph": "e.g. admin_xxxxxx",
      "login.password": "Web Login Password",
      "login.password_ph": "Enter panel password",
      "login.show": "Show",
      "login.hide": "Hide",
      "login.submit": "Sign In",
      "login.verify_submit": "Verify & Sign In",
      "nav.overview": "Overview",
      "nav.proxy": "Proxy Manager",
      "nav.sites": "App & Runtime Center",
      "nav.ports": "Ports & TLS",
      "nav.docker": "Docker & Sandbox",
      "nav.settings": "Settings & Diagnostics",
      "topbar.console": "Console",
      "topbar.manage_vps": "Manage VPS",
      "topbar.refresh": "Refresh",
      "topbar.sign_out": "Sign Out",
      "theme.system": "Theme: System",
      "theme.dark": "Theme: Dark",
      "theme.light": "Theme: Light",
      "toast.copied": "Copied to clipboard",
      "toast.lang_switched": "Interface language updated",
      "toast.locale_reloaded": "Custom locale status reloaded",
    },
    "zh-TW": {
      "brand.sub": "模組化代理、端口與容器控制面板",
      "login.username": "管理員帳號",
      "login.username_ph": "例如 admin_xxxxxx",
      "login.password": "Web 登入密碼",
      "login.password_ph": "請輸入面板登入密碼",
      "login.show": "顯示",
      "login.hide": "隱藏",
      "login.submit": "登入控制台",
      "login.verify_submit": "驗證並登入",
      "nav.overview": "系統總覽",
      "nav.proxy": "代理管理",
      "nav.sites": "應用與執行中心",
      "nav.ports": "端口與 TLS",
      "nav.docker": "Docker 與沙盒",
      "nav.settings": "設定與體檢",
      "topbar.console": "指令台",
      "topbar.manage_vps": "管理 VPS",
      "topbar.refresh": "重新整理",
      "topbar.sign_out": "登出",
      "theme.system": "主題：跟隨系統",
      "theme.dark": "主題：深色",
      "theme.light": "主題：淺色",
      "toast.copied": "已複製到剪貼簿",
      "toast.lang_switched": "已切換介面語言",
      "toast.locale_reloaded": "已重新載入自訂語言包狀態",
    },
  };

  const loadedPacks = {};
  const inflightFetches = {};

  function compilePack(code, raw) {
    if (!raw || typeof raw !== "object" || Array.isArray(raw)) return null;
    const ui = {};
    const phrases = {};
    const prefixes = [];
    const regex = [];
    const trippedSurfaces = [];
    const trippedScopes = new Set();
    let skipped = 0;
    let driftBlocked = 0;

    const mergedScopes = Object.assign(
      {},
      (raw.meta && raw.meta.scope_versions && typeof raw.meta.scope_versions === "object" && !Array.isArray(raw.meta.scope_versions)) ? raw.meta.scope_versions : null,
      (raw.scope_versions && typeof raw.scope_versions === "object" && !Array.isArray(raw.scope_versions)) ? raw.scope_versions : null
    );
    Object.keys(mergedScopes).forEach((sc) => {
      if (Object.prototype.hasOwnProperty.call(ACTIVE_SCOPE_VERSIONS, sc)) {
        if (Number(mergedScopes[sc]) !== ACTIVE_SCOPE_VERSIONS[sc]) {
          trippedScopes.add(sc);
        }
      }
    });

    const addMap = (src, dst, baseMap, surfaceName, isPhraseMap) => {
      if (src == null) return;
      if (typeof src !== "object" || Array.isArray(src)) {
        if (surfaceName && !trippedSurfaces.includes(surfaceName)) trippedSurfaces.push(surfaceName);
        return;
      }
      const keys = Object.keys(src);
      for (let i = 0; i < keys.length; i++) {
        const k = keys[i];
        const ent = extractEntry(src[k]);
        if (!ent.text || !ent.text.trim()) {
          skipped++;
          continue;
        }
        const baseVal = isPhraseMap ? k : (baseMap && baseMap[k] ? baseMap[k] : "");
        if (baseVal && ent.hash && ent.hash !== sourceTextHash(baseVal)) {
          driftBlocked++;
          continue;
        }
        if (baseVal && !placeholdersMatch(baseVal, ent.text)) {
          skipped++;
          continue;
        }
        dst[k] = ent.text;
      }
    };

    const enUI = (loadedPacks["en-US"] && loadedPacks["en-US"].ui) || FALLBACK_CHROME["en-US"];
    if (!trippedScopes.has("ui_chrome")) {
      addMap(raw.ui, ui, enUI, "webui_ui", false);
    }
    addMap(raw.phrases, phrases, null, "webui_phrases", true);
    if (raw.messages != null) {
      addMap(raw.messages, ui, enUI, "messages", false);
      addMap(raw.messages, phrases, null, "messages", true);
    }

    if (raw.prefixes != null) {
      if (!Array.isArray(raw.prefixes)) {
        trippedSurfaces.push("webui_prefixes");
      } else {
        for (let i = 0; i < raw.prefixes.length; i++) {
          const pair = raw.prefixes[i];
          if (Array.isArray(pair) && typeof pair[0] === "string" && pair[0] && typeof pair[1] === "string" && pair[1].trim()) {
            prefixes.push([pair[0], pair[1]]);
          } else {
            skipped++;
          }
        }
      }
    }

    if (raw.regex != null) {
      if (!Array.isArray(raw.regex)) {
        trippedSurfaces.push("webui_regex");
      } else {
        for (let i = 0; i < raw.regex.length; i++) {
          const pair = raw.regex[i];
          if (Array.isArray(pair) && typeof pair[0] === "string" && pair[0] && typeof pair[1] === "string" && pair[1].trim()) {
            try {
              regex.push([new RegExp(pair[0]), pair[1]]);
            } catch {
              skipped++;
            }
          } else {
            skipped++;
          }
        }
      }
    }

    const meta = (raw.meta && typeof raw.meta === "object") ? raw.meta : {};
    const compiled = {
      code: normalizeLocale(code || meta.code),
      name: String(meta.name || code),
      dir: String(meta.dir || "").toLowerCase() === "rtl" ? "rtl" : "ltr",
      fallback: String(meta.fallback || "en-US"),
      packVersion: String(meta.pack_version || ""),
      ui,
      phrases,
      prefixes,
      regex,
      trippedSurfaces,
      trippedScopes,
      keyCount: Object.keys(ui).length + Object.keys(phrases).length + prefixes.length + regex.length,
      skippedKeys: skipped,
      driftBlockedKeys: driftBlocked,
    };
    loadedPacks[compiled.code] = compiled;
    return compiled;
  }

  async function fetchPackFile(code) {
    const canon = normalizeLocale(code);
    if (loadedPacks[canon]) return loadedPacks[canon];
    if (canon !== "en-US" && canon !== "zh-CN" && canon !== "zh-TW") return null;
    if (inflightFetches[canon]) return inflightFetches[canon];

    const url = (ASSET_BASE ? ASSET_BASE + "/locales/" : "./locales/") + canon + ".json";
    inflightFetches[canon] = (async () => {
      try {
        for (let attempt = 0; attempt < 2; attempt++) {
          try {
            const res = await fetch(url, { credentials: "same-origin", cache: "default" });
            if (!res.ok) return null;
            const data = await res.json();
            return compilePack(canon, data);
          } catch {
            if (attempt === 0) {
              await new Promise((resolve) => setTimeout(resolve, 80));
            }
          }
        }
        return null;
      } finally {
        delete inflightFetches[canon];
      }
    })();
    return inflightFetches[canon];
  }

  async function ensureLocale(code, customFallback) {
    const chain = fallbackChain(code, customFallback);
    if (!loadedPacks["en-US"]) {
      await fetchPackFile("en-US");
    }
    const jobs = [];
    for (let i = 0; i < chain.length; i++) {
      if (chain[i] === "zh-CN" || chain[i] === "zh-TW") {
        jobs.push(fetchPackFile(chain[i]));
      }
    }
    await Promise.all(jobs);
    return loadedPacks[normalizeLocale(code)] || null;
  }

  function setExternalPack(code, rawPack) {
    const canon = normalizeLocale(code);
    if (!rawPack || typeof rawPack !== "object") {
      delete loadedPacks[canon];
      return null;
    }
    return compilePack(canon, rawPack);
  }

  function getPackStats(code) {
    const canon = normalizeLocale(code);
    const pack = loadedPacks[canon];
    if (!pack) {
      return {
        code: canon,
        loaded: false,
        keyCount: 0,
        skippedKeys: 0,
        driftBlockedKeys: 0,
        trippedSurfaces: [],
        trippedScopes: [],
        packVersion: "",
        dir: isRTL(canon) ? "rtl" : "ltr",
        fallbackChain: fallbackChain(canon),
      };
    }
    return {
      code: pack.code,
      loaded: true,
      keyCount: pack.keyCount,
      skippedKeys: pack.skippedKeys,
      driftBlockedKeys: pack.driftBlockedKeys,
      trippedSurfaces: pack.trippedSurfaces.slice(),
      trippedScopes: Array.from(pack.trippedScopes),
      packVersion: pack.packVersion,
      dir: pack.dir,
      fallbackChain: fallbackChain(pack.code, pack.fallback),
    };
  }

  function translateText(raw, locale, customMap, activeScope) {
    if (!raw) return raw;
    const trimmed = raw.trim();
    if (!trimmed) return raw;
    const collapsed = trimmed.replace(/\s+/g, " ");

    if (customMap) {
      if (Object.prototype.hasOwnProperty.call(customMap, trimmed) && customMap[trimmed] && placeholdersMatch(trimmed, customMap[trimmed])) {
        return raw.replace(trimmed, customMap[trimmed]);
      }
      if (collapsed !== trimmed && Object.prototype.hasOwnProperty.call(customMap, collapsed) && customMap[collapsed] && placeholdersMatch(collapsed, customMap[collapsed])) {
        return raw.replace(trimmed, customMap[collapsed]);
      }
    }

    const normLoc = normalizeLocale(locale);
    const packFallback = loadedPacks[normLoc] && loadedPacks[normLoc].fallback;
    const chain = fallbackChain(normLoc, packFallback);
    for (let c = 0; c < chain.length; c++) {
      const code = chain[c];
      if (code === "en-US") break;
      const pack = loadedPacks[code];
      if (!pack) continue;
      if (activeScope && pack.trippedScopes && pack.trippedScopes.has(activeScope)) {
        continue;
      }

      if (Object.prototype.hasOwnProperty.call(pack.phrases, trimmed)) {
        return raw.replace(trimmed, pack.phrases[trimmed]);
      }
      if (collapsed !== trimmed && Object.prototype.hasOwnProperty.call(pack.phrases, collapsed)) {
        return raw.replace(trimmed, pack.phrases[collapsed]);
      }
      for (let i = 0; i < pack.prefixes.length; i++) {
        const pair = pack.prefixes[i];
        if (collapsed.startsWith(pair[0])) {
          return raw.replace(trimmed, pair[1] + collapsed.slice(pair[0].length));
        }
      }
      for (let i = 0; i < pack.regex.length; i++) {
        const rule = pack.regex[i];
        if (rule[0].test(collapsed)) {
          return raw.replace(trimmed, collapsed.replace(rule[0], rule[1]));
        }
      }
    }
    return raw;
  }

  function shouldSkipElement(el) {
    if (!el || el.nodeType !== 1) return false;
    const tag = el.tagName;
    if (tag === "SCRIPT" || tag === "STYLE" || tag === "CODE" || tag === "PRE" || tag === "TEXTAREA") return true;
    if (el.hasAttribute("data-i18n-skip")) return true;
    if (el.classList && (el.classList.contains("ltr-tech") || el.classList.contains("code-box") || el.classList.contains("sb-term-box"))) {
      return true;
    }
    return false;
  }

  function detectScope(el, explicitScope) {
    if (explicitScope) return explicitScope;
    if (el && el.getAttribute) {
      const own = el.getAttribute("data-i18n-scope");
      if (own) return own;
      if (el.closest) {
        const anc = el.closest("[data-i18n-scope]");
        if (anc) return anc.getAttribute("data-i18n-scope") || "";
      }
    }
    return "";
  }

  function translateNodeTree(root, locale, customMap, explicitScope) {
    if (!root) return;
    const norm = normalizeLocale(locale);
    const hasCustom = customMap && Object.keys(customMap).length > 0;
    if (norm === "en-US" && !hasCustom) return;
    const activeScope = detectScope(root, explicitScope);

    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, {
      acceptNode(node) {
        let p = node.parentElement;
        while (p && p !== root) {
          if (shouldSkipElement(p)) return NodeFilter.FILTER_REJECT;
          p = p.parentElement;
        }
        return NodeFilter.FILTER_ACCEPT;
      },
    });
    const textNodes = [];
    while (walker.nextNode()) {
      textNodes.push(walker.currentNode);
    }
    for (let i = 0; i < textNodes.length; i++) {
      const n = textNodes[i];
      const next = translateText(n.nodeValue, norm, customMap, activeScope);
      if (next !== n.nodeValue) {
        n.nodeValue = next;
      }
    }

    const attrTargets = root.querySelectorAll("input[placeholder], textarea[placeholder], [title]");
    for (let i = 0; i < attrTargets.length; i++) {
      const el = attrTargets[i];
      if (el.hasAttribute("data-i18n-skip") || el.hasAttribute("data-i18n-placeholder")) continue;
      if (el.hasAttribute("placeholder")) {
        const ph = el.getAttribute("placeholder");
        const nextPh = translateText(ph, norm, customMap, activeScope);
        if (nextPh !== ph) el.setAttribute("placeholder", nextPh);
      }
      if (el.hasAttribute("title")) {
        const ti = el.getAttribute("title");
        const nextTi = translateText(ti, norm, customMap, activeScope);
        if (nextTi !== ti) el.setAttribute("title", nextTi);
      }
    }
  }

  function resolveChromeDict(locale, customMap) {
    const enBase = Object.assign({}, FALLBACK_CHROME["en-US"], (loadedPacks["en-US"] && loadedPacks["en-US"].ui) || {});
    const normLoc = normalizeLocale(locale);
    const packFallback = loadedPacks[normLoc] && loadedPacks[normLoc].fallback;
    const chain = fallbackChain(normLoc, packFallback);
    const dict = Object.assign({}, enBase);
    for (let i = chain.length - 1; i >= 0; i--) {
      const code = chain[i];
      if (code === "en-US") continue;
      const fb = FALLBACK_CHROME[code];
      if (fb) Object.assign(dict, fb);
      const pack = loadedPacks[code];
      if (pack && pack.ui && (!pack.trippedScopes || !pack.trippedScopes.has("ui_chrome"))) {
        const keys = Object.keys(pack.ui);
        for (let k = 0; k < keys.length; k++) {
          const key = keys[k];
          const val = pack.ui[key];
          if (val && placeholdersMatch(enBase[key] || "", val)) {
            dict[key] = val;
          }
        }
      }
    }
    if (customMap && typeof customMap === "object") {
      const keys = Object.keys(customMap);
      for (let k = 0; k < keys.length; k++) {
        const key = keys[k];
        const val = customMap[key];
        if (typeof val === "string" && val.trim() && placeholdersMatch(enBase[key] || "", val)) {
          dict[key] = val;
        }
      }
    }
    return dict;
  }

  function applyChrome(locale, customMap) {
    const dict = resolveChromeDict(locale, customMap);
    document.querySelectorAll("[data-i18n]").forEach((el) => {
      const key = el.getAttribute("data-i18n");
      if (key && Object.prototype.hasOwnProperty.call(dict, key)) {
        el.textContent = dict[key];
      }
    });
    document.querySelectorAll("[data-i18n-placeholder]").forEach((el) => {
      const key = el.getAttribute("data-i18n-placeholder");
      if (key && Object.prototype.hasOwnProperty.call(dict, key)) {
        el.setAttribute("placeholder", dict[key]);
      }
    });
    return dict;
  }

  window.UMX_I18N = {
    ACTIVE_SCOPE_VERSIONS,
    setActiveScopes,
    sourceTextHash,
    normalizeLocale,
    isHiddenHebrewTrigger,
    isRTL,
    fallbackChain,
    placeholdersMatch,
    ensureLocale,
    setExternalPack,
    getPackStats,
    messages: FALLBACK_CHROME,
    translateText,
    applyChrome,
    translateNodeTree,
  };
})();
