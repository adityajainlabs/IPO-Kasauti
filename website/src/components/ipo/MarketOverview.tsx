// Home: market numbers, featured open IPOs, upcoming and recently closed, and the issue-size chart.
// All from the IPO list API.
import { useCallback, useMemo, useState } from 'react';
import type { IpoSummary } from '../../types/api';
import { liveIpos } from '../../lib/api/ipos';
import { useLive } from '../../lib/api/useLive';
import { crore, day, issueValue, rupees, band } from '../../lib/utils/format';
import Chart, { type Tokens } from '../charts/Chart';
import { Countdown, Empty, IpoCard, IpoLogo, ipoHref } from './bits';
import CountUp from '../common/CountUp';
import { closesAt, left, useNow } from '../../lib/utils/time';
import { AlarmClock } from 'lucide-react';
import { L, t as tr, useHi } from '../../lib/i18n/lang';

// Home tabs: switch between open, upcoming, closed and listed IPOs, and mainboard or SME, in one tap.
const TABS = [
  { k: 'open', label: 'Open', empty: 'No IPO is open today' },
  { k: 'upcoming', label: 'Upcoming', empty: 'No upcoming IPO announced yet' },
  { k: 'closed', label: 'Closed', empty: 'No recently closed IPO' },
  { k: 'listed', label: 'Listed', empty: 'No recently listed IPO' },
] as const;
const BOARDS = [
  { k: 'all', label: 'All' },
  { k: 'mainboard', label: 'Mainboard' },
  { k: 'sme', label: 'SME' },
] as const;

