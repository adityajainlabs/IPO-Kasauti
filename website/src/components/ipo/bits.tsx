// Small IPO pieces shared by Astro pages (rendered to HTML) and React islands.
import type { IpoSummary } from '../../types/api';
import { band, boardLabel, day, rupees, slugOf, statusLabel, todayIST } from '../../lib/utils/format';
import { closesAt, left, opensAt, useNow } from '../../lib/utils/time';
import { useEffect, useState } from 'react';
import { Star } from 'lucide-react';
import { onStore, watchlist } from '../../lib/utils/local';
import { toast } from '../../lib/utils/toast';

/** Star to add/remove an IPO from the watchlist (kept in this browser). */
export function WatchStar({ x, className = '' }: { x: Pick<IpoSummary, 'id' | 'symbol' | 'company_name'>; className?: string }) {
  const [on, setOn] = useState(false);
  useEffect(() => {
    const sync = () => setOn(watchlist.has(x.id));
    sync();
    return onStore(sync);
  }, [x.id]);
  return (
    <button type="button" aria-pressed={on} aria-label={on ? `Stop watching ${x.company_name}` : `Watch ${x.company_name}`}
      onClick={(e) => {
        e.preventDefault();
        const now = watchlist.toggle({ id: x.id, symbol: x.symbol, name: x.company_name });
        toast(now ? `Watching ${x.company_name}. You'll get alerts when it opens, closes or allots.` : 'Removed from your watchlist', 'ok');
      }}
      className={`grid size-9 place-items-center rounded-full border border-line bg-surf/90 backdrop-blur cursor-pointer transition-transform active:scale-90 hover:border-acc ${className}`}>
      <Star className={`size-4 transition-colors ${on ? 'fill-acc text-acc' : 'text-mut'}`} />
    </button>
  );
}

/** Live time left to bid (open) or to opening (upcoming). Falls back to the date line before hydration. */
export function Countdown({ x, bar = false }: { x: IpoSummary; bar?: boolean }) {
  const now = useNow();
  if (now == null) return <>{whenLine(x, null)}</>;
  if (!x.close_date || !x.open_date || !['open', 'upcoming'].includes(x.status)) return <>{whenLine(x)}</>;
  if (x.status === 'upcoming') return <>{`Opens in ${left(opensAt(x.open_date) - now)}`}</>;
  const end = closesAt(x.close_date), start = opensAt(x.open_date);
  const ms = end - now;
  const frac = Math.max(0.04, Math.min(1, ms / (end - start)));
  const urgent = ms < 86400000;
  return (
    <span className="inline-flex flex-col gap-1 min-w-[96px]">
      <span className={urgent ? 'text-neg font-semibold' : 'text-pos font-medium'}>{ms <= 0 ? 'Bidding closed' : `${left(ms)} left`}</span>
      {bar && (
        <span className="h-1 rounded-full bg-surf2 overflow-hidden" aria-hidden>
          <span className={`block h-full rounded-full ${urgent ? 'bg-neg' : 'bg-pos'}`} style={{ width: `${frac * 100}%` }} />
        </span>
      )}
    </span>
  );
}

export function IpoLogo({ x, size = 44 }: { x: Pick<IpoSummary, 'logo_url' | 'initials' | 'company_name'>; size?: number }) {
  const s = { width: size, height: size };
  return x.logo_url ? (
    <img src={x.logo_url} alt="" style={s} loading="lazy" className="rounded-xl bg-white object-contain p-1 shrink-0 border border-line" />
  ) : (
    <div style={s} aria-hidden className="rounded-xl bg-tint text-acc grid place-items-center font-bold shrink-0 text-sm">
      {x.initials || x.company_name.slice(0, 2).toUpperCase()}
    </div>
  );
}

