// Self-check for the apply rules: node --experimental-strip-types src/lib/apply/rules.test.ts
import assert from 'node:assert/strict';
import { amountOf, applyBody, checkBid, checkInvestor, fieldKey, maxRetailLots, minLots, type Investor } from './rules.ts';

const ipo = { id: 'x', lot_size: 67, min_bid_quantity: 67, price_min: 211, price_max: 222, board: 'mainboard' } as any;
const ok: Investor = { id: '1', name: 'Asha Verma', pan: 'ABCPE1234F', depository: 'NSDL', dpId: 'IN301234', boId: '12345678', upi: 'asha@okhdfc' };

assert.deepEqual(checkInvestor(ok), {});
assert.equal(checkInvestor({ ...ok, pan: 'ABCCE1234F' }).pan, 'pan_not_individual');
assert.equal(checkInvestor({ ...ok, pan: 'abc' }).pan, 'invalid_pan');
assert.equal(checkInvestor({ ...ok, id: '2' }, [ok]).pan, 'duplicate');
assert.equal(checkInvestor({ ...ok, dpId: 'IN12' }).dpId, 'invalid_dp_id');
assert.equal(checkInvestor({ ...ok, depository: 'CDSL', boId: '12345678' }).boId, 'invalid_client_ben_id');
assert.deepEqual(checkInvestor({ ...ok, depository: 'CDSL', dpId: undefined, boId: '1234567812345678' }), {});
assert.equal(checkInvestor({ ...ok, upi: 'nope' }).upi, 'invalid_upi');
assert.equal(checkInvestor({ ...ok, name: '9abc' }).name, 'invalid_client_name');

assert.equal(minLots(ipo), 1);
assert.equal(minLots({ ...ipo, min_bid_quantity: 100 }), 2);
assert.equal(maxRetailLots(ipo, 222), 13); // 13 × 67 × 222 = 193,362
assert.equal(amountOf(ipo, { lots: 2, cutOff: true, price: null }), 29748);
assert.deepEqual(checkBid(ipo, { lots: 1, cutOff: true, price: null }, 'retail'), {});
assert.equal(checkBid(ipo, { lots: 14, cutOff: true, price: null }, 'retail').qty, 'above_retail_limit');
assert.equal(checkBid(ipo, { lots: 13, cutOff: false, price: 222 }, 'hni').qty, 'below_hni_minimum');
assert.equal(checkBid(ipo, { lots: 1, cutOff: false, price: 300 }, 'retail').price, 'outside_price_band');
assert.equal(checkBid(ipo, { lots: 1, cutOff: false, price: null }, 'retail').price, 'invalid_price');
assert.equal(checkBid(ipo, { lots: 0, cutOff: true, price: null }, 'retail').qty, 'below_min_bid_quantity');

const cut = applyBody(ipo, { lots: 2, cutOff: true, price: null }, ok);
assert.deepEqual(cut.bids, [{ quantity: 134, at_cut_off: true }]); // no price at cut-off
assert.equal(cut.investor.dp_id, 'IN301234');
const cdsl = applyBody(ipo, { lots: 1, cutOff: false, price: 215 }, { ...ok, depository: 'CDSL', boId: '1234567812345678' });
assert.equal(cdsl.bids[0].price, 215);
assert.equal('dp_id' in cdsl.investor, false); // CDSL: no dp_id

assert.equal(fieldKey('bids[0].quantity'), 'qty');
assert.equal(fieldKey('investor.upi'), 'upi');
assert.equal(checkBid(ipo, { lots: 14, cutOff: true, price: null }, 'hni').price, 'cutoff_not_allowed');
assert.deepEqual(checkBid(ipo, { lots: 14, cutOff: false, price: 222 }, 'hni'), {});
console.log('rules: all checks pass');
