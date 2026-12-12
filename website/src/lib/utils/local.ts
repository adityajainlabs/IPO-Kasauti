// Saved PANs live on the account (encrypted on the server), the same list in the app and on the website.
// The watchlist stays only in this browser.
import type { Investor } from '../apply/rules';
import { ApiError, api } from '../api/client';
import { DEMO } from '../demo';

/** Old place of saved PANs (this browser only). Moved to the account on first load, then removed. */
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

// API shape (backend-go/internal/apply/saved.go).
interface SavedApi { id: string; pan: string; depository: 'NSDL' | 'CDSL'; dp_id?: string; client_ben_id: string; upi: string; client_name: string }
const toApi = (p: Investor) => ({ pan: p.pan, depository: p.depository, dp_id: p.depository === 'NSDL' ? p.dpId : undefined, client_ben_id: p.boId, upi: p.upi, client_name: p.name });
const fromApi = (r: SavedApi): Investor => ({ id: r.id, name: r.client_name, pan: r.pan, depository: r.depository, dpId: r.dp_id || undefined, boId: r.client_ben_id, upi: r.upi });
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

let cache: Investor[] = [];
let loading: Promise<Investor[]> | null = null;

const put = (p: Investor) => api<SavedApi>(`/me/investors/${p.id}`, { method: 'PUT', auth: true, body: toApi(p) });

/** Saved PANs kept in this browser by the old website: send them to the account, then delete them here. */
async function moveOld() {
  const old = read<Investor[]>(INV, []);
  if (!old.length) return;
  let left = false;
  for (const p of old) {
    try {
      await put({ ...p, id: UUID.test(p.id) ? p.id : crypto.randomUUID() });
    } catch (e) {
      // 409: already on the account. 422: incomplete old entry, can't be kept. Anything else: try again next time.
      if (!(e instanceof ApiError && (e.status === 409 || e.status === 422))) left = true;
    }
  }
  if (!left) localStorage.removeItem(INV);
}

export const investors = {
  /** The list last loaded (empty until load() finishes). */
  all: (): Investor[] => cache,
  /** Fetch the account's saved PANs (signed in only). Shared by every caller on the page. */
  load(force = false): Promise<Investor[]> {
    if (DEMO) return Promise.resolve((cache = read<Investor[]>(INV, [])));
    if (!loading || force) {
      loading = (async () => {
        await moveOld();
        cache = (await api<SavedApi[]>('/me/investors', { auth: true })).map(fromApi);
        emit(INV);
        return cache;
      })();
      loading.catch(() => (loading = null));
    }
    return loading;
  },
  /** Add or edit one saved PAN on the account. Throws ApiError (409 = PAN already saved). */
  async upsert(p: Investor) {
    const v = DEMO ? p : fromApi(await put(p));
    const i = cache.findIndex((x) => x.id === v.id);
    cache = i >= 0 ? cache.map((x) => (x.id === v.id ? v : x)) : [...cache, v];
    if (DEMO) localStorage.setItem(INV, JSON.stringify(cache));
    emit(INV);
    return v;
  },
  async remove(id: string) {
    if (!DEMO) await api(`/me/investors/${id}`, { method: 'DELETE', auth: true });
    cache = cache.filter((x) => x.id !== id);
    if (DEMO) localStorage.setItem(INV, JSON.stringify(cache));
    emit(INV);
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