const statusCls: Record<string, string> = {
  open: 'bg-posbg text-pos',
  upcoming: 'bg-tint text-acc',
  closed: 'bg-surf2 text-mut',
  listed: 'bg-surf2 text-tx',
  archived: 'bg-surf2 text-mut',
};
export const StatusBadge = ({ s }: { s: string }) => (
  <span className={`chip ${statusCls[s] ?? 'bg-surf2 text-tx'}`}>
    {s === 'open' && <span className="size-1.5 rounded-full bg-pos" aria-hidden />}
    {statusLabel[s] ?? s}
  </span>
);
export const BoardBadge = ({ b }: { b: string }) => <span className="chip border border-line text-mut">{boardLabel(b)}</span>;

/** One line about timing: "Closes today", "Opens 12 Dec", "Allotment 11 Dec". */
/** today = null before hydration: no "Closes today", only dates that do not depend on the day. */
export function whenLine(x: IpoSummary, today: string | null = todayIST()) {
  const t = today;
  if (x.status === 'open') return x.close_date === t ? 'Closes today' : `Closes ${day(x.close_date)}`;
  if (x.status === 'upcoming') return x.open_date ? `Opens ${day(x.open_date)}` : 'Dates to be announced';
  if (x.status === 'closed') return x.expected_allotment_date ? `Allotment ${day(x.expected_allotment_date)} (est.)` : 'Closed';
  if (x.status === 'listed') return x.expected_listing_date ? `Listed ${day(x.expected_listing_date)}` : 'Listed';
  return statusLabel[x.status] ?? x.status;
}

/** IPO page address; pre = '/hi' on Hindi pages. */
export const ipoHref = (x: Pick<IpoSummary, 'symbol'>, pre = '') => `${pre}/ipos/${slugOf(x.symbol)}/`;

export function IpoCard({ x, pre = '' }: { x: IpoSummary; pre?: string }) {
  return (
    <div className="relative">
    <WatchStar x={x} className="absolute right-3 top-3 z-10" />
    <a href={ipoHref(x, pre)} className="card group flex h-full flex-col p-5 transition-[border-color,transform,box-shadow] duration-200 hover:border-acc/60 hover:-translate-y-0.5 hover:shadow-[0_18px_40px_-24px_var(--acc)] focus-visible:border-acc">
      <div className="flex items-start gap-3">
        <IpoLogo x={x} />
        <div className="min-w-0 flex-1 pr-8">
          <h3 className="font-semibold leading-snug group-hover:text-acc transition-colors line-clamp-2">{x.company_name}</h3>
          <div className="mt-1.5 flex flex-wrap gap-1.5">
            <StatusBadge s={x.status} />
            <BoardBadge b={x.board} />
          </div>
        </div>
      </div>
      <dl className="mt-5 grid grid-cols-3 gap-3 text-sm">
        <div>
          <dt className="text-mut">Price band</dt>
          <dd className="num font-semibold mt-0.5">{band(x.price_min, x.price_max)}</dd>
        </div>
        <div>
          <dt className="text-mut">Lot</dt>
          <dd className="num font-semibold mt-0.5">{x.lot_size ?? '—'} sh</dd>
        </div>
        <div>
          <dt className="text-mut">Min. invest</dt>
          <dd className="num font-semibold mt-0.5">{rupees(x.min_investment)}</dd>
        </div>
      </dl>
      <div className="mt-4 pt-4 border-t border-line flex items-center justify-between text-sm">
        <span className={x.status === 'upcoming' ? 'text-acc font-medium' : 'text-mut'}><Countdown x={x} bar /></span>
        <span className="text-mut">{day(x.open_date)} – {day(x.close_date)}</span>
      </div>
    </a>
    </div>
  );
}

export function Empty({ title, children }: { title: string; children?: React.ReactNode }) {
  return (
    <div className="rounded-2xl border border-dashed border-line px-6 py-10 text-center">
      <p className="font-semibold">{title}</p>
      {children && <div className="mt-1.5 text-mut text-[15px]">{children}</div>}
    </div>
  );
}
