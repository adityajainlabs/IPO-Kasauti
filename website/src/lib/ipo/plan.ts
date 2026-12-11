// Numbers worked out from an IPO's own data (no new data needed): how many lots each investor
// category can bid for, and the T+2 day when blocked money is released and shares reach demat.

const RETAIL_MAX = 2_00_000; // ₹2 lakh
const SNII_MAX = 10_00_000; // ₹10 lakh

export interface LotRow { key: 'retailMin' | 'retailMax' | 'shniMin' | 'shniMax' | 'bhniMin'; lots: number; shares: number; amount: number }

/** Mainboard bid limits by category at the upper price. Null when lot or price is unknown. */
export function lotTable(lot: number | null, price: number | null, minShares?: number | null): LotRow[] | null {
  if (!lot || !price) return null;
  const per = lot * price;
  const row = (key: LotRow['key'], lots: number): LotRow => ({ key, lots, shares: lots * lot, amount: lots * per });
  const minLots = Math.max(1, Math.ceil((minShares ?? lot) / lot));
  const rMax = Math.floor(RETAIL_MAX / per);
  const sMax = Math.floor(SNII_MAX / per);
  const out: LotRow[] = [];
  if (rMax >= minLots) out.push(row('retailMin', minLots), row('retailMax', rMax));
  const sMin = Math.max(rMax + 1, minLots);
  if (sMax >= sMin) out.push(row('shniMin', sMin), row('shniMax', sMax));
  out.push(row('bhniMin', Math.max(sMax + 1, minLots)));
  return out;
}

const iso = (d: Date) => d.toISOString().slice(0, 10);
/** The working day before a date (skips Saturday and Sunday; exchange holidays are not known here). */
export function prevWorkday(date: string) {
  const d = new Date(`${date}T00:00:00Z`);
  do d.setUTCDate(d.getUTCDate() - 1);
  while (d.getUTCDay() === 0 || d.getUTCDay() === 6);
  return iso(d);
}

/** T+2: money unblocked and shares credited, the working day before listing (T+3), never before allotment. */
export function creditDate(allotment: string | null, listing: string | null) {
  if (!listing) return null;
  const d = prevWorkday(listing);
  return allotment && d < allotment ? allotment : d;
}
