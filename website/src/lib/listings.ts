// Listing-day prices of IPOs (saved by scripts/listings.mjs from NSE's end-of-day file) and the
// numbers shown on IPO pages and /ipos/listed/. Gains are before brokerage and taxes.
import data from '../data/listings.json' with { type: 'json' };

export interface Listing {
  symbol: string;
  name: string;
  board: 'mainboard' | 'sme';
  lot: number | null;
  date: string; // listing day, YYYY-MM-DD
  issue: number;
  open: number;
  high: number;
  low: number;
  close: number;
}

/** Newest first. */
export const listings = data as Listing[];
export const listingOf = (symbol: string) => listings.find((l) => l.symbol === symbol);

const pct = (to: number, from: number) => Math.round(((to - from) / from) * 1000) / 10;
/** Gain at the open and close of listing day, in % and in rupees on one lot. */
export function gains(l: Listing) {
  const lot = l.lot ?? 0;
  return {
    openPct: pct(l.open, l.issue),
    closePct: pct(l.close, l.issue),
    openLot: Math.round((l.open - l.issue) * lot),
    closeLot: Math.round((l.close - l.issue) * lot),
  };
}

/** Summary for a set of listings (by the close of listing day). */
export function stats(ls: Listing[]) {
  if (!ls.length) return null;
  const g = ls.map((l) => ({ l, ...gains(l) }));
  const by = [...g].sort((a, b) => b.closePct - a.closePct);
  const avg = (k: 'openPct' | 'closePct') => Math.round((g.reduce((s, x) => s + x[k], 0) / g.length) * 10) / 10;
  return {
    count: g.length,
    up: g.filter((x) => x.closePct > 0).length,
    openedAbove: g.filter((x) => x.openPct > 0).length,
    avgOpen: avg('openPct'),
    avgClose: avg('closePct'),
    best: by[0],
    worst: by[by.length - 1],
    since: ls.reduce((m, l) => (l.date < m ? l.date : m), ls[0].date),
  };
}

/** "+8.4%" / "−0.6%" / "0%". */
export const signed = (n: number) => (n > 0 ? `+${n}%` : n < 0 ? `−${Math.abs(n)}%` : '0%');
/** "+₹2,714" / "−₹502". */
export const signedRupees = (n: number) => `${n > 0 ? '+' : n < 0 ? '−' : ''}₹${new Intl.NumberFormat('en-IN').format(Math.abs(n))}`;

/** Latest NSE close saved by scripts/listings.mjs (src/data/prices.json, made on every build). */
export interface Prices { date: string; close: Record<string, number> }
/** Latest price and % change from the issue price, or null when no newer price is saved. */
export function latest(l: Listing, p: Prices | undefined) {
  const price = p?.close[l.symbol];
  return price == null ? null : { price, pct: pct(price, l.issue), date: p!.date };
}
