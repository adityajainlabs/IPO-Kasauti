import { useEffect, useMemo, useState } from 'react';
import { useToday } from '../../lib/utils/time';
import { LayoutGrid, List, Search, Star, RefreshCw } from 'lucide-react';
import type { IpoSummary } from '../../types/api';
import { listIpos } from '../../lib/api/ipos';
import { useLive } from '../../lib/api/useLive';
import { band, crore, day, issueValue, rupees, todayIST } from '../../lib/utils/format';
import { watchlist, onStore } from '../../lib/utils/local';
import { BoardBadge, Empty, IpoCard, IpoLogo, StatusBadge, ipoHref, whenLine } from './bits';

const TABS = [
  { k: 'open', label: 'Open' },
  { k: 'upcoming', label: 'Upcoming' },
  { k: 'closed', label: 'Closed' },
  { k: 'listed', label: 'Listed' },
  { k: 'all', label: 'All' },
] as const;
type Tab = (typeof TABS)[number]['k'];

// Quick filters: tap to narrow the list; several can be on together.
const QUICK: Record<string, { label: string; fn: (x: IpoSummary, watched: string[]) => boolean }> = {
  today: { label: 'Closing today', fn: (x) => x.status === 'open' && x.close_date === todayIST() },
  cheap: { label: 'Under ₹15,000', fn: (x) => x.min_investment != null && x.min_investment <= 15000 },
  watched: { label: 'Watching', fn: (x, w) => w.includes(x.id) },
  big: { label: 'Above ₹1,000 Cr', fn: (x) => (issueValue(x.issue_size_shares, x.price_max) ?? 0) >= 1e10 },
};

const SORTS: Record<string, { label: string; fn: (a: IpoSummary, b: IpoSummary) => number }> = {
  date: { label: 'Key date', fn: (a, b) => keyDate(a).localeCompare(keyDate(b)) },
  size: { label: 'Issue size', fn: (a, b) => (issueValue(b.issue_size_shares, b.price_max) ?? 0) - (issueValue(a.issue_size_shares, a.price_max) ?? 0) },
  min: { label: 'Min. investment', fn: (a, b) => (a.min_investment ?? Infinity) - (b.min_investment ?? Infinity) },
  price: { label: 'Price', fn: (a, b) => (a.price_max ?? Infinity) - (b.price_max ?? Infinity) },
  name: { label: 'Name', fn: (a, b) => a.company_name.localeCompare(b.company_name) },
};
// Open: closing soonest first. Upcoming: opening soonest. Closed/listed: latest first.
function keyDate(x: IpoSummary) {
  if (x.status === 'open') return x.close_date ?? '9';
  if (x.status === 'upcoming') return x.open_date ?? '9';
  return String(99999999 - Number((x.close_date ?? '0').replaceAll('-', '')));
}

