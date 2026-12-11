import { el, setText, syncList } from '../dom.js';
import { hms } from '../time.js';
import { T, callKey } from '../std28.js';
import { recURL, KIND } from '../rec.js';
import { table, cells, put, pct, sec } from '../s28util.js';

const COLS = [['♪', 18], ['#', 30], ['開始', '8'], ['経過', '6'], ['経路', 30], ['CS', 84], ['PS-ID', 62], ['PS 番号', 66], ['発', 0], ['着', 0],
  ['キャリア/S', 64], ['秘話', '7'], ['状態', 58], ['CRC', 38, 'r'], ['SN', 36, 'r'], ['最後のメッセージ', 0, 'sans']];
const STATE = { 通話中: 'st-talk', 呼出: 'st-ring', 呼設定: 'st-setup', 確立中: 'st-setup', 位置登録: 'st-reg', 解放: 'st-rel' };
const MAX_ENDED = 150;
const isReg = (c) => c.purpose === '位置登録';

export function init(store) {
  const body = document.getElementById('calls-body');
  const sub = document.getElementById('calls-sub');
  const tb = table(body, COLS);
  let showReg = true;
  const regTog = el('span', { class: 'tag on', text: '位置登録も出す' });
  regTog.title = '位置登録の回線（声は流れない）も一覧に出す。外すと隠す';
  regTog.addEventListener('click', () => { showReg = !showReg; regTog.classList.toggle('on', showReg); draw(); });
  document.getElementById('calls-tools').appendChild(regTog);
  const player = new Audio();
  let playing = '';
  player.addEventListener('ended', () => { playing = ''; draw(); });
  player.addEventListener('error', () => { playing = ''; draw(); });
  function play(c) {
    const k = callKey(c);
    if (playing === k) { player.pause(); playing = ''; draw(); return; }
    player.src = recURL('audio', c.name, KIND.audio);
    player.play().catch(() => { playing = ''; draw(); });
    playing = k;
    draw();
  }

  function makeRow() {
    const tr = el('tr');
    const c = cells(tr, COLS);
    tr._pill = el('span', { class: 'pill' });
    c[12].appendChild(tr._pill);
    c[0].style.cursor = 'pointer';
    c[0].addEventListener('click', (e) => {
      e.stopPropagation();
      const c0 = tr._c0;
      if (!c0) return;
      if (c0.open) store.s28toggleListen(c0); else if (c0.audio && c0.name) play(c0);
    });
    tr.addEventListener('click', () => { if (tr._c0) store.s28pickCall(tr._c0); });
    return tr;
  }

  function draw() {
    const s = store.state;
    const all = s.ext[T.call] || [];
    const shown = showReg ? all : all.filter((c) => !isReg(c));
    const open = shown.filter((c) => c.open).sort((a, b) => b.t_sec - a.t_sec);
    const ended = shown.filter((c) => !c.open).sort((a, b) => b.end_t_sec - a.end_t_sec).slice(0, MAX_ENDED);
    const nReg = all.filter(isReg).length;
    setText(sub, `進行中 ${open.length}・終了 ${all.length - open.length}（うち位置登録 ${nReg}）・♪ = 鳴らす（選んだ通話だけ、複数で混ぜる）・▶ = 終わった通話の録音`);
    if (!s.s28.call && open.length) store.s28pickCall(open[0]);
    const now = s.lastT;
    const selKey = s.s28.call;
    const csName = new Map((s.ext[T.cs] || []).map((r) => [r.cs, r.public ? `公衆 ${r.cs}` : `${r.system}/${r.add}`]));
    syncList(tb, open.concat(ended), callKey, makeRow, (tr, c) => {
      tr._c0 = c;
      const k = callKey(c);
      const d = tr._c;
      if (c.open) {
        put(d[0], s.s28.listen.has(k) ? '♪' : '·');
        d[0].style.color = s.s28.listen.has(k) ? 'var(--crit)' : '';
        d[0].title = '♪ = 今の音声を鳴らす';
      } else {
        put(d[0], !(c.audio && c.name) ? '' : playing === k ? '■' : '▶');
        d[0].style.color = playing === k ? 'var(--crit)' : '';
        d[0].title = c.audio && c.name ? '録音した音声を再生（もう一度押すと止める）' : '音声の録音なし';
      }
      put(d[1], `#${c.no}`);
      put(d[2], hms(c.t_sec));
      put(d[3], sec(c.open ? Math.max(0, now - c.t_sec) : c.sec));
      put(d[4], c.route || 'CS');
      put(d[5], c.cs ? (csName.get(c.cs) || c.cs) : '—');
      put(d[6], c.ps || '—');
      put(d[7], c.ps_number || '—');
      put(d[8], c.calling || '—');
      put(d[9], c.called || '—');
      put(d[10], `${c.carrier || c.mhz.toFixed(2)} S${c.pair + 1}·S${c.pair + 5}`);
      put(d[11], c.key ? `鍵 ${c.key}` : '—');
      d[11].title = c.key ? `秘匿鍵 ${c.key}（${c.key_from}）` : '';
      const state = isReg(c) ? '位置登録' : c.open ? (c.state || '確立中') : (c.end_reason === '解放' || c.release ? '解放' : '終了');
      setText(tr._pill, state);
      tr._pill.className = `pill ${STATE[state] || 'st-rel'}`;
      tr._pill.title = c.open ? '' : `終わり: ${c.end_reason}${isReg(c) ? '（位置登録の回線。声は流れない）' : ''}`;
      const ok = (c.down_ok || 0) + (c.up_ok || 0);
      put(d[13], pct(ok, ok + (c.down_bad || 0) + (c.up_bad || 0)));
      put(d[14], c.snr_db ? c.snr_db.toFixed(1) : '-');
      put(d[15], c.last_msg || (c.follow ? `割当 ${c.follow}` : ''));
      tr.className = `${k === selKey ? 'sel' : ''} ${c.open ? '' : 'end'} ${isReg(c) ? 'reg' : ''}`;
    });
  }
  for (const t of [T.call, T.sel, T.listen]) store.on(t, draw);
  setInterval(draw, 1000);
  draw();
}
