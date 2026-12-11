import { TOPIC } from '../store.js';
import { el, setText } from '../dom.js';
import { mountScope } from '../scope.js';
import { slotClass, useColor } from '../s28util.js';

const CELL = { 's-ctl': '#AFA9EC', 's-tch': '#5DCAA5', 's-fac': '#2fb589', 's-dir': '#EF9F27', 's-sync': '#85B7EB', 's-bad': '#f0b4b3' };

export function init(store) {
  const body = document.getElementById('band-body');
  const sub = document.getElementById('band-sub');
  const gainHost = document.getElementById('band-gain');
  let lastSt = [];
  const sc = mountScope(body, 'in0', {
    height: 118, bottom: 30, noReadout: true, axis: false, dbMin: -100, dbMax: 0,
    overlay(g, box, s, xOf) {
      const now = store.state.lastT;
      const stations = lastSt;
      if (!stations.length) return;
      const cw = Math.abs(xOf(300e3) - xOf(0));
      const y0 = box.plotH + 3;
      g.fillStyle = '#ffffff';
      g.fillRect(0, box.plotH, box.w, box.h - box.plotH);
      g.strokeStyle = '#d9d8d2';
      g.beginPath(); g.moveTo(0, box.plotH + 0.5); g.lineTo(box.w, box.plotH + 0.5); g.stroke();
      for (const st of stations) {
        const x = xOf(st.mhz * 1e6) - cw / 2;
        if (x + cw < 0 || x > box.w) continue;
        const w8 = Math.max(1, (cw - 2) / 8);
        for (let j = 0; j < 8; j++) {
          const sl = (st.slots || [])[j] || {};
          let col = '#ecebe6';
          if (sl.t_sec && now - sl.t_sec < 1.0) col = CELL[slotClass(sl.ch, false)] || '#ecebe6';
          g.fillStyle = col;
          g.fillRect(x + 1 + j * w8 + (j >= 4 ? 1 : 0), y0, Math.max(1, w8 - 0.6), 12);
        }
        g.fillStyle = useColor(st.carrier) || '#666';
        g.font = '10px ui-monospace, monospace';
        const t = st.carrier ? String(st.carrier) : st.mhz.toFixed(2);
        g.fillText(t, x + cw / 2 - g.measureText(t).width / 2, box.h - 3);
      }
    },
    onData(s) {
      setText(sub, `${((s.center_hz - s.sample_rate / 2) / 1e6).toFixed(2)}–${((s.center_hz + s.sample_rate / 2) / 1e6).toFixed(2)} MHz・スペクトル（上）・キャリアごとの 8 スロット（左 4 下り・右 4 上り）・番号の色 = 用途`);
      drawGain(s);
    },
  });

  const slider = el('input', { type: 'range', min: '-3', max: '71', step: '0.1' });
  const gv = el('b');
  const agc = el('input', { type: 'checkbox' });
  const rms = el('b'), peak = el('b'), clip = el('b');
  gainHost.append('利得', slider, gv, el('label', {}, [agc, 'AGC']), '実効', rms, '尖頭', peak, '張り付き', clip);
  let inited = false, timer = 0, controllable = true;
  const send = () => {
    clearTimeout(timer);
    timer = setTimeout(async () => {
      try {
        const res = await fetch('api/inputs/in0/gain', { method: 'POST', headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ gain_db: Number(slider.value), agc: agc.checked }) });
        gv.title = res.ok ? '' : (await res.text()).trim();
        gv.className = res.ok ? '' : 'bad';
      } catch (e) { gv.title = String(e); }
    }, 150);
  };
  slider.addEventListener('input', () => { setText(gv, `${Number(slider.value).toFixed(1)} dB`); send(); });
  agc.addEventListener('change', send);
  async function status() {
    try {
      const res = await fetch('api/inputs');
      const a = await res.json();
      const st = a && a[0] && a[0].status;
      if (!st) return;
      controllable = st.controllable && !st.done;
      slider.disabled = agc.disabled = !controllable;
      gainHost.title = controllable ? '' : '入力は利得を変えられない（rtltcp://・pluto://・sdrsharp:// だけ）';
      if (!inited) {
        slider.value = String(st.gain_db);
        agc.checked = !!st.agc;
        setText(gv, st.agc ? 'AGC' : `${st.gain_db.toFixed(1)} dB`);
        inited = true;
      }
    } catch {  }
  }
  function drawGain(s) {
    const pf = (v) => (v >= 0.01 ? `${(v * 100).toFixed(1)}%` : v > 0 ? `${(v * 100).toFixed(3)}%` : '0%');
    setText(rms, `${s.rms_db.toFixed(1)}`);
    setText(peak, `${s.peak_db.toFixed(1)} dBFS`);
    peak.className = s.peak_db > -1 ? 'bad' : '';
    setText(clip, `I ${pf(s.clip_i)} Q ${pf(s.clip_q)}`);
    clip.className = Math.max(s.clip_i, s.clip_q) > 1e-4 ? 'bad' : '';
  }
  setInterval(status, 2000);
  status();
  store.on(TOPIC.stations, (s) => { lastSt = s.stations.filter((x) => x.watched !== false); sc.redraw(); });
}