export default function IpoExplorer({ initial, pre = '' }: { initial: IpoSummary[]; pre?: string }) {
  const { data, loading, error, reload } = useLive(initial, (s) => listIpos(undefined, s));
  const [tab, setTab] = useState<Tab>('open');
  const [q, setQ] = useState('');
  const [board, setBoard] = useState<'all' | 'mainboard' | 'sme'>('all');
  const [sort, setSort] = useState('date');
  const [view, setView] = useState<'cards' | 'table'>('cards');
  const [watched, setWatched] = useState<string[]>([]);
  const [quick, setQuick] = useState<string[]>([]);

  useEffect(() => {
    const p = new URLSearchParams(location.search);
    const t = p.get('tab');
    if (t && TABS.some((x) => x.k === t)) setTab(t as Tab);
    if (p.get('q')) setQ(p.get('q')!);
    setView((localStorage.getItem('ipolagao.view') as 'cards' | 'table') ?? 'cards');
    const sync = () => setWatched(watchlist.all().map((w) => w.id));
    sync();
    return onStore(sync);
  }, []);
  useEffect(() => {
    const p = new URLSearchParams(location.search);
    p.set('tab', tab);
    q ? p.set('q', q) : p.delete('q');
    history.replaceState(null, '', `?${p}`);
  }, [tab, q]);

  const counts = useMemo(() => {
    const c: Record<string, number> = { all: data.length };
    for (const x of data) c[x.status] = (c[x.status] ?? 0) + 1;
    return c;
  }, [data]);

  const rows = useMemo(() => {
    const s = q.trim().toLowerCase();
    return data
      .filter((x) => tab === 'all' || x.status === tab)
      .filter((x) => board === 'all' || x.board === board)
      .filter((x) => !s || x.company_name.toLowerCase().includes(s) || x.symbol.toLowerCase().includes(s))
      .filter((x) => quick.every((k) => QUICK[k].fn(x, watched)))
      .sort(SORTS[sort].fn);
  }, [data, tab, board, q, sort, quick, watched]);

  const setV = (v: 'cards' | 'table') => {
    setView(v);
    localStorage.setItem('ipolagao.view', v);
  };

  return (
    <div>
      <div role="tablist" aria-label="IPO status" className="flex justify-between sm:justify-start sm:gap-1 overflow-x-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden border-b border-line">
        {TABS.map((t) => (
          <button
            key={t.k}
            role="tab"
            aria-selected={tab === t.k}
            onClick={() => setTab(t.k)}
            className={`relative shrink-0 px-1.5 sm:px-4 py-3 text-sm sm:text-[15px] font-medium whitespace-nowrap cursor-pointer transition-colors ${tab === t.k ? 'text-tx' : 'text-mut hover:text-tx'}`}
          >
            {t.label}
            <span className="ml-1 sm:ml-1.5 num text-xs text-mut">{counts[t.k] ?? 0}</span>
            {tab === t.k && <span className="absolute inset-x-3 -bottom-px h-0.5 rounded bg-acc" />}
          </button>
        ))}
      </div>

      <div className="mt-5 grid grid-cols-[minmax(0,1fr)_auto] items-center gap-3 sm:flex sm:flex-wrap">
        <label className="relative min-w-0 sm:flex-1 sm:min-w-[220px]">
          <span className="sr-only">Search IPOs</span>
          <Search className="absolute left-3.5 top-1/2 -translate-y-1/2 size-4 text-mut" aria-hidden />
          <input className="field pl-10" placeholder="Search company or symbol" value={q} onChange={(e) => setQ(e.target.value)} />
        </label>
        <div className="col-span-2 row-start-2 grid grid-cols-2 gap-3 sm:contents">
        <label className="sr-only" htmlFor="board">Board</label>
        <select id="board" className="field min-w-0 text-center [text-align-last:center] sm:w-auto sm:text-left sm:[text-align-last:auto]" value={board} onChange={(e) => setBoard(e.target.value as typeof board)}>
          <option value="all">All boards</option>
          <option value="mainboard">Mainboard</option>
          <option value="sme">SME</option>
        </select>
        <label className="sr-only" htmlFor="sort">Sort by</label>
        <select id="sort" className="field min-w-0 text-center [text-align-last:center] sm:w-auto sm:text-left sm:[text-align-last:auto]" value={sort} onChange={(e) => setSort(e.target.value)}>
          {Object.entries(SORTS).map(([k, s]) => (
            <option key={k} value={k}>Sort: {s.label}</option>
          ))}
        </select>
        </div>
        <div className="col-start-2 row-start-1 flex shrink-0 rounded-xl border border-line p-1 sm:order-last" role="group" aria-label="View">
          {(['cards', 'table'] as const).map((v) => {
            const I = v === 'cards' ? LayoutGrid : List;
            return (
              <button key={v} aria-pressed={view === v} aria-label={v === 'cards' ? 'Card view' : 'Table view'} onClick={() => setV(v)}
                className={`grid size-8 place-items-center rounded-lg cursor-pointer ${view === v ? 'bg-surf2 text-tx' : 'text-mut'}`}>
                <I className="size-4" />
              </button>
            );
          })}
        </div>
      </div>

      <div className="mt-3 grid grid-cols-2 gap-2 sm:flex sm:flex-wrap" role="group" aria-label="Quick filters">
        {Object.entries(QUICK).map(([k, f]) => {
          const on = quick.includes(k);
          return (
            <button key={k} aria-pressed={on} onClick={() => setQuick((l) => (on ? l.filter((y) => y !== k) : [...l, k]))}
              className={`chip justify-center whitespace-nowrap px-3 py-1.5 text-sm cursor-pointer border transition-colors ${on ? 'border-acc bg-tint text-acc' : 'border-line text-mut hover:text-tx hover:border-mut'}`}>
              {f.label}
            </button>
          );
        })}
        {quick.length > 0 && <button className="col-span-2 justify-self-start text-sm text-acc hover:underline px-2 cursor-pointer" onClick={() => setQuick([])}>Clear</button>}
      </div>

      {error && (
        <div className="mt-4 flex items-center justify-between gap-3 rounded-xl bg-negbg text-neg px-4 py-3 text-sm">
          <span>Couldn't refresh: {error} Showing the last saved list.</span>
          <button className="btn-ghost btn-sm" onClick={reload}><RefreshCw className="size-4" /> Retry</button>
        </div>
      )}

      <div className="mt-6" aria-busy={loading}>
        {rows.length === 0 ? (
          loading && data.length === 0 ? (
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">{[0, 1, 2].map((i) => <div key={i} className="skel h-56" />)}</div>
          ) : (
            <Empty title={q ? `No IPO matches “${q}”` : 'No IPOs here right now'}>
              {q ? 'Try another name or the All tab.' : 'Check the Upcoming tab or the calendar for what opens next.'}
            </Empty>
          )
        ) : view === 'cards' ? (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">{rows.map((x) => <IpoCard key={x.id} x={x} pre={pre} />)}</div>
        ) : (
          <IpoTable rows={rows} watched={watched} pre={pre} />
        )}
      </div>
    </div>
  );
}

