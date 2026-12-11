import { store } from './store.js';

export const T = { call: 'std28call', l3: 'std28l3', lcch: 'std28lcch', cs: 'std28cs', cons: 'std28const', slots: 'std28slots',
  follow: 'std28follow', sel: 's28sel', msg: 's28msg', listen: 's28listen' };
const LIMIT = { msgs: 3000, calls: 400, slots: 4000 };

export const callKey = (c) => `${c.idx}/${c.no}/${c.t_sec.toFixed(3)}`;
export const msgKey = (kind, r) => `${kind}/${r.idx}/${r.no}`;

function upsert(api, type, rec, same, limit) {
  const a = api.state.ext[type] || (api.state.ext[type] = []);
  for (let i = a.length - 1; i >= 0 && i >= a.length - 400; i--) {
    if (same(a[i], rec)) { a[i] = rec; api.touch(type); return; }
  }
  a.push(rec);
  api.trim(a, limit);
  api.touch(type);
}

store.extend({
  topics: { s28sel: T.sel, s28msg: T.msg, s28listen: T.listen },
  state() {
    return { s28: { call: '', msg: '', listen: new Set(), ladder: true, tags: new Set(), cons: {} } };
  },
  events: {
    std28lcch(ev, api) { upsert(api, T.lcch, ev.data, (a, b) => a.idx === b.idx && a.no === b.no, LIMIT.msgs); },
    std28l3(ev, api) { upsert(api, T.l3, ev.data, (a, b) => a.idx === b.idx && a.no === b.no, LIMIT.msgs); },
    std28call(ev, api) { upsert(api, T.call, ev.data, (a, b) => a.idx === b.idx && a.no === b.no && a.t_sec === b.t_sec, LIMIT.calls); },
    std28cs(ev, api) { upsert(api, T.cs, ev.data, (a, b) => a.cs === b.cs, 500); },
    std28const(ev, api) { api.state.s28.cons[ev.data.idx] = ev.data; api.touch(T.cons); },
    std28slots(ev, api) {
      const a = api.state.ext[T.slots] || (api.state.ext[T.slots] = []);
      for (const it of ev.data.items || []) a.push(it);
      api.trim(a, LIMIT.slots);
      api.touch(T.slots);
    },
  },
  selected(idx) {
    fetch(`api/select?idx=${encodeURIComponent(idx)}`, { method: 'POST' }).catch(() => {});
  },
  methods: {
    s28() { return store.state.s28; },
    s28calls() { return store.state.ext[T.call] || []; },
    s28call() {
      const k = store.state.s28.call;
      const all = store.s28calls();
      return all.find((c) => callKey(c) === k) || null;
    },
    s28pickCall(c) {
      store.state.s28.call = c ? callKey(c) : '';
      if (c) store.select(c.idx);
      store.touch(T.sel);
    },
    s28pickMsg(key) { store.state.s28.msg = key; store.touch(T.msg); },
    s28msg() {
      const k = store.state.s28.msg;
      if (!k) return null;
      const [kind, idx, no] = k.split('/');
      const a = store.state.ext[kind === 'l3' ? T.l3 : T.lcch] || [];
      for (let i = a.length - 1; i >= 0; i--) if (a[i].idx === Number(idx) && a[i].no === Number(no)) return { kind, r: a[i] };
      return null;
    },
    s28toggleListen(c) {
      const s = store.state.s28.listen;
      const k = callKey(c);
      if (s.has(k)) s.delete(k); else s.add(k);
      store.touch(T.listen);
    },
  },
});
