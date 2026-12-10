// Compare up to 3 IPOs side by side. Shareable: /compare/?s=SYMBOL1,SYMBOL2
import { useCallback, useEffect, useMemo, useState } from 'react';
import { Plus, X } from 'lucide-react';
import type { IpoSummary, Subscription } from '../../types/api';
import { getSubscription, liveIpos } from '../../lib/api/ipos';
import { useLive } from '../../lib/api/useLive';
import { band, crore, day, issueValue, num, rupees, shares } from '../../lib/utils/format';
import { maxRetailLots } from '../../lib/apply/rules';
import Chart, { type Tokens } from '../charts/Chart';
import { BoardBadge, Countdown, Empty, IpoLogo, StatusBadge, ipoHref } from './bits';

const MAX = 3;
type Row = { k: string; v: (x: IpoSummary) => React.ReactNode; best?: (x: IpoSummary) => number | null; low?: boolean };

const ROWS: Row[] = [
  { k: 'Status', v: (x) => <StatusBadge s={x.status} /> },
  { k: 'Board', v: (x) => <BoardBadge b={x.board} /> },
  { k: 'Price band', v: (x) => band(x.price_min, x.price_max) },
  { k: 'Lot size', v: (x) => (x.lot_size ? `${num(x.lot_size)} shares` : '—') },
  { k: 'Minimum investment', v: (x) => rupees(x.min_investment), best: (x) => x.min_investment, low: true },
  { k: 'Most retail lots', v: (x) => (x.price_max && x.board !== 'sme' ? `${maxRetailLots(x, x.price_max)} lots` : '—') },
  { k: 'Issue size', v: (x) => crore(issueValue(x.issue_size_shares, x.price_max)), best: (x) => issueValue(x.issue_size_shares, x.price_max) },
  { k: 'Shares offered', v: (x) => shares(x.issue_size_shares) },
  { k: 'Bidding', v: (x) => `${day(x.open_date)} – ${day(x.close_date)}` },
  { k: 'Time left', v: (x) => <Countdown x={x} /> },
  { k: 'Allotment (est.)', v: (x) => day(x.expected_allotment_date) },
  { k: 'Listing (est.)', v: (x) => day(x.expected_listing_date) },
  { k: 'Registrar', v: (x) => x.registrar_name ?? '—' },
];

