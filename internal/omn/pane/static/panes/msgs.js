import { hms, hmsMilli } from '../time.js';
import { el, setText, setClass, syncList } from '../dom.js';

const MAX_ROWS = 300;
const COLS = [['時刻', 'l'], ['ST', ''], ['種類', 'l kind'], ['回数', ''], ['位置', ''], ['中身', 'l text'], ['本体', 'l hex']];
const KINDS = [['idle', '待ち受け'], ['head', '単位の頭'], ['poll', 'ポーリング'], ['time', '時刻'], ['callset', '呼の設定'], ['other', 'その他']];
const REDRAW_MS = 300;

export function init(store) {
  const body = document.getElementById('msgs-body');
  const sub = document.getElementById('msgs-sub');
  const bar = document.getElementById('msgs-toolbar');
  if (!body) return;
  const slotBoxes = [0, 1, 2, 3].map((n) => { const b = el('input', { type: 'checkbox' }); b.checked = true; return [n, b]; });
  const kindBoxes = KINDS.map(([k, name]) => { const b = el('input', { type: 'checkbox' }); b.checked = true; return [k, name, b]; });
  const search = el('input', { type: 'search', placeholder: '絞り込み（中身・本体）' });
  if (bar) {
    for (const [n, b] of slotBoxes) bar.append(el('label', { class: 'tiny' }, [b, ` ST#${n}`]));
    for (const [, name, b] of kindBoxes) bar.append(el('label', { class: 'tiny' }, [b, ` ${name}`]));
    bar.append(search);
  }
  const tbody = el('tbody');
  body.appendChild(el('div', { class: 'scroll tall' }, [el('table', { class: 'omntbl' }, [
    el('thead', {}, [el('tr', {}, COLS.map(([c, cls]) => el('th', { text: c, class: cls })))]), tbody])]));

  function makeRow() {
    const tr = el('tr');
    tr._cells = COLS.map(([, cls]) => { const d = el('td', cls ? { class: cls } : {}); tr.appendChild(d); return d; });
    tr.addEventListener('click', () => { if (tr._m) store.pick(tr._m.idx); });
    return tr;
  }

  const keyOf = (m) => `${m.idx}/${m.no}`;

  function draw() {
    const all = store.state.ext.omnmsg || [];
    const last = new Map();
    for (const m of all) last.set(keyOf(m), m);
    const slots = new Set(slotBoxes.filter(([, b]) => b.checked).map(([n]) => n));
    const kinds = new Set(kindBoxes.filter(([, , b]) => b.checked).map(([k]) => k));
    const q = search.value.trim().toLowerCase();
    const shown = [...last.values()].filter((m) => store.inScope(m.idx) && slots.has(m.slot) && kinds.has(m.kind)
      && (!q || `${m.text} ${m.hex}`.toLowerCase().includes(q)));
    shown.sort((a, b) => b.t_sec - a.t_sec || b.no - a.no);
    setText(sub, shown.length === last.size ? `${last.size} 件` : `${shown.length} 件（全部で ${last.size} 件）`);
    syncList(tbody, shown.slice(0, MAX_ROWS), keyOf, makeRow, (tr, m) => {
      tr._m = m;
      const c = tr._cells;
      setText(c[0], hmsMilli(m.t_sec));
      setText(c[1], String(m.slot));
      setText(c[2], m.label);
      setText(c[3], m.rep > 1 ? `×${m.rep}（${hms(m.last_t_sec)} まで）` : '');
      setText(c[4], m.pos >= 0 ? String(m.pos) : '');
      setText(c[5], m.call ? `${m.text}　→ 通話 #${m.call}` : m.text);
      setText(c[6], m.hex);
      setClass(tr, [`k-${m.kind}`, store.marked(m.idx) ? 'sel' : ''].filter(Boolean).join(' '));
    });
  }

  let pending = false;
  function later() {
    if (pending) return;
    pending = true;
    setTimeout(() => { pending = false; draw(); }, REDRAW_MS);
  }
  for (const [, b] of slotBoxes) b.addEventListener('change', draw);
  for (const [, , b] of kindBoxes) b.addEventListener('change', draw);
  search.addEventListener('input', draw);
  store.on('omnmsg', later);
  store.on('selection', draw);
  draw();
}
