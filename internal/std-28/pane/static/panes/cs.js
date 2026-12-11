import { el, syncList } from '../dom.js';
import { T } from '../std28.js';
import { table, cells, put, sec } from '../s28util.js';

const STALE = 60;
const COLS = [['呼出符号', '9'], ['付加', '4', 'r'], ['制御', '5'], ['キャリア', 70], ['LCCH', 0], ['PS', '3', 'r'], ['通話', '3', 'r'], ['最終', '5', 'r']];

export function init(store) {
  const body = document.getElementById('cs-body');
  const sub = document.getElementById('cs-sub');
  const tb = table(body, COLS);
  function makeRow() {
    const tr = el('tr');
    cells(tr, COLS);
    return tr;
  }
  function draw() {
    const s = store.state;
    const all = (s.ext[T.cs] || []).slice().sort((a, b) => (a.public - b.public) || String(a.system).localeCompare(String(b.system))
      || (a.add - b.add) || a.cs.localeCompare(b.cs));
    const live = all.filter((r) => s.lastT - r.last_t_sec < STALE).length;
    sub.textContent = `${all.length} 局（直近 ${STALE} 秒に見た ${live} 局）`;
    const call = store.s28call();
    syncList(tb, all, (r) => r.cs, makeRow, (tr, r) => {
      const c = tr._c;
      put(c[0], r.public ? '公衆' : r.system);
      c[0].title = `${r.cs}・${r.text}`;
      put(c[1], r.public ? '' : r.add);
      put(c[2], (r.controls || []).join(','));
      put(c[3], (r.carriers || []).join(','));
      put(c[4], r.radio || '');
      put(c[5], r.ps);
      put(c[6], r.calls);
      put(c[7], sec(Math.max(0, s.lastT - r.last_t_sec)));
      tr.className = call && call.cs === r.cs ? 'sel' : s.lastT - r.last_t_sec >= STALE ? 'end' : '';
    });
  }
  for (const t of [T.cs, T.sel]) store.on(t, draw);
  setInterval(draw, 1000);
  draw();
}