export default function Compare({ initial }: { initial: IpoSummary[] }) {
  const { data } = useLive(initial, () => liveIpos());
  const [syms, setSyms] = useState<string[]>([]);
  const [adding, setAdding] = useState('');
  const [subs, setSubs] = useState<Record<string, Subscription | null>>({});

  useEffect(() => {
    const s = new URLSearchParams(location.search).get('s');
    if (s) setSyms(s.split(',').filter(Boolean).slice(0, MAX));
    else {
      // Start with the open IPOs closing soonest, so the page is useful straight away.
      const open = initial.filter((x) => x.status === 'open').sort((a, b) => (a.close_date ?? '').localeCompare(b.close_date ?? ''));
      setSyms(open.slice(0, 2).map((x) => x.symbol));
    }
  }, []);
  useEffect(() => {
    if (syms.length) history.replaceState(null, '', `?s=${syms.join(',')}`);
  }, [syms]);

  const picked = useMemo(() => syms.map((s) => data.find((x) => x.symbol === s)).filter(Boolean) as IpoSummary[], [syms, data]);
  useEffect(() => {
    for (const x of picked) if (!(x.id in subs)) getSubscription(x.id).then((d) => setSubs((m) => ({ ...m, [x.id]: d }))).catch(() => setSubs((m) => ({ ...m, [x.id]: null })));
  }, [picked]);

  const cats = useMemo(() => [...new Set(picked.flatMap((x) => subs[x.id]?.categories.map((c) => c.category) ?? []))], [picked, subs]);
  const config = useCallback(
    (t: Tokens) => ({
      type: 'bar' as const,
      data: {
        labels: cats,
        datasets: picked.map((x, i) => ({
          label: x.symbol,
          data: cats.map((c) => (subs[x.id]?.categories ?? []).filter((r) => r.category === c).reduce((s, r) => s + r.quantity, 0)),
          backgroundColor: [t.acc, t.pos, t.mut][i],
          borderRadius: 6,
        })),
      },
      options: { responsive: true, maintainAspectRatio: false, plugins: { legend: { labels: { color: t.tx } } }, scales: { x: { grid: { display: false } }, y: { grid: { color: t.line }, ticks: { callback: (v: any) => shares(Number(v)) } } } },
    }),
    [cats, picked, subs],
  );

  const options = data.filter((x) => !syms.includes(x.symbol)).sort((a, b) => a.company_name.localeCompare(b.company_name));
  const bestOf = (r: Row) => {
    if (!r.best || picked.length < 2) return null;
    const vals = picked.map((x) => r.best!(x)).filter((v): v is number => v != null);
    return vals.length ? (r.low ? Math.min(...vals) : Math.max(...vals)) : null;
  };

  return (
    <div>
      <div className="flex flex-wrap items-center gap-3">
        {picked.map((x) => (
          <span key={x.id} className="chip border border-line bg-surf py-1.5 pl-1.5 pr-2 text-sm text-tx">
            <IpoLogo x={x} size={22} /> {x.company_name}
            <button aria-label={`Remove ${x.company_name}`} className="ml-1 text-mut hover:text-neg cursor-pointer" onClick={() => setSyms((s) => s.filter((y) => y !== x.symbol))}><X className="size-3.5" /></button>
          </span>
        ))}
        {syms.length < MAX && (
          <label className="flex items-center gap-2">
            <span className="sr-only">Add an IPO to compare</span>
            <Plus className="size-4 text-mut" aria-hidden />
            <select className="field h-10 w-64" value={adding} onChange={(e) => (setSyms((s) => [...s, e.target.value]), setAdding(''))}>
              <option value="">Add an IPO to compare…</option>
              {options.map((x) => <option key={x.id} value={x.symbol}>{x.company_name} ({x.status})</option>)}
            </select>
          </label>
        )}
      </div>

      {picked.length === 0 ? (
        <div className="mt-8"><Empty title="Pick IPOs to compare">Add up to three from the list above.</Empty></div>
      ) : (
        <>
          <div className="relative mt-8 card overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-line">
                  <th className="w-44 px-4 py-4 text-left font-medium text-mut">IPO</th>
                  {picked.map((x) => (
                    <th key={x.id} className="px-4 py-4 text-left align-top min-w-[200px]">
                      <a href={ipoHref(x)} className="flex items-center gap-3 hover:text-acc"><IpoLogo x={x} size={36} /><span className="font-semibold">{x.company_name}</span></a>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {ROWS.map((r) => {
                  const best = bestOf(r);
                  return (
                    <tr key={r.k} className="border-b border-line last:border-0">
                      <th scope="row" className="px-4 py-3 text-left font-normal text-mut">{r.k}</th>
                      {picked.map((x) => {
                        const win = best != null && r.best!(x) === best;
                        return <td key={x.id} className={`px-4 py-3 num ${win ? 'font-semibold text-pos' : ''}`}>{r.v(x)}{win && <span className="sr-only"> (best)</span>}</td>;
                      })}
                    </tr>
                  );
                })}
                <tr>
                  <th scope="row" className="px-4 py-3" />
                  {picked.map((x) => (
                    <td key={x.id} className="px-4 py-4">
                      {x.status === 'open' || x.status === 'upcoming' ? <a href={`/apply/?ipo=${encodeURIComponent(x.id)}`} className="btn-cta btn-sm">{x.status === 'open' ? 'Apply' : 'Pre-apply'}</a> : <a href={ipoHref(x)} className="btn-ghost btn-sm">Details</a>}
                    </td>
                  ))}
                </tr>
              </tbody>
            </table>
          </div>
          <p className="mt-2 text-xs text-mut">Green marks the lowest minimum investment and the largest issue. This is not advice on which IPO to pick.</p>

          <section className="mt-8 card p-6">
            <h2 className="text-lg font-semibold">Demand by category</h2>
            <p className="text-sm text-mut mt-1">Shares bid for on NSE, as published.</p>
            <div className="mt-5">
              {cats.length ? <Chart config={config} label="Shares bid for by category for each IPO" /> : <p className="text-mut">No demand data published yet for these IPOs.</p>}
            </div>
          </section>
        </>
      )}
    </div>
  );
}
