// Listing gain: what you made (or lost) selling IPO shares at a price, before charges.
// Tax line is an estimate only: listed shares sold within 12 months = short-term capital gain at 20%
// (before surcharge and cess). Not tax advice.

export const STCG_RATE = 0.2;

export interface GainInput { issue: number; lot: number; lots: number; sell: number }
export interface Gain { shares: number; invested: number; value: number; gain: number; pct: number; tax: number; afterTax: number }

const r2 = (n: number) => Math.round(n * 100) / 100;

/** Null when an input is missing or not positive. */
export function calcGain({ issue, lot, lots, sell }: GainInput): Gain | null {
  if (!(issue > 0 && lot > 0 && lots > 0 && sell > 0)) return null;
  const shares = Math.round(lot) * Math.round(lots);
  const invested = r2(shares * issue);
  const value = r2(shares * sell);
  const gain = r2(value - invested);
  const tax = gain > 0 ? r2(gain * STCG_RATE) : 0;
  return { shares, invested, value, gain, pct: Math.round((gain / invested) * 1000) / 10, tax, afterTax: r2(gain - tax) };
}