function IpoTable({ rows, watched, pre }: { rows: IpoSummary[]; watched: string[]; pre: string }) {
  const today = useToday();
  return (
    <div className="relative card overflow-x-auto">
      <table className="w-full text-sm">
        <thead className="text-left text-mut">
          <tr className="border-b border-line">
            <th className="w-10 px-3 py-3"><span className="sr-only">Watch</span></th>
            <th className="px-3 py-3 font-medium">Company</th>
            <th className="px-3 py-3 font-medium">Status</th>
            <th className="px-3 py-3 font-medium text-right">Price band</th>
            <th className="px-3 py-3 font-medium text-right">Lot</th>
            <th className="px-3 py-3 font-medium text-right">Min. invest</th>
            <th className="px-3 py-3 font-medium text-right">Issue size</th>
            <th className="px-3 py-3 font-medium">Dates</th>
            <th className="px-3 py-3 font-medium">Listing (est.)</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((x) => {
            const on = watched.includes(x.id);
            return (
              <tr key={x.id} className="border-b border-line last:border-0 hover:bg-surf2/60">
                <td className="px-3 py-3">
                  <button aria-label={on ? `Remove ${x.company_name} from watchlist` : `Watch ${x.company_name}`} aria-pressed={on}
                    onClick={() => watchlist.toggle({ id: x.id, symbol: x.symbol, name: x.company_name })} className="cursor-pointer text-mut hover:text-acc">
                    <Star className={`size-4 ${on ? 'fill-acc text-acc' : ''}`} />
                  </button>
                </td>
                <td className="px-3 py-3">
                  <a href={ipoHref(x, pre)} className="flex items-center gap-3 font-medium hover:text-acc">
                    <IpoLogo x={x} size={32} />
                    <span className="min-w-[160px]">{x.company_name}<span className="block text-xs text-mut font-normal">{x.symbol}</span></span>
                  </a>
                </td>
                <td className="px-3 py-3"><div className="flex gap-1.5"><StatusBadge s={x.status} /><BoardBadge b={x.board} /></div></td>
                <td className="px-3 py-3 num text-right whitespace-nowrap">{band(x.price_min, x.price_max)}</td>
                <td className="px-3 py-3 num text-right">{x.lot_size ?? '—'}</td>
                <td className="px-3 py-3 num text-right">{rupees(x.min_investment)}</td>
                <td className="px-3 py-3 num text-right whitespace-nowrap">{crore(issueValue(x.issue_size_shares, x.price_max))}</td>
                <td className="px-3 py-3 whitespace-nowrap">{day(x.open_date)} – {day(x.close_date)}<span className="block text-xs text-mut">{whenLine(x, today)}</span></td>
                <td className="px-3 py-3 whitespace-nowrap">{day(x.expected_listing_date)}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
