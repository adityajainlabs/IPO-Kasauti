// Alert rules for the header bell, from real data only (see components/layout/AlertsBell.tsx).
import type { Application, IpoSummary } from '../../types/api';
import { addDaysIso, slugOf } from './format.ts';
import { closesAt, left } from './time.ts';

const ipoHref = (x: Pick<IpoSummary, 'symbol'>) => `/ipos/${slugOf(x.symbol)}/`;

export interface Alert { key: string; tone: 'warn' | 'pos' | 'acc' | 'neg'; title: string; text: string; href: string }

export function buildAlerts(apps: Application[], ipos: IpoSummary[], watched: string[], today: string, now: number): Alert[] {
  const out: Alert[] = [];
  const name = (id: string, sym: string) => ipos.find((x) => x.id === id)?.company_name ?? sym;
  for (const a of apps) {
    const href = `/dashboard/?app=${encodeURIComponent(a.id)}`;
    if (a.dry_run) continue;
    if (a.status === 'submitted' && a.nse.payment_state === 'mandate_pending')
      out.push({ key: `m-${a.id}`, tone: 'warn', title: `Approve the UPI mandate: ${name(a.ipo_id, a.symbol)}`, text: `Open your UPI app (${a.upi_masked}) and approve ${a.pan_masked}'s mandate before 5 PM on the last day.`, href });
    if (a.status === 'queued' && a.queued_for === today)
      out.push({ key: `q-${a.id}`, tone: 'acc', title: `Pre-application goes out today: ${name(a.ipo_id, a.symbol)}`, text: 'Your UPI mandate request comes today after 10 AM.', href });
    if (a.allotment.status === 'allotted')
      out.push({ key: `al-${a.id}`, tone: 'pos', title: `Allotted: ${name(a.ipo_id, a.symbol)}`, text: `${a.allotment.allotted_quantity} shares for ${a.pan_masked}.`, href });
  }
  const tomorrow = addDaysIso(today, 1);
  for (const x of ipos) {
    const w = watched.includes(x.id);
    if (x.status === 'open' && x.close_date === today && closesAt(today) > now)
      out.push({ key: `c-${x.id}-${today}`, tone: 'neg', title: `${w ? 'Watched: ' : ''}${x.company_name} closes today`, text: `Bidding ends at 5 PM, ${left(closesAt(today) - now)} left.`, href: ipoHref(x) });
    if (!w) continue;
    if (x.status === 'upcoming' && (x.open_date === today || x.open_date === tomorrow))
      out.push({ key: `o-${x.id}-${x.open_date}`, tone: 'acc', title: `Watched: ${x.company_name} opens ${x.open_date === today ? 'today' : 'tomorrow'}`, text: 'Bidding starts at 10 AM.', href: ipoHref(x) });
    if (x.status === 'open' && x.close_date === tomorrow)
      out.push({ key: `t-${x.id}-${tomorrow}`, tone: 'warn', title: `Watched: ${x.company_name} closes tomorrow`, text: 'Apply before 5 PM tomorrow.', href: ipoHref(x) });
    if (x.expected_allotment_date === today && x.status !== 'upcoming' && x.status !== 'open')
      out.push({ key: `a-${x.id}-${today}`, tone: 'pos', title: `Watched: ${x.company_name} allotment expected today`, text: 'Check your allotment.', href: '/allotment/' });
  }
  return out;
}

