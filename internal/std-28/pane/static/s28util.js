import { el, setText } from './dom.js';

const ABBR = { BCCH: 'BC', PCH: 'PC', SCCH: 'SC', 'USCCH(1)': 'U1', 'USCCH(2)': 'U2', '同期バースト': 'SY', 'USPCH(2)': 'P2',
  TCH: 'TC', FACCH: 'FA', 'USPCH(1)': 'P1', TCH2: 'T2', VOX: 'VX' };
export const abbr = (ch) => ABBR[ch] || (ch ? ch.slice(0, 2) : '');

export function slotClass(ch, direct) {
  if (!ch) return 's-bad';
  if (direct) return 's-dir';
  if (ch === 'FACCH') return 's-fac';
  if (ch === '同期バースト') return 's-sync';
  if (['BCCH', 'PCH', 'SCCH', 'USCCH(1)', 'USCCH(2)'].includes(ch)) return 's-ctl';
  return 's-tch';
}

export const METHOD = ['同期', '差動', 'Chase', 'CRC 外れ'];
export const methodDot = (m) => `m${Math.max(0, METHOD.indexOf(m))}`;
export const METHOD_COLOR = ['var(--s28-tch)', 'var(--s28-diff)', 'var(--s28-chase)', 'var(--s28-bad)'];

export function useColor(n) {
  if (n === 12 || n === 18) return '#534AB7';
  if (n === 4 || n === 7 || n === 9) return '#854F0B';
  return '';
}

export function table(host, cols, cls = '') {
  const tb = el('tbody');
  const cg = el('colgroup', {}, cols.map(([, w]) => el('col', w ? { style: `width:${typeof w === 'string' ? `calc(${w}ch + 9px)` : `${w}px`}` } : {})));
  const th = el('thead', {}, [el('tr', {}, cols.map(([h, , c]) => el('th', c ? { text: h, class: c } : { text: h })))]);
  host.appendChild(el('table', { class: cls }, [cg, th, tb]));
  return tb;
}

export function cells(tr, cols) {
  tr._c = cols.map(([, , c]) => { const d = el('td', c ? { class: c } : {}); tr.appendChild(d); return d; });
  return tr._c;
}

export function put(td, text) {
  const t = text == null ? '' : String(text);
  if (td._t === t) return;
  td._t = t;
  setText(td, t);
  td.title = t;
}

export const pct = (a, b) => (b > 0 ? `${Math.round((100 * a) / b)}%` : '-');
export const sec = (s) => (s >= 60 ? `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, '0')}` : `${s.toFixed(0)}s`);
