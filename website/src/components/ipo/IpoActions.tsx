// Apply / watch / remind buttons on an IPO page. Re-reads the IPO so the buttons follow its live status.
import { useEffect, useState } from 'react';
import { CalendarPlus, GitCompare, Share2, Star } from 'lucide-react';
import type { IpoDetail } from '../../types/api';
import { getIpo } from '../../lib/api/ipos';
import { useLive } from '../../lib/api/useLive';
import { downloadIcs } from '../../lib/utils/ics';
import { onStore, watchlist } from '../../lib/utils/local';
import { toast } from '../../lib/utils/toast';
import { Countdown, StatusBadge } from './bits';

export default function IpoActions({ initial }: { initial: IpoDetail }) {
  const { data: x } = useLive(initial, (s) => getIpo(initial.id, s), [initial.id]);
  const [watched, setWatched] = useState(false);
  useEffect(() => {
    const sync = () => setWatched(watchlist.has(x.id));
    sync();
    return onStore(sync);
  }, [x.id]);

  const share = async () => {
    const data = { title: `${x.company_name} IPO`, url: location.href };
    if (navigator.share) await navigator.share(data).catch(() => {});
    else {
      await navigator.clipboard.writeText(location.href);
      toast('Link copied', 'ok');
    }
  };
  const canApply = x.status === 'open' || x.status === 'upcoming';

  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center gap-2 text-sm">
        <StatusBadge s={x.status} />
        <span className={x.status === 'upcoming' ? 'text-acc font-medium' : 'text-mut'}><Countdown x={x} /></span>
      </div>
      {canApply ? (
        <a href={`/apply/?ipo=${encodeURIComponent(x.id)}`} className="btn-cta h-12 text-base">
          {x.status === 'open' ? 'Apply now' : 'Pre-apply'}
        </a>
      ) : (
        <a href="/allotment/" className="btn-ghost h-12">Check allotment</a>
      )}
      {x.status === 'upcoming' && <p className="text-xs text-mut">Pre-apply is checked now and sent to NSE when bidding opens. The UPI mandate comes that day.</p>}
      <div className="grid grid-cols-2 gap-2">
        <button
          className="btn-ghost btn-sm"
          aria-pressed={watched}
          onClick={() => {
            const on = watchlist.toggle({ id: x.id, symbol: x.symbol, name: x.company_name });
            toast(on ? 'Added to your watchlist' : 'Removed from your watchlist', 'ok');
          }}
        >
          <Star className={`size-4 ${watched ? 'fill-acc text-acc' : ''}`} /> {watched ? 'Watching' : 'Watch'}
        </button>
        <button className="btn-ghost btn-sm" onClick={() => (downloadIcs(x), toast('Calendar file downloaded', 'ok'))} disabled={!x.open_date}>
          <CalendarPlus className="size-4" /> Remind
        </button>
        <button className="btn-ghost btn-sm" onClick={share}><Share2 className="size-4" /> Share</button>
        <a className="btn-ghost btn-sm" href={`/compare/?s=${encodeURIComponent(x.symbol)}`}><GitCompare className="size-4" /> Compare</a>
      </div>
    </div>
  );
}
