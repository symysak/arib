import { el, setText, syncList } from '../dom.js';
import { hms, hmsMilli } from '../time.js';
import { fit, COLOR } from '../draw.js';
import { T, msgKey } from '../std28.js';
import { METHOD, METHOD_COLOR, put } from '../s28util.js';

export function init(store) {
  const body = document.getElementById('detail-body');
  const sub = document.getElementById('detail-sub');

  const cons = el('canvas', { style: 'width:96px;height:96px;border-right:1px solid var(--s28-line);display:block' });
  const bar = el('span', { class: 'bar' });
  const barTxt = el('span', { class: 'mono' });
  const trend = el('canvas', { style: 'width:100%;height:54px;display:block' });
  const sigTxt = el('div', { class: 'mono muted', style: 'white-space:nowrap;overflow:hidden;text-overflow:ellipsis' });
  const top = el('div', { style: 'display:grid;grid-template-columns:96px minmax(0,1fr);border-bottom:1px solid var(--s28-line)' }, [
    cons,
    el('div', { style: 'padding:2px 4px;min-width:0' }, [
      el('div', { style: 'display:flex;gap:6px;align-items:center;white-space:nowrap' }, ['検波', bar, barTxt]), trend, sigTxt]),
  ]);

  const flowHead = el('div', { class: 'ph sub2' });
  const ladBtn = el('span', { class: 'btn28', text: 'ラダー' });
  const tabBtn = el('span', { class: 'btn28', text: '表' });
  flowHead.append('流れ', ladBtn, tabBtn, el('span', { text: '行を押すと情報要素を全部開く' }));
  const flow = el('table', { class: 'ladder mono' });
  const flowBody = el('tbody');
  flow.append(el('colgroup', {}, [el('col', { style: 'width:62px' }), el('col'), el('col', { style: 'width:16px' }), el('col')]), flowBody);
  const flowBox = el('div', { style: 'max-height:210px;overflow-y:auto;overflow-x:hidden' }, [flow]);
  const setMode = (lad) => {
    store.state.s28.ladder = lad;
    ladBtn.classList.toggle('on', lad);
    tabBtn.classList.toggle('on', !lad);
    drawFlow();
  };
  ladBtn.addEventListener('click', () => setMode(true));
  tabBtn.addEventListener('click', () => setMode(false));

  const openHead = el('div', { class: 'ph sub2' });
  const openTb = el('tbody');
  const openTable = el('table', { class: 'kv2 mono' }, [el('colgroup', {}, [el('col', { style: 'width:110px' }), el('col')]), openTb]);

  const treeHead = el('div', { class: 'ph sub2' });
  const tree = el('div', { class: 'mono tree', style: 'padding:2px 4px;font-size:10.5px' });
  const hexHead = el('div', { class: 'ph sub2', text: '16 進' });
  hexHead.append(el('span', { text: '木で選んだ欄に色' }));
  const hex = el('div', { style: 'padding:2px 4px;font-size:10.5px;line-height:1.5' });

  body.append(top, flowHead, flowBox, openHead, openTable, treeHead, tree, hexHead, hex);
  setMode(true);

  let selNode = -1;
  const closed = new Set();
  let treeKey = '';

  function msgsOf(c) {
    const s = store.state;
    const out = [];
    for (const r of s.ext[T.l3] || []) {
      if (r.idx === c.idx && r.call === c.no) out.push({ kind: 'l3', r });
    }
    if (c.ps) {
      const end = c.open ? Infinity : c.end_t_sec + 2;
      for (const r of s.ext[T.lcch] || []) {
        if (r.ps === c.ps && r.t_sec >= c.t_sec - 10 && r.t_sec <= end) out.push({ kind: 'lcch', r });
      }
    }
    out.sort((a, b) => a.r.t_sec - b.r.t_sec);
    return out;
  }

  function drawTop(c) {
    const m = c.methods || {};
    const tot = METHOD.reduce((a, k) => a + (m[k] || 0), 0) || 1;
    bar.replaceChildren(...METHOD.map((k, i) => el('i', { style: `width:${(100 * (m[k] || 0)) / tot}%;background:${METHOD_COLOR[i]}` })));
    setText(barTxt, METHOD.map((k, i) => `${['同', '差', 'C', '外'][i]}${Math.round((100 * (m[k] || 0)) / tot)}`).join(' '));
    setText(sigTxt, `SN ${(c.snr_db || 0).toFixed(1)} dB（下 ${(c.snr_down_db || 0).toFixed(1)}・上 ${(c.snr_up_db || 0).toFixed(1)}）ずれ ${c.cfo_hz >= 0 ? '+' : ''}${(c.cfo_hz || 0).toFixed(0)} Hz`);
    {
      const { g, w, h } = fit(trend);
      g.fillStyle = COLOR.bg(); g.fillRect(0, 0, w, h);
      const pts = c.trend || [];
      if (pts.length > 1) {
        const t0 = pts[0].t, t1 = pts[pts.length - 1].t;
        const xs = (t) => ((t - t0) / Math.max(1e-6, t1 - t0)) * (w - 2) + 1;
        const plot = (key, lo, hi, color) => {
          g.strokeStyle = color; g.lineWidth = 1.2; g.beginPath();
          pts.forEach((p, i) => {
            const y = h - 2 - ((Math.max(lo, Math.min(hi, p[key])) - lo) / (hi - lo)) * (h - 4);
            if (i) g.lineTo(xs(p.t), y); else g.moveTo(xs(p.t), y);
          });
          g.stroke();
        };
        const cf = pts.map((p) => p.cfo);
        const cmin = Math.min(...cf) - 50, cmax = Math.max(...cf) + 50;
        plot('snr', 0, 30, '#1d9e75');
        plot('cfo', cmin, cmax, '#ba7517');
      }
      g.font = '10px sans-serif';
      g.fillStyle = '#1d9e75'; g.fillText('SN', 2, 9);
      g.fillStyle = '#ba7517'; g.fillText('ずれ', 2, h - 2);
    }
    drawCons(c);
  }

  function drawCons(c) {
    const { g, w, h } = fit(cons);
    g.fillStyle = COLOR.bg(); g.fillRect(0, 0, w, h);
    g.strokeStyle = '#ddd'; g.beginPath(); g.arc(w / 2, h / 2, w * 0.38, 0, 2 * Math.PI); g.stroke();
    const k = c && store.state.s28.cons[c.idx];
    if (!k || !k.points) return;
    const p = k.points;
    let a = 0;
    for (let i = 0; i < p.length; i += 2) a += Math.hypot(p[i], p[i + 1]);
    const sc = (w * 0.38) / Math.max(1e-9, a / (p.length / 2));
    g.fillStyle = k.method === '同期' ? '#1d9e75' : '#534AB7';
    for (let i = 0; i < p.length; i += 2) g.fillRect(w / 2 + p[i] * sc - 1, h / 2 - p[i + 1] * sc - 1, 2, 2);
    cons.title = `${hmsMilli(k.t_sec)} スロット ${k.slot}・${k.ch}・${k.method}`;
  }

  function drawFlow() {
    const c = store.s28call();
    const items = c ? msgsOf(c) : [];
    const lad = store.state.s28.ladder;
    const selK = store.state.s28.msg;
    const t0 = c ? c.t_sec : 0;
    const head = { k: '_head' };
    syncList(flowBody, [head, ...items.map((x) => ({ k: msgKey(x.kind, x.r), x }))], (it) => it.k, () => {
      const tr = el('tr');
      tr._c = [el('td', { class: 'muted' }), el('td'), el('td', { class: 'ar' }), el('td')];
      tr.append(...tr._c);
      tr.addEventListener('click', () => { if (tr._k && tr._k !== '_head') store.s28pickMsg(tr._k); });
      return tr;
    }, (tr, it) => {
      tr._k = it.k;
      const d = tr._c;
      if (it.k === '_head') {
        put(d[0], lad ? 's' : '時刻'); put(d[1], lad ? 'CS → PS' : '向き・層'); put(d[2], ''); put(d[3], lad ? 'PS → CS' : 'メッセージ');
        d[1].style.textAlign = lad ? 'right' : 'left';
        for (const x of d) x.classList.add('muted');
        return;
      }
      const r = it.x.r;
      const name = (it.x.kind === 'lcch' ? `${r.ch} ` : `${r.proto} `) + r.name;
      const down = r.dir === '下り';
      put(d[0], lad ? (r.t_sec - t0).toFixed(3) : hms(r.t_sec));
      if (lad) {
        put(d[1], down ? name : '');
        put(d[2], down ? '→' : '←');
        put(d[3], down ? '' : name);
        d[1].style.textAlign = 'right';
      } else {
        put(d[1], `${down ? '↓' : '↑'} ${it.x.kind === 'lcch' ? 'LCCH' : r.via}`);
        put(d[2], '');
        put(d[3], name);
        d[1].style.textAlign = 'left';
      }
      tr.className = it.k === selK ? 'sel' : '';
    });
  }

  function drawOpen() {
    const m = store.s28msg();
    if (!m) {
      setText(openHead, '開いた行');
      openTb.replaceChildren();
      return;
    }
    const r = m.r;
    setText(openHead, `開いた行: ${m.kind === 'l3' ? `${r.proto} ${r.name}（${r.dir} ${r.via} ${hmsMilli(r.t_sec)}）` : `${r.ch} ${r.name}（${r.dir} ${hmsMilli(r.t_sec)}）`}`);
    const rows = [];
    if (m.kind === 'l3') {
      if (r.call_ref >= 0) rows.push(['呼番号', String(r.call_ref)]);
      for (const ie of r.ies || []) {
        if (!(ie.fields || []).length) rows.push([ie.name, ie.hex]);
        for (const f of ie.fields || []) rows.push([f.name === ie.name ? f.name : `${ie.name}・${f.name}`, f.value]);
      }
      for (const n of r.notes || []) rows.push(['⚠', n]);
    } else {
      if (r.cs) rows.push(['CS-ID', r.cs]);
      if (r.ps) rows.push(['PS-ID', r.ps]);
      for (const f of r.fields || []) rows.push([f.name, f.value]);
      for (const n of r.notes || []) rows.push(['注', n]);
    }
    openTb.replaceChildren(...rows.map(([a, b]) => el('tr', {}, [el('td', { text: a, title: a }), el('td', { text: b, title: b })])));
  }

  function drawTree() {
    const m = store.s28msg();
    if (!m || !m.r.dis) {
      setText(treeHead, '解析（メッセージで行を選ぶ）');
      tree.replaceChildren();
      hex.replaceChildren();
      return;
    }
    const r = m.r;
    const key = store.state.s28.msg;
    if (key !== treeKey) {
      treeKey = key;
      selNode = -1;
      closed.clear();
    }
    treeHead.replaceChildren('解析', el('span', { text: `${hmsMilli(r.t_sec)} ${r.carrier || r.mhz.toFixed(2)} 番 S${r.slot} ${r.dir} ${m.kind === 'l3' ? r.via : r.ch}・▸ を押すと閉じる / 開く` }));
    const nodes = r.dis.tree || [];
    const kids = nodes.map((n, i) => i + 1 < nodes.length && nodes[i + 1].d > n.d);
    const rows = [];
    let hideBelow = Infinity;
    nodes.forEach((n, i) => {
      if (n.d > hideBelow) return;
      hideBelow = Infinity;
      if (kids[i] && closed.has(i)) hideBelow = n.d;
      const tw = el('span', { class: 'tw', text: kids[i] ? (closed.has(i) ? '▸' : '▾') : '' });
      const row = el('div', { class: i === selNode ? 'on' : '', style: `padding-left:${n.d * 14}px` }, [tw, el('b', { text: n.name, style: 'font-weight:500' })]);
      if (n.value) row.append(': ', el('span', { class: 'v', text: n.value }));
      if (n.desc) row.append(' ', el('span', { class: 'd', text: n.desc }));
      row.title = `${n.name}${n.value ? `: ${n.value}` : ''}${n.desc ? ` ${n.desc}` : ''}${n.len ? `（${n.dump} ビット ${n.off}〜${n.off + n.len - 1}）` : ''}`;
      tw.addEventListener('click', (e) => { e.stopPropagation(); if (closed.has(i)) closed.delete(i); else closed.add(i); drawTree(); });
      row.addEventListener('click', () => { selNode = i; drawTree(); });
      rows.push(row);
    });
    tree.replaceChildren(...rows);
    drawHex(r.dis, nodes[selNode]);
  }

  function drawHex(dis, node) {
    const out = [];
    for (const d of dis.dumps || []) {
      const bytes = d.hex.match(/../g) || [];
      const g = el('div', { class: 'hx' });
      const on = node && node.dump === d.name && node.len > 0;
      const b0 = on ? Math.floor(node.off / 8) : -1, b1 = on ? Math.floor((node.off + node.len - 1) / 8) : -2;
      bytes.forEach((b, i) => {
        if (i % 16 === 0) g.append(el('span', { class: 'lb', text: i === 0 ? d.name.toUpperCase() : `+${i.toString(16).toUpperCase()}` }));
        g.append(el('span', { class: i >= b0 && i <= b1 ? 'h' : '', text: b, title: `${d.label} オクテット ${i}` }));
      });
      out.push(g);
      out.push(el('div', { class: 'muted', text: `${d.label}・${d.bits} ビット${on ? `・色 = ${node.name}（ビット ${node.off}〜${node.off + node.len - 1}）` : ''}`,
        style: 'white-space:nowrap;overflow:hidden;text-overflow:ellipsis;margin-bottom:2px' }));
    }
    hex.replaceChildren(...out);
  }

  function draw() {
    const c = store.s28call();
    if (!c) {
      setText(sub, '通話を選んでください');
    } else {
      setText(sub, `${c.purpose === '位置登録' ? '位置登録' : '通話'} #${c.no}・PS ${c.ps || '?'} ⇄ CS ${c.cs || '?'}・${c.carrier || c.mhz.toFixed(2)} 番 S${c.pair + 1}${c.key ? `・秘話 ${c.key}` : ''}${c.follow ? `・${c.follow}` : ''}`);
      drawTop(c);
    }
    drawFlow();
  }

  store.on(T.sel, draw);
  store.on(T.call, draw);
  store.on(T.l3, drawFlow);
  store.on(T.lcch, drawFlow);
  store.on(T.cons, () => drawCons(store.s28call()));
  store.on(T.msg, () => { drawFlow(); drawOpen(); drawTree(); });
  draw();
  drawOpen();
  drawTree();
}
