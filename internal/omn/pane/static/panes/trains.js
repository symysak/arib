import { TOPIC } from '../store.js';
import { hms, dur } from '../time.js';
import { el, setText, setClass, syncList } from '../dom.js';

const COLS = [['編成', 'l'], ['運用', 'l'], ['旗', 'l'], ['旗の続き', 'l'], ['運用の時刻', ''], ['最終', ''], ['回数', ''], ['値', 'l']];
const FLAG_ON_SEC = 4;

export function init(store) {
  const body = document.getElementById('trains-body');
  const sub = document.getElementById('trains-sub');
  if (!body) return;
  const tbody = el('tbody');
  body.appendChild(el('div', { class: 'scroll tall' }, [el('table', { class: 'omntbl' }, [
    el('thead', {}, [el('tr', {}, COLS.map(([c, cls]) => el('th', { text: c, class: cls })))]), tbody])]));
  const empty = el('div', { class: 'muted tiny', text: 'まだポーリング要求を受けていない' });
  body.appendChild(empty);

  function makeRow() {
    const tr = el('tr');
    const cells = COLS.map(([, cls]) => { const d = el('td', cls ? { class: cls } : {}); tr.appendChild(d); return d; });
    const dot = el('i', { class: 'omnflag' });
    const ft = el('span');
    cells[2].append(dot, ft);
    tr._p = { cells, dot, ft };
    return tr;
  }

  function draw() {
    const st = store.selectedStation();
    const trains = (st && st.trains) || [];
    const now = st ? st.last_t_sec : 0;
    const seen = trains.filter((t) => t.op >= 0);
    empty.style.display = seen.length ? 'none' : '';
    let lit = 0, assigned = 0;
    syncList(tbody, trains, (t) => t.train, makeRow, (tr, t) => {
      const c = tr._p.cells;
      setText(c[0], String(t.train).padStart(2, '0'));
      if (t.op < 0) setText(c[1], '-');
      else if (t.op === 0) setText(c[1], '割り当てなし');
      else setText(c[1], `運用 ${String(t.op).padStart(2, '0')}`);
      setClass(c[1], t.op === 0 ? 'l omnop0' : 'l');
      if (t.op > 0) assigned++;
      const on = t.flag_t_sec > 0 && now - t.flag_t_sec < FLAG_ON_SEC;
      if (on) lit++;
      setClass(tr._p.dot, `omnflag${on ? ' on' : (t.flag_t_sec > 0 ? ' recent' : '')}`);
      setText(tr._p.ft, on ? (t.flag ? '点灯' : '点灯（消えている間）') : (t.flag_t_sec > 0 ? `最後 ${hms(t.flag_t_sec)}` : ''));
      setText(c[3], t.flag_on_t_sec > 0 ? `${hms(t.flag_on_t_sec)} から ${dur(t.flag_t_sec - t.flag_on_t_sec)}` : '-');
      setText(c[4], t.op_t_sec > 0 ? hms(t.op_t_sec) : '-');
      setText(c[5], t.last_t_sec > 0 ? hms(t.last_t_sec) : '-');
      setText(c[6], String(t.polls || 0));
      setText(c[7], t.op_raw || '');
      setClass(tr, t.op < 0 ? 'dim' : '');
    });
    const parts = [];
    if (st && st.net_time) parts.push(`網の時刻 ${st.net_time}`);
    if (st && st.sf_pos >= 0) parts.push(`スーパーフレーム ${st.sf_pos}/27`);
    if (seen.length) parts.push(`運用中 ${assigned} 編成・旗 ${lit}`);
    setText(sub, parts.join('・'));
  }

  store.on(TOPIC.stations, draw);
  store.on(TOPIC.selection, draw);
  draw();
}
