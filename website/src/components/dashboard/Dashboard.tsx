// My applications (GET /applications, latest 50) with filters, a status chart, details and the watchlist.
import { useCallback, useEffect, useMemo, useState } from 'react';
import { RefreshCw, Star } from 'lucide-react';
import type { Application, IpoSummary } from '../../types/api';
import { listApplications, liveIpos } from '../../lib/api/ipos';
import { friendlyError } from '../../lib/api/client';
import { profileOf } from '../../lib/auth/session';
import { statusText, toneCls } from '../../lib/apply/status';
import { day, rupees } from '../../lib/utils/format';
import { onStore, watchlist, type WatchItem } from '../../lib/utils/local';
import Chart, { type Tokens } from '../charts/Chart';
import RequireAuth from '../common/RequireAuth';
import { Empty, IpoLogo, StatusBadge, ipoHref, whenLine } from '../ipo/bits';
import ApplicationDetail from './ApplicationDetail';

const FILTERS = [
  { k: 'all', label: 'All', fn: () => true },
  { k: 'action', label: 'Needs action', fn: (a: Application) => a.status === 'submitted' && a.nse.payment_state === 'mandate_pending' },
  { k: 'active', label: 'In progress', fn: (a: Application) => ['queued', 'submitting', 'pending', 'submitted'].includes(a.status) },
  { k: 'allotted', label: 'Allotted', fn: (a: Application) => a.allotment.status === 'allotted' },
  { k: 'closed', label: 'Failed or cancelled', fn: (a: Application) => a.status === 'failed' || a.status === 'cancelled' },
] as const;

export default function Dashboard() {
  return <RequireAuth what="see your applications">{(s) => <Inner name={profileOf(s)?.name ?? null} />}</RequireAuth>;
}

