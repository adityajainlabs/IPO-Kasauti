// Slim bar with name, price and Apply that slides in once the main price box scrolls out of view.
// Top of the screen on desktop, above the bottom bar on phones.
import { useEffect, useState } from 'react';
import type { IpoSummary } from '../../types/api';
import { band } from '../../lib/utils/format';
import { Countdown, IpoLogo, WatchStar } from './bits';

export default function StickyApply({ x, target = 'apply-box' }: { x: IpoSummary; target?: string }) {
  const [show, setShow] = useState(false);
  useEffect(() => {
    const el = document.getElementById(target);
    if (!el) return;
    const io = new IntersectionObserver(([e]) => setShow(!e.isIntersecting && e.boundingClientRect.top < 0), { rootMargin: '-64px 0px 0px 0px' });
    io.observe(el);
    return () => io.disconnect();
  }, [target]);
  const canApply = x.status === 'open' || x.status === 'upcoming';

  return (
    <div aria-hidden={!show} className={`fixed inset-x-0 z-30 bottom-14 md:bottom-auto md:top-16 transition-all duration-300 ${show ? 'opacity-100 translate-y-0' : 'pointer-events-none opacity-0 translate-y-3 md:-translate-y-3'}`}>
      <div className="border-y border-line bg-bg/90 backdrop-blur-md">
        <div className="wrap flex h-14 items-center gap-3">
          <IpoLogo x={x} size={32} />
          <div className="min-w-0 flex-1">
            <div className="truncate font-semibold text-sm">{x.company_name}</div>
            <div className="text-xs text-mut num">{band(x.price_min, x.price_max)} · <Countdown x={x} /></div>
          </div>
          <WatchStar x={x} className="hidden sm:grid" />
          {canApply ? (
            <a href={`/apply/?ipo=${encodeURIComponent(x.id)}`} tabIndex={show ? 0 : -1} className="btn-cta btn-sm">{x.status === 'open' ? 'Apply now' : 'Pre-apply'}</a>
          ) : (
            <a href="/allotment/" tabIndex={show ? 0 : -1} className="btn-ghost btn-sm">Check allotment</a>
          )}
        </div>
      </div>
    </div>
  );
}
