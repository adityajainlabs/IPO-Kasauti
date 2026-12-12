// Apply rules, the same checks as the app (app/lib/pans/pan_store.dart, app/lib/apply/apply_draft.dart)
// and the server (backend-go/internal/apply/investor.go, validate.go). The server checks again and decides.
import type { ApplyBody, IpoSummary } from '../../types/api';

export interface Investor {
  id: string;
  name: string;
  pan: string;
  depository: 'NSDL' | 'CDSL';
  dpId?: string; // NSDL only: IN + 6 digits
  boId: string; // NSDL client ID (8 digits) or CDSL BO ID (16 digits)
  upi: string;
}

export const RE = {
  pan: /^[A-Z]{5}[0-9]{4}[A-Z]$/,
  nsdlDp: /^IN[0-9]{6}$/,
  nsdlClient: /^[0-9]{8}$/,
  cdslBo: /^[0-9]{16}$/,
  upi: /^[A-Za-z0-9._-]{2,40}@[A-Za-z][A-Za-z0-9]{1,19}$/,
  name: /^[A-Za-z][A-Za-z .']{0,49}$/,
};

export const MSG: Record<string, string> = {
  required: 'This is required.',
  invalid_client_name: 'Use letters only, as on the PAN card (up to 50).',
  invalid_pan: 'Enter a valid 10-character PAN, like ABCDE1234F.',
  pan_not_individual: 'Only individual PANs can apply (4th letter is P).',
  duplicate: 'This PAN is already saved.',
  invalid_dp_id: 'DP ID is IN followed by 6 digits, like IN301234.',
  invalid_client_ben_id: 'NSDL client ID is 8 digits; CDSL BO ID is 16 digits.',
  invalid_upi: 'Enter a UPI ID like name@okhdfc.',
  below_min_bid_quantity: 'Below the minimum bid for this IPO.',
  not_multiple_of_lot: 'Quantity must be whole lots.',
  invalid_price: 'Enter your bid price.',
  outside_price_band: 'Price must be inside the price band.',
  cutoff_not_allowed: 'HNI bids cannot be at cut-off. Enter a price.',
  above_retail_limit: 'Retail bids can be up to ₹2,00,000. Pick fewer lots or the HNI category.',
  below_hni_minimum: 'HNI bids must be above ₹2,00,000. Pick more lots or the Retail category.',
};

/** Field -> error code. Empty = fine. */
export function checkInvestor(p: Investor, others: Investor[] = []): Record<string, string> {
  const e: Record<string, string> = {};
  if (!p.name.trim()) e.name = 'required';
  else if (!RE.name.test(p.name.trim())) e.name = 'invalid_client_name';
  if (!RE.pan.test(p.pan)) e.pan = 'invalid_pan';
  else if (p.pan[3] !== 'P') e.pan = 'pan_not_individual';
  else if (others.some((o) => o.id !== p.id && o.pan === p.pan)) e.pan = 'duplicate';
  if (p.depository === 'NSDL' && !RE.nsdlDp.test(p.dpId ?? '')) e.dpId = 'invalid_dp_id';
  if (p.depository === 'NSDL' && !RE.nsdlClient.test(p.boId)) e.boId = 'invalid_client_ben_id';
  if (p.depository === 'CDSL' && !RE.cdslBo.test(p.boId)) e.boId = 'invalid_client_ben_id';
  if (p.upi.length > 45 || !RE.upi.test(p.upi)) e.upi = 'invalid_upi';
  return e;
}

/** Investor category the user picks. The server confirms it from the amount (ca_code). */
export type Category = 'retail' | 'hni';
export const RETAIL_LIMIT = 200000;

export function minLots(x: IpoSummary) {
  const lot = x.lot_size ?? 1;
  const min = x.min_bid_quantity ?? lot;
  return Math.max(1, Math.ceil(min / lot));
}

/** Most lots a retail investor can bid at this price (₹2 lakh). */
export function maxRetailLots(x: IpoSummary, price: number) {
  return Math.floor(RETAIL_LIMIT / (price * (x.lot_size ?? 1)));
}

export interface Bid { lots: number; cutOff: boolean; price: number | null }

/** Price used for the money block: cut-off = upper band. */
export const perShare = (x: IpoSummary, b: Bid) => (b.cutOff ? x.price_max : b.price);
export const amountOf = (x: IpoSummary, b: Bid) => {
  const p = perShare(x, b);
  return p == null ? null : p * b.lots * (x.lot_size ?? 1);
};

export function checkBid(x: IpoSummary, b: Bid, cat: Category): Record<string, string> {
  const e: Record<string, string> = {};
  const lot = x.lot_size ?? 1;
  const q = b.lots * lot;
  if (!Number.isInteger(b.lots) || q < (x.min_bid_quantity ?? lot)) e.qty = 'below_min_bid_quantity';
  if (b.cutOff && cat === 'hni') e.price = 'cutoff_not_allowed';
  if (!b.cutOff) {
    const p = b.price;
    if (p == null || !(p > 0) || Math.round(p * 100) !== p * 100) e.price = 'invalid_price';
    else if ((x.price_min != null && p < x.price_min) || (x.price_max != null && p > x.price_max)) e.price = 'outside_price_band';
  }
  const amt = amountOf(x, b);
  if (!e.qty && !e.price && amt != null) {
    if (cat === 'retail' && amt > RETAIL_LIMIT) e.qty = 'above_retail_limit';
    if (cat === 'hni' && amt <= RETAIL_LIMIT) e.qty = 'below_hni_minimum';
  }
  return e;
}

/** Request body for POST /applications (one investor, one bid). */
export function applyBody(x: IpoSummary, b: Bid, p: Investor): ApplyBody {
  return {
    ipo_id: x.id,
    bids: [{ quantity: b.lots * (x.lot_size ?? 1), at_cut_off: b.cutOff, ...(b.cutOff ? {} : { price: b.price! }) }],
    investor: {
      pan: p.pan,
      depository: p.depository,
      ...(p.depository === 'NSDL' ? { dp_id: p.dpId } : {}),
      client_ben_id: p.boId,
      upi: p.upi,
      client_name: p.name.trim(),
    },
  };
}

/** Server 422 field -> form key (app: ApplyDraft.fromServer). */
export function fieldKey(f: string) {
  if (f.endsWith('.quantity') || f === 'bids') return 'qty';
  if (f.endsWith('.price') || f.endsWith('.at_cut_off')) return 'price';
  const m: Record<string, string> = {
    'investor.pan': 'pan', 'investor.client_name': 'name', 'investor.depository': 'dep',
    'investor.dp_id': 'dpId', 'investor.client_ben_id': 'boId', 'investor.upi': 'upi',
  };
  return m[f] ?? 'general';
}

/** Idempotency-Key: 32 hex chars from a secure random source. */
export const newIdemKey = () => Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join('');

export const maskPan = (pan: string) => (pan.length === 10 ? `XXXXXX${pan.slice(6)}` : 'XXXXXXXXXX');
/** "as***@okhdfc" (same as the server's masked UPI). */
export const maskUpi = (upi: string) => { const at = upi.lastIndexOf('@'); return at < 2 ? '***' : `${upi.slice(0, 2)}***${upi.slice(at)}`; };
