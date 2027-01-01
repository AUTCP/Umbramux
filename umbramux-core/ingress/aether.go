package ingress

import (
	"fmt"
	"html"
	"strings"
)

const defaultAetherTitle = "On Vacuum, Light, and the Missing Medium"

func RenderAetherPoemHTML(siteTitle string, unlockedPopup bool) string {
	heading := strings.TrimSpace(siteTitle)
	if heading == "" {
		heading = defaultAetherTitle
	}
	escHeading := html.EscapeString(heading)
	docTitle := escHeading + " — 1887"

	popupCSS := ""
	popupHTML := ""
	popupJS := ""
	if unlockedPopup {
		popupCSS = `
    .chamber-backdrop {
      position: fixed;
      inset: 0;
      z-index: 20;
      display: flex;
      align-items: center;
      justify-content: center;
      padding: 1.5rem;
      background: rgba(6, 8, 13, 0.78);
      backdrop-filter: blur(8px);
      -webkit-backdrop-filter: blur(8px);
      transition: opacity 0.28s ease;
    }
    .chamber-backdrop.hidden {
      opacity: 0;
      pointer-events: none;
    }
    .chamber-modal {
      width: 100%;
      max-width: 440px;
      background: rgba(12, 16, 26, 0.94);
      border: 1px solid rgba(148, 163, 184, 0.22);
      border-radius: 10px;
      padding: 1.65rem 1.75rem;
      box-shadow: 0 24px 64px rgba(0, 0, 0, 0.55);
      color: var(--text-primary);
    }
    .chamber-kicker {
      font-family: var(--font-mono);
      font-size: 0.7rem;
      letter-spacing: 0.18em;
      text-transform: uppercase;
      color: var(--aether-cyan);
      margin-bottom: 0.65rem;
    }
    .chamber-modal h2 {
      font-family: var(--font-serif);
      font-size: 1.25rem;
      font-weight: 500;
      color: #edf2f9;
      margin-bottom: 0.75rem;
    }
    .chamber-modal p {
      font-size: 0.9rem;
      line-height: 1.65;
      color: var(--text-secondary);
      margin-bottom: 1.35rem;
    }
    .chamber-actions {
      display: flex;
      gap: 0.65rem;
      justify-content: flex-end;
    }
    .chamber-btn {
      font-family: var(--font-mono);
      font-size: 0.78rem;
      letter-spacing: 0.06em;
      padding: 0.52rem 1rem;
      border-radius: 6px;
      border: 1px solid rgba(148, 163, 184, 0.28);
      background: transparent;
      color: var(--text-primary);
      cursor: pointer;
      transition: background 0.18s ease, border-color 0.18s ease;
    }
    .chamber-btn:hover {
      background: rgba(148, 163, 184, 0.12);
      border-color: rgba(216, 225, 238, 0.45);
    }
    .chamber-btn.primary {
      background: rgba(86, 204, 242, 0.14);
      border-color: rgba(86, 204, 242, 0.52);
      color: #e0f7ff;
    }
    .chamber-btn.primary:hover {
      background: rgba(86, 204, 242, 0.24);
    }
    .chamber-trigger {
      position: fixed;
      right: 1rem;
      bottom: 1rem;
      z-index: 10;
      width: 30px;
      height: 30px;
      border-radius: 999px;
      border: 1px solid rgba(148, 163, 184, 0.2);
      background: rgba(12, 16, 26, 0.65);
      color: var(--text-muted);
      font-family: var(--font-mono);
      font-size: 0.75rem;
      cursor: pointer;
      transition: color 0.18s ease, border-color 0.18s ease;
    }
    .chamber-trigger:hover {
      color: var(--aether-cyan);
      border-color: rgba(86, 204, 242, 0.45);
    }`
		popupHTML = `
  <div id="aether-modal" class="chamber-backdrop" role="dialog" aria-modal="true" aria-labelledby="chamber-title">
    <div class="chamber-modal">
      <div class="chamber-kicker">Essay No. 1887 &middot; Private Chamber</div>
      <h2 id="chamber-title">Aether Poem</h2>
      <p>Unlocked reading room. Dismiss this window, then sweep your pointer quickly or click anywhere in the void to excite interference ripples.</p>
      <div class="chamber-actions">
        <button type="button" id="chamber-return" class="chamber-btn">Return</button>
        <button type="button" id="chamber-enter" class="chamber-btn primary">Enter</button>
      </div>
    </div>
  </div>
  <button type="button" id="aether-reopen" class="chamber-trigger" title="Chamber Info">i</button>`
		popupJS = `
      const modal = document.getElementById('aether-modal');
      const enterBtn = document.getElementById('chamber-enter');
      const returnBtn = document.getElementById('chamber-return');
      const reopenBtn = document.getElementById('aether-reopen');
      function closeChamber(e) {
        if (e) e.stopPropagation();
        if (!modal) return;
        modal.classList.add('hidden');
        spawnRipple(state.width * 0.5, state.height * 0.5, {
          amplitude: 0.95,
          speed: 3.1,
          decay: 0.011
        });
      }
      if (enterBtn) enterBtn.addEventListener('click', closeChamber);
      if (returnBtn) {
        returnBtn.addEventListener('click', (e) => {
          e.stopPropagation();
          if (window.history.length > 1) {
            window.history.back();
          } else {
            window.location.href = './dashboard';
          }
        });
      }
      if (modal) {
        modal.addEventListener('click', (e) => {
          if (e.target === modal) closeChamber(e);
        });
      }
      if (reopenBtn) {
        reopenBtn.addEventListener('click', (e) => {
          e.stopPropagation();
          if (modal) modal.classList.remove('hidden');
        });
      }
      window.addEventListener('keydown', (e) => {
        if (e.key === 'Escape' && modal && !modal.classList.contains('hidden')) {
          closeChamber();
        }
      });`
	}

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>%s</title>
  <style>
    :root {
      --bg-void: #06080d;
      --text-primary: #d8e1ee;
      --text-secondary: #8391a8;
      --text-muted: #4b576d;
      --aether-cyan: #56ccf2;
      --aether-violet: #a78bfa;
      --aether-rose: #f472b6;
      --font-serif: Georgia, "Times New Roman", serif;
      --font-sans: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
      --font-mono: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
    }

    * {
      box-sizing: border-box;
      margin: 0;
      padding: 0;
    }

    html, body {
      min-height: 100%%;
      background-color: var(--bg-void);
      color: var(--text-primary);
      font-family: var(--font-sans);
      line-height: 1.85;
      overflow-x: hidden;
      -webkit-font-smoothing: antialiased;
    }

    ::selection {
      background: rgba(86, 204, 242, 0.22);
      color: #f8fafc;
    }

    #aether-canvas {
      position: fixed;
      inset: 0;
      width: 100%%;
      height: 100%%;
      pointer-events: none;
      z-index: 1;
    }

    .essay-shell {
      position: relative;
      z-index: 2;
      min-height: 100vh;
      display: flex;
      flex-direction: column;
      justify-content: center;
      align-items: center;
      padding: clamp(4rem, 10vh, 7rem) 1.5rem;
    }

    .essay-article {
      width: 100%%;
      max-width: 640px;
      animation: fadeRise 1.2s ease-out both;
    }

    @keyframes fadeRise {
      from {
        opacity: 0;
        transform: translateY(10px);
      }
      to {
        opacity: 1;
        transform: translateY(0);
      }
    }

    .essay-meta {
      font-family: var(--font-mono);
      font-size: 0.72rem;
      letter-spacing: 0.2em;
      text-transform: uppercase;
      color: var(--text-muted);
      margin-bottom: 1.15rem;
    }

    .essay-title {
      font-family: var(--font-serif);
      font-size: clamp(1.7rem, 3.8vw, 2.3rem);
      font-weight: 500;
      line-height: 1.35;
      color: #edf2f9;
      margin-bottom: 2rem;
    }

    .essay-epigraph {
      border-left: 1px solid rgba(148, 163, 184, 0.24);
      padding-left: 1.25rem;
      margin-bottom: 2.25rem;
      color: var(--text-secondary);
      font-family: var(--font-serif);
      font-size: 0.98rem;
      font-style: italic;
    }

    .essay-body p {
      font-family: var(--font-serif);
      font-size: clamp(1rem, 1.5vw, 1.08rem);
      color: rgba(216, 225, 238, 0.88);
      margin-bottom: 1.5rem;
    }%s
  </style>
