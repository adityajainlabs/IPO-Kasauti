// What an application's status means for the user (docs/api.md, "status" table).
// Applying never means shares are allotted: allotment is shown separately.
import type { Application } from '../../types/api';
import { day, rupees } from '../utils/format';

export type Tone = 'pos' | 'neg' | 'warn' | 'acc' | 'mut';
export interface StatusText { label: string; tone: Tone; detail: string }

const FAIL: Record<string, string> = {
  price_band_changed: 'The price band changed before bidding opened. Nothing was sent to NSE; apply again at the new price.',
  category_changed: 'The investor category changed before bidding opened. Nothing was sent to NSE; apply again.',
  bidding_closed: 'Bidding closed before this could be sent. Nothing was sent to NSE.',
  ipo_not_on_nse: 'This IPO was not on NSE when bidding opened. Nothing was sent.',
};

export function statusText(a: Application): StatusText {
  if (a.dry_run && a.status !== 'failed' && a.status !== 'cancelled')
    return { label: 'Test application', tone: 'warn', detail: 'Checked by the server but not sent to NSE (test mode). No UPI mandate will come.' };
  switch (a.status) {
    case 'queued':
      return { label: 'Pre-applied', tone: 'acc', detail: `Saved and checked. Goes to NSE when bidding opens${a.queued_for ? ` on ${day(a.queued_for)}` : ''}; the UPI mandate comes that day.` };
    case 'submitting':
      return { label: 'Sending to NSE', tone: 'acc', detail: 'Being sent to NSE now. Check again in a minute.' };
    case 'pending':
      return { label: 'Confirming', tone: 'warn', detail: "NSE hasn't confirmed yet. Don't apply again; this updates on its own." };
    case 'cancelled':
      return { label: 'Cancelled', tone: 'mut', detail: a.nse.payment_state === 'released' ? 'Cancelled. The blocked amount was released.' : 'Cancelled. You can apply again.' };
    case 'failed':
      return { label: 'Failed', tone: 'neg', detail: (a.fail_code && FAIL[a.fail_code]) || a.nse.reason || 'NSE did not accept this application. You can apply again.' };
    case 'submitted':
      switch (a.nse.payment_state) {
        case 'blocked':
          return { label: 'Applied', tone: 'pos', detail: `Money blocked${a.nse.upi_amount_blocked ? `: ${rupees(a.nse.upi_amount_blocked)}` : ''}. Wait for allotment.` };
        case 'failed':
          return { label: 'Payment failed', tone: 'neg', detail: 'The UPI mandate failed or was declined. Apply again before bidding closes.' };
        case 'released':
          return { label: 'Money released', tone: 'mut', detail: 'The UPI block was released.' };
        case 'mandate_pending':
          return { label: 'Approve UPI mandate', tone: 'warn', detail: `Open your UPI app (${a.upi_masked}) and approve the mandate before 5 PM on the last day.` };
        default:
          return { label: 'Submitted', tone: 'pos', detail: 'NSE accepted the application.' };
      }
  }
}

export const toneCls: Record<Tone, string> = {
  pos: 'bg-posbg text-pos',
  neg: 'bg-negbg text-neg',
  warn: 'bg-warnbg text-warn',
  acc: 'bg-tint text-acc',
  mut: 'bg-surf2 text-mut',
};

/** Steps of the application's life, for the status timeline. done = reached. */
export function steps(a: Application) {
  const sent = ['submitted', 'cancelled'].includes(a.status) && !!a.nse.status;
  const sentOk = a.status === 'submitted' && !a.dry_run; // a test application never reached NSE
  const paid = a.nse.payment_state === 'blocked' || a.nse.payment_state === 'released';
  const allot = a.allotment.status !== 'not_available';
  return [
    { label: 'Application created', done: true, when: a.created_at },
    { label: a.status === 'queued' ? `Goes to NSE ${a.queued_for ? day(a.queued_for) : 'when bidding opens'}` : 'Accepted by NSE', done: sentOk || sent, bad: a.status === 'failed' },
    { label: 'UPI mandate approved, money blocked', done: paid, bad: a.nse.payment_state === 'failed' },
    { label: allot ? (a.allotment.status === 'allotted' ? `Allotted ${a.allotment.allotted_quantity} shares` : 'Not allotted') : 'Allotment', done: allot, bad: a.allotment.status === 'not_allotted' },
  ];
}
