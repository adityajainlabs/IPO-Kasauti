// Answer-first text for an IPO page, built only from the IPO's own data: a summary paragraph
// and FAQs (shown on the page and sent as FAQPage data). Missing values are left out, never guessed.
import type { IpoDetail } from '../../types/api';
import { band, crore, day, issueValue, num, rupees } from '../utils/format.ts';

const d = (s: string | null | undefined) => (s ? day(s, true) : null);
const board = (x: IpoDetail) => (x.board === 'sme' ? 'an SME' : 'a mainboard');

export function ipoSummary(x: IpoDetail): string {
  const name = `${x.company_name} IPO`;
  const open = d(x.open_date), close = d(x.close_date);
  const allot = d(x.allotment_date) ?? d(x.expected_allotment_date);
  const list = d(x.listing_date) ?? d(x.expected_listing_date);
  const size = issueValue(x.issue_size_shares, x.price_max);
  const out: string[] = [];

  if (x.status === 'upcoming') out.push(open && close ? `${name} opens for bidding on ${open} and closes on ${close}.` : `${name} is upcoming; the bidding dates are not announced yet.`);
  else if (x.status === 'open') out.push(close ? `${name} is open for bidding until 5 PM on ${close}${open ? ` (it opened on ${open})` : ''}.` : `${name} is open for bidding.`);
  else if (x.status === 'listed') out.push(`${name} has closed${list ? ` and the shares listed on ${list}` : ' and the shares are listed'}.`);
  else out.push(`${name} ${close ? `closed for bidding on ${close}` : 'has closed for bidding'}.`);

  if (x.price_min != null || x.price_max != null) out.push(`The price band is ${band(x.price_min, x.price_max)} per share${x.face_value ? ` (face value ${rupees(x.face_value)})` : ''}.`);
  if (x.issue_price != null) out.push(`The final issue price is ${rupees(x.issue_price)}.`);
  if (x.lot_size) out.push(`One lot is ${num(x.lot_size)} shares${x.min_investment ? `, and the minimum investment is ${rupees(x.min_investment)}` : ''}.`);
  out.push(`It is ${board(x)} issue${size ? ` of about ${crore(size)}` : ''}.`);
  if (x.status === 'upcoming' || x.status === 'open') {
    if (allot) out.push(`Allotment is expected on ${allot}${list ? ` and listing on ${list}` : ''}.`);
  } else if (x.status !== 'listed' && allot) out.push(`Allotment ${x.allotment_date ? 'was' : 'is expected'} on ${allot}${list ? `, with listing ${x.listing_date ? 'on' : 'expected on'} ${list}` : ''}.`);
  if (x.registrar_name ?? x.registrar) out.push(`The registrar is ${x.registrar_name ?? x.registrar}.`);
  return out.join(' ');
}

export function ipoFaqs(x: IpoDetail): [string, string][] {
  const n = `${x.company_name} IPO`;
  const open = d(x.open_date), close = d(x.close_date);
  const allot = d(x.allotment_date) ?? d(x.expected_allotment_date);
  const list = d(x.listing_date) ?? d(x.expected_listing_date);
  const reg = x.registrar_name ?? x.registrar;
  const f: [string, string][] = [];

  if (open && close) f.push([`When does ${n} open and close?`, `${n} ${x.status === 'upcoming' ? 'opens' : 'opened'} on ${open} and ${x.status === 'upcoming' || x.status === 'open' ? 'closes' : 'closed'} on ${close}. UPI mandates must be approved by 5 PM on the closing day.`]);
  if (x.price_min != null || x.price_max != null) f.push([`What is the price band of ${n}?`, `The price band is ${band(x.price_min, x.price_max)} per share.${x.issue_price != null ? ` The final issue price is ${rupees(x.issue_price)}.` : ' Retail investors can bid at the cut-off price, which is the final issue price.'}`]);
  if (x.lot_size) f.push([`What is the lot size and minimum investment for ${n}?`, `One lot is ${num(x.lot_size)} shares.${x.min_investment ? ` The minimum investment is ${rupees(x.min_investment)}${x.board === 'sme' ? ', as SME IPOs need a larger minimum application' : ' at the upper price'}.` : ''} Retail investors can apply for up to ₹2 lakh.`]);
  if (allot) f.push([`What is the allotment date of ${n}?`, `Allotment ${x.allotment_date ? 'was on' : 'is expected on'} ${allot}.${reg ? ` You can check your allotment status on the registrar ${reg}'s website with your PAN or application number, or in My applications on IPOLagao if you applied here.` : ''}`]);
  if (list) f.push([`When will ${n} list?`, `Listing ${x.listing_date ? 'was on' : 'is expected on'} ${list}. Allotted shares reach your demat account before listing.`]);
  if (reg) f.push([`Who is the registrar of ${n}?`, `${reg} is the registrar. It decides the allotment and runs the allotment status page.`]);
  f.push([`Is ${n} a mainboard or SME IPO?`, x.board === 'sme' ? `${n} is an SME IPO. SME issues list on the exchanges' SME platforms and usually need a bigger minimum application than mainboard IPOs.` : `${n} is a mainboard IPO. Retail investors can bid up to ₹2 lakh, including at the cut-off price.`]);
  if (x.status === 'open' || x.status === 'upcoming') f.push([`How do I apply for ${n} with UPI?`, `Log in to IPOLagao with Google, add each investor's PAN, demat account and UPI ID, choose the lots and confirm. The application goes to NSE, and you approve the UPI mandate in your UPI app to block the amount. It is debited only if shares are allotted.`]);
  return f;
}
