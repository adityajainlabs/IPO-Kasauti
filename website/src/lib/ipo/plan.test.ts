// Self-check: node --experimental-strip-types src/lib/ipo/plan.test.ts
import assert from 'node:assert/strict';
import { creditDate, lotTable, prevWorkday } from './plan.ts';

// Atomberg: lot 118 at ₹127 (same numbers as the exchange/RHP tables).
const t = lotTable(118, 127)!;
assert.deepEqual(t.map((r) => [r.key, r.lots, r.shares, r.amount]), [
  ['retailMin', 1, 118, 14986],
  ['retailMax', 13, 1534, 194818],
  ['shniMin', 14, 1652, 209804],
  ['shniMax', 66, 7788, 989076],
  ['bhniMin', 67, 7906, 1004062],
]);
// One lot above ₹2 lakh: no retail rows.
assert.equal(lotTable(1000, 250)![0].key, 'shniMin');
// Minimum bid of 2 lots is respected.
assert.equal(lotTable(100, 100, 200)![0].lots, 2);
assert.equal(lotTable(null, 127), null);
assert.equal(lotTable(118, null), null);

assert.equal(prevWorkday('2026-12-18'), '2026-12-17'); // Fri -> Thu
assert.equal(prevWorkday('2026-12-14'), '2026-12-11'); // Mon -> Fri
assert.equal(creditDate('2026-12-16', '2026-12-18'), '2026-12-17');
assert.equal(creditDate('2026-12-16', '2026-12-16'), '2026-12-16'); // never before allotment
assert.equal(creditDate('2026-12-16', null), null);
console.log('plan: all checks pass');
