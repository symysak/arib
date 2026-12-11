import { fit, COLOR } from './draw.js';
import { el, setText } from './dom.js';

export const SCOPE_TICK_MS = 200;
const DB_MIN = -110;
const DB_MAX = 0;

const pct = (v) => (v >= 0.01 ? `${(v * 100).toFixed(1)}%` : v > 0 ? `${(v * 100).toFixed(3)}%` : '0%');

export function mountScope(host, inputId, opts = {}) {
  const height = opts.height || 110;
  const cv = el('canvas', { class: 'scope-cv' });
  cv.style.cssText = `width:100%;height:${height}px;display:block`;
  const hist = el('canvas', { class: 'scope-hist' });
  hist.style.cssText = 'width:120px;height:22px;display:inline-block;vertical-align:middle';
  const vals = {};
  const read = el('div', { class: 'scope-read tiny mono' });
  for (const [k, n] of [['rms', '実効'], ['peak', '尖頭'], ['clip', '張り付き'], ['gain', '利得']]) {
    vals[k] = el('b');
    read.append(el('span', { class: 'muted', text: ` ${n} ` }), vals[k]);
  }
  read.append(el('span', { class: 'muted', text: ' 分布 ' }), hist);
  if (!opts.noReadout) host.append(cv, read);
  else host.append(cv);
  let lastScope = null;
  let timer = 0;
  let busy = false;
  const url = `api/inputs/${encodeURIComponent(inputId)}/scope`;

  function draw() {
    const s = lastScope;
    const { g, w, h } = fit(cv);
    g.fillStyle = COLOR.bg();
    g.fillRect(0, 0, w, h);
    if (!s || !s.seq || !s.avg_db) {
      g.fillStyle = COLOR.ink3();
      g.font = '11px sans-serif';
      g.fillText('入力の眺めはまだありません', 6, 14);
      return;
    }
    const n = s.avg_db.length;
    const lo0 = opts.dbMin ?? DB_MIN, hi0 = opts.dbMax ?? DB_MAX;
    const ph = Math.max(10, h - (opts.bottom || 0));
    const y = (v) => ph - ((Math.max(lo0, Math.min(hi0, v)) - lo0) / (hi0 - lo0)) * ph;
    g.strokeStyle = COLOR.grid();
    g.lineWidth = 1;
    g.fillStyle = COLOR.ink3();
    g.font = '9px sans-serif';
    for (let d = hi0; d >= lo0; d -= 20) {
      const yy = Math.round(y(d)) + 0.5;
      g.beginPath(); g.moveTo(0, yy); g.lineTo(w, yy); g.stroke();
      g.fillText(`${d}`, 2, Math.max(9, yy - 1));
    }
    const line = (arr, color, width) => {
      g.strokeStyle = color;
      g.lineWidth = width;
      g.beginPath();
      const per = n / w;
      for (let px = 0; px < w; px++) {
        const a = Math.floor(px * per);
        const b = Math.max(a + 1, Math.floor((px + 1) * per));
        let m = -Infinity;
        for (let i = a; i < b && i < n; i++) m = Math.max(m, arr[i]);
        const yy = y(m);
        if (px === 0) g.moveTo(px, yy); else g.lineTo(px, yy);
      }
      g.stroke();
    };
    line(s.max_db, COLOR.line(), 1);
    line(s.avg_db, COLOR.data(), 1.2);
    const lo = s.center_hz - s.sample_rate / 2;
    const xOf = (hz) => ((hz - lo) / s.sample_rate) * w;
    if (opts.overlay) {
      try { opts.overlay(g, { w, h, y, plotH: ph }, s, xOf); } catch (e) { console.error('scope overlay', e); }
    }
    if (opts.axis === false) return;
    g.fillStyle = COLOR.ink3();
    g.font = '9px sans-serif';
    const f = (hz) => (hz / 1e6).toFixed(3);
    g.fillText(f(lo), 2, h - 2);
    const right = f(lo + s.sample_rate);
    g.fillText(right, w - g.measureText(right).width - 2, h - 2);
    const mid = `${f(s.center_hz)} MHz`;
    g.fillText(mid, w / 2 - g.measureText(mid).width / 2, h - 2);
  }

  function drawReadout() {
    const s = lastScope;
    if (!s || !s.seq) return;
    setText(vals.rms, `${s.rms_db.toFixed(1)} dBFS`);
    setText(vals.peak, `${s.peak_db.toFixed(1)} dBFS`);
    const clip = Math.max(s.clip_i, s.clip_q);
    setText(vals.clip, `I ${pct(s.clip_i)} Q ${pct(s.clip_q)}`);
    vals.clip.style.color = clip > 1e-4 ? 'var(--crit)' : '';
    vals.peak.style.color = s.peak_db > -1 ? 'var(--crit)' : s.peak_db < -30 ? 'var(--warn)' : '';
    setText(vals.gain, s.agc ? 'AGC' : `${s.gain_db.toFixed(1)} dB`);
    const { g, w, h } = fit(hist);
    g.fillStyle = COLOR.bg();
    g.fillRect(0, 0, w, h);
    const hs = s.hist || [];
    const bw = w / Math.max(1, hs.length);
    const mx = Math.max(1e-9, ...hs);
    hs.forEach((v, k) => {
      g.fillStyle = k === 0 ? COLOR.crit() : COLOR.data();
      const bh = (v / mx) * h;
      g.fillRect(k * bw, h - bh, Math.max(1, bw - 1), bh);
    });
    hist.title = hs.map((v, k) => `${-k * s.hist_db}〜${-(k + 1) * s.hist_db} dBFS: ${pct(v)}`).join('\n');
  }

  async function tick() {
    if (busy || document.hidden || !cv.isConnected || cv.offsetParent === null) return;
    busy = true;
    try {
      const res = await fetch(url, { cache: 'no-store' });
      if (res.ok) {
        const s = await res.json();
        if (!lastScope || s.seq !== lastScope.seq) {
          lastScope = s;
          draw();
          drawReadout();
          if (opts.onData) opts.onData(s);
        }
      }
    } catch {  }
    busy = false;
  }
  timer = setInterval(tick, SCOPE_TICK_MS);
  tick();
  draw();
  return {
    last: () => lastScope,
    redraw: () => draw(),
    stop: () => clearInterval(timer),
  };
}
