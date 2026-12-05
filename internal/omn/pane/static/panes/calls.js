import { hms, dur } from '../time.js';
import { el, setText, setClass, syncList } from '../dom.js';
import { recURL, KIND } from '../rec.js';

const COLS = [['#', ''], ['時刻', 'l'], ['周波数', 'l'], ['ST', ''], ['長さ', ''], ['呼の設定', 'l'], ['TCH', ''], ['音声の検査', ''], ['音声', 'l'], ['終わり', 'l']];

export function init(store) {
  const body = document.getElementById('calls-body');
  const sub = document.getElementById('calls-sub');
  if (!body) return;
  const tbody = el('tbody');
  body.appendChild(el('div', { class: 'hscroll scroll' }, [el('table', { class: 'omntbl' }, [
    el('thead', {}, [el('tr', {}, COLS.map(([c, cls]) => el('th', { text: c, class: cls })))]), tbody])]));
  const empty = el('div', { class: 'muted tiny', text: 'まだ通話は無い（呼の設定 0x52 のあと、同じスロットが TCH になると 1 行）' });
  body.appendChild(empty);

  function makeRow() {
    const tr = el('tr');
    const cells = COLS.map(([, cls]) => { const d = el('td', cls ? { class: cls } : {}); tr.appendChild(d); return d; });
    tr.addEventListener('click', () => { if (tr._c) store.pick(tr._c.idx); });
    tr._cells = cells;
    return tr;
  }

  const keyOf = (c) => `${c.idx}/${c.no}`;

  function draw() {
    const last = new Map();
    for (const c of store.state.ext.omncall || []) last.set(keyOf(c), c);
    const shown = [...last.values()].filter((c) => store.inScope(c.idx)).sort((a, b) => b.t_sec - a.t_sec);
    empty.style.display = shown.length ? 'none' : '';
    const open = shown.filter((c) => c.open).length;
    setText(sub, `${shown.length} 本${open ? `・通話中 ${open}` : ''}`);
    syncList(tbody, shown, keyOf, makeRow, (tr, c) => {
      tr._c = c;
      const x = tr._cells;
      setText(x[0], String(c.no));
      setText(x[1], hms(c.t_sec));
      setText(x[2], c.mhz.toFixed(4));
      setText(x[3], String(c.slot));
      setText(x[4], c.open ? '通話中' : dur(c.sec));
      setText(x[5], c.setup ? `${hms(c.setup_t_sec)} ${c.setup}` : 'なし');
      setText(x[6], String(c.frames));
      setText(x[7], c.units ? `${c.units_ok}/${c.units}（${Math.round((100 * c.units_ok) / c.units)}%）` : '-');
      x[8].textContent = '';
      if (c.audio && c.name) x[8].append(el('a', { class: 'btn', href: recURL('audio', c.name, KIND.audio), text: `音声 ${dur(c.audio_sec)}` }));
      else x[8].append(document.createTextNode(c.open ? '' : (c.codec || '-')));
      setText(x[9], c.open ? '' : `${c.reason}${c.stats ? `・${c.stats}` : ''}`);
      setClass(tr, [c.open ? 'open' : '', store.marked(c.idx) ? 'sel' : ''].filter(Boolean).join(' '));
    });
  }

  store.on('omncall', draw);
  store.on('selection', draw);
  draw();
}
