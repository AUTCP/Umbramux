(function () {
  "use strict";

  const SPECTRUM_PALETTES = {
    red: {
      dot: "#ef4444",
      dark: { bg: "#140709", surface: "#1e0c10", surface2: "#2a1218", fg: "#fff1f2", muted: "#d49aa2", border: "#4c1d24", strong: "#f87171", invBg: "#ef4444", invFg: "#ffffff" },
      light: { bg: "#fff5f5", surface: "#ffffff", surface2: "#ffe4e6", fg: "#2a0a0e", muted: "#88434c", border: "#fecdd3", strong: "#dc2626", invBg: "#dc2626", invFg: "#ffffff" },
    },
    orange: {
      dot: "#f97316",
      dark: { bg: "#140c06", surface: "#21140a", surface2: "#2e1c0e", fg: "#fff7ed", muted: "#d6a985", border: "#4d2c12", strong: "#fb923c", invBg: "#f97316", invFg: "#140a02" },
      light: { bg: "#fff7ed", surface: "#ffffff", surface2: "#ffedd5", fg: "#291405", muted: "#8c5426", border: "#fed7aa", strong: "#ea580c", invBg: "#ea580c", invFg: "#ffffff" },
    },
    yellow: {
      dot: "#eab308",
      dark: { bg: "#131005", surface: "#1f1a09", surface2: "#2b240d", fg: "#fefce8", muted: "#cfc284", border: "#4a3e14", strong: "#facc15", invBg: "#eab308", invFg: "#141002" },
      light: { bg: "#fefce8", surface: "#ffffff", surface2: "#fef9c3", fg: "#261f04", muted: "#7c6b1c", border: "#fde047", strong: "#ca8a04", invBg: "#ca8a04", invFg: "#ffffff" },
    },
    green: {
      dot: "#22c55e",
      dark: { bg: "#05120b", surface: "#0a1f14", surface2: "#102c1d", fg: "#ecfdf5", muted: "#8fc4a5", border: "#18472e", strong: "#4ade80", invBg: "#22c55e", invFg: "#031208" },
      light: { bg: "#f0fdf4", surface: "#ffffff", surface2: "#dcfce7", fg: "#052411", muted: "#2f7449", border: "#bbf7d0", strong: "#16a34a", invBg: "#16a34a", invFg: "#ffffff" },
    },
    cyan: {
      dot: "#06b6d4",
      dark: { bg: "#041115", surface: "#091d24", surface2: "#0f2a33", fg: "#ecfeff", muted: "#86beca", border: "#154654", strong: "#22d3ee", invBg: "#06b6d4", invFg: "#031318" },
      light: { bg: "#ecfeff", surface: "#ffffff", surface2: "#cffafe", fg: "#07262e", muted: "#276c7c", border: "#a5f3fc", strong: "#0891b2", invBg: "#0891b2", invFg: "#ffffff" },
    },
    blue: {
      dot: "#3b82f6",
      dark: { bg: "#060d1c", surface: "#0c1830", surface2: "#132445", fg: "#eff6ff", muted: "#93b3dc", border: "#1e3a6d", strong: "#60a5fa", invBg: "#3b82f6", invFg: "#ffffff" },
      light: { bg: "#eff6ff", surface: "#ffffff", surface2: "#dbeafe", fg: "#0a1d3b", muted: "#365b91", border: "#bfdbfe", strong: "#2563eb", invBg: "#2563eb", invFg: "#ffffff" },
    },
    purple: {
      dot: "#a855f7",
      dark: { bg: "#10081a", surface: "#1a0e2b", surface2: "#26153d", fg: "#faf5ff", muted: "#bda0db", border: "#3d2163", strong: "#c084fc", invBg: "#a855f7", invFg: "#ffffff" },
      light: { bg: "#faf5ff", surface: "#ffffff", surface2: "#f3e8ff", fg: "#230b38", muted: "#6f3c99", border: "#e9d5ff", strong: "#9333ea", invBg: "#9333ea", invFg: "#ffffff" },
    },
  };

  const THEME_BTN_LABELS = {
    "en-US": "Theme", "zh-TW": "外觀", "zh-CN": "外观", "ja-JP": "外観", "ko-KR": "테마",
    "ru-RU": "Тема", "fa-IR": "پوسته", "ar-SA": "المظهر", "tr-TR": "Tema", "vi-VN": "Giao diện",
    "th-TH": "ธีม", "id-ID": "Tema", "ms-MY": "Tema", "hi-IN": "थीम", "es-419": "Tema",
    "pt-BR": "Tema", "de-DE": "Design", "fr-FR": "Thème", hbo: "מראה",
  };

  const DYNAMIC_VARS = [
    "--bg", "--surface", "--surface-2", "--fg", "--fg-muted",
    "--border", "--border-strong", "--inv-bg", "--inv-fg", "--code-bg",
    "--umx-custom-bg", "--umx-card-gray", "--umx-card-blur",
    "--umx-modal-bg", "--umx-aether-grid-alpha",
  ];

  function defaultConfig() {
    return {
      preset: "system", aether_gpu: "low", aether_opacity: 100,
      spectrum_hue: "blue", spectrum_tone: "dark", color_temp: 0,
      custom_mode: "gradient", custom_color_a: "#0b1120", custom_color_b: "#1e293b", gradient_angle: 90,
      accent_color: "#38bdf8", overlay_color: "#0c0e14", card_grayscale: 0, card_opacity: 88, card_blur: 14,
      text_contrast: "auto", wallpaper_blur: 4, wallpaper_dim: 45,
      has_wallpaper: false, wallpaper_mime: "", wallpaper_updated_at: "",
    };
  }

  function clampNum(val, lo, hi, fb) {
    if (val === null || val === undefined || val === "") return fb;
    const n = Number(val);
    return Number.isNaN(n) ? fb : Math.max(lo, Math.min(hi, n));
  }

  function hexToRGB(hex, fb) {
    const m = /^#([0-9a-f]{6})$/i.exec(String(hex || "").trim());
    if (!m) return fb || "12, 14, 20";
    const n = parseInt(m[1], 16);
    return `${(n >> 16) & 255}, ${(n >> 8) & 255}, ${n & 255}`;
  }

  function hexLuminance(hex) {
    const m = /^#([0-9a-f]{6})$/i.exec(String(hex || "").trim());
    if (!m) return 0.1;
    const n = parseInt(m[1], 16);
    return 0.2126 * (((n >> 16) & 255) / 255) + 0.7152 * (((n >> 8) & 255) / 255) + 0.0722 * ((n & 255) / 255);
  }

  function isSafeUIMode() {
    try {
      return new URLSearchParams(window.location.search).get("safe_ui") === "1";
    } catch {
      return false;
    }
  }

  function ensureLayers() {
    const ids = ["umx-bg-wallpaper", "umx-bg-dim", "umx-aether-canvas", "umx-temp-overlay"];
    const out = {};
    for (let i = 0; i < ids.length; i++) {
      let el = document.getElementById(ids[i]);
      if (!el) {
        el = document.createElement(ids[i] === "umx-aether-canvas" ? "canvas" : "div");
        el.id = ids[i];
        document.body.prepend(el);
      }
      out[ids[i]] = el;
    }
    return out;
  }

  let aetherState = null;

  function stopAetherCanvas() {
    if (aetherState) {
      if (aetherState.rafId) cancelAnimationFrame(aetherState.rafId);
      if (aetherState.resizeTimer) clearTimeout(aetherState.resizeTimer);
      if (aetherState.onMove) window.removeEventListener("mousemove", aetherState.onMove);
      if (aetherState.onTouchMove) window.removeEventListener("touchmove", aetherState.onTouchMove);
      if (aetherState.onClick) window.removeEventListener("click", aetherState.onClick);
      if (aetherState.onResize) window.removeEventListener("resize", aetherState.onResize);
      if (aetherState.onVis) document.removeEventListener("visibilitychange", aetherState.onVis);
      aetherState = null;
    }
    const cv = document.getElementById("umx-aether-canvas");
    if (cv) {
      cv.style.display = "none";
      const ctx = cv.getContext("2d");
      if (ctx) ctx.clearRect(0, 0, cv.width, cv.height);
    }
  }

  function startAetherCanvas() {
    if (window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      stopAetherCanvas();
      return;
    }
    if (aetherState) return;
    const layers = ensureLayers();
    const cv = layers["umx-aether-canvas"];
    const ctx = cv.getContext("2d");
    if (!ctx) return;
    cv.style.display = "block";

    const HALF_PI = Math.PI * 0.5;
    const TWO_PI = Math.PI * 2;
    const state = {
      width: 0, height: 0, dpr: 1, spacing: 38, cols: 0, rows: 0,
      disp: new Float32Array(0), energy: new Float32Array(0),
      waveSum: new Float32Array(0), sources: new Uint8Array(0),
      ripples: [], lastPointer: { x: null, y: null, time: 0 },
      lastRippleSpawn: 0, rafId: 0, resizeTimer: 0,
    };

    const resizeCanvas = () => {
      state.width = window.innerWidth;
      state.height = window.innerHeight;
      state.dpr = Math.min(window.devicePixelRatio || 1, 2);
      cv.width = Math.floor(state.width * state.dpr);
      cv.height = Math.floor(state.height * state.dpr);
      cv.style.width = state.width + "px";
      cv.style.height = state.height + "px";
      ctx.setTransform(state.dpr, 0, 0, state.dpr, 0, 0);
      state.spacing = state.width < 640 ? 44 : 38;
      state.cols = Math.ceil(state.width / state.spacing) + 1;
      state.rows = Math.ceil(state.height / state.spacing) + 1;
      const total = state.cols * state.rows;
      if (state.disp.length !== total) {
        state.disp = new Float32Array(total);
        state.energy = new Float32Array(total);
        state.waveSum = new Float32Array(total);
        state.sources = new Uint8Array(total);
      }
    };

    const ensureAnimating = () => {
      if (!state.rafId && !document.hidden && state.ripples.length > 0) state.rafId = requestAnimationFrame(animate);
    };

    const spawnRipple = (x, y, options) => {
      const opts = options || {};
      state.ripples.push({
        x, y, radius: opts.initialRadius || 4,
        maxRadius: opts.maxRadius || Math.min(state.width, state.height) * 0.42 + 120,
        speed: opts.speed || 3.4, amplitude: opts.amplitude || 1.0,
        wavelength: opts.wavelength || 34, life: 1.0,
        decay: opts.decay || 0.011, chromaticShift: opts.chromaticShift || 3.2,
      });
      if (state.ripples.length > 26) state.ripples.shift();
      ensureAnimating();
    };

    const computeGridField = () => {
      const { cols, rows, spacing, disp, energy, waveSum, sources, ripples } = state;
      const rLen = ripples.length;
      disp.fill(0); energy.fill(0); waveSum.fill(0); sources.fill(0);

      for (let i = 0; i < rLen; i++) {
        const rp = ripples[i];
        const bandwidth = rp.wavelength * 1.35;
        const minR = Math.max(0, rp.radius - bandwidth);
        const maxR = rp.radius + bandwidth;
        const minRow = Math.max(0, Math.floor((rp.y - maxR) / spacing));
        const maxRow = Math.min(rows - 1, Math.ceil((rp.y + maxR) / spacing));
        const minCol = Math.max(0, Math.floor((rp.x - maxR) / spacing));
        const maxCol = Math.min(cols - 1, Math.ceil((rp.x + maxR) / spacing));
        const ampLife = rp.life * rp.amplitude;
        const invBW = HALF_PI / bandwidth;

        for (let r = minRow; r <= maxRow; r++) {
          const dy = r * spacing - rp.y;
          const dy2 = dy * dy;
          const rowOff = r * cols;
          for (let c = minCol; c <= maxCol; c++) {
            const dx = c * spacing - rp.x;
            const dist2 = dx * dx + dy2;
            if (dist2 > maxR * maxR || dist2 < minR * minR) continue;
            const dist = Math.sqrt(dist2);
            const delta = dist - rp.radius;
            const band = delta < 0 ? -delta : delta;
            if (band < bandwidth) {
              const idx = rowOff + c;
              const envelope = Math.cos(band * invBW) * ampLife;
              const phaseVal = Math.sin(delta * 0.19);
              const pe = phaseVal * envelope;
              disp[idx] += pe * 9.5;
              energy[idx] += envelope;
              waveSum[idx] += pe;
              sources[idx]++;
            }
          }
        }
      }
    };

    const drawDistortedGrid = () => {
      computeGridField();
      const { cols, rows, spacing, disp, energy, waveSum, sources } = state;

      ctx.save();
      ctx.lineWidth = 0.75;

      for (let r = 0; r < rows; r++) {
        const by = r * spacing;
        const rowOff = r * cols;
        for (let c = 0; c < cols; c++) {
          const idx = rowOff + c;
          const en = energy[idx];
          if (en < 0.08) continue;

          const bx = c * spacing;
          const off = disp[idx] * 0.65;
          const x1 = bx + off;
          const y1 = by + off;
          const alpha = Math.min(0.32, en * 0.24);

          if (c + 1 < cols) {
            const rOff = disp[idx + 1] * 0.65;
            ctx.strokeStyle = "rgba(125,211,252," + alpha.toFixed(3) + ")";
            ctx.beginPath();
            ctx.moveTo(x1, y1);
            ctx.lineTo(bx + spacing + rOff, by + rOff);
            ctx.stroke();
          }

          if (r + 1 < rows) {
            const dOff = disp[idx + cols] * 0.65;
            ctx.strokeStyle = "rgba(167,139,250," + (alpha * 0.88).toFixed(3) + ")";
            ctx.beginPath();
            ctx.moveTo(x1, y1);
            ctx.lineTo(bx + dOff, by + spacing + dOff);
            ctx.stroke();
          }

          if (sources[idx] >= 2) {
            const interference = Math.abs(waveSum[idx]);
            if (interference > 0.85) {
              const glowAlpha = Math.min(0.72, (interference - 0.7) * 0.42);
              ctx.save();
              ctx.globalCompositeOperation = "lighter";
              ctx.fillStyle = "rgba(147,233,255," + glowAlpha.toFixed(3) + ")";
              ctx.beginPath();
              ctx.arc(x1, y1, Math.min(3.4, 1.2 + interference * 0.9), 0, TWO_PI);
              ctx.fill();
              ctx.restore();
            }
          }
        }
      }
      ctx.restore();
    };

    const drawRipples = () => {
      ctx.save();
      ctx.globalCompositeOperation = "lighter";

      for (let i = state.ripples.length - 1; i >= 0; i--) {
        const r = state.ripples[i];
        r.radius += r.speed;
        r.life -= r.decay;

        if (r.life <= 0 || r.radius > r.maxRadius) {
          state.ripples.splice(i, 1);
          continue;
        }

        const baseAlpha = r.life * 0.28;
        const shift = r.chromaticShift * r.life;

        ctx.lineWidth = 1.25;
        ctx.strokeStyle = "rgba(86,204,242," + baseAlpha.toFixed(3) + ")";
        ctx.beginPath();
        ctx.arc(r.x, r.y, r.radius, 0, TWO_PI);
        ctx.stroke();

        if (r.radius > shift + 2) {
          ctx.strokeStyle = "rgba(167,139,250," + (baseAlpha * 0.78).toFixed(3) + ")";
          ctx.beginPath();
          ctx.arc(r.x, r.y, r.radius - shift, 0, TWO_PI);
          ctx.stroke();
        }

        ctx.strokeStyle = "rgba(244,114,182," + (baseAlpha * 0.42).toFixed(3) + ")";
        ctx.beginPath();
        ctx.arc(r.x, r.y, r.radius + shift * 0.85, 0, TWO_PI);
        ctx.stroke();

        if (r.radius > r.wavelength * 0.9) {
          ctx.lineWidth = 0.8;
          ctx.strokeStyle = "rgba(125,211,252," + (baseAlpha * 0.36).toFixed(3) + ")";
          ctx.beginPath();
          ctx.arc(r.x, r.y, r.radius - r.wavelength * 0.65, 0, TWO_PI);
          ctx.stroke();
        }
      }

      ctx.restore();
    };

    const animate = () => {
      state.rafId = 0;
      ctx.clearRect(0, 0, state.width, state.height);
      if (state.ripples.length === 0 || document.hidden) return;
      drawDistortedGrid();
      drawRipples();
      if (state.ripples.length > 0 && !document.hidden) {
        state.rafId = requestAnimationFrame(animate);
      } else {
        ctx.clearRect(0, 0, state.width, state.height);
      }
    };

    const handlePointerMove = (x, y) => {
      const now = performance.now();
      if (state.lastPointer.x !== null) {
        const dx = x - state.lastPointer.x;
        const dy = y - state.lastPointer.y;
        const dt = Math.max(1, now - state.lastPointer.time);
        const speed = Math.hypot(dx, dy) / dt;

        if (speed > 0.72 && now - state.lastRippleSpawn > 48) {
          spawnRipple(x, y, {
            amplitude: Math.min(1.25, 0.45 + speed * 0.35),
            speed: Math.min(5.2, 2.6 + speed * 1.1),
            decay: 0.015,
            chromaticShift: Math.min(5, 2.2 + speed * 1.2),
          });
          state.lastRippleSpawn = now;
        }
      }
      state.lastPointer = { x, y, time: now };
    };

    state.onMove = (e) => handlePointerMove(e.clientX, e.clientY);
    state.onTouchMove = (e) => { if (e.touches.length > 0) handlePointerMove(e.touches[0].clientX, e.touches[0].clientY); };
    state.onClick = (e) => spawnRipple(e.clientX, e.clientY, { amplitude: 1.05, speed: 3.4, decay: 0.012 });
    state.onVis = () => { if (!document.hidden && state.ripples.length > 0) ensureAnimating(); };
    state.onResize = () => { clearTimeout(state.resizeTimer); state.resizeTimer = setTimeout(resizeCanvas, 90); };
    resizeCanvas();
    window.addEventListener("mousemove", state.onMove, { passive: true });
    window.addEventListener("touchmove", state.onTouchMove, { passive: true });
    window.addEventListener("click", state.onClick, { passive: true });
    document.addEventListener("visibilitychange", state.onVis);
    window.addEventListener("resize", state.onResize);
    aetherState = state;
    spawnRipple(state.width * 0.5, state.height * 0.5, { amplitude: 0.95, speed: 3.1, decay: 0.011 });
  }

  const UMXTheme = (window.UMXTheme = {
    current: defaultConfig(),
    draft: null,
    wallpaperURL: "",
    activeHubTab: "lang",
    _safeModeNotified: false,

    themeBtnLabel(locale) {
      return THEME_BTN_LABELS[locale] || THEME_BTN_LABELS["en-US"];
    },

    updateCornerButtons(locale) {
      const label = UMXTheme.themeBtnLabel(locale || (window.UMX && UMX.locale) || "en-US");
      const appBtn = document.getElementById("appearance-toggle-btn");
      if (appBtn) appBtn.textContent = label;
      const loginBtn = document.getElementById("login-lang-btn");
      if (loginBtn) loginBtn.textContent = `EN / 中 · ${label}`;
    },

    clearDynamicStyles() {
      const root = document.documentElement;
      root.removeAttribute("data-theme-preset");
      root.removeAttribute("data-aether-gpu");
      for (let i = 0; i < DYNAMIC_VARS.length; i++) {
        root.style.removeProperty(DYNAMIC_VARS[i]);
      }
      stopAetherCanvas();
      const wp = document.getElementById("umx-bg-wallpaper");
      if (wp) {
        wp.style.opacity = "0";
        wp.style.backgroundImage = "none";
      }
      const dim = document.getElementById("umx-bg-dim");
      if (dim) dim.style.opacity = "0";
      const temp = document.getElementById("umx-temp-overlay");
      if (temp) temp.style.opacity = "0";
    },

    deactivateForLogin() {
      UMXTheme.clearDynamicStyles();
      if (window.UMX && UMX.applyTheme) {
        UMX.applyTheme(localStorage.getItem("umx_theme") || "system");
      }
    },

    apply(cfg, wpURL) {
      const th = Object.assign(defaultConfig(), cfg || {});
      if (wpURL !== undefined) UMXTheme.wallpaperURL = wpURL || "";
      UMXTheme.current = th;
      UMXTheme.clearDynamicStyles();

      if (isSafeUIMode()) {
        if (window.UMX && UMX.applyTheme) UMX.applyTheme("system");
        if (!UMXTheme._safeModeNotified && window.UMX && UMX.toast) {
          UMXTheme._safeModeNotified = true;
          UMX.toast("Safe UI mode (?safe_ui=1): GPU effects & custom theme bypassed.");
        }
        return;
      }

      const root = document.documentElement;
      const layers = ensureLayers();
      const p = th.preset || "system";

      if (p === "system" || p === "dark" || p === "light") {
        if (window.UMX && UMX.applyTheme) UMX.applyTheme(p);
      } else {
        root.setAttribute("data-theme-preset", p);
        if (p === "pure_black") {
          root.setAttribute("data-theme", "dark");
        } else if (p === "bauhaus") {
          const op = clampNum(th.card_opacity, 0, 100, 82) / 100;
          const cardBlur = clampNum(th.card_blur, 0, 40, 12);
          root.setAttribute("data-theme", "light");
          root.style.setProperty("--surface", `rgba(255, 251, 242, ${op.toFixed(2)})`);
          root.style.setProperty("--surface-2", `rgba(247, 239, 224, ${Math.min(1, op + 0.08).toFixed(2)})`);
          root.style.setProperty("--umx-modal-bg", `rgba(255, 251, 242, ${Math.max(0.76, op).toFixed(2)})`);
          root.style.setProperty("--umx-card-blur", `${cardBlur}px`);
        } else if (p === "spectrum") {
          const pal = (SPECTRUM_PALETTES[th.spectrum_hue] || SPECTRUM_PALETTES.blue)[th.spectrum_tone === "light" ? "light" : "dark"];
          root.setAttribute("data-theme", th.spectrum_tone === "light" ? "light" : "dark");
          root.style.setProperty("--bg", pal.bg);
          root.style.setProperty("--surface", pal.surface);
          root.style.setProperty("--surface-2", pal.surface2);
          root.style.setProperty("--fg", pal.fg);
          root.style.setProperty("--fg-muted", pal.muted);
          root.style.setProperty("--border", pal.border);
          root.style.setProperty("--border-strong", pal.strong);
          root.style.setProperty("--inv-bg", pal.invBg);
          root.style.setProperty("--inv-fg", pal.invFg);
          root.style.setProperty("--code-bg", pal.bg);
        } else if (p === "aether" || p === "custom_color" || p === "custom_wallpaper") {
          const op = clampNum(th.card_opacity, 0, 100, 88) / 100;
          const cardBlur = clampNum(th.card_blur, 0, 40, 14);
          const gray = clampNum(th.card_grayscale, 0, 100, 0);
          const ovColor = /^#[0-9a-f]{6}$/i.test(String(th.overlay_color || "")) ? th.overlay_color : "#0c0e14";
          const ovRGB = hexToRGB(ovColor, "12, 14, 20");
          const ovLum = hexLuminance(ovColor);
          const dimAlpha = clampNum(th.wallpaper_dim, 0, 100, p === "aether" ? 0 : 45) / 100;
          const bgDark = p === "custom_color"
            ? ((hexLuminance(th.custom_color_a) + hexLuminance(th.custom_color_b)) / 2 < 0.48)
            : true;
          const autoDark = op >= 0.45 ? (ovLum < 0.55) : bgDark;
          const isDarkText = th.text_contrast === "dark" || (th.text_contrast === "auto" && !autoDark);
          root.setAttribute("data-theme", isDarkText ? "light" : "dark");
          root.style.setProperty("--surface", `rgba(${ovRGB}, ${op.toFixed(2)})`);
          root.style.setProperty("--surface-2", `rgba(${ovRGB}, ${Math.min(1, op + 0.08).toFixed(2)})`);
          root.style.setProperty("--umx-modal-bg", `rgba(${ovRGB}, ${Math.max(0.62, op).toFixed(2)})`);
          root.style.setProperty("--umx-card-blur", `${cardBlur}px`);
          root.style.setProperty("--umx-card-gray", `${gray}%`);
          root.style.setProperty("--fg", isDarkText ? "#09090b" : "#f8fafc");
          root.style.setProperty("--fg-muted", isDarkText ? "#52525b" : "#a1a1aa");
          root.style.setProperty("--border", isDarkText ? "rgba(24,24,27,0.18)" : "rgba(255,255,255,0.16)");
          root.style.setProperty("--border-strong", th.accent_color || "#38bdf8");
          root.style.setProperty("--inv-bg", th.accent_color || "#38bdf8");
          root.style.setProperty("--inv-fg", hexLuminance(th.accent_color || "#38bdf8") > 0.55 ? "#09090b" : "#ffffff");

          const dimEl = layers["umx-bg-dim"];
          dimEl.style.background = `rgba(${ovRGB}, ${dimAlpha.toFixed(2)})`;
          dimEl.style.opacity = dimAlpha > 0 ? "1" : "0";

          if (p === "aether") {
            const aetherOp = clampNum(th.aether_opacity, 0, 100, 100);
            root.setAttribute("data-aether-gpu", th.aether_gpu === "high" ? "high" : "low");
            root.style.setProperty("--umx-aether-grid-alpha", ((0.055 * aetherOp) / 100).toFixed(4));
            layers["umx-aether-canvas"].style.opacity = (aetherOp / 100).toFixed(2);
            if (th.aether_gpu === "high") startAetherCanvas();
          } else if (p === "custom_color") {
            const bgCSS = th.custom_mode === "solid"
              ? (th.custom_color_a || "#0b1120")
              : `linear-gradient(${clampNum(th.gradient_angle, 0, 360, 90)}deg, ${th.custom_color_a || "#0b1120"}, ${th.custom_color_b || "#1e293b"})`;
            root.style.setProperty("--umx-custom-bg", bgCSS);
          } else if (p === "custom_wallpaper" && th.has_wallpaper && UMXTheme.wallpaperURL) {
            const fullWP = (window.UMX && UMX.basePath ? UMX.basePath : "") + UMXTheme.wallpaperURL;
            const wpEl = layers["umx-bg-wallpaper"];
            wpEl.style.backgroundImage = `url("${fullWP}")`;
            wpEl.style.filter = `blur(${clampNum(th.wallpaper_blur, 0, 40, 0)}px)`;
            wpEl.style.opacity = "1";
          }
        }
      }

      const tempVal = clampNum(th.color_temp, -100, 100, 0);
      const tempEl = layers["umx-temp-overlay"];
      if (tempVal !== 0) {
        const alpha = (Math.abs(tempVal) / 100) * 0.22;
        tempEl.style.background = tempVal < 0 ? `rgba(255, 166, 77, ${alpha.toFixed(3)})` : `rgba(96, 178, 255, ${alpha.toFixed(3)})`;
        tempEl.style.opacity = "1";
      } else {
        tempEl.style.opacity = "0";
      }
    },

    async loadFromServer() {
      try {
        const res = await UMX.api("GET", "/theme", undefined, { localOnly: true, ignoreAuthRedirect: true });
        if (res && res.theme) UMXTheme.apply(res.theme, res.wallpaper_url || "");
      } catch {}
    },

    async openHubModal(initialTab) {
      UMXTheme.activeHubTab = initialTab === "theme" ? "theme" : "lang";
      UMXTheme.draft = Object.assign(defaultConfig(), UMXTheme.current);
      if (UMXTheme.activeHubTab === "lang" && window.UMXViewsOps && window.UMXViewsOps.openLanguageHubModal) return window.UMXViewsOps.openLanguageHubModal();
      return UMXTheme.renderAppearanceModal();
    },

    renderHubTabsBar(active) {
      return `
        <div class="seg-control" style="width:100%" data-i18n-skip>
          <button type="button" class="seg-btn ${active === "lang" ? "active" : ""}" style="flex:1" onclick="UMXTheme.openHubModal('lang')">EN / 中 · Language</button>
          <button type="button" class="seg-btn ${active === "theme" ? "active" : ""}" style="flex:1" onclick="UMXTheme.openHubModal('theme')">${UMX.esc(UMXTheme.themeBtnLabel(UMX.locale))} · Appearance</button>
        </div>`;
    },

    fieldDefault(preset, key) {
      const def = defaultConfig();
      if (preset === "aether" && key === "wallpaper_dim") return 0;
      if (preset === "bauhaus" && key === "card_opacity") return 82;
      if (preset === "bauhaus" && key === "card_blur") return 12;
      return def[key];
    },

    resetBtnHTML(d, key) {
      const def = UMXTheme.fieldDefault(d.preset, key);
      const same = String(d[key]).toLowerCase() === String(def).toLowerCase();
      return `<button type="button" class="theme-reset-btn${same ? " is-default" : ""}" data-umx-reset="${key}" title="Reset to default (${UMX.esc(String(def))})" onclick="UMXTheme.resetDraftField('${key}')">↺</button>`;
    },

    rangeFieldHTML(d, key, label, min, max, step, unit) {
      const st = step ? ` step="${step}"` : "";
      return `
        <div class="field">
          <div class="theme-field-head">
            <span>${label} (<span data-umx-readout="${key}">${d[key]}${unit}</span>)</span>
            ${UMXTheme.resetBtnHTML(d, key)}
          </div>
          <div class="theme-range-row"><input type="range" min="${min}" max="${max}"${st} value="${d[key]}" oninput="UMXTheme.updateDraftField('${key}',Number(this.value),true)" /></div>
        </div>`;
    },

    colorFieldHTML(d, key, label, extraClass) {
      return `
        <div class="field${extraClass ? " " + extraClass : ""}">
          <div class="theme-field-head">
            <span>${label} <code class="small muted" data-umx-readout="${key}">${UMX.esc(d[key])}</code></span>
            ${UMXTheme.resetBtnHTML(d, key)}
          </div>
          <input type="color" class="theme-color-input" value="${UMX.esc(d[key])}" oninput="UMXTheme.updateDraftField('${key}',this.value,true)" />
        </div>`;
    },

    renderGlassControlsHTML(d) {
      return `
        <div class="grid-2">
          ${UMXTheme.rangeFieldHTML(d, "card_opacity", "Card Opacity", 0, 100, 0, "%")}
          ${UMXTheme.rangeFieldHTML(d, "card_blur", "Glass Blur / 毛玻璃模糊", 0, 40, 0, "px")}
          ${UMXTheme.rangeFieldHTML(d, "wallpaper_dim", "Overlay Opacity", 0, 100, 0, "%")}
          ${UMXTheme.rangeFieldHTML(d, "card_grayscale", "Card Grayscale", 0, 100, 0, "%")}
        </div>
        <div class="theme-color-grid">
          ${UMXTheme.colorFieldHTML(d, "overlay_color", "Overlay / Glass Color")}
          ${UMXTheme.colorFieldHTML(d, "accent_color", "Accent Color")}
          <div class="field">
            <div class="theme-field-head">
              <span>Text Contrast</span>
              ${UMXTheme.resetBtnHTML(d, "text_contrast")}
            </div>
            <select onchange="UMXTheme.updateDraftField('text_contrast',this.value,true)">
              <option value="auto" ${d.text_contrast === "auto" ? "selected" : ""}>Auto Contrast</option>
              <option value="light" ${d.text_contrast === "light" ? "selected" : ""}>Light Text</option>
              <option value="dark" ${d.text_contrast === "dark" ? "selected" : ""}>Dark Text</option>
            </select>
          </div>
        </div>`;
    },

    renderAppearanceModal() {
      const d = UMXTheme.draft || Object.assign(defaultConfig(), UMXTheme.current);
      UMXTheme.draft = d;
      const presets = [
        { id: "system", title: "System Default", desc: "Follow OS (Recommended)" },
        { id: "pure_black", title: "Pure Black", desc: "OLED #000000" },
        { id: "dark", title: "Dark (Black)", desc: "Charcoal monochrome" },
        { id: "light", title: "White (Light)", desc: "Crisp daylight" },
        { id: "bauhaus", title: "Bauhaus (Light)", desc: "Warm cream SVG poster" },
        { id: "aether", title: "Aether", desc: "Low / High GPU void + glass" },
        { id: "spectrum", title: "7-Color Spectrum", desc: "Red to Purple + Tone" },
        { id: "custom_color", title: "Custom: Solid / Gradient", desc: "Solid or directional gradient" },
        { id: "custom_wallpaper", title: "Custom: Wallpaper", desc: "Upload PNG/JPG/WebP" },
      ];
      const presetCardsHTML = presets.map((pr) => `
        <button type="button" class="theme-preset-card ${d.preset === pr.id ? "active" : ""}" onclick="UMXTheme.selectDraftPreset(${UMX.jsArg(pr.id)})">
          <strong class="small">${UMX.esc(pr.title)}</strong>
          <span class="small muted">${UMX.esc(pr.desc)}</span>
        </button>`).join("");

      let detailHTML = "";
      if (d.preset === "bauhaus") {
        detailHTML = `
          <div class="card stack-sm">
            <strong>Bauhaus (Light Only · Pure Inline SVG)</strong>
            <div class="small muted">Original warm-parchment geometric poster rendered strictly with inline HTML/SVG primitives (zero raster images, zero GPU canvas) featuring the vertical <code>UMBRAMUX</code> architectural spine and eclipse-mux motif.</div>
            <div class="grid-2">
              ${UMXTheme.rangeFieldHTML(d, "card_opacity", "Card Opacity", 0, 100, 0, "%")}
              ${UMXTheme.rangeFieldHTML(d, "card_blur", "Glass Blur / 毛玻璃模糊", 0, 40, 0, "px")}
            </div>
          </div>`;
      } else if (d.preset === "aether") {
        const isHigh = d.aether_gpu === "high";
        detailHTML = `
          <div class="card stack-sm">
            <div class="row-between">
              <strong>Aether (${isHigh ? "1887 High GPU" : "Void Low GPU"})</strong>
              <div class="row" style="gap:6px;align-items:center">
                <div class="seg-control">
                  <button type="button" class="seg-btn ${!isHigh ? "active" : ""}" onclick="UMXTheme.updateDraftField('aether_gpu','low')">Low GPU</button>
                  <button type="button" class="seg-btn ${isHigh ? "active" : ""}" onclick="UMXTheme.updateDraftField('aether_gpu','high')">High GPU</button>
                </div>
                ${UMXTheme.resetBtnHTML(d, "aether_gpu")}
              </div>
            </div>
            <div class="small muted">${isHigh ? "Pure <code>#06080d</code> void at rest; sweep pointer or click to trigger interference ripples." : "Calm <code>#06080d</code> void with static 38px gridlines and zero JS animation loop."}</div>
            ${isHigh ? `<div class="alert-box small"><strong>GPU Notice / 顯卡提醒:</strong> High GPU renders real-time Canvas wave interference. Switch to <em>Low GPU</em> or reset via SSH <code>um-ui → [30] → [5]</code> / <code>umbramux sys setting theme reset</code> (or <code>?safe_ui=1</code>) if needed.</div>` : ""}
            ${UMXTheme.rangeFieldHTML(d, "aether_opacity", "Aether Background Opacity", 0, 100, 0, "%")}
            ${UMXTheme.renderGlassControlsHTML(d)}
          </div>`;
      } else if (d.preset === "spectrum") {
        const hues = [
          ["red", "Red 紅"], ["orange", "Orange 橙"], ["yellow", "Yellow 黃"],
          ["green", "Green 綠"], ["cyan", "Cyan 青"], ["blue", "Blue 藍"], ["purple", "Purple 紫"],
        ];
        detailHTML = `
          <div class="card stack-sm">
            <div class="row-between">
              <strong>7-Color Spectrum / 七彩色譜預設</strong>
              ${UMXTheme.resetBtnHTML(d, "spectrum_hue")}
            </div>
            <div class="theme-swatch-row">
              ${hues.map(([id, label]) => `
                <button type="button" class="theme-swatch-btn ${d.spectrum_hue === id ? "active" : ""}" onclick="UMXTheme.updateDraftField('spectrum_hue',${UMX.jsArg(id)})">
                  <span class="theme-dot" style="background:${SPECTRUM_PALETTES[id].dot}"></span>${UMX.esc(label)}
                </button>`).join("")}
            </div>
            <div class="row" style="gap:8px;align-items:center">
              <button type="button" class="btn btn-sm ${d.spectrum_tone !== "light" ? "btn-primary" : ""}" onclick="UMXTheme.updateDraftField('spectrum_tone','dark')">Dark Base</button>
              <button type="button" class="btn btn-sm ${d.spectrum_tone === "light" ? "btn-primary" : ""}" onclick="UMXTheme.updateDraftField('spectrum_tone','light')">Light Base</button>
              ${UMXTheme.resetBtnHTML(d, "spectrum_tone")}
            </div>
          </div>`;
      } else if (d.preset === "custom_color") {
        detailHTML = `
          <div class="card stack-sm">
            <div class="row-between">
              <strong>Custom Mode A: Solid &amp; Gradient (Mutually Exclusive w/ Wallpaper)</strong>
              <div class="row" style="gap:6px;align-items:center">
                <div class="seg-control">
                  <button type="button" class="seg-btn ${d.custom_mode === "solid" ? "active" : ""}" onclick="UMXTheme.updateDraftField('custom_mode','solid')">Solid</button>
                  <button type="button" class="seg-btn ${d.custom_mode !== "solid" ? "active" : ""}" onclick="UMXTheme.updateDraftField('custom_mode','gradient')">Gradient</button>
                </div>
                ${UMXTheme.resetBtnHTML(d, "custom_mode")}
              </div>
            </div>
            <div class="${d.custom_mode === "solid" ? "" : "theme-color-grid-2"}">
              ${UMXTheme.colorFieldHTML(d, "custom_color_a", "Color A (Start / Solid)")}
              ${d.custom_mode === "solid" ? "" : UMXTheme.colorFieldHTML(d, "custom_color_b", "Color B (End)")}
            </div>
            ${d.custom_mode !== "solid" ? UMXTheme.rangeFieldHTML(d, "gradient_angle", "Gradient Direction · 90° = Left → Right", 0, 360, 5, "°") : ""}
            ${UMXTheme.renderGlassControlsHTML(d)}
          </div>`;
      } else if (d.preset === "custom_wallpaper") {
        detailHTML = `
          <div class="card stack-sm">
            <strong>Custom Mode B: Background Wallpaper (Mutually Exclusive w/ Gradient)</strong>
            <div class="small muted">Allowed formats: PNG, JPEG, WebP (max 5 MB; SVG/HTML strictly blocked for security). Status: <strong>${d.has_wallpaper ? `Uploaded (${UMX.esc(d.wallpaper_mime || "image")})` : "No wallpaper uploaded yet"}</strong></div>
            <div class="row" style="gap:8px;flex-wrap:wrap">
              <input id="umx-wp-file" type="file" accept="image/png,image/jpeg,image/webp" style="flex:1;min-width:200px" />
              <button type="button" class="btn btn-primary btn-sm" onclick="UMXTheme.uploadWallpaper()">Upload Wallpaper</button>
              ${d.has_wallpaper ? `<button type="button" class="btn btn-danger btn-sm" onclick="UMXTheme.deleteWallpaper()">Remove Wallpaper</button>` : ""}
            </div>
            ${UMXTheme.rangeFieldHTML(d, "wallpaper_blur", "Background Blur", 0, 40, 0, "px")}
            ${UMXTheme.renderGlassControlsHTML(d)}
          </div>`;
      }

      UMX.openModal(
        UMX.bilingualTitle("Language & Appearance", "语言与外观中心"),
        `Active Preset: ${d.preset}${d.preset === "aether" ? ` (${d.aether_gpu} GPU)` : ""}`,
        `<div class="stack-md">
          ${UMXTheme.renderHubTabsBar("theme")}
          <div class="theme-preset-grid">${presetCardsHTML}</div>
          ${detailHTML}
          <div class="card stack-xs">
            <div class="row-between">
              ${UMX.bilingualHTML("Color Temperature", "色温调节", { enHTML: '<strong class="small">Color Temperature</strong>' })}
              <div class="row" style="gap:6px;align-items:center">
                <span class="mono small muted" id="umx-temp-readout">${d.color_temp === 0 ? "Neutral (0)" : d.color_temp < 0 ? `Warm (${d.color_temp})` : `Cool (+${d.color_temp})`}</span>
                ${UMXTheme.resetBtnHTML(d, "color_temp")}
              </div>
            </div>
            <div class="theme-range-row">
              <span class="small muted">Warm</span>
              <input type="range" min="-100" max="100" step="5" value="${d.color_temp}" oninput="UMXTheme.updateDraftField('color_temp',Number(this.value),true)" />
              <span class="small muted">Cool</span>
            </div>
          </div>
          <div class="small muted">${UMX.bilingualHTML(
            "SSH Rescue: um-ui -> [30] -> [5] or umbramux sys setting theme reset",
            "显卡崩溃救援：um-ui → [30] → [5] 或 umbramux sys setting theme reset",
            { enHTML: "SSH Rescue: <code>um-ui → [30] → [5]</code> or <code>umbramux sys setting theme reset</code>" }
          )}</div>
        </div>`,
        `<button type="button" class="btn btn-danger btn-sm" onclick="UMXTheme.resetServerTheme()">Reset to System</button>
         <button type="button" class="btn btn-sm" onclick="UMXTheme.cancelDraft()">Cancel</button>
         <button type="button" class="btn btn-primary btn-sm" onclick="UMXTheme.saveDraft()">Save Appearance</button>`,
        true
      );
    },

    selectDraftPreset(presetID) {
      const d = UMXTheme.draft || Object.assign(defaultConfig(), UMXTheme.current);
      d.preset = presetID;
      UMXTheme.draft = d;
      UMXTheme.apply(d);
      UMXTheme.renderAppearanceModal();
    },

    resetDraftField(key) {
      const d = UMXTheme.draft || Object.assign(defaultConfig(), UMXTheme.current);
      UMXTheme.updateDraftField(key, UMXTheme.fieldDefault(d.preset, key), false);
    },

    updateDraftField(key, val, liveOnly) {
      const d = UMXTheme.draft || Object.assign(defaultConfig(), UMXTheme.current);
      d[key] = val;
      UMXTheme.draft = d;
      UMXTheme.apply(d);
      if (key === "color_temp") {
        const rd = document.getElementById("umx-temp-readout");
        if (rd) rd.textContent = val === 0 ? "Neutral (0)" : val < 0 ? `Warm (${val})` : `Cool (+${val})`;
      } else {
        const el = document.querySelector(`[data-umx-readout="${key}"]`);
        if (el) {
          const unit = key === "card_blur" || key === "wallpaper_blur" ? "px" : key === "gradient_angle" ? "°" : key.indexOf("color") >= 0 ? "" : "%";
          el.textContent = `${val}${unit}`;
        }
      }
      const rb = document.querySelector(`[data-umx-reset="${key}"]`);
      if (rb) rb.classList.toggle("is-default", String(val).toLowerCase() === String(UMXTheme.fieldDefault(d.preset, key)).toLowerCase());
      if (!liveOnly) UMXTheme.renderAppearanceModal();
    },

    async cancelDraft() {
      UMXTheme.draft = null;
      await UMXTheme.loadFromServer();
      UMX.closeModal();
    },

    async saveDraft() {
      const d = UMXTheme.draft || UMXTheme.current;
      try {
        const res = await UMX.api("PUT", "/theme", d, { localOnly: true });
        if (res && res.theme) {
          UMXTheme.apply(res.theme, res.wallpaper_url || "");
        }
        UMXTheme.draft = null;
        UMX.closeModal();
        UMX.toast("Appearance settings saved");
        if (UMX.activeTab === "settings") await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Save theme failed: " + err.message);
      }
    },

    async resetServerTheme() {
      try {
        const res = await UMX.api("POST", "/theme/reset", { purge_wallpaper: false }, { localOnly: true });
        if (res && res.theme) {
          UMXTheme.apply(res.theme, res.wallpaper_url || "");
        }
        UMXTheme.draft = null;
        UMX.closeModal();
        UMX.toast("Appearance reset to System Default");
        if (UMX.activeTab === "settings") await UMX.renderActiveTab();
      } catch (err) {
        UMX.toast("Reset failed: " + err.message);
      }
    },

    async uploadWallpaper() {
      const inp = document.getElementById("umx-wp-file");
      const file = inp && inp.files && inp.files[0];
      if (!file) {
        UMX.toast("Select a PNG, JPEG, or WebP image first");
        return;
      }
      if (file.size > 5 * 1024 * 1024) {
        UMX.toast("Image exceeds 5 MB limit");
        return;
      }
      try {
        const fd = new FormData();
        fd.append("file", file);
        const res = await fetch(UMX.basePath + "/api/admin/theme/wallpaper", {
          method: "POST",
          credentials: "same-origin",
          body: fd,
        });
        const data = await res.json();
        if (!res.ok) {
          throw new Error((data && data.error) || `HTTP ${res.status}`);
        }
        if (data && data.theme) {
          UMXTheme.draft = Object.assign(defaultConfig(), data.theme);
          UMXTheme.apply(data.theme, data.wallpaper_url || "");
        }
        UMX.toast("Wallpaper uploaded successfully");
        UMXTheme.renderAppearanceModal();
      } catch (err) {
        UMX.toast("Wallpaper upload failed: " + err.message);
      }
    },

    async deleteWallpaper() {
      try {
        const res = await UMX.api("DELETE", "/theme/wallpaper", undefined, { localOnly: true });
        if (res && res.theme) {
          UMXTheme.draft = Object.assign(defaultConfig(), res.theme);
          UMXTheme.apply(res.theme, "");
        }
        UMX.toast("Wallpaper removed");
        UMXTheme.renderAppearanceModal();
      } catch (err) {
        UMX.toast("Remove failed: " + err.message);
      }
    },
  });
})();
