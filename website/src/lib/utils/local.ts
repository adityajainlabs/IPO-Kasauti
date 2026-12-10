// Things kept only in this browser, like the app keeps them only on the phone:
// saved investors (PAN, demat, UPI) and the watchlist. Never sent anywhere except inside an application.
import type { Investor } from '../apply/rules';

const INV = 'ipolagao.investors.v1';
const WATCH = 'ipolagao.watchlist.v1';

function read<T>(k: string, fallback: T): T {
  try {
    const v = JSON.parse(localStorage.getItem(k) ?? 'null');
    return v ?? fallback;
  } catch {
    return fallback; // broken data: start empty (PAN never shown in an error)
  }
}
const emit = (k: string) => window.dispatchEvent(new CustomEvent('ipolagao:store', { detail: k }));

export const investors = {
  all: (): Investor[] => read<Investor[]>(INV, []),
  save(list: Investor[]) {
    localStorage.setItem(INV, JSON.stringify(list));
    emit(INV);
  },
  upsert(p: Investor) {
    const l = investors.all();
    const i = l.findIndex((x) => x.id === p.id);
    i >= 0 ? (l[i] = p) : l.push(p);
    investors.save(l);
  },
  remove(id: string) {
    investors.save(investors.all().filter((x) => x.id !== id));
  },
};

export interface WatchItem { id: string; symbol: string; name: string }
export const watchlist = {
  all: (): WatchItem[] => read<WatchItem[]>(WATCH, []),
  has: (id: string) => watchlist.all().some((w) => w.id === id),
  toggle(w: WatchItem) {
    const l = watchlist.all();
    const next = l.some((x) => x.id === w.id) ? l.filter((x) => x.id !== w.id) : [...l, w];
    localStorage.setItem(WATCH, JSON.stringify(next));
    emit(WATCH);
    return next.some((x) => x.id === w.id);
  },
};

export const onStore = (cb: () => void) => {
  const h = () => cb();
  window.addEventListener('ipolagao:store', h);
  window.addEventListener('storage', h);
  return () => {
    window.removeEventListener('ipolagao:store', h);
    window.removeEventListener('storage', h);
  };
};
