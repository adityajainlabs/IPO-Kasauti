import { useEffect, useState } from 'react';

// Retail bidding on NSE closes at 5 PM IST on the last day (docs/apply.md, category end time).
// shortcut: 5 PM is the usual retail end time; per-category times from ipomaster are not in the public API yet.
export const closesAt = (date: string) => new Date(`${date}T17:00:00+05:30`).getTime();
export const opensAt = (date: string) => new Date(`${date}T10:00:00+05:30`).getTime();

/** Current time, ticking every `ms`. null on the server and the first render, so HTML matches. */
export function useNow(ms = 30000) {
  const [now, setNow] = useState<number | null>(null);
  useEffect(() => {
    setNow(Date.now());
    const t = setInterval(() => setNow(Date.now()), ms);
    return () => clearInterval(t);
  }, [ms]);
  return now;
}

/** Today's date in IST (YYYY-MM-DD) once mounted; null on the server and the first render, so the HTML
 *  (built hours or days earlier) matches and React does not throw error #418. */
export function useToday() {
  const now = useNow(60000);
  return now == null ? null : new Date(now).toLocaleDateString('en-CA', { timeZone: 'Asia/Kolkata' });
}

/** "2d 4h", "3h 12m", "8m". */
export function left(ms: number) {
  if (ms <= 0) return 'closed';
  const m = Math.floor(ms / 60000);
  const d = Math.floor(m / 1440), h = Math.floor((m % 1440) / 60), mm = m % 60;
  if (d) return `${d}d ${h}h`;
  if (h) return `${h}h ${mm}m`;
  return `${mm}m`;
}
