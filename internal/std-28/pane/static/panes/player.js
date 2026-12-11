import { el, setText } from '../dom.js';
import { T, callKey } from '../std28.js';

const JITTER = 0.4;
const MAX_BUFFER = 2.5;

export function init(store) {
  const host = document.getElementById('player');
  const btn = el('span', { class: 'btn28', text: '音声 停止中' });
  const vol = el('input', { type: 'range', min: '0', max: '300', value: '100', style: 'width:70px;height:12px' });
  const info = el('span', { class: 'mono' });
  host.append(btn, '音量', vol, info);
  let ctx = null, gain = null, recv = 0, drops = 0;
  const streams = new Map();
  const client = Math.random().toString(36).slice(2) + Date.now().toString(36);
  let mine = new Set();

  function ensure() {
    if (!ctx) {
      ctx = new (window.AudioContext || window.webkitAudioContext)();
      gain = ctx.createGain();
      gain.gain.value = Number(vol.value) / 100;
      gain.connect(ctx.destination);
    }
    ctx.resume().catch(() => {});
  }
  vol.addEventListener('input', () => { if (gain) gain.gain.value = Number(vol.value) / 100; });
  btn.addEventListener('click', () => {
    if (ctx && ctx.state === 'running') ctx.suspend(); else ensure();
    setTimeout(status, 50);
  });

  function push(id, pcm, rate) {
    recv += pcm.length / rate;
    if (!ctx || ctx.state !== 'running') return;
    let st = streams.get(id);
    if (!st) { st = { head: 0, pend: [] }; streams.set(id, st); }
    const buf = ctx.createBuffer(1, pcm.length, rate);
    const ch = buf.getChannelData(0);
    for (let i = 0; i < pcm.length; i++) ch[i] = pcm[i] / 32768;
    const now = ctx.currentTime;
    if (st.head < now + 0.02) st.head = now + JITTER;
    if (st.head - now > MAX_BUFFER) {
      for (const p of st.pend.splice(0)) if (p.at > now) { try { p.node.stop(); } catch {  } }
      st.head = now + JITTER;
      drops++;
    }
    const node = ctx.createBufferSource();
    node.buffer = buf;
    node.connect(gain);
    node.start(st.head);
    st.pend.push({ node, at: st.head });
    st.head += buf.duration;
    while (st.pend.length && st.pend[0].at < now) st.pend.shift();
  }

  function connect() {
    const ws = new WebSocket(new URL('ws/audio', location.href).href.replace(/^http/, 'ws'));
    ws.binaryType = 'arraybuffer';
    ws.onmessage = (e) => {
      const dv = new DataView(e.data);
      if (dv.byteLength < 12) return;
      const id = dv.getUint16(8, true);
      if (!mine.has(id)) return;
      push(id, new Int16Array(e.data, 12), dv.getUint16(10, true) || 8000);
    };
    ws.onclose = () => setTimeout(connect, 1000);
    ws.onerror = () => ws.close();
  }
  connect();

  let sent = '';
  async function sync(force) {
    const s = store.state.s28;
    const calls = store.s28calls();
    const byKey = new Map(calls.map((c) => [callKey(c), c]));
    for (const k of [...s.listen]) { const c = byKey.get(k); if (c && !c.open) s.listen.delete(k); }
    const list = [...s.listen].map((k) => byKey.get(k)).filter(Boolean).map((c) => ({ idx: c.idx, no: c.no }));
    const body = JSON.stringify({ client, calls: list });
    if (body === sent && !force) return;
    sent = body;
    try {
      const r = await fetch('api/listen', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body });
      const j = await r.json();
      mine = new Set((j.calls || []).map((c) => c.stream).filter(Boolean));
    } catch { sent = ''; }
  }
  function status() {
    const on = ctx && ctx.state === 'running';
    setText(btn, on ? '音声 再生中' : '音声 停止中');
    btn.classList.toggle('on', !!on);
    let buf = 0;
    if (ctx) for (const st of streams.values()) buf = Math.max(buf, st.head - ctx.currentTime);
    setText(info, `${store.state.s28.listen.size} 本・受信 ${recv.toFixed(0)} 秒・遅れ ${Math.max(0, buf).toFixed(2)} 秒${drops ? `・破棄 ${drops}` : ''}`);
  }
  store.on(T.listen, () => { ensure(); sync(false); status(); });
  store.on(T.call, () => sync(false));
  setInterval(() => sync(true), 5000);
  setInterval(status, 500);
  status();
}
