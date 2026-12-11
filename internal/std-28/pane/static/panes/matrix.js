import { TOPIC } from '../store.js';
import { el, setText, setClass, syncList } from '../dom.js';
import { abbr, slotClass, methodDot, useColor, table, cells, put } from '../s28util.js';

const COLS = [['番号', '3'], ['MHz', '7'], ['CS', '11'], ...['下1', '下2', '下3', '下4', '上1', '上2', '上3', '上4'].map((h) => [h, 0])];
const FRESH = 1.5;
const HOLD = 120;

export function init(store) {
  const body = document.getElementById('mx-body');
  const tb = table(body, COLS);
  let activeOnly = true;
  const sub = document.getElementById('mx-sub');
  const tog = el('span', { class: 'tag on', text: '受信のあるキャリアだけ' });
  tog.title = `直近 ${HOLD} 秒に何か受けたキャリアと 12・18・選択局だけを出す。外すと監視している全キャリア`;
  tog.addEventListener('click', () => { activeOnly = !activeOnly; tog.classList.toggle('on', activeOnly); draw(store.state); });
  document.getElementById('mx-tools').appendChild(tog);

  function makeRow() {
    const tr = el('tr');
    const c = cells(tr, COLS);
    tr._s = [];
    for (let j = 0; j < 8; j++) {
      const sp = el('span', { class: 'c s-no' });
      const tx = document.createTextNode('');
      const dot = el('span', { class: 'm' });
      sp.append(tx, dot);
      c[3 + j].appendChild(sp);
      tr._s.push({ sp, tx, dot });
    }
    tr.addEventListener('click', () => { if (tr._st) store.select(tr._st.idx); });
    return tr;
  }

  function draw(s) {
    const now = s.lastT;
    const all = s.stations.filter((x) => x.watched !== false);
    const st = activeOnly ? all.filter((x) => x.carrier === 12 || x.carrier === 18 || x.idx === s.selected
      || (x.slots || []).some((sl) => sl && sl.t_sec && now - sl.t_sec < HOLD)) : all;
    setText(sub, `${st.length}/${all.length} 本`);
    syncList(tb, st, (x) => String(x.idx), makeRow, (tr, x) => {
      tr._st = x;
      const c = tr._c;
      put(c[0], x.carrier || '-');
      c[0].style.color = useColor(x.carrier);
      put(c[1], x.mhz.toFixed(2));
      const cs = (x.cs && x.cs[0]) ? x.cs[0].cs.slice(0, 7) : '';
      put(c[2], cs);
      c[2].title = (x.cs || []).map((k) => `${k.cs} ${k.text}（${k.n}）`).join('\n') || '';
      for (let j = 0; j < 8; j++) {
        const sl = (x.slots || [])[j] || {};
        const p = tr._s[j];
        const fresh = sl.t_sec && now - sl.t_sec < FRESH;
        if (!fresh) {
          setClass(p.sp, 'c s-no');
          if (p.tx.data) p.tx.data = '';
          setClass(p.dot, '');
          p.sp.title = '';
          continue;
        }
        setClass(p.sp, `c ${slotClass(sl.ch, false)}`);
        const t = `${abbr(sl.ch) || '??'}${Math.round(sl.snr_db)}`;
        if (p.tx.data !== t) p.tx.data = t;
        setClass(p.dot, `m ${methodDot(sl.method)}`);
        p.sp.title = `${sl.dir} スロット ${j}・${sl.ch || '?'}・${sl.method}・SN ${sl.snr_db.toFixed(1)} dB・ずれ ${sl.cfo_hz.toFixed(0)} Hz`
          + `・CRC ${sl.ok}/${sl.n}${sl.cs ? `・CS ${sl.cs}` : ''}${sl.ps ? `・PS ${sl.ps}` : ''}${sl.call ? `・通話 #${sl.call}` : ''}${sl.privacy ? '・秘話' : ''}`;
      }
      setClass(tr, store.marked(x.idx) ? 'sel' : '');
    });
  }
  store.on(TOPIC.stations, draw);
  store.on(TOPIC.selection, draw);
  draw(store.state);
}