</head>
<body>
  <canvas id="aether-canvas" aria-hidden="true"></canvas>

  <main class="essay-shell">
    <article class="essay-article">
      <div class="essay-meta">Essay No. 1887 &middot; Vacuum &amp; Light</div>
      <h1 class="essay-title">%s</h1>

      <blockquote class="essay-epigraph">
        &ldquo;We assumed we were sailing across a boundless, stationary sea until we raised an instrument to measure the wind and found no surface at all.&rdquo;
      </blockquote>

      <div class="essay-body">
        <p>
          Nineteenth-century physicists were confident that just as sound requires air and ripples require water, light crossing interstellar space must depend on an all-pervading, weightless, yet rigid medium they called the aether.
        </p>
        <p>
          In 1887, Albert Michelson and Edward Morley set up a precision interferometer in a basement, splitting a single beam of light along perpendicular paths and waiting for Earth&rsquo;s motion to shift the fringes in their eyepiece. No matter how they rotated the stone slab, the interference pattern remained still.
        </p>
        <p>
          It became the most famous null result in physics. Failing to find the expected medium opened a quieter truth: a vacuum is not an empty box, and light needs no scaffolding to cross it.
        </p>
      </div>
    </article>
  </main>%s

  <script>
    (function () {
      'use strict';

      const canvas = document.getElementById('aether-canvas');
      const ctx = canvas.getContext('2d');
      const reducedMotion = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
      const HALF_PI = Math.PI * 0.5;
      const TWO_PI = Math.PI * 2;

      const state = {
        width: 0,
        height: 0,
        dpr: 1,
        spacing: 38,
        cols: 0,
        rows: 0,
        disp: new Float32Array(0),
        energy: new Float32Array(0),
        waveSum: new Float32Array(0),
        sources: new Uint8Array(0),
        ripples: [],
        lastPointer: { x: null, y: null, time: 0 },
        lastRippleSpawn: 0,
        rafId: 0
      };

      function resizeCanvas() {
        state.width = window.innerWidth;
        state.height = window.innerHeight;
        state.dpr = Math.min(window.devicePixelRatio || 1, 2);
        canvas.width = Math.floor(state.width * state.dpr);
        canvas.height = Math.floor(state.height * state.dpr);
        canvas.style.width = state.width + 'px';
        canvas.style.height = state.height + 'px';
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
      }

      function ensureAnimating() {
        if (!state.rafId && !document.hidden && state.ripples.length > 0) {
          state.rafId = requestAnimationFrame(animate);
        }
      }

      function spawnRipple(x, y, options) {
        const opts = options || {};
        const maxRadius = opts.maxRadius || Math.min(state.width, state.height) * 0.42 + 120;
        state.ripples.push({
          x,
          y,
          radius: opts.initialRadius || 4,
          maxRadius,
          speed: opts.speed || 3.4,
          amplitude: opts.amplitude || 1.0,
          wavelength: opts.wavelength || 34,
          life: 1.0,
          decay: opts.decay || 0.011,
          chromaticShift: opts.chromaticShift || 3.2
        });
        if (state.ripples.length > 26) {
          state.ripples.shift();
        }
        ensureAnimating();
      }

      function computeGridField() {
        const cols = state.cols;
        const rows = state.rows;
        const spacing = state.spacing;
        const disp = state.disp;
        const energy = state.energy;
        const waveSum = state.waveSum;
        const sources = state.sources;
        const ripples = state.ripples;
        const rLen = ripples.length;

        disp.fill(0);
        energy.fill(0);
        waveSum.fill(0);
        sources.fill(0);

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
      }

      function drawDistortedGrid() {
        computeGridField();
        const cols = state.cols;
        const rows = state.rows;
        const spacing = state.spacing;
        const disp = state.disp;
        const energy = state.energy;
        const waveSum = state.waveSum;
        const sources = state.sources;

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
              ctx.strokeStyle = 'rgba(125,211,252,' + alpha.toFixed(3) + ')';
              ctx.beginPath();
              ctx.moveTo(x1, y1);
              ctx.lineTo(bx + spacing + rOff, by + rOff);
              ctx.stroke();
            }

            if (r + 1 < rows) {
              const dOff = disp[idx + cols] * 0.65;
              ctx.strokeStyle = 'rgba(167,139,250,' + (alpha * 0.88).toFixed(3) + ')';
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
                ctx.globalCompositeOperation = 'lighter';
                ctx.fillStyle = 'rgba(147,233,255,' + glowAlpha.toFixed(3) + ')';
                ctx.beginPath();
                ctx.arc(x1, y1, Math.min(3.4, 1.2 + interference * 0.9), 0, TWO_PI);
                ctx.fill();
                ctx.restore();
              }
            }
          }
        }
        ctx.restore();
      }

      function drawRipples() {
        ctx.save();
        ctx.globalCompositeOperation = 'lighter';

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
          ctx.strokeStyle = 'rgba(86,204,242,' + baseAlpha.toFixed(3) + ')';
          ctx.beginPath();
          ctx.arc(r.x, r.y, r.radius, 0, TWO_PI);
          ctx.stroke();

          if (r.radius > shift + 2) {
            ctx.strokeStyle = 'rgba(167,139,250,' + (baseAlpha * 0.78).toFixed(3) + ')';
            ctx.beginPath();
            ctx.arc(r.x, r.y, r.radius - shift, 0, TWO_PI);
            ctx.stroke();
          }

          ctx.strokeStyle = 'rgba(244,114,182,' + (baseAlpha * 0.42).toFixed(3) + ')';
          ctx.beginPath();
          ctx.arc(r.x, r.y, r.radius + shift * 0.85, 0, TWO_PI);
          ctx.stroke();

          if (r.radius > r.wavelength * 0.9) {
            ctx.lineWidth = 0.8;
            ctx.strokeStyle = 'rgba(125,211,252,' + (baseAlpha * 0.36).toFixed(3) + ')';
            ctx.beginPath();
            ctx.arc(r.x, r.y, r.radius - r.wavelength * 0.65, 0, TWO_PI);
            ctx.stroke();
          }
        }

        ctx.restore();
      }

      function animate() {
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
      }

      function handlePointerMove(x, y) {
        if (reducedMotion) return;
        const m = document.getElementById('aether-modal');
        if (m && !m.classList.contains('hidden')) return;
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
              chromaticShift: Math.min(5, 2.2 + speed * 1.2)
            });
            state.lastRippleSpawn = now;
          }
        }
        state.lastPointer = { x, y, time: now };
      }

      window.addEventListener('mousemove', (e) => {
        handlePointerMove(e.clientX, e.clientY);
      }, { passive: true });

      window.addEventListener('touchmove', (e) => {
        if (e.touches.length > 0) {
          handlePointerMove(e.touches[0].clientX, e.touches[0].clientY);
        }
      }, { passive: true });

      window.addEventListener('click', (e) => {
        const m = document.getElementById('aether-modal');
        if (m && !m.classList.contains('hidden')) return;
        spawnRipple(e.clientX, e.clientY, {
          amplitude: 1.05,
          speed: 3.4,
          decay: 0.012
        });
      });

      document.addEventListener('visibilitychange', () => {
        if (!document.hidden && state.ripples.length > 0) {
          ensureAnimating();
        }
      });

      let resizeTimer = 0;
      window.addEventListener('resize', () => {
        clearTimeout(resizeTimer);
        resizeTimer = setTimeout(resizeCanvas, 90);
      });

      resizeCanvas();%s
    })();
  </script>
</body>
</html>
`, docTitle, popupCSS, escHeading, popupHTML, popupJS)
}

func RenderAetherPoemTerminal() string {
	return `
====================================================================
  ESSAY NO. 1887 · VACUUM & LIGHT
  On Vacuum, Light, and the Missing Medium
====================================================================

  "We assumed we were sailing across a boundless, stationary sea
   until we raised an instrument to measure the wind and found no
   surface at all."

  Nineteenth-century physicists were confident that just as sound
  requires air and ripples require water, light crossing interstellar
  space must depend on an all-pervading, weightless, yet rigid medium
  they called the aether.

  In 1887, Albert Michelson and Edward Morley set up a precision
  interferometer in a basement, splitting a single beam of light
  along perpendicular paths and waiting for Earth's motion to shift
  the fringes in their eyepiece. No matter how they rotated the stone
  slab, the interference pattern remained still.

  It became the most famous null result in physics. Failing to find
  the expected medium opened a quieter truth: a vacuum is not an
  empty box, and light needs no scaffolding to cross it.

====================================================================
`
}