export default function MarketOverview({ initial, pre = '' }: { initial: IpoSummary[]; pre?: string }) {
  const { data, error } = useLive(initial, () => liveIpos());
  const [tab, setTab] = useState<(typeof TABS)[number]['k']>('open');
  const [board, setBoard] = useState<(typeof BOARDS)[number]['k']>('all');
  const by = (s: string) => data.filter((x) => x.status === s);
  const open = by('open').sort((a, b) => (a.close_date ?? '').localeCompare(b.close_date ?? ''));
  const upcoming = by('upcoming').sort((a, b) => (a.open_date ?? '9').localeCompare(b.open_date ?? '9'));
  const closed = [...by('closed'), ...by('listed')].sort((a, b) => (b.close_date ?? '').localeCompare(a.close_date ?? '')).slice(0, 6);
  const listed = by('listed').sort((a, b) => (b.close_date ?? '').localeCompare(a.close_date ?? ''));
  const lists = { open, upcoming, closed: by('closed').sort((a, b) => (b.close_date ?? '').localeCompare(a.close_date ?? '')), listed };
  const shown = lists[tab].filter((x) => board === 'all' || x.board === board);
  const raising = open.reduce((s, x) => s + (issueValue(x.issue_size_shares, x.price_max) ?? 0), 0);
  const sme = open.filter((x) => x.board === 'sme').length;

  const sized = useMemo(
    () => [...open, ...upcoming].filter((x) => issueValue(x.issue_size_shares, x.price_max)).sort((a, b) => issueValue(b.issue_size_shares, b.price_max)! - issueValue(a.issue_size_shares, a.price_max)!).slice(0, 8),
    [data],
  );
  const config = useCallback(
    (t: Tokens) => ({
      type: 'bar' as const,
      data: {
        labels: sized.map((x) => x.symbol),
        datasets: [{
          label: tr('Issue size (₹ crore)'),
          data: sized.map((x) => Math.round(issueValue(x.issue_size_shares, x.price_max)! / 1e7)),
          backgroundColor: sized.map((x) => (x.status === 'open' ? t.acc : t.bar)),
          borderRadius: 6,
          maxBarThickness: 40,
        }],
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        plugins: {
          legend: { display: false },
          tooltip: { callbacks: { title: (i: any) => sized[i[0].dataIndex].company_name, label: (c: any) => ` ₹${c.raw.toLocaleString('en-IN')} Cr · ${sized[c.dataIndex].status}` } },
        },
        scales: { x: { grid: { display: false } }, y: { grid: { color: t.line }, ticks: { callback: (v: any) => `₹${v} Cr` } } },
      },
    }),
    [sized],
  );

  const now = useNow();
  const h = useHi();
  const lastDay = now == null ? [] : open.filter((x) => x.close_date && closesAt(x.close_date) > now && closesAt(x.close_date) - now < 86400000);
  const stats = [
    { k: 'Open now', v: <CountUp value={open.length} />, sub: sme ? `${open.length - sme} mainboard · ${sme} SME` : 'Mainboard and SME' },
    { k: 'Upcoming', v: <CountUp value={upcoming.length} />, sub: upcoming[0]?.open_date ? `Next opens ${day(upcoming[0].open_date)}` : 'None announced' },
    { k: 'Raising now', v: raising ? <CountUp value={raising} format={crore} /> : '—', sub: 'Open issues at the upper price' },
    { k: 'Awaiting listing', v: <CountUp value={by('closed').length} />, sub: 'Closed, allotment and listing next' },
  ];

  return (
    <div className="space-y-20">
      <section aria-labelledby="stats-h">
        <h2 id="stats-h" className="sr-only">IPO market today</h2>
        {error && <p className="mb-3 text-sm text-neg">Couldn't refresh live data: {error}</p>}
        {lastDay.length > 0 && (
          <div role="status" className="mb-4 flex flex-wrap items-center gap-x-4 gap-y-2 rounded-2xl border border-neg/30 bg-negbg px-5 py-4">
            <AlarmClock className="size-5 text-neg shrink-0" aria-hidden />
            <span className="font-semibold text-neg">{L(h, `Last chance: bidding closes at 5 PM, ${left(closesAt(lastDay[0].close_date!) - now!)} left`, `आख़िरी मौका: बोली शाम 5 बजे बंद होगी, ${left(closesAt(lastDay[0].close_date!) - now!).replace(/(\d+)d/, '$1 दिन').replace(/(\d+)h/, '$1 घं').replace(/(\d+)m/, '$1 मि')} बाकी`)}</span>
            <span className="flex flex-wrap gap-2">
              {lastDay.map((x) => <a key={x.id} href={`/apply/?ipo=${encodeURIComponent(x.id)}`} className="chip bg-surf border border-line text-tx hover:border-neg py-1">{x.company_name} · {L(h, 'Apply', 'आवेदन करें')}</a>)}
            </span>
          </div>
        )}
        <dl className="grid grid-cols-2 lg:grid-cols-4 gap-px overflow-hidden rounded-2xl border border-line bg-line">
          {stats.map((s) => (
            <div key={s.k} className="bg-surf p-5 md:p-6">
              <dt className="text-sm text-mut">{s.k}</dt>
              <dd className="num text-3xl md:text-4xl font-bold mt-2 tracking-tight">{s.v}</dd>
              <dd className="text-sm text-mut mt-1">{s.sub}</dd>
            </div>
          ))}
        </dl>
      </section>

      <section aria-labelledby="open-h">
        <div className="flex flex-wrap items-end justify-between gap-4 mb-5">
          <div>
            <h2 id="open-h" className="h-sec">IPOs right now</h2>
            <p className="text-mut mt-1">{tab === 'open' ? 'Closing soonest first. Apply before 5 PM on the last day.' : tab === 'upcoming' ? 'Opening soonest first.' : 'Latest first.'}</p>
          </div>
          <a href={`${pre}/ipos/?tab=${tab}`} className="btn-ghost btn-sm shrink-0">See all</a>
        </div>
        <div className="mb-6 flex flex-wrap items-center justify-between gap-3">
          <div role="tablist" aria-label="IPO status" className="grid w-full grid-cols-2 min-[370px]:grid-cols-4 gap-1 rounded-xl border border-line bg-surf p-1 sm:flex sm:w-auto">
            {TABS.map((t) => (
              <button key={t.k} role="tab" aria-selected={tab === t.k} onClick={() => setTab(t.k)}
                className={`whitespace-nowrap rounded-lg px-1 py-1.5 text-[13px] sm:px-3 sm:text-sm font-medium transition-colors ${tab === t.k ? 'bg-acc text-white' : 'text-mut hover:text-tx'}`}>
                {t.label} <span className="num opacity-80">{lists[t.k].length}</span>
              </button>
            ))}
          </div>
          <div role="group" aria-label="Board" className="flex gap-1">
            {BOARDS.map((b) => (
              <button key={b.k} aria-pressed={board === b.k} onClick={() => setBoard(b.k)}
                className={`chip border px-3 py-1.5 ${board === b.k ? 'border-acc text-acc bg-tint' : 'border-line text-mut hover:text-tx'}`}>
                {b.label}
              </button>
            ))}
          </div>
        </div>
        {shown.length ? (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">{shown.slice(0, 6).map((x) => <IpoCard key={x.id} x={x} pre={pre} />)}</div>
        ) : (
          <Empty title={TABS.find((t) => t.k === tab)!.empty}>{board === 'all' ? 'Try another tab.' : 'Try "All" or another tab.'}</Empty>
        )}
        {tab === 'listed' && <p className="mt-4"><a href={`${pre}/ipos/listed/`} className="text-acc hover:underline">How recent IPOs did on listing day</a></p>}
      </section>

      <section className="grid gap-6 grid-cols-[minmax(0,1fr)] lg:grid-cols-[1.3fr_1fr]">
        <div className="card p-6">
          <h2 className="text-lg font-semibold">Issue size: open and upcoming</h2>
          <p className="text-sm text-mut mt-1">Shares offered × upper price. <span className="text-acc">Orange</span> = open now.</p>
          <div className="mt-5">
            {sized.length ? <Chart config={config} label={`Issue size in crore: ${sized.map((x) => `${x.symbol} ${Math.round(issueValue(x.issue_size_shares, x.price_max)! / 1e7)}`).join(', ')}`} /> : <Empty title="No sized issues right now" />}
          </div>
        </div>
        <div className="card p-6">
          <h2 className="text-lg font-semibold">Coming up</h2>
          <ul className="mt-3 divide-y divide-line">
            {upcoming.slice(0, 6).map((x) => (
              <li key={x.id}>
                <a href={ipoHref(x, pre)} className="flex items-center gap-3 py-3 hover:text-acc">
                  <IpoLogo x={x} size={36} />
                  <span className="flex-1 min-w-0"><span className="block font-medium leading-snug line-clamp-2">{x.company_name}</span><span className="text-sm text-mut num">{band(x.price_min, x.price_max)}</span></span>
                  <span className="text-sm text-acc whitespace-nowrap"><Countdown x={x} /></span>
                </a>
              </li>
            ))}
            {!upcoming.length && <li className="py-6 text-mut">Nothing announced yet.</li>}
          </ul>
        </div>
      </section>

      <section aria-labelledby="closed-h">
        <div className="flex items-end justify-between gap-4 mb-6">
          <div>
            <h2 id="closed-h" className="h-sec">Recently closed</h2>
            <p className="text-mut mt-1">Allotment and listing dates are estimates until the registrar confirms them.</p>
          </div>
          <a href={`${pre}/allotment/`} className="btn-ghost btn-sm shrink-0">Check allotment</a>
        </div>
        <div className="relative card overflow-x-auto">
          <table className="w-full text-sm">
            <thead className="text-left text-mut"><tr className="border-b border-line">
              <th className="px-4 py-3 font-medium">Company</th><th className="px-4 py-3 font-medium text-right">Price band</th>
              <th className="px-4 py-3 font-medium text-right">Min. invest</th><th className="px-4 py-3 font-medium">Closed</th>
              <th className="px-4 py-3 font-medium">Allotment</th><th className="px-4 py-3 font-medium">Listing</th>
            </tr></thead>
            <tbody>
              {closed.map((x) => (
                <tr key={x.id} className="border-b border-line last:border-0">
                  <td className="px-4 py-3"><a href={ipoHref(x, pre)} className="flex items-center gap-3 font-medium hover:text-acc"><IpoLogo x={x} size={30} />{x.company_name}</a></td>
                  <td className="px-4 py-3 text-right num whitespace-nowrap">{band(x.price_min, x.price_max)}</td>
                  <td className="px-4 py-3 text-right num">{rupees(x.min_investment)}</td>
                  <td className="px-4 py-3 whitespace-nowrap">{day(x.close_date)}</td>
                  <td className="px-4 py-3 whitespace-nowrap">{day(x.expected_allotment_date)} <span className="text-mut">est.</span></td>
                  <td className="px-4 py-3 whitespace-nowrap">{day(x.expected_listing_date)} <span className="text-mut">est.</span></td>
                </tr>
              ))}
              {!closed.length && <tr><td colSpan={6} className="px-4 py-8 text-center text-mut">No recently closed IPOs.</td></tr>}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  );
}
