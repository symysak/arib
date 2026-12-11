import { TOPIC } from '../store.js';
import { el, setText } from '../dom.js';
import { T } from '../std28.js';

export function init(store) {
  const host = document.getElementById('s28-head');
  const v = {};
  const add = (k, label) => {
    if (label) host.append(el('span', { class: 'k', text: label }));
    v[k] = el('span', { class: 'v' });
    host.append(v[k]);
  };
  host.append(el('b', { text: 'std-28' }));
  add('input', '入力');
  add('watch', '見張り');
  add('live', '動作');
  add('cs', 'CS');
  add('calls', '通話');
  add('direct', '直接');
  add('crc', 'CRC');
  add('lost', '取りこぼし');
  add('rec', '録音');
  add('cpu', 'CPU');

  function draw() {
    const s = store.state;
    const m = s.meta || {};
    const ins = m.inputs && m.inputs.length ? m.inputs : [{ input: m.input, center_mhz: m.center_mhz, sample_rate: m.sample_rate }];
    setText(v.input, ins.map((i) => `${i.input || '-'} @${(i.center_mhz || 0).toFixed(2)} MHz ${((i.sample_rate || 0) / 1e6).toFixed(2)} MS/s`).join('・')
      + (m.finished ? '（終端）' : ''));
    v.input.title = v.input.textContent;
    const st = s.stations.filter((x) => x.watched !== false);
    setText(v.watch, `${st.length} 波`);
    setText(v.live, `${st.filter((x) => x.synced).length} 波`);
    setText(v.cs, String((s.ext[T.cs] || []).length));
    const open = (s.ext[T.call] || []).filter((c) => c.open);
    setText(v.calls, String(open.length));
    setText(v.direct, String(open.filter((c) => c.route === '直接').length));
    const tot = { 同期: 0, 差動: 0, Chase: 0, 'CRC 外れ': 0 };
    let lost = 0;
    for (const x of st) {
      for (const k of Object.keys(tot)) tot[k] += (x.methods && x.methods[k]) || 0;
      lost += x.overflows || 0;
    }
    const n = Object.values(tot).reduce((a, b) => a + b, 0) || 1;
    const p = (k) => Math.round((100 * tot[k]) / n);
    setText(v.crc, `同 ${p('同期')}% 差 ${p('差動')}% C ${p('Chase')}% 外 ${p('CRC 外れ')}%`);
    setText(v.lost, String(lost));
    v.lost.className = lost ? 'v bad' : 'v';
    setText(v.rec, `${s.recs.filter((r) => r.open).length} 本`);
    setText(v.cpu, m.cpu ? `${m.cpu.toFixed(0)}%` : '-');
  }
  for (const t of [TOPIC.meta, TOPIC.stations, TOPIC.activity, T.call, T.cs]) store.on(t, draw);
  draw();
}
