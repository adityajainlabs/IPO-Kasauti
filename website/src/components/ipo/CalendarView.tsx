// IPO calendar from GET /calendar: a month grid with event dots, and the day's events beside it.
import { useToday } from '../../lib/utils/time';
import { useEffect, useMemo, useState } from 'react';
import { ChevronLeft, ChevronRight } from 'lucide-react';
import type { Calendar, CalendarDay } from '../../types/api';
import { getCalendar } from '../../lib/api/ipos';
import { useLive } from '../../lib/api/useLive';
import { day, slugOf, todayIST } from '../../lib/utils/format';
import { IpoLogo } from './bits';

const EV: Record<string, { label: string; cls: string; dot: string }> = {
  open: { label: 'Opens', cls: 'bg-posbg text-pos', dot: 'bg-pos' },
  close: { label: 'Closes', cls: 'bg-negbg text-neg', dot: 'bg-neg' },
  expected_allotment: { label: 'Allotment (est.)', cls: 'bg-tint text-acc', dot: 'bg-acc' },
  expected_listing: { label: 'Listing (est.)', cls: 'bg-surf2 text-tx', dot: 'bg-tx' },
};

const ym = (d: string) => d.slice(0, 7);
const addMonth = (m: string, n: number) => {
  const [y, mo] = m.split('-').map(Number);
  const d = new Date(Date.UTC(y, mo - 1 + n, 1));
  return d.toISOString().slice(0, 7);
};

export default function CalendarView({ initial, pre = '' }: { initial: Calendar | null; pre?: string }) {
  const { data, loading, error, reload } = useLive<Calendar | null>(initial, (s) => getCalendar(s));
  // Build day until mounted (so the HTML matches), then the real day.
  const today = useToday() ?? initial?.from ?? todayIST();
  const byDate = useMemo(() => new Map((data?.days ?? []).map((d) => [d.date, d])), [data]);
  const [month, setMonth] = useState(ym(today));
  const [picked, setPicked] = useState(today);
  // When the real day becomes known (or changes), show it.
  useEffect(() => {
    setPicked(today);
    setMonth(ym(today));
  }, [today]);

  const cells = useMemo(() => {
    const [y, m] = month.split('-').map(Number);
    const first = new Date(Date.UTC(y, m - 1, 1));
    const lead = (first.getUTCDay() + 6) % 7; // Monday first
    const n = new Date(Date.UTC(y, m, 0)).getUTCDate();
    return [...Array(lead).fill(null), ...Array.from({ length: n }, (_, i) => `${month}-${String(i + 1).padStart(2, '0')}`)];
  }, [month]);

  const pickedDay: CalendarDay | undefined = byDate.get(picked);
  const upcoming = (data?.days ?? []).filter((d) => d.date >= today && d.events.length).slice(0, 8);
  const title = new Date(`${month}-01T00:00:00Z`).toLocaleDateString('en-IN', { month: 'long', year: 'numeric', timeZone: 'UTC' });
  const minM = ym(data?.from ?? today), maxM = ym(data?.to ?? today);

  return (
    <div className="grid gap-6 grid-cols-[minmax(0,1fr)] lg:grid-cols-[1.3fr_1fr]">
      <div className="card p-5 md:p-6">
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-semibold" aria-live="polite">{title}</h2>
          <div className="flex gap-1">
            <button className="btn-ghost btn-sm" aria-label="Previous month" disabled={month <= minM} onClick={() => setMonth((m) => addMonth(m, -1))}><ChevronLeft className="size-4" /></button>
            <button className="btn-ghost btn-sm" aria-label="Next month" disabled={month >= maxM} onClick={() => setMonth((m) => addMonth(m, 1))}><ChevronRight className="size-4" /></button>
          </div>
        </div>
        {error && <p className="mt-3 text-sm text-neg">Couldn't load the calendar: {error} <button className="underline" onClick={reload}>Retry</button></p>}
        <div className="mt-4 grid grid-cols-7 text-center text-xs text-mut" aria-hidden>
          {['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'].map((d) => <div key={d} className="py-2">{d}</div>)}
        </div>
        <div className="grid grid-cols-7 gap-1" role="grid" aria-busy={loading}>
          {cells.map((d, i) => {
            if (!d) return <div key={`x${i}`} />;
            const evs = byDate.get(d)?.events ?? [];
            const sel = d === picked;
            return (
              <button
                key={d}
                onClick={() => setPicked(d)}
                aria-pressed={sel}
                aria-label={`${day(d, true)}: ${evs.length ? `${evs.length} events` : 'no events'}`}
                className={`aspect-square rounded-xl p-1.5 flex flex-col items-center justify-between text-sm cursor-pointer transition-colors ${sel ? 'bg-acc text-white' : evs.length ? 'bg-surf2 hover:bg-bar/40' : 'hover:bg-surf2'} ${d === today && !sel ? 'ring-1 ring-acc' : ''}`}
              >
                <span className="num font-medium">{Number(d.slice(8))}</span>
                <span className="flex gap-0.5 flex-wrap justify-center">
                  {evs.slice(0, 4).map((e, j) => <span key={j} className={`size-1.5 rounded-full ${sel ? 'bg-white' : EV[e.event].dot}`} />)}
                </span>
              </button>
            );
          })}
        </div>
        <div className="mt-4 flex flex-wrap gap-3 text-xs text-mut">
          {Object.values(EV).map((e) => <span key={e.label} className="flex items-center gap-1.5"><span className={`size-2 rounded-full ${e.dot}`} />{e.label}</span>)}
        </div>
      </div>

      <div className="space-y-6">
        <section className="card p-5 md:p-6" aria-live="polite">
          <h2 className="text-lg font-semibold">{picked === today ? 'Today' : day(picked, true)}</h2>
          <EventList pre={pre} evs={pickedDay?.events ?? []} empty="Nothing on this day." />
        </section>
        <section className="card p-5 md:p-6">
          <h2 className="text-lg font-semibold">Next 30 days</h2>
          {upcoming.length === 0 ? <p className="mt-3 text-mut">No events announced.</p> : upcoming.map((d) => (
            <div key={d.date} className="mt-4">
              <div className="text-sm font-semibold text-mut">{d.date === today ? 'Today' : day(d.date)}</div>
              <EventList pre={pre} evs={d.events} empty="" />
            </div>
          ))}
        </section>
      </div>
    </div>
  );
}

function EventList({ evs, empty, pre = '' }: { evs: CalendarDay['events']; empty: string; pre?: string }) {
  if (!evs.length) return empty ? <p className="mt-3 text-mut">{empty}</p> : null;
  return (
    <ul className="mt-2 divide-y divide-line">
      {evs.map((e, i) => (
        <li key={i}>
          <a href={`${pre}/ipos/${slugOf(e.symbol)}/`} className="flex items-center gap-3 py-2.5 hover:text-acc">
            <IpoLogo x={{ logo_url: e.logo_url, initials: e.initials ?? '', company_name: e.company_name }} size={32} />
            <span className="flex-1 min-w-0 line-clamp-2 leading-snug font-medium">{e.company_name}</span>
            <span className={`chip ${EV[e.event].cls}`}>{EV[e.event].label}</span>
          </a>
        </li>
      ))}
    </ul>
  );
}
