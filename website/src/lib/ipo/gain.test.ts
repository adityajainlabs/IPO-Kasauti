// Self-check: node --experimental-strip-types src/lib/ipo/gain.test.ts
import assert from 'node:assert/strict';
import { calcGain } from './gain.ts';

// 2 lots of 118 at ₹127, sold at ₹150: 236 shares, ₹29,972 in, ₹35,400 out, ₹5,428 gain.
assert.deepEqual(calcGain({ issue: 127, lot: 118, lots: 2, sell: 150 }), {
  shares: 236, invested: 29972, value: 35400, gain: 5428, pct: 18.1, tax: 1085.6, afterTax: 4342.4,
});
// Loss: no tax.
const loss = calcGain({ issue: 175, lot: 85, lots: 1, sell: 169.09 })!;
assert.equal(loss.gain, -502.35);
assert.equal(loss.pct, -3.4);
assert.equal(loss.tax, 0);
// Missing or zero input: nothing to show.
assert.equal(calcGain({ issue: 0, lot: 118, lots: 2, sell: 150 }), null);
assert.equal(calcGain({ issue: 127, lot: 118, lots: 0, sell: 150 }), null);
assert.equal(calcGain({ issue: 127, lot: 118, lots: 2, sell: NaN }), null);
console.log('gain: all checks pass');
