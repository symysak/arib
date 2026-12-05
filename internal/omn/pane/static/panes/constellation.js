import { TOPIC } from '../store.js';
import { fit, fade, clear, COLOR } from '../draw.js';
import { el, setText, setClass } from '../dom.js';

const SCALE = 1.6;

export function init(store) {
  const body = document.getElementById('const-body');
  const sub = document.getElementById('const-sub');
  if (!body) return;
  const cv = el('canvas', { style: 'width:100%;height:220px;display:block' });
  const info = el('div', { class: 'row tiny muted' });
  const slots = el('div', { class: 'omnslots' });
  const cells = [0, 1, 2, 3].map((n) => {
    const b = el('b', { text: `ST#${n}` });
    const t = el('span');
    const d = el('div', {}, [b, t]);
    slots.appendChild(d);
    return { d, t };
  });
  body.append(cv, info, slots);
  let lastKey = '';

  function axes(g, w, h) {
    const cx = w / 2, cy = h / 2, r = Math.min(w, h) / 2 - 6;
    g.save();
    g.strokeStyle = COLOR.grid();
    g.beginPath(); g.moveTo(cx - r, cy); g.lineTo(cx + r, cy); g.moveTo(cx, cy - r); g.lineTo(cx, cy + r); g.stroke();
    g.beginPath(); g.arc(cx, cy, r / SCALE, 0, Math.PI * 2); g.stroke();
    g.restore();
    return { cx, cy, r };
  }

  function drawPoints() {
    const all = store.state.ext.omnconst || [];
    let p = null;
    for (let i = all.length - 1; i >= 0; i--) if (all[i].idx === store.state.selected) { p = all[i]; break; }
    const { g, w, h } = fit(cv);
    if (!p) { clear(g, w, h); axes(g, w, h); return; }
    const key = `${p.idx}/${p.t_sec}/${p.slot}`;
    if (key === lastKey) return;
    lastKey = key;
    fade(g, w, h, 0.35);
    const { cx, cy, r } = axes(g, w, h);
    const st = store.selectedStation();
    g.fillStyle = st && st.synced ? COLOR.data() : COLOR.ink3();
    const pts = p.points || [];
    for (let i = 0; i + 1 < pts.length; i += 2) {
      g.fillRect(cx + (pts[i] / SCALE) * r - 1, cy - (pts[i + 1] / SCALE) * r - 1, 2, 2);
    }
    setText(sub, `ST#${p.slot} ${p.kind}・相関 ${p.score.toFixed(2)}`);
  }

  function drawStats() {
    const st = store.selectedStation();
    if (!st) { setText(info, '-'); return; }
    const pct = (a, b) => (b > 0 ? `${((100 * a) / b).toFixed(2)}%` : '-');
    setText(info, `${st.locked ? '捕捉中' : '捕捉していない'}（${st.acq} 回）・周波数ずれ ${st.cfo_hz >= 0 ? '+' : ''}${st.cfo_hz.toFixed(0)} Hz・`
      + `相関 ${st.score.toFixed(2)}・残差 ${st.resid.toFixed(3)}・CRC ${pct(st.crc_ok, st.facch)}（${st.crc_ok}/${st.facch}）・読めた ${pct(st.read, st.slots)}`);
    (st.slot || []).forEach((s, n) => {
      if (!cells[n]) return;
      setText(cells[n].t, `${s.kind}${s.busy ? ' 通話中' : ''}・CRC ${pct(s.crc_ok, s.facch)}・相関 ${s.score.toFixed(2)}・TCH ${s.tch}${s.type ? `・電文 ${s.type}` : ''}`);
      setClass(cells[n].d, s.busy ? 'busy' : '');
    });
  }

  store.on('omnconst', drawPoints);
  store.on(TOPIC.stations, drawStats);
  store.on(TOPIC.selection, () => { lastKey = ''; drawPoints(); drawStats(); });
  drawPoints();
  drawStats();
}
