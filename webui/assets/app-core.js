(function () {
  "use strict";

  const metaBase = document.querySelector('meta[name="app-base"]');
  const BASE_PATH = metaBase ? String(metaBase.getAttribute("content") || "").replace(/\/+$/, "") : "";

  const PAGE_TITLES = {
    overview: "Overview",
    proxy: "Proxy Manager",
    sites: "App & Runtime Center",
    ports: "Ports & TLS Manager",
    docker: "Docker & Sandbox",
    settings: "Settings & Diagnostics",
  };

  const TAB_TO_ROUTE = {
    overview: "/dashboard",
    proxy: "/proxy",
    sites: "/sites",
    ports: "/ports",
    docker: "/docker",
    settings: "/settings",
  };

  const ROUTE_TO_TAB = {
    "/": "overview",
    "/dashboard": "overview",
    "/proxy": "proxy",
    "/sites": "sites",
    "/templates": "proxy",
    "/ports": "ports",
    "/docker": "docker",
    "/settings": "settings",
  };

  function resolveTabFromLocation() {
    let p = window.location.pathname || "/";
    if (BASE_PATH && p.startsWith(BASE_PATH)) {
      p = p.slice(BASE_PATH.length) || "/";
    }
    p = p.replace(/\/+$/, "") || "/";
    return ROUTE_TO_TAB[p] || "overview";
  }

  function mapDomainAPIPath(path) {
    const clean = path.startsWith("/") ? path : "/" + path;
    const pathOnly = clean.split("?")[0];
    if (pathOnly.startsWith("/auth/") || pathOnly.startsWith("/admin/") || pathOnly.startsWith("/core/") || pathOnly.startsWith("/features/")) {
      return BASE_PATH + "/api" + clean;
    }
    if (pathOnly.startsWith("/security/") || pathOnly.startsWith("/diagnostics/") || pathOnly.startsWith("/probe/")) {
      return BASE_PATH + "/api/features" + clean;
    }
    if (
      pathOnly === "/panel-config" ||
      pathOnly === "/servers" ||
      pathOnly.startsWith("/servers/") ||
      pathOnly.startsWith("/fleet/sub/") ||
      pathOnly === "/fleet/batch-apply" ||
      pathOnly === "/fleet/certs/distribute" ||
      pathOnly.startsWith("/backup/") ||
      pathOnly === "/version" ||
      pathOnly === "/components" ||
      pathOnly.startsWith("/rescue/") ||
      pathOnly === "/languages" ||
      pathOnly.startsWith("/languages/") ||
      pathOnly === "/theme" ||
      pathOnly.startsWith("/theme/") ||
      pathOnly === "/identities" ||
      pathOnly.startsWith("/identities/")
    ) {
      return BASE_PATH + "/api/admin" + clean;
    }
    return BASE_PATH + "/api/core" + clean;
  }

  function readCookie(name) {
    try {
      const target = encodeURIComponent(name) + "=";
      const parts = String(document.cookie || "").split(";");
      for (let i = 0; i < parts.length; i++) {
        const c = parts[i].trim();
        if (c.startsWith(target)) {
          return decodeURIComponent(c.slice(target.length));
        }
      }
    } catch {}
    return "";
  }

  function writeCookie(name, value, days) {
    try {
      const maxAge = Math.max(0, Math.floor((days || 365) * 86400));
      const sec = window.location.protocol === "https:" ? "; Secure" : "";
      document.cookie = `${encodeURIComponent(name)}=${encodeURIComponent(String(value || ""))}; Path=/; Max-Age=${maxAge}; SameSite=Lax${sec}`;
    } catch {}
  }

  const PRE_LOGIN_LANG_COOKIE = "umx_login_lang";
  const KNOWN_19_LOCALES = new Set([
    "en-US", "zh-CN", "zh-TW", "ru-RU", "fa-IR", "ar-SA", "tr-TR",
    "ja-JP", "ko-KR", "vi-VN", "th-TH", "id-ID", "ms-MY", "hi-IN",
    "es-419", "pt-BR", "de-DE", "fr-FR", "hbo",
  ]);

  function isCustomLocaleCode(raw) {
    const low = String(raw || "").trim().toLowerCase();
    return low === "custom" || low.startsWith("custom:");
  }

  function matchKnown19Locale(raw) {
    const low = String(raw || "").trim().toLowerCase().replace(/_/g, "-");
    if (!low || isCustomLocaleCode(low)) return "";
    if (low === "zh-tw" || low === "zh-hk" || low === "zh-mo" || low.startsWith("zh-hant")) return "zh-TW";
    if (low === "zh-cn" || low === "zh-sg" || low.startsWith("zh-hans") || low === "zh") return "zh-CN";
    if (low === "en" || low.startsWith("en-")) return "en-US";
    if (low === "ru" || low.startsWith("ru-")) return "ru-RU";
    if (low === "fa" || low.startsWith("fa-")) return "fa-IR";
    if (low === "ar" || low.startsWith("ar-")) return "ar-SA";
    if (low === "tr" || low.startsWith("tr-")) return "tr-TR";
    if (low === "ja" || low.startsWith("ja-")) return "ja-JP";
    if (low === "ko" || low.startsWith("ko-")) return "ko-KR";
    if (low === "vi" || low.startsWith("vi-")) return "vi-VN";
    if (low === "th" || low.startsWith("th-")) return "th-TH";
    if (low === "id" || low.startsWith("id-")) return "id-ID";
    if (low === "ms" || low.startsWith("ms-")) return "ms-MY";
    if (low === "hi" || low.startsWith("hi-")) return "hi-IN";
    if (low === "es" || low.startsWith("es-")) return "es-419";
    if (low === "pt" || low.startsWith("pt-")) return "pt-BR";
    if (low === "de" || low.startsWith("de-")) return "de-DE";
    if (low === "fr" || low.startsWith("fr-")) return "fr-FR";
    if (low === "hbo" || low === "he" || low.startsWith("he-")) return "hbo";
    return "";
  }

  function detectBrowserLocale(rawListOpt) {
    const rawList = Array.isArray(rawListOpt)
      ? rawListOpt
      : ((Array.isArray(navigator.languages) && navigator.languages.length > 0)
        ? navigator.languages
        : (navigator.language ? [navigator.language] : []));
    for (let i = 0; i < rawList.length; i++) {
      const matched = matchKnown19Locale(rawList[i]);
      if (matched && KNOWN_19_LOCALES.has(matched)) return matched;
    }
    return "en-US";
  }

  function mapToPreLoginLocale(raw) {
    if (isCustomLocaleCode(raw)) return "en-US";
    const matched = matchKnown19Locale(raw);
    if (!matched || !KNOWN_19_LOCALES.has(matched)) return "en-US";
    if (matched === "zh-CN") return "zh-CN";
    if (matched === "zh-TW") return "zh-TW";
    return "en-US";
  }

  function readPreLoginLangCookie() {
    const saved = String(readCookie(PRE_LOGIN_LANG_COOKIE) || "").trim();
    if (!saved || isCustomLocaleCode(saved)) return "";
    if (saved === "zh-CN") return "zh-CN";
    if (saved === "zh-TW") return "zh-TW";
    if (saved === "en-US") return "en-US";
    return "";
  }

  function resolvePreLoginLocale(rawListOpt) {
    const saved = readPreLoginLangCookie();
    if (saved) return saved;
    return mapToPreLoginLocale(detectBrowserLocale(rawListOpt));
  }

  function initialPreLoginLocale() {
    return resolvePreLoginLocale();
  }

  const UMX = (window.UMX = {
    basePath: BASE_PATH,
    PRE_LOGIN_LANG_COOKIE,
    resolveTabFromLocation,
    readCookie,
    writeCookie,
    detectBrowserLocale: detectBrowserLocale,
    mapToPreLoginLocale: mapToPreLoginLocale,
    resolvePreLoginLocale: resolvePreLoginLocale,
    _activeSSE: null,
    _browserLangChecked: false,
    _eggTapCount: 0,
    _eggTapTimer: null,
    _revealPublicIP: false,
    activeServer: localStorage.getItem("umx_active_server") || "local",
    theme: localStorage.getItem("umx_theme") || "system",
    activeTab: resolveTabFromLocation(),
    subTabs: {
      proxyTab: "nodes",
      proxyCatalog: "proxy_main",
      proxyMoreOpen: false,
      sites: "templates",
      siteCatalog: "ingress",
      supplementFilter: "all",
      composerEditionFilter: "all",
      ports: "matrix",
      settings: "panel",
    },
    servers: [],
    me: null,
    manifest: null,
    locale: initialPreLoginLocale(),
    dir: "ltr",
    i18nMessages: {},
    customMessages: {},
    langMeta: null,
    _pendingChallengeToken: "",

    maskIPAddress(raw) {
      const s = String(raw || "").trim();
      if (!s) return "\u2014";
      if (s.includes(":")) return "\u2022\u2022\u2022\u2022:\u2022\u2022\u2022\u2022:\u2022\u2022\u2022\u2022:\u2022\u2022\u2022\u2022";
      return "\u2022\u2022\u2022.\u2022\u2022\u2022.\u2022\u2022\u2022.\u2022\u2022\u2022";
    },

    togglePublicIPReveal() {
      UMX._revealPublicIP = !UMX._revealPublicIP;
      const valEl = document.getElementById("overview-public-ip-val");
      const btnEl = document.getElementById("overview-public-ip-btn");
      if (valEl) {
        const raw = valEl.getAttribute("data-raw-ip") || "";
        valEl.textContent = UMX._revealPublicIP ? (raw || "\u2014") : UMX.maskIPAddress(raw);
      }
      if (btnEl) {
        btnEl.textContent = UMX._revealPublicIP ? "Hide" : "Show";
      }
    },

    applyLocaleMeta(lang, dir, customMessages, opts) {
      const o = opts && typeof opts === "object" ? opts : {};
      const isPreLogin = !!o.isPreLogin;
      const code = String(lang || "en-US").trim() || "en-US";
      const low = code.toLowerCase();
      const norm = isPreLogin
        ? mapToPreLoginLocale(code)
        : (window.UMX_I18N ? window.UMX_I18N.normalizeLocale(code) : (low.startsWith("zh") ? "zh-TW" : "en-US"));
      const htmlLang = norm === "zh-TW" ? "zh-Hant" : (norm === "zh-CN" ? "zh-Hans" : (norm.startsWith("custom") ? "en-US" : norm));
      const effDir = isPreLogin
        ? "ltr"
        : (dir === "rtl" || (window.UMX_I18N && window.UMX_I18N.isRTL && window.UMX_I18N.isRTL(norm)) ? "rtl" : "ltr");
      UMX.locale = norm;
      UMX.dir = effDir;
      const isCustomLoc = !isPreLogin && (norm === "custom" || norm.startsWith("custom:"));
      if (!isCustomLoc) {
        UMX.customMessages = {};
      } else if (customMessages && typeof customMessages === "object") {
        UMX.customMessages = customMessages;
      }
      if (isPreLogin) {
        if (o.persistPreLoginCookie) {
          writeCookie(PRE_LOGIN_LANG_COOKIE, norm, 365);
        }
      } else {
        try {
          localStorage.setItem("umx_ui_lang", norm);
        } catch {}
        writeCookie("umx_ui_lang", norm, 365);
      }
      document.documentElement.setAttribute("lang", htmlLang);
      document.documentElement.setAttribute("dir", effDir);
      if (window.UMX_I18N) {
        UMX.i18nMessages = window.UMX_I18N.applyChrome(norm, UMX.customMessages);
      }
      const titleEl = document.getElementById("page-title");
      if (titleEl) {
        titleEl.textContent = UMX.t("page." + UMX.activeTab, PAGE_TITLES[UMX.activeTab] || UMX.activeTab);
      }
      const langBtn = document.getElementById("lang-toggle-btn");
      if (langBtn) {
        langBtn.textContent = "EN / 中";
      }
      if (window.UMXTheme && window.UMXTheme.updateCornerButtons) {
        window.UMXTheme.updateCornerButtons(norm);
      } else {
        const loginLangBtn = document.getElementById("login-lang-btn");
        if (loginLangBtn) loginLangBtn.textContent = "EN / 中 · Theme";
      }
      UMX.applyTheme(UMX.theme);
    },

    applyViewTranslations(root, explicitScope) {
      if (window.UMX_I18N && root) {
        window.UMX_I18N.translateNodeTree(root, UMX.locale, UMX.customMessages, explicitScope);
      }
    },

    async loadLocalePack() {
      try {
        const data = await UMX.api("GET", "/languages", undefined, { localOnly: true, ignoreAuthRedirect: true });
        if (data) {
          UMX.langMeta = data;
          if (data.repo_url) document.querySelectorAll(".sidebar-gh-link").forEach((el) => { el.href = data.repo_url; });
          const targetLang = data.ui_language || data.current || "en-US";
          if (window.UMX_I18N) {
            if (data.active_scopes && window.UMX_I18N.setActiveScopes) {
              window.UMX_I18N.setActiveScopes(data.active_scopes);
            }
            if (window.UMX_I18N.ensureLocale) {
              await window.UMX_I18N.ensureLocale(targetLang, data.custom_locale && data.custom_locale.fallback);
            }
            if (data.external_pack && typeof data.external_pack === "object") {
              window.UMX_I18N.setExternalPack(targetLang, data.external_pack);
            }
          }
          const lowTarget = String(targetLang || "").toLowerCase();
          const isCustomTarget = lowTarget === "custom" || lowTarget.startsWith("custom:");
          UMX.applyLocaleMeta(targetLang, data.dir, isCustomTarget ? (data.custom_messages || {}) : {});
        }
      } catch {}
    },

    async toggleLanguage() {
      return UMX.openLanguageSwitcherModal();
    },

    resolveBilingualSub(enText, defaultZhCN) {
      const active = UMX.locale || "en-US";
      const key = String(enText || "").trim();
      if (key && active && active !== "en-US" && window.UMX_I18N && typeof window.UMX_I18N.translateText === "function") {
        const translated = String(window.UMX_I18N.translateText(key) || "").trim();
        if (translated && translated !== key) {
          return translated;
        }
      }
      return String(defaultZhCN || "");
    },

    bilingualTitle(enText, defaultZhCN) {
      return { __bilingual: true, en: String(enText || ""), zhCN: String(defaultZhCN || "") };
    },

    bilingualHTML(enText, defaultZhCN, opts) {
      const o = opts && typeof opts === "object" ? opts : {};
      const enContent = o.enHTML ? String(o.enHTML) : UMX.esc(String(enText || ""));
      const subText = UMX.resolveBilingualSub(enText, defaultZhCN);
      const cls = ["bilingual-stack"];
      if (o.compact) cls.push("bilingual-compact");
      if (o.title) cls.push("bilingual-title");
      if (o.className) cls.push(o.className);
      const tag = o.tag === "div" ? "div" : "span";
      const subHTML = subText ? `<span class="bilingual-sub">${UMX.esc(subText)}</span>` : "";
      return `<${tag} class="${cls.join(" ")}" data-i18n-skip><span class="bilingual-en" dir="ltr">${enContent}</span>${subHTML}</${tag}>`;
    },

    async openLanguageSwitcherModal(initialTab) {
      const appVisible = !document.getElementById("app-shell").classList.contains("hidden");
      if (appVisible) {
        if (window.UMXTheme && window.UMXTheme.openHubModal) {
          return window.UMXTheme.openHubModal(initialTab || "lang");
        }
        if (window.UMXViewsOps && window.UMXViewsOps.openLanguageHubModal) {
          return window.UMXViewsOps.openLanguageHubModal();
        }
      }
      const cur = (UMX.locale === "zh-CN" || UMX.locale === "zh-TW") ? UMX.locale : "en-US";
      const curTheme = UMX.theme || "system";
      UMX.openModal(
        UMX.bilingualTitle("Language & Theme", "语言与外观"),
        UMX.bilingualTitle("Pre-login display settings", "登录页显示设置"),
        `<div class="stack-md">
          <div class="alert-box small">
            ${UMX.bilingualHTML(
              "Select your preferred sign-in language and monochrome theme.",
              "选择登录界面的显示语言与黑白外观。"
            )}
          </div>
          <div class="stack-xs">
            ${UMX.bilingualHTML("Language", "界面语言", { enHTML: '<strong class="small">Language</strong>' })}
            <div class="grid-3">
              <button type="button" class="btn ${cur === "en-US" ? "btn-primary" : ""}" onclick="UMX.applyPreLoginLocale('en-US')">English (en-US)</button>
              <button type="button" class="btn ${cur === "zh-CN" ? "btn-primary" : ""}" onclick="UMX.applyPreLoginLocale('zh-CN')">简体中文 (zh-CN)</button>
              <button type="button" class="btn ${cur === "zh-TW" ? "btn-primary" : ""}" onclick="UMX.applyPreLoginLocale('zh-TW')">繁體中文 (zh-TW)</button>
            </div>
          </div>
          <div class="stack-xs">
            ${UMX.bilingualHTML("Monochrome Theme", "黑白外观", { enHTML: '<strong class="small">Monochrome Theme</strong>' })}
            <div class="grid-3">
              <button type="button" class="btn btn-sm ${curTheme === "system" ? "btn-primary" : ""}" onclick="UMX.applyPreLoginTheme('system')">${UMX.bilingualHTML("System", "跟随系统", { compact: true })}</button>
              <button type="button" class="btn btn-sm ${curTheme === "dark" ? "btn-primary" : ""}" onclick="UMX.applyPreLoginTheme('dark')">${UMX.bilingualHTML("Dark", "黑色", { compact: true })}</button>
              <button type="button" class="btn btn-sm ${curTheme === "light" ? "btn-primary" : ""}" onclick="UMX.applyPreLoginTheme('light')">${UMX.bilingualHTML("Light", "白色", { compact: true })}</button>
            </div>
          </div>
        </div>`,
        `<button type="button" class="btn btn-sm" onclick="UMX.closeModal()">${UMX.bilingualHTML("Close", "关闭", { compact: true })}</button>`
      );
    },

    applyPreLoginTheme(mode) {
      const allowed = mode === "dark" || mode === "light" ? mode : "system";
      UMX.applyTheme(allowed);
      UMX.openLanguageSwitcherModal();
    },

    async applyPreLoginLocale(code) {
      const target = mapToPreLoginLocale(code);
      if (window.UMX_I18N && window.UMX_I18N.ensureLocale) {
        await window.UMX_I18N.ensureLocale(target);
      }
      UMX.applyLocaleMeta(target, "ltr", {}, { isPreLogin: true, persistPreLoginCookie: true });
      UMX.closeModal();
      UMX.toast(target === "zh-CN" ? "已切换登录页语言：简体中文" : (target === "zh-TW" ? "已切換登入頁語言：繁體中文" : "Login language switched: English (en-US)"));
    },

    restorePreLoginLocale() {
      const target = resolvePreLoginLocale();
      if (window.UMX_I18N && window.UMX_I18N.ensureLocale) {
        Promise.resolve(window.UMX_I18N.ensureLocale(target)).then(() => {
          const loginView = document.getElementById("login-view");
          if (loginView && !loginView.classList.contains("hidden")) {
            UMX.applyLocaleMeta(target, "ltr", {}, { isPreLogin: true, persistPreLoginCookie: false });
          }
        }).catch(() => {});
      }
      UMX.applyLocaleMeta(target, "ltr", {}, { isPreLogin: true, persistPreLoginCookie: false });
    },

    handleVersionEggTap() {
      if (UMX._eggTapTimer) clearTimeout(UMX._eggTapTimer);
      UMX._eggTapCount = (UMX._eggTapCount || 0) + 1;
      UMX._eggTapTimer = setTimeout(() => {
        UMX._eggTapCount = 0;
      }, 2600);
      const rem = 7 - UMX._eggTapCount;
      if (rem > 0 && rem <= 3) {
        UMX.toast(`${rem} more tap${rem === 1 ? "" : "s"} to enter Aether...`);
        return;
      }
      if (rem <= 0) {
        UMX._eggTapCount = 0;
        clearTimeout(UMX._eggTapTimer);
        const eggURL = (UMX.basePath || "") + "/Aether-Poem";
        const win = UMX.basePath ? window.open(eggURL, "_blank", "noopener") : null;
        if (!win && window.UMXViewsOps && window.UMXViewsOps.openAetherEasterEggModal) {
          window.UMXViewsOps.openAetherEasterEggModal();
        }
      }
    },

    maybePromptBrowserLanguage() {
      if (UMX._browserLangChecked) return;
      UMX._browserLangChecked = true;
      if (readCookie("umx_lang_prompt_dismissed") === "1" || localStorage.getItem("umx_lang_prompt_dismissed") === "1") {
        return;
      }
      const detected = detectBrowserLocale();
      const active = UMX.locale || "en-US";
      if (!detected || !KNOWN_19_LOCALES.has(detected) || isCustomLocaleCode(detected)) {
        return;
      }
      if (detected === active || active === "hbo" || isCustomLocaleCode(active)) {
        return;
      }
      const backdrop = document.getElementById("modal-backdrop");
      if (backdrop && !backdrop.classList.contains("hidden")) return;
      const slots = (UMX.langMeta && Array.isArray(UMX.langMeta.languages)) ? UMX.langMeta.languages : [];
      const match = slots.find((s) => s.code === detected);
      if (!match || (!match.supported && !match.installed && !match.builtin)) {
        return;
      }
      const targetName = String(match.name || detected).replace(/\s*\(External pack\)\s*$/i, "").trim();
      const subBody = UMX.resolveBilingualSub(
        "Your browser default language differs from the current panel language. Switch now?",
        "检测到您的浏览器默认语言与当前面板语言不一致，是否立即切换？"
      );
      UMX.openModal(
        UMX.bilingualTitle("Browser Language Detected", "检测到浏览器语言"),
        `${targetName} (${detected})`,
        `<div class="stack-sm" data-i18n-skip>
          <div class="small" dir="ltr">Your browser prefers <strong>${UMX.esc(targetName)}</strong> (<code class="ltr-tech">${UMX.esc(detected)}</code>), while the panel is currently set to <code class="ltr-tech">${UMX.esc(active)}</code>.</div>
          <div class="small muted">${UMX.esc(subBody)}</div>
        </div>`,
        `<button type="button" class="btn btn-sm" onclick="UMX.dismissBrowserLanguagePrompt(true)">${UMX.bilingualHTML("Don't Ask Again", "不再提示", { compact: true })}</button>
         <button type="button" class="btn btn-sm" onclick="UMX.dismissBrowserLanguagePrompt(false)">${UMX.bilingualHTML("Keep Current", "保持当前", { compact: true })}</button>
         <button type="button" class="btn btn-primary btn-sm" onclick="UMX.acceptBrowserLanguagePrompt(${UMX.jsArg(detected)})">${UMX.bilingualHTML("Switch Now", "立即切换", { compact: true })}</button>`
      );
    },

    dismissBrowserLanguagePrompt(remember) {
      if (remember) {
        try {
          localStorage.setItem("umx_lang_prompt_dismissed", "1");
        } catch {}
        writeCookie("umx_lang_prompt_dismissed", "1", 365);
      }
      UMX.closeModal();
    },

    async acceptBrowserLanguagePrompt(code) {
      const saveCode = code === "en-US" ? "en" : code;
      try {
        await UMX.api("PUT", "/panel-config", { ui_language: saveCode }, { localOnly: true });
        await UMX.loadLocalePack();
        UMX.closeModal();
        UMX.toast(UMX.t("toast.lang_switched", "Interface language updated"));
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.closeModal();
        UMX.toast("Switch failed: " + err.message);
      }
    },

    async reloadCustomLocale() {
      await UMX.loadLocalePack();
      UMX.toast(UMX.t("toast.locale_reloaded", "Custom locale status reloaded"));
      await UMX.renderActiveTab();
    },

    t(key, fallback) {
      if (UMX.i18nMessages && Object.prototype.hasOwnProperty.call(UMX.i18nMessages, key)) {
        return UMX.i18nMessages[key];
      }
      return fallback !== undefined ? fallback : key;
    },

    esc(v) {
      return String(v == null ? "" : v)
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;")
        .replace(/'/g, "&#39;");
    },

    jsArg(v) {
      return UMX.esc(JSON.stringify(v == null ? "" : String(v)));
    },

    safeExternalURL(raw) {
      const s = String(raw == null ? "" : raw).trim();
      if (!/^https?:\/\//i.test(s)) return "";
      try {
        const u = new URL(s);
        if (u.protocol !== "http:" && u.protocol !== "https:") return "";
        return u.href;
      } catch {
        return "";
      }
    },

    fmtBytes(n) {
      const v = Number(n || 0);
      if (!isFinite(v) || v <= 0) return "0 B";
      const units = ["B", "KB", "MB", "GB", "TB"];
      let idx = 0;
      let cur = v;
      while (cur >= 1024 && idx < units.length - 1) {
        cur /= 1024;
        idx++;
      }
      return (cur >= 100 || idx === 0 ? cur.toFixed(0) : cur.toFixed(2)) + " " + units[idx];
    },

    fmtTime(iso) {
      if (!iso || String(iso).startsWith("0001-")) return "\u2014";
      try {
        return new Date(iso).toLocaleString(UMX.locale || "en-US", { hour12: false });
      } catch {
        return String(iso);
      }
    },

    toast(msg) {
      const stack = document.getElementById("toast-stack");
      if (!stack) return;
      const el = document.createElement("div");
      el.className = "toast";
      const displayMsg = window.UMX_I18N && window.UMX_I18N.translateText
        ? window.UMX_I18N.translateText(String(msg == null ? "" : msg), UMX.locale, UMX.customMessages)
        : String(msg == null ? "" : msg);
      el.textContent = displayMsg;
      stack.appendChild(el);
      setTimeout(() => {
        el.remove();
      }, 3600);
    },

    async copyText(text) {
      try {
        await navigator.clipboard.writeText(text);
        UMX.toast(UMX.t("toast.copied", "Copied to clipboard"));
      } catch {
        const ta = document.createElement("textarea");
        ta.value = text;
        document.body.appendChild(ta);
        ta.select();
        document.execCommand("copy");
        ta.remove();
        UMX.toast(UMX.t("toast.copied", "Copied to clipboard"));
      }
    },

    applyTheme(mode) {
      UMX.theme = mode || "system";
      localStorage.setItem("umx_theme", UMX.theme);
      const root = document.documentElement;
      if (UMX.theme === "dark") root.setAttribute("data-theme", "dark");
      else if (UMX.theme === "light") root.setAttribute("data-theme", "light");
      else root.removeAttribute("data-theme");
      const labels = {
        system: UMX.t("theme.system", "Theme: System"),
        dark: UMX.t("theme.dark", "Theme: Dark"),
        light: UMX.t("theme.light", "Theme: Light"),
      };
      const btn = document.getElementById("theme-toggle-btn");
      if (btn) btn.textContent = labels[UMX.theme] || UMX.t("theme.system", "Theme: System");
      const cfgSel = document.getElementById("cfg-theme");
      if (cfgSel && cfgSel.value !== UMX.theme) cfgSel.value = UMX.theme;
      const lmSel = document.getElementById("lm-theme");
      if (lmSel && lmSel.value !== UMX.theme) lmSel.value = UMX.theme;
    },

    setTheme(mode) {
      const allowed = mode === "dark" || mode === "light" ? mode : "system";
      UMX.applyTheme(allowed);
      UMX.toast(UMX.t("theme." + allowed, "Theme updated"));
    },

    cycleTheme() {
      const order = ["system", "dark", "light"];
      const next = order[(order.indexOf(UMX.theme) + 1) % order.length];
      UMX.applyTheme(next);
    },

    async api(method, path, body, opts) {
      opts = opts || {};
      const headers = {};
      if (!opts.localOnly && UMX.activeServer && UMX.activeServer !== "local") {
        headers["X-Umbramux-Server"] = UMX.activeServer;
      }
      if (body !== undefined) {
        headers["Content-Type"] = "application/json";
      }
      const res = await fetch(mapDomainAPIPath(path), {
        method,
        headers,
        credentials: "same-origin",
        body: body !== undefined ? JSON.stringify(body) : undefined,
      });
      const text = await res.text();
      let data = null;
      try {
        data = text ? JSON.parse(text) : {};
      } catch {
        data = { raw: text };
      }
      if (res.status === 401 && !opts.ignoreAuthRedirect) {
        UMX.showLogin("Session expired or invalid. Please sign in again.");
        throw new Error("unauthorized");
      }
      if (!res.ok) {
        const errMsg = (data && (data.error || data.message)) || ("HTTP " + res.status);
        const err = new Error(errMsg);
        err.status = res.status;
        err.code = (data && data.error_code) || "";
        err.payload = data;
        throw err;
      }
      return data;
    },

    openModal(title, subtitle, bodyHTML, footHTML, wide, locked) {
      UMX.closeSSE();
      UMX._modalLocked = !!locked;
      const backdrop = document.getElementById("modal-backdrop");
      const panel = document.getElementById("modal-panel");
      panel.classList.toggle("wide", !!wide);
      const titleEl = document.getElementById("modal-title");
      const subEl = document.getElementById("modal-subtitle");
      if (title && typeof title === "object" && title.__bilingual) {
        titleEl.innerHTML = UMX.bilingualHTML(title.en, title.zhCN, { title: true });
      } else {
        titleEl.textContent = title || "";
      }
      if (subtitle && typeof subtitle === "object" && subtitle.__bilingual) {
        subEl.innerHTML = UMX.bilingualHTML(subtitle.en, subtitle.zhCN);
      } else {
        subEl.textContent = subtitle || "";
      }
      document.getElementById("modal-body").innerHTML = bodyHTML || "";
      const foot = document.getElementById("modal-foot");
      if (footHTML) {
        foot.innerHTML = footHTML;
        foot.classList.remove("hidden");
      } else {
        foot.innerHTML = "";
        foot.classList.add("hidden");
      }
      UMX.applyViewTranslations(panel);
      backdrop.classList.remove("hidden");
    },

    closeModal() {
      UMX.closeSSE();
      UMX._modalLocked = false;
      document.getElementById("modal-backdrop").classList.add("hidden");
      document.getElementById("modal-body").innerHTML = "";
    },

    closeSSE() {
      if (UMX._activeSSE) {
        try { UMX._activeSSE.close(); } catch {}
        UMX._activeSSE = null;
      }
    },

    isBuiltinProxy(inst) {
      if (!inst) return false;
      if (inst.source_type === "custom_image" || inst.source_type === "custom_compose" || inst.category === "custom" || inst.ui_schema === "docker_raw") {
        return false;
      }
      return inst.category === "proxy" || inst.category === "legacy";
    },

    isExternalDocker(inst) {
      if (!inst) return false;
      return inst.source_type === "custom_image" || inst.source_type === "custom_compose" || inst.category === "custom" || inst.ui_schema === "docker_raw";
    },

    resetLogin2FA() {
      UMX._pendingChallengeToken = "";
      const passFields = document.getElementById("login-password-fields");
      const totpFields = document.getElementById("login-2fa-fields");
      const userEl = document.getElementById("login-user");
      const passEl = document.getElementById("login-pass");
      const totpEl = document.getElementById("login-totp-code");
      const btnEl = document.getElementById("login-submit-btn");
      const toggleEl = document.getElementById("login-pass-toggle");
      if (passFields) passFields.classList.remove("hidden");
      if (totpFields) totpFields.classList.add("hidden");
      if (userEl) userEl.required = true;
      if (passEl) {
        passEl.required = true;
        passEl.type = "password";
      }
      if (toggleEl) toggleEl.textContent = UMX.t("login.show", "Show");
      if (totpEl) {
        totpEl.required = false;
        totpEl.value = "";
      }
      if (btnEl) btnEl.textContent = UMX.t("login.submit", "Sign In");
    },

    enterLogin2FA(challengeToken) {
      UMX._pendingChallengeToken = challengeToken || "";
      const passFields = document.getElementById("login-password-fields");
      const totpFields = document.getElementById("login-2fa-fields");
      const userEl = document.getElementById("login-user");
      const passEl = document.getElementById("login-pass");
      const totpEl = document.getElementById("login-totp-code");
      const btnEl = document.getElementById("login-submit-btn");
      const errBox = document.getElementById("login-error");
      if (passFields) passFields.classList.add("hidden");
      if (totpFields) totpFields.classList.remove("hidden");
      if (userEl) userEl.required = false;
      if (passEl) passEl.required = false;
      if (totpEl) {
        totpEl.required = true;
        totpEl.value = "";
      }
      if (btnEl) btnEl.textContent = UMX.t("login.verify_submit", "Verify & Sign In");
      if (errBox) errBox.classList.add("hidden");
      if (totpEl) setTimeout(() => totpEl.focus(), 30);
    },

    localizeLoginError(rawMsg, status, retryAfter, attemptsRemaining, errorCode) {
      const zhTW = UMX.locale === "zh-TW";
      const zhCN = UMX.locale === "zh-CN";
      const code = String(errorCode || "").toUpperCase();
      const low = String(rawMsg || "").toLowerCase();
      if (code === "LOGIN_RATE_LIMITED" || status === 429 || low.includes("too many failed") || low.includes("temporarily locked")) {
        if (zhTW) {
          const waitHint = retryAfter ? `請於 ${retryAfter} 秒後再試，` : "";
          return `登入失敗次數過多，已暫時鎖定（${waitHint}或於 SSH 執行 "umbramux sys setting unlock-login" 解鎖）。`;
        }
        if (zhCN) {
          const waitHint = retryAfter ? `请于 ${retryAfter} 秒后再试，` : "";
          return `登录失败次数过多，已暂时锁定（${waitHint}或在 SSH 执行 "umbramux sys setting unlock-login" 解锁）。`;
        }
        const waitHint = retryAfter ? `Retry in ${retryAfter}s, ` : "";
        return `Too many failed sign-in attempts. Temporarily locked (${waitHint}or run "umbramux sys setting unlock-login" via SSH).\n登录失败次数过多已暂时锁定，请稍后再试或在 SSH 执行 "umbramux sys setting unlock-login" 解锁。`;
      }
      if (code === "API_KEY_WEB_LOGIN_DISABLED" || low.includes("api key login disabled")) {
        if (zhTW) return "Web 介面僅限使用管理員帳號密碼登入，請勿貼入 48 碼 Root API Key。";
        if (zhCN) return "Web 界面仅限使用管理员账号密码登录，请勿粘贴 48 位 Root API Key。";
        return "Web login accepts administrator username and password only. Do not paste the 48-char Root API Key.\nWeb 登录仅支持管理员账号密码，请勿粘贴 48 位 Root API Key。";
      }
      if (code === "TOTP_CHALLENGE_EXPIRED" || low.includes("2fa challenge expired") || low.includes("challenge expired")) {
        if (zhTW) return "2FA 驗證已逾時，請重新輸入帳號與密碼。";
        if (zhCN) return "2FA 验证已超时，请重新输入账号与密码。";
        return "2FA verification step expired. Please enter your username and password again.";
      }
      if (code === "TOTP_CODE_INVALID" || low.includes("invalid 2fa code")) {
        const rem = typeof attemptsRemaining === "number"
          ? (zhTW ? `（剩餘 ${attemptsRemaining} 次機會）` : (zhCN ? `（剩余 ${attemptsRemaining} 次机会）` : ` (${attemptsRemaining} attempts remaining)`))
          : "";
        return (zhTW ? "2FA 驗證碼或復原碼不正確" : (zhCN ? "2FA 验证码或恢复码不正确" : "Invalid 2FA or recovery code")) + rem;
      }
      if (code === "INVALID_CREDENTIALS" || low.includes("invalid username or password")) {
        const rem = typeof attemptsRemaining === "number"
          ? (zhTW ? `（剩餘 ${attemptsRemaining} 次機會）` : (zhCN ? `（剩余 ${attemptsRemaining} 次机会）` : ` (${attemptsRemaining} attempts remaining)`))
          : "";
        return (zhTW ? "帳號或密碼不正確" : (zhCN ? "账号或密码不正确" : "Invalid username or password")) + rem;
      }
      const rem = status === 401 && typeof attemptsRemaining === "number"
        ? (zhTW ? `（剩餘 ${attemptsRemaining} 次機會）` : (zhCN ? `（剩余 ${attemptsRemaining} 次机会）` : ` (${attemptsRemaining} attempts remaining)`))
        : "";
      return (rawMsg || (zh ? `驗證失敗 (HTTP ${status})` : `Authentication failed (HTTP ${status})`)) + rem;
    },

    showLogin(errMsg, keep2FA) {
      if (!document.getElementById("app-shell") || !document.getElementById("login-view")) {
        UMX.toast(errMsg || "Session expired. Please sign in from the main Umbramux panel first.");
        return;
      }
      UMX.closeModal();
      if (!keep2FA) {
        UMX.resetLogin2FA();
      }
      try {
        if (UMX.activeTab && UMX.activeTab !== "overview" && !sessionStorage.getItem("umx_return_tab")) {
          sessionStorage.setItem("umx_return_tab", UMX.activeTab);
        }
      } catch {}
      document.getElementById("app-shell").classList.add("hidden");
      document.getElementById("login-view").classList.remove("hidden");
      UMX.restorePreLoginLocale();
      if (window.UMXTheme && window.UMXTheme.deactivateForLogin) {
        window.UMXTheme.deactivateForLogin();
      }
      if (BASE_PATH && window.history && window.history.replaceState) {
        window.history.replaceState(null, "", BASE_PATH + "/login");
      }
      const box = document.getElementById("login-error");
      if (errMsg) {
        box.textContent = errMsg;
        box.classList.remove("hidden");
      } else {
        box.classList.add("hidden");
      }
    },

    async showApp() {
      document.getElementById("login-view").classList.add("hidden");
      document.getElementById("app-shell").classList.remove("hidden");
      try {
        const savedTab = sessionStorage.getItem("umx_return_tab");
        if (savedTab && TAB_TO_ROUTE[savedTab]) {
          UMX.activeTab = savedTab;
        }
        sessionStorage.removeItem("umx_return_tab");
      } catch {}
      await UMX.loadLocalePack();
      if (window.UMXTheme && window.UMXTheme.loadFromServer) {
        await window.UMXTheme.loadFromServer();
      }
      await UMX.loadServers();
      await UMX.switchTab(UMX.activeTab || "overview", true);
      UMX.maybePromptBrowserLanguage();
    },

    async loadServers() {
      try {
        const list = await UMX.api("GET", "/servers", undefined, { localOnly: true });
        UMX.servers = Array.isArray(list) ? list : [];
      } catch {
        UMX.servers = [{ id: "local", name: "Local VPS", is_local: true, healthy: true }];
      }
      if (!UMX.servers.some((s) => s.id === UMX.activeServer)) {
        UMX.activeServer = "local";
        localStorage.setItem("umx_active_server", "local");
      }
      const sel = document.getElementById("vps-select");
      if (sel) {
        sel.innerHTML = UMX.servers
          .map((s) => {
            const tag = s.is_local ? "local" : (s.region || "remote");
            const lat = !s.is_local && s.latency_ms ? ` \u00b7 ${s.latency_ms}ms` : "";
            return `<option value="${UMX.esc(s.id)}" ${s.id === UMX.activeServer ? "selected" : ""}>${UMX.esc(s.name)} (${UMX.esc(tag)}${UMX.esc(lat)})</option>`;
          })
          .join("");
      }
      const localSrv = UMX.servers.find((s) => s.is_local || s.id === "local") || UMX.servers[0];
      const cur = UMX.servers.find((s) => s.id === UMX.activeServer) || localSrv;
      const dot = document.getElementById("vps-status-dot");
      if (dot) dot.classList.toggle("offline", cur && cur.healthy === false);
      const sb = document.getElementById("sidebar-active-vps");
      if (sb) {
        const localName = localSrv ? localSrv.name : "local";
        if (cur && !cur.is_local && cur.id !== "local" && localSrv && cur.id !== localSrv.id) {
          sb.textContent = `${localName} > ${cur.name}`;
        } else {
          sb.textContent = cur ? cur.name : "local";
        }
        sb.title = sb.textContent;
      }
    },

    async switchTab(tab, skipPush) {
      if (tab === "ports" && !skipPush && window.UMXViewsOps) {
        window.UMXViewsOps._selectedPort = null;
      }
      UMX.activeTab = tab;
      document.querySelectorAll("#main-nav .nav-item").forEach((el) => {
        el.classList.toggle("active", el.dataset.tab === tab);
      });
      document.getElementById("page-title").textContent = UMX.t("page." + tab, PAGE_TITLES[tab] || tab);
      document.getElementById("sidebar").classList.remove("open");
      if (BASE_PATH && window.history) {
        const targetURL = BASE_PATH + (TAB_TO_ROUTE[tab] || "/dashboard");
        if (window.location.pathname !== targetURL) {
          if (skipPush) window.history.replaceState({ tab }, "", targetURL);
          else window.history.pushState({ tab }, "", targetURL);
        }
      }
      await UMX.renderActiveTab();
    },

    async renderActiveTab() {
      const root = document.getElementById("view-root");
      const scopeMap = {
        overview: "tab_overview",
        proxy: "tab_proxy",
        templates: "tab_proxy",
        sites: "tab_apps",
        ports: "tab_ports",
        docker: "tab_docker",
        settings: "tab_settings",
      };
      const activeScope = scopeMap[UMX.activeTab] || "tab_overview";
      root.setAttribute("data-i18n-scope", activeScope);
      root.innerHTML = `<div class="card"><span class="muted">Loading (${UMX.esc(UMX.activeServer)})...</span></div>`;
      try {
        switch (UMX.activeTab) {
          case "overview":
            await window.UMXViewsCore.renderOverview(root);
            break;
          case "proxy":
          case "templates":
            await window.UMXViewsCore.renderProxyAndBuiltin(root);
            break;
          case "sites":
            await window.UMXViewsCore.renderWebRuntimeCenter(root);
            break;
          case "ports":
            await window.UMXViewsOps.renderPortManager(root);
            break;
          case "docker":
            await window.UMXViewsOps.renderDockerManager(root);
            break;
          case "settings":
            await window.UMXViewsOps.renderSettingsAndDiag(root);
            break;
        }
        UMX.applyViewTranslations(root, activeScope);
      } catch (err) {
        if (err.message === "unauthorized") return;
        root.innerHTML = `
          <div class="card-dashed stack-sm">
            <div class="card-title">Unable to reach target server (${UMX.esc(UMX.activeServer)})</div>
            <div class="mono muted">${UMX.esc(err.message)}</div>
            <div class="row">
              <button class="btn btn-primary btn-sm" onclick="UMX.renderActiveTab()">Retry</button>
              ${UMX.activeServer !== "local" ? `<button class="btn btn-sm" onclick="UMX.openVPSManager()">Update Remote Token</button><button class="btn btn-sm" onclick="UMX.switchServer('local')">Switch to Local VPS</button>` : ""}
            </div>
          </div>`;
        UMX.applyViewTranslations(root);
      }
    },

    async switchServer(id) {
      UMX.activeServer = id || "local";
      localStorage.setItem("umx_active_server", UMX.activeServer);
      await UMX.loadServers();
      UMX.toast("Switched active server to: " + UMX.activeServer);
      await UMX.renderActiveTab();
    },

    async runInstanceAction(id, action) {
      try {
        if (action === "delete") {
          if (!confirm(`Delete instance "${id}" and clean up its linked nodes, identities, and port rules?`)) return;
          const purge = confirm("Also delete its config directory on disk?\nClick OK to purge files, or Cancel to stop and remove the container only.");
          await UMX.api("DELETE", `/instances/${encodeURIComponent(id)}?purge=${purge}`);
          UMX.toast("Removed instance: " + id);
        } else if (action === "validate") {
          const res = await UMX.api("POST", `/instances/${encodeURIComponent(id)}/validate`);
          UMX.openModal(
            `Syntax Check: ${id}`,
            res.valid ? "Passed (VALID)" : "Failed (INVALID)",
            `<div class="stack-sm">
              <div class="mono small muted">${UMX.esc(res.command)}</div>
              <pre class="code-box">${UMX.esc(res.output || "(no output)")}</pre>
            </div>`
          );
          return;
        } else {
          await UMX.api("POST", `/instances/${encodeURIComponent(id)}/${action}`);
          UMX.toast(`Instance ${id}: ${action} complete`);
        }
        await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Action failed: " + err.message);
      }
    },

  });
})();