function Inner({ name }: { name: string | null }) {
  const [apps, setApps] = useState<Application[] | null>(null);
  const [err, setErr] = useState('');
  const [ipos, setIpos] = useState<IpoSummary[]>([]);
  const [filter, setFilter] = useState<(typeof FILTERS)[number]['k']>('all');
  const [open, setOpen] = useState<string | null>(null);
  const [watch, setWatch] = useState<WatchItem[]>([]);

  const load = () => {
    setErr('');
    listApplications().then(setApps).catch((e) => setErr(friendlyError(e)));
  };
  useEffect(() => {
    load();
    liveIpos().then(setIpos).catch(() => {});
    setOpen(new URLSearchParams(location.search).get('app'));
    const sync = () => setWatch(watchlist.all());
    sync();
    return onStore(sync);
  }, []);

  const ipoOf = (id: string) => ipos.find((x) => x.id === id);
  const rows = (apps ?? []).filter(FILTERS.find((f) => f.k === filter)!.fn);
  const counts = useMemo(() => Object.fromEntries(FILTERS.map((f) => [f.k, (apps ?? []).filter(f.fn).length])), [apps]);
  const blocked = (apps ?? []).reduce((s, a) => s + (a.status === 'submitted' && a.nse.payment_state === 'blocked' ? a.nse.upi_amount_blocked ?? a.amount : 0), 0);

  const byStatus = useMemo(() => {
    const m = new Map<string, number>();
    for (const a of apps ?? []) m.set(statusText(a).label, (m.get(statusText(a).label) ?? 0) + 1);
    return [...m.entries()];
  }, [apps]);
  const config = useCallback(
    (t: Tokens) => ({
      type: 'doughnut' as const,
      data: { labels: byStatus.map(([k]) => k), datasets: [{ data: byStatus.map(([, v]) => v), backgroundColor: [t.acc, t.pos, t.bar, t.mut, t.cta, t.tx], borderColor: t.surf, borderWidth: 3 }] },
      options: { responsive: true, maintainAspectRatio: false, cutout: '68%', plugins: { legend: { position: (innerWidth < 640 ? 'bottom' : 'right') as 'bottom' | 'right', labels: { boxWidth: 10, color: t.tx } } } },
    }),
    [byStatus],
  );

  const replace = (x: Application) => setApps((l) => (l ?? []).map((a) => (a.id === x.id ? x : a)));

  return (
    <div className="space-y-8">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-3xl md:text-4xl font-bold tracking-tight">{name ? `Hi, ${name.split(' ')[0]}` : 'My applications'}</h1>
          <p className="mt-1 text-mut">Applications made with IPOLagao on the app or the website.</p>
        </div>
        <div className="flex gap-2">
          <button className="btn-ghost" onClick={load}><RefreshCw className="size-4" /> Refresh</button>
          <a href="/ipos/?tab=open" className="btn-cta">Apply for an IPO</a>
        </div>
      </div>

      {err && <p role="alert" className="rounded-xl bg-negbg text-neg px-4 py-3">{err} <button className="underline ml-2" onClick={load}>Retry</button></p>}

      <div className="grid gap-6 grid-cols-[minmax(0,1fr)] lg:grid-cols-[1fr_360px]">
        <dl className="grid grid-cols-2 gap-px overflow-hidden rounded-2xl border border-line bg-line self-start">
          {[
            ['Applications', apps ? String(apps.length) : '—'],
            ['Needs your action', apps ? String(counts.action) : '—'],
            ['Money blocked now', apps ? rupees(blocked) : '—'],
            ['Allotted', apps ? String(counts.allotted) : '—'],
          ].map(([k, v]) => (
            <div key={k} className="bg-surf p-5">
              <dt className="text-sm text-mut">{k}</dt>
              <dd className={`num text-3xl font-bold mt-1 ${k === 'Needs your action' && counts.action ? 'text-warn' : ''}`}>{v}</dd>
            </div>
          ))}
        </dl>
        <div className="card p-5">
          <h2 className="font-semibold">By status</h2>
          {apps === null ? <div className="skel h-40 mt-3" /> : byStatus.length ? <div className="mt-3"><Chart config={config} label={byStatus.map(([k, v]) => `${k}: ${v}`).join(', ')} height={typeof innerWidth !== 'undefined' && innerWidth < 640 ? 230 : 160} /></div> : <p className="mt-3 text-mut text-sm">No applications yet.</p>}
        </div>
      </div>

      <section aria-labelledby="apps-h">
        <h2 id="apps-h" className="sr-only">Applications</h2>
        <div className="flex flex-wrap gap-2" role="group" aria-label="Filter applications">
          {FILTERS.map((f) => (
            <button key={f.k} aria-pressed={filter === f.k} onClick={() => setFilter(f.k)}
              className={`chip px-3.5 py-1.5 text-sm cursor-pointer border ${filter === f.k ? 'border-acc bg-tint text-acc' : 'border-line text-mut hover:text-tx'}`}>
              {f.label} <span className="num">{counts[f.k] ?? 0}</span>
            </button>
          ))}
        </div>
        <div className="mt-4">
          {apps === null && !err ? (
            <div className="space-y-2">{[0, 1, 2].map((i) => <div key={i} className="skel h-16" />)}</div>
          ) : rows.length === 0 ? (
            <Empty title={filter === 'all' ? 'No applications yet' : 'Nothing here'}>
              {filter === 'all' ? <a href="/ipos/?tab=open" className="text-acc hover:underline">Find an open IPO to apply</a> : 'Try another filter.'}
            </Empty>
          ) : (
            <>
            {/* Phones: one card per application instead of a wide table. */}
            <ul className="sm:hidden card divide-y divide-line">
              {rows.map((a) => {
                const s = statusText(a);
                const x = ipoOf(a.ipo_id);
                return (
                  <li key={a.id}>
                    <button className="flex w-full items-start gap-3 p-4 text-left cursor-pointer" onClick={() => setOpen(a.id)}>
                      {x && <IpoLogo x={x} size={36} />}
                      <span className="min-w-0 flex-1">
                        <span className="block font-medium leading-snug">{x?.company_name ?? a.symbol}</span>
                        <span className="mt-1.5 flex flex-wrap items-center gap-1.5">
                          <span className={`chip ${toneCls[s.tone]}`}>{s.label}</span>
                          {a.dry_run && <span className="chip bg-warnbg text-warn">Test</span>}
                        </span>
                        <span className="mt-1.5 block text-xs text-mut num">{a.pan_masked} · {day(a.created_at.slice(0, 10))}</span>
                      </span>
                      <span className="num font-semibold whitespace-nowrap">{rupees(a.amount)}</span>
                    </button>
                  </li>
                );
              })}
            </ul>
            <div className="relative hidden sm:block card overflow-x-auto">
              <table className="w-full text-sm">
                <thead className="text-left text-mut"><tr className="border-b border-line">
                  <th className="px-4 py-3 font-medium">IPO</th><th className="px-4 py-3 font-medium">Status</th>
                  <th className="px-4 py-3 font-medium text-right">Amount</th><th className="px-4 py-3 font-medium">PAN</th>
                  <th className="px-4 py-3 font-medium">Allotment</th><th className="px-4 py-3 font-medium">Applied</th>
                </tr></thead>
                <tbody>
                  {rows.map((a) => {
                    const s = statusText(a);
                    const x = ipoOf(a.ipo_id);
                    return (
                      <tr key={a.id} className="border-b border-line last:border-0 hover:bg-surf2/60 cursor-pointer" onClick={() => setOpen(a.id)}>
                        <td className="px-4 py-3">
                          <button className="flex items-center gap-3 text-left font-medium hover:text-acc cursor-pointer" onClick={(e) => (e.stopPropagation(), setOpen(a.id))}>
                            {x && <IpoLogo x={x} size={32} />}
                            <span>{x?.company_name ?? a.symbol}<span className="block text-xs text-mut font-normal num">{a.application_number}</span></span>
                          </button>
                        </td>
                        <td className="px-4 py-3"><span className={`chip ${toneCls[s.tone]}`}>{s.label}</span>{a.dry_run && <span className="chip bg-warnbg text-warn ml-1">Test</span>}</td>
                        <td className="px-4 py-3 text-right num">{rupees(a.amount)}</td>
                        <td className="px-4 py-3 num">{a.pan_masked}</td>
                        <td className="px-4 py-3">{a.allotment.status === 'allotted' ? <span className="text-pos font-medium">{a.allotment.allotted_quantity} shares</span> : a.allotment.status === 'not_allotted' ? <span className="text-mut">Not allotted</span> : <span className="text-mut">{x?.expected_allotment_date ? `Expected ${day(x.expected_allotment_date)}` : 'Awaited'}</span>}</td>
                        <td className="px-4 py-3 whitespace-nowrap">{day(a.created_at.slice(0, 10))}</td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
            </>
          )}
        </div>
      </section>

      <section aria-labelledby="watch-h">
        <h2 id="watch-h" className="text-xl font-semibold flex items-center gap-2"><Star className="size-5 text-acc" aria-hidden /> Watchlist</h2>
        <p className="text-sm text-mut mt-1">IPOs you starred, saved in this browser.</p>
        <div className="mt-4">
          {watch.length === 0 ? (
            <Empty title="Nothing on your watchlist">Tap Watch on any IPO page to follow it here.</Empty>
          ) : (
            <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {watch.map((w) => {
                const x = ipoOf(w.id);
                return (
                  <li key={w.id} className="card p-4 flex items-center gap-3">
                    {x && <IpoLogo x={x} size={36} />}
                    <a href={ipoHref(w)} className="flex-1 min-w-0 hover:text-acc">
                      <span className="block font-medium leading-snug line-clamp-2">{w.name}</span>
                      <span className="text-sm text-mut">{x ? whenLine(x) : w.symbol}</span>
                    </a>
                    {x && <StatusBadge s={x.status} />}
                    <button className="text-mut hover:text-neg cursor-pointer" aria-label={`Remove ${w.name}`} onClick={() => watchlist.toggle(w)}><Star className="size-4 fill-acc text-acc" /></button>
                  </li>
                );
              })}
            </ul>
          )}
        </div>
      </section>

      {open && <ApplicationDetail id={open} ipo={ipoOf(apps?.find((a) => a.id === open)?.ipo_id ?? '')} onClose={() => {
        setOpen(null);
        const p = new URLSearchParams(location.search);
        p.delete('app');
        history.replaceState(null, '', p.size ? `?${p}` : location.pathname);
      }} onChange={replace} />}
    </div>
  );
}
