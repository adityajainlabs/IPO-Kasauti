// Money planner: pick open/upcoming IPOs, lots and how many family members apply,
// and see how much money gets blocked in bank accounts and until when.
// Uses the upper price (cut-off) and the estimated allotment date from the API.
import { useToday } from '../../lib/utils/time';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { Minus, Plus, Users } from 'lucide-react';
import type { IpoSummary } from '../../types/api';
import { liveIpos } from '../../lib/api/ipos';
import { useLive } from '../../lib/api/useLive';
import { day, rupees, todayIST } from '../../lib/utils/format';
import { minLots } from '../../lib/apply/rules';
import Chart, { type Tokens } from '../charts/Chart';
import CountUp from '../common/CountUp';
import { Countdown, Empty, IpoLogo, ipoHref } from './bits';

interface Pick { on: boolean; lots: number; people: number }
const KEY = 'ipolagao.planner.v1';

const addDays = (d: string, n: number) => new Date(Date.parse(`${d}T00:00:00Z`) + n * 86400000).toISOString().slice(0, 10);

export default function Planner({ initial }: { initial: IpoSummary[] }) {
  const { data } = useLive(initial, () => liveIpos());
  const ipos = useMemo(
    () => data.filter((x) => (x.status === 'open' || x.status === 'upcoming') && x.price_max && x.lot_size)
      .sort((a, b) => (a.open_date ?? '9').localeCompare(b.open_date ?? '9')),
    [data],
  );
  const [picks, setPicks] = useState<Record<string, Pick>>({});
  useEffect(() => {
    try { setPicks(JSON.parse(localStorage.getItem(KEY) ?? '{}')); } catch { /* start empty */ }
  }, []);
  useEffect(() => {
    localStorage.setItem(KEY, JSON.stringify(picks));
  }, [picks]);

  const pickOf = (x: IpoSummary): Pick => picks[x.id] ?? { on: false, lots: minLots(x), people: 1 };
  const set = (x: IpoSummary, p: Partial<Pick>) => setPicks((m) => ({ ...m, [x.id]: { ...pickOf(x), ...p } }));
  const amountOf = (x: IpoSummary) => { const p = pickOf(x); return p.lots * x.lot_size! * x.price_max! * p.people; };

  const chosen = ipos.filter((x) => pickOf(x).on);
  const total = chosen.reduce((s, x) => s + amountOf(x), 0);
  const apps = chosen.reduce((s, x) => s + pickOf(x).people, 0);
  const today = useToday() ?? '';

  // Each day: money blocked from the day you can apply until the estimated allotment day.
  const timeline = useMemo(() => {
    if (!chosen.length) return { days: [] as string[], rows: [] as { x: IpoSummary; vals: number[] }[], peak: 0 };
    const from = (x: IpoSummary) => (x.open_date && x.open_date > today ? x.open_date : today);
    const to = (x: IpoSummary) => x.expected_allotment_date ?? addDays(x.close_date ?? today, 2);
    const end = chosen.map(to).sort().at(-1)!;
    const days: string[] = [];
    for (let d = today; d <= end && days.length < 40; d = addDays(d, 1)) days.push(d);
    const rows = chosen.map((x) => ({ x, vals: days.map((d) => (d >= from(x) && d < to(x) ? amountOf(x) : 0)) }));
    const peak = Math.max(0, ...days.map((_, i) => rows.reduce((s, r) => s + r.vals[i], 0)));
    return { days, rows, peak };
  }, [chosen, picks, today]);

  const config = useCallback(
    (t: Tokens) => ({
      type: 'bar' as const,
      data: {
        labels: timeline.days.map((d) => day(d)),
        datasets: timeline.rows.map((r, i) => ({
          label: r.x.symbol,
          data: timeline.rows.length ? r.vals : [],
          backgroundColor: [t.acc, t.pos, t.cta, t.mut, t.tx, t.bar][i % 6],
          borderRadius: 3,
          stack: 'm',
        })),
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        plugins: { legend: { labels: { color: t.tx, boxWidth: 10 } }, tooltip: { callbacks: { label: (c: any) => ` ${c.dataset.label}: ${rupees(c.raw)}` } } },
        scales: { x: { stacked: true, grid: { display: false } }, y: { stacked: true, grid: { color: t.line }, ticks: { callback: (v: any) => `₹${(Number(v) / 1e5).toFixed(1)}L` } } },
      },
    }),
    [timeline],
  );

  if (!ipos.length) return <Empty title="No open or upcoming IPOs to plan for">Check back when new IPOs are announced.</Empty>;

  return (
    <div className="grid gap-6 grid-cols-[minmax(0,1fr)] lg:grid-cols-[1fr_380px] items-start">
      <div className="space-y-3">
        {ipos.map((x) => {
          const p = pickOf(x);
          return (
            <div key={x.id} className={`card p-4 md:p-5 transition-colors ${p.on ? '!border-acc' : ''}`}>
              <div className="flex items-center gap-3">
                <input type="checkbox" checked={p.on} onChange={(e) => set(x, { on: e.target.checked })} className="accent-[var(--acc)] size-5 cursor-pointer" aria-label={`Include ${x.company_name}`} />
                <IpoLogo x={x} size={40} />
                <div className="flex-1 min-w-0">
                  <a href={ipoHref(x)} className="font-semibold hover:text-acc line-clamp-2 leading-snug">{x.company_name}</a>
                  <div className="text-sm text-mut"><Countdown x={x} /> · {`${rupees(x.price_max! * x.lot_size!)} a lot`}</div>
                </div>
                <div className="text-right num font-semibold hidden sm:block">{p.on ? rupees(amountOf(x)) : ''}</div>
              </div>
              {p.on && (
                <div className="mt-4 flex flex-wrap items-center gap-x-6 gap-y-3 border-t border-line pt-4 text-sm">
                  <Stepper label="Lots each" value={p.lots} min={minLots(x)} max={50} onChange={(lots) => set(x, { lots })} />
                  <Stepper label="Applicants" icon value={p.people} min={1} max={10} onChange={(people) => set(x, { people })} />
                  <span className="text-mut">{`Blocked till ~${day(x.expected_allotment_date)}`}</span>
                  {p.lots * x.lot_size! * x.price_max! > 200000 && <span className="chip bg-warnbg text-warn">Over ₹2 lakh each: HNI category</span>}
                  <a href={`/apply/?ipo=${encodeURIComponent(x.id)}&lots=${p.lots}`} className="btn-cta btn-sm ml-auto">{x.status === 'open' ? 'Apply' : 'Pre-apply'}</a>
                </div>
              )}
            </div>
          );
        })}
      </div>

      <aside className="lg:sticky lg:top-24 space-y-4">
        <div className="card p-6">
          <div className="text-sm text-mut">Total to keep in bank accounts</div>
          <div className="num text-4xl font-bold tracking-tight mt-1 text-acc"><CountUp value={total} format={(n) => rupees(Math.round(n))} /></div>
          <dl className="mt-5 grid grid-cols-2 gap-4 text-sm">
            <div><dt className="text-mut">IPOs</dt><dd className="num font-semibold text-lg">{chosen.length}</dd></div>
            <div><dt className="text-mut">Applications</dt><dd className="num font-semibold text-lg">{apps}</dd></div>
            <div className="col-span-2"><dt className="text-mut">Most blocked on one day</dt><dd className="num font-semibold text-lg">{rupees(timeline.peak)}</dd></div>
          </dl>
          <p className="mt-4 text-xs text-mut">At the upper price. Each applicant needs this in their own bank account linked to their UPI. Money for shares not allotted is released after allotment.</p>
        </div>
        {chosen.length > 0 && (
          <div className="card p-6">
            <h2 className="font-semibold">Money blocked, day by day</h2>
            <div className="mt-4"><Chart config={config} label={`Money blocked per day, peak ${rupees(timeline.peak)}`} height={240} /></div>
          </div>
        )}
      </aside>
    </div>
  );
}

function Stepper({ label, value, min, max, onChange, icon }: { label: string; value: number; min: number; max: number; onChange: (n: number) => void; icon?: boolean }) {
  return (
    <span className="flex items-center gap-2">
      <span className="text-mut flex items-center gap-1">{icon && <Users className="size-4" aria-hidden />}{label}</span>
      <span className="flex items-center rounded-lg border border-line" role="group" aria-label={label}>
        <button className="grid size-8 place-items-center text-mut hover:text-tx disabled:opacity-40 cursor-pointer" aria-label={`Fewer ${label.toLowerCase()}`} disabled={value <= min} onClick={() => onChange(value - 1)}><Minus className="size-3.5" /></button>
        <span className="num w-8 text-center font-semibold" aria-live="polite">{value}</span>
        <button className="grid size-8 place-items-center text-mut hover:text-tx disabled:opacity-40 cursor-pointer" aria-label={`More ${label.toLowerCase()}`} disabled={value >= max} onClick={() => onChange(value + 1)}><Plus className="size-3.5" /></button>
      </span>
    </span>
  );
}
