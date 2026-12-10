// Alerts bell: what needs attention now, from real data only.
// - your applications: UPI mandate to approve, pre-apply going out today, shares allotted
// - your watchlist: opens or closes today/tomorrow, allotment expected today
// - any IPO whose bidding closes today
// "Seen" is remembered in this browser, so the red dot shows only new alerts.
import { useEffect, useMemo, useRef, useState } from 'react';
import { Bell, BellRing } from 'lucide-react';
import type { Application, IpoSummary } from '../../types/api';
import { listApplications, liveIpos } from '../../lib/api/ipos';
import { useSession } from '../../lib/auth/useSession';
import { todayIST } from '../../lib/utils/format';
import { buildAlerts } from '../../lib/utils/alerts';
import { onStore, watchlist } from '../../lib/utils/local';
import { useNow } from '../../lib/utils/time';

const SEEN = 'ipolagao.alerts.seen.v1';
const dot = { warn: 'bg-warn', pos: 'bg-pos', acc: 'bg-acc', neg: 'bg-neg' };

export default function AlertsBell() {
  const s = useSession();
  const now = useNow(60000);
  const [apps, setApps] = useState<Application[]>([]);
  const [ipos, setIpos] = useState<IpoSummary[]>([]);
  const [watched, setWatched] = useState<string[]>([]);
  const [seen, setSeen] = useState<string[]>([]);
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    liveIpos().then(setIpos).catch(() => {});
    try { setSeen(JSON.parse(localStorage.getItem(SEEN) ?? '[]')); } catch { /* none seen */ }
    const sync = () => setWatched(watchlist.all().map((w) => w.id));
    sync();
    // composedPath, not target: the clicked icon may already be re-rendered away.
    const close = (e: MouseEvent) => ref.current && !e.composedPath().includes(ref.current) && setOpen(false);
    document.addEventListener('click', close);
    const off = onStore(sync);
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false);
    document.addEventListener('keydown', esc);
    return () => {
      document.removeEventListener('keydown', esc);
      (off(), document.removeEventListener('click', close));
    };
  }, []);
  useEffect(() => {
    if (s) listApplications().then(setApps).catch(() => {});
  }, [s]);

  const alerts = useMemo(() => (now == null ? [] : buildAlerts(apps, ipos, watched, todayIST(), now)), [apps, ipos, watched, now]);
  const fresh = alerts.filter((a) => !seen.includes(a.key)).length;

  const toggle = () => {
    setOpen((o) => !o);
    if (!open && fresh) {
      const next = [...new Set([...seen, ...alerts.map((a) => a.key)])].slice(-200);
      setSeen(next);
      localStorage.setItem(SEEN, JSON.stringify(next));
    }
  };

  const I = fresh ? BellRing : Bell;
  return (
    // Phones: not positioned here, so the panel anchors to the sticky header and spans the screen.
    <div ref={ref} className="sm:relative">
      <button type="button" onClick={toggle} aria-expanded={open} aria-haspopup="dialog"
        aria-label={fresh ? `Alerts, ${fresh} new` : 'Alerts'}
        className="relative grid size-9 place-items-center rounded-lg border border-line text-mut hover:text-tx cursor-pointer">
        <I className={`size-[18px] ${fresh ? 'text-acc motion-safe:animate-[wiggle_1s_ease-in-out_2]' : ''}`} />
        {fresh > 0 && <span className="absolute -top-1 -right-1 grid min-w-4 h-4 place-items-center rounded-full bg-neg px-1 text-[10px] font-bold text-white num">{fresh}</span>}
      </button>
      {open && (
        <div role="dialog" aria-label="Alerts" className="absolute inset-x-3 top-full mt-2 z-50 card p-2 sm:inset-x-auto sm:right-0 sm:top-11 sm:mt-0 sm:w-[360px]">
          <div className="px-3 py-2 font-semibold">Alerts</div>
          {alerts.length === 0 ? (
            <p className="px-3 pb-4 text-sm text-mut">You're all caught up. Star IPOs with Watch to get alerts when they open, close or allot.</p>
          ) : (
            <ul className="max-h-[60vh] overflow-y-auto">
              {alerts.map((a) => (
                <li key={a.key}>
                  <a href={a.href} className="flex gap-3 rounded-xl px-3 py-2.5 hover:bg-surf2">
                    <span className={`mt-1.5 size-2 shrink-0 rounded-full ${dot[a.tone]}`} aria-hidden />
                    <span><span className="block text-sm font-medium">{a.title}</span><span className="block text-xs text-mut mt-0.5">{a.text}</span></span>
                  </a>
                </li>
              ))}
            </ul>
          )}
          {!s && <p className="border-t border-line px-3 pt-2 pb-1 text-xs text-mut"><a href="/login/" className="text-acc hover:underline">Log in</a> to also get alerts about your applications.</p>}
        </div>
      )}
    </div>
  );
}
