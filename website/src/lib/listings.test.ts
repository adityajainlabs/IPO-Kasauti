// Self-check: node --experimental-strip-types src/lib/listings.test.ts
import assert from 'node:assert/strict';
import { gains, latest, signed, signedRupees, stats, type Listing } from './listings.ts';

const a: Listing = { symbol: 'TMCINDIA', name: 'TMC', board: 'mainboard', lot: 23, date: '2026-12-11', issue: 642, open: 700, high: 770, low: 700, close: 770 };
const b: Listing = { symbol: 'TRAVELPLUS', name: 'Travelstack', board: 'mainboard', lot: 85, date: '2026-12-10', issue: 175, open: 173.9, high: 174.89, low: 142.2, close: 169.09 };

assert.deepEqual(gains(a), { openPct: 9, closePct: 19.9, openLot: 1334, closeLot: 2944 });
assert.deepEqual(gains(b), { openPct: -0.6, closePct: -3.4, openLot: -93, closeLot: -502 });
assert.equal(gains({ ...a, lot: null }).closeLot, 0);

const s = stats([a, b])!;
assert.equal(s.count, 2);
assert.equal(s.up, 1);
assert.equal(s.openedAbove, 1);
assert.equal(s.avgClose, 8.3); // (19.9 - 3.4) / 2 = 8.25 -> 8.3
assert.equal(s.best.l.symbol, 'TMCINDIA');
assert.equal(s.worst.l.symbol, 'TRAVELPLUS');
assert.equal(s.since, '2026-12-10');
assert.equal(stats([]), null);

assert.equal(signed(19.9), '+19.9%');
assert.equal(signed(-3.4), '−3.4%');
assert.equal(signed(0), '0%');
assert.equal(signedRupees(2944), '+₹2,944');
assert.equal(signedRupees(-502), '−₹502');
assert.deepEqual(latest(a, { date: '2026-12-14', close: { TMCINDIA: 800 } }), { price: 800, pct: 24.6, date: '2026-12-14' });
assert.equal(latest(a, { date: '2026-12-14', close: {} }), null);
assert.equal(latest(a, undefined), null);
console.log('listings: all checks pass');
