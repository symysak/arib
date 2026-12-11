import { el, setText, syncList } from '../dom.js';
import { hmsMilli } from '../time.js';
import { T, msgKey } from '../std28.js';
import { table, cells, put } from '../s28util.js';

const COLS = [['時刻', '12'], ['番号', '4', 'r'], ['S', 22, 'r'], ['', 16], ['層', 38], ['メッセージ', 170, 'sans'], ['要点', 0, 'sans']];
const MAX = 400;
const TAGS = ['まとめる', 'LCCH', 'RT', 'MM', 'CC', '通話', '⚠'];
const THROTTLE_MS = 300;

export function init(store) {
  const body = document.getElementById('log-body');
  const sub = document.getElementById('log-sub');
  const tagHost = document.getElementById('log-tags');
  const tags = store.state.s28.tags;
  tags.add('まとめる');
  const pauseEl = document.getElementById('log-pause');
  for (const t of TAGS) {
    const b = el('span', { class: tags.has(t) ? 'tag on' : 'tag', text: t === '通話' ? '選んだ通話' : t === '⚠' ? '⚠ 規格の検査' : t });
    b.addEventListener('click', () => { if (tags.has(t)) tags.delete(t); else tags.add(t); b.classList.toggle('on', tags.has(t)); draw(); });
    tagHost.append(b, ' ');
  }
  const tb = table(body, COLS, 'log');

  let selRow = '';
  let selMk = '';
  function makeRow() {
    const tr = el('tr');
    cells(tr, COLS);
    tr.addEventListener('click', () => { if (tr._k) { selRow = tr._k; selMk = tr._mk; store.s28pickMsg(tr._mk); } });
    return tr;
  }

  function rows() {
    const s = store.state;
    const call = store.s28call();
    const layerOn = ['LCCH', 'RT', 'MM', 'CC'].filter((t) => tags.has(t));
    const merge = tags.has('まとめる');
    const groups = new Map();
    const out = [];
    const keep = (layer, r) => {
      if (!store.inScope(r.idx)) return false;
      if (layerOn.length && !layerOn.includes(layer)) return false;
      if (tags.has('⚠') && !(r.notes && r.notes.length)) return false;
      if (tags.has('通話')) {
        if (!call) return false;
        if (layer === 'LCCH') return !!(call.ps && r.ps === call.ps);
        return r.idx === call.idx && r.call === call.no;
      }
      return true;
    };
    for (const r of s.ext[T.l3] || []) if (keep(r.proto, r)) out.push({ k: msgKey('l3', r), r, layer: r.proto, n: 1, t0: r.t_sec });
    for (const r of s.ext[T.lcch] || []) {
      if (!keep('LCCH', r)) continue;
      if (!merge) { out.push({ k: msgKey('lcch', r), r, layer: 'LCCH', n: r.repeat || 1, t0: r.t_sec }); continue; }
      const g = `${r.idx}|${r.ch}|${r.cs || ''}|${r.name}|${gist('LCCH', r)}`;
      const x = groups.get(g);
      if (!x) {
        const y = { k: `g:${g}`, r, layer: 'LCCH', n: r.repeat || 1, t0: r.t_sec };
        groups.set(g, y);
        out.push(y);
      } else {
        x.n += r.repeat || 1;
        if (r.t_sec >= x.r.t_sec) x.r = r; else x.t0 = Math.min(x.t0, r.t_sec);
      }
    }
    out.sort((a, b) => b.t0 - a.t0);
    return out;
  }

  let hover = false;
  let shownKeys = null;
  body.addEventListener('mouseenter', () => { hover = true; });
  body.addEventListener('mouseleave', () => { hover = false; draw(); });
  body.addEventListener('scroll', () => { if (body.scrollTop < 4) draw(); });
  let last = 0;
  let timer = 0;
  function draw() {
    const wait = THROTTLE_MS - (performance.now() - last);
    if (wait > 0) { if (!timer) timer = setTimeout(() => { timer = 0; draw(); }, wait); return; }
    last = performance.now();
    const all = rows();
    const paused = hover || body.scrollTop >= 4;
    let shown;
    if (paused && shownKeys) {
      const by = new Map(all.map((x) => [x.k, x]));
      shown = shownKeys.map((k) => by.get(k)).filter(Boolean);
      const had = new Set(shownKeys);
      const fresh = all.slice(0, MAX).filter((x) => !had.has(x.k)).length;
      setText(pauseEl, fresh ? `一時停止中（新しい行 ${fresh}）` : '一時停止中');
      pauseEl.className = 'paused';
    } else {
      shown = all.slice(0, MAX);
      shownKeys = shown.map((x) => x.k);
      setText(pauseEl, '');
      pauseEl.className = '';
    }
    setText(sub, `${all.length} 件${all.length > MAX ? `（新しい ${MAX} 件）` : ''}`);
    const selK = store.state.s28.msg;
    syncList(tb, shown, (x) => x.k, makeRow, (tr, x) => {
      tr._k = x.k;
      tr._mk = x.layer === 'LCCH' ? msgKey('lcch', x.r) : x.k;
      const r = x.r;
      const c = tr._c;
      put(c[0], hmsMilli(r.t_sec));
      put(c[1], r.carrier || r.mhz.toFixed(2));
      put(c[2], `S${r.slot}`);
      put(c[3], r.dir === '下り' ? '↓' : '↑');
      put(c[4], x.layer === 'LCCH' ? r.ch.replace('直接通話 ', '直') : x.layer);
      put(c[5], (r.notes && r.notes.length ? '⚠ ' : '') + r.name + (x.n > 1 ? ` ×${x.n}` : ''));
      put(c[6], gist(x.layer, r));
      tr.className = selK && (x.k === selK || (x.k === selRow && selK === selMk)) ? 'sel' : '';
    });
  }
  for (const t of [T.l3, T.lcch, T.msg, T.sel, 'selection']) store.on(t, draw);
  draw();
}

function gist(layer, r) {
  const parts = [];
  if (layer === 'LCCH') {
    if (r.ps) parts.push(`PS ${r.ps}`);
    if (r.assign) parts.push(`→ ${r.assign.carrier}/S${r.assign.slot}`);
    if (r.paged && r.paged.length) parts.push(`着呼 ${r.paged.join(',')}`);
    if (r.radio) parts.push(r.radio);
    for (const f of r.fields || []) parts.push(`${f.name}=${f.value}`);
  } else {
    if (r.call) parts.push(`通話 #${r.call}`);
    if (r.call_ref >= 0) parts.push(`呼番号 ${r.call_ref}`);
    if (r.assign) parts.push(`→ ${r.assign.carrier}/S${r.assign.slot}`);
    if (r.key) parts.push(`鍵 ${r.key}`);
    for (const ie of r.ies || []) for (const f of ie.fields || []) parts.push(`${f.name}=${f.value}`);
    for (const n of r.notes || []) parts.push(`⚠ ${n}`);
  }
  return parts.join('・');
}
