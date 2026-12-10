// Hero panel: today's open IPOs, closing soonest first, with how much of the bidding window is left.
import type { IpoSummary } from '../../types/api';
import { liveIpos } from '../../lib/api/ipos';
import { useLive } from '../../lib/api/useLive';
import { band, rupees } from '../../lib/utils/format';
import { Countdown, IpoLogo, ipoHref } from './bits';
import { L, t, useHi } from '../../lib/i18n/lang';

export default function LiveBoard({ initial, pre = '' }: { initial: IpoSummary[]; pre?: string }) {
  const { data, loading } = useLive(initial, () => liveIpos());
  const open = data.filter((x) => x.status === 'open').sort((a, b) => (a.close_date ?? '').localeCompare(b.close_date ?? ''));
  const next = data.filter((x) => x.status === 'upcoming').sort((a, b) => (a.open_date ?? '9').localeCompare(b.open_date ?? '9'));
  const rows = [...open, ...next].slice(0, 5);
  const h = useHi();

  return (
    <div className="card p-2 md:p-3">
      <div className="flex items-center justify-between px-3 pt-2 pb-3">
        <div className="flex items-center gap-2 text-sm font-medium">
          <span className="relative flex size-2.5" aria-hidden>
            <span className="absolute inline-flex size-full rounded-full bg-pos opacity-60 motion-safe:animate-ping" />
            <span className="relative inline-flex size-2.5 rounded-full bg-pos" />
          </span>
          {L(h, `${open.length} open now · ${next.length} upcoming`, `${open.length} अभी खुले · ${next.length} आगामी`)}
        </div>
        <a href={`${pre}/ipos/`} className="text-sm text-acc hover:underline">All IPOs</a>
      </div>
      <ul className="flex flex-col gap-1" aria-busy={loading}>
        {rows.length === 0 && <li className="px-3 py-8 text-center text-mut">No IPO is open right now. See the calendar for what opens next.</li>}
        {rows.map((x, i) => (
          <li key={x.id} className="motion-safe:animate-[rise_.5s_ease-out_both]" style={{ animationDelay: `${120 + i * 70}ms` }}>
            <a href={ipoHref(x, pre)} className="flex items-center gap-3 rounded-xl px-3 py-3 hover:bg-surf2 transition-colors">
              <IpoLogo x={x} size={40} />
              <div className="min-w-0 flex-1">
                <div className="font-medium leading-snug line-clamp-2">{x.company_name}</div>
                <div className="text-sm text-mut num">{band(x.price_min, x.price_max)}<span className="hidden sm:inline"> · min {rupees(x.min_investment)}</span></div>
              </div>
              <div className="text-right shrink-0 w-24 sm:w-28 text-sm">
                {x.status === 'open' ? <Countdown x={x} bar /> : <span className="text-acc font-medium"><Countdown x={x} /></span>}
              </div>
            </a>
          </li>
        ))}
      </ul>
    </div>
  );
}
