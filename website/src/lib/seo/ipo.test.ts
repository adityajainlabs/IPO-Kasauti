// Self-check: node --experimental-strip-types src/lib/seo/ipo.test.ts
import assert from 'node:assert/strict';
import { ipoFaqs, ipoSummary } from './ipo.ts';

const base: any = {
  company_name: 'Abc Ltd', symbol: 'ABC', board: 'mainboard', status: 'open', price_min: 123, price_max: 130, lot_size: 115,
  min_investment: 14950, open_date: '2026-12-09', close_date: '2026-12-11', issue_size_shares: 82100000, registrar_name: 'KFin Technologies',
  expected_allotment_date: '2026-12-14', expected_listing_date: '2026-12-16', allotment_date: null, listing_date: null, issue_price: null, face_value: 10, registrar: null,
};

const s = ipoSummary(base);
assert.match(s, /^Abc Ltd IPO is open for bidding until 5 PM on 11 Dec 2026/);
assert.match(s, /₹123 – 130 per share/);
assert.match(s, /One lot is 115 shares, and the minimum investment is ₹14,950/);
assert.match(s, /Allotment is expected on 14 Dec 2026 and listing on 16 Dec 2026/);
assert.ok(!s.includes('TBA') && !s.includes('—'), s);

// Missing data is left out, never shown as TBA or a dash.
const bare = { ...base, status: 'upcoming', open_date: null, close_date: null, price_min: null, price_max: null, lot_size: null, min_investment: null, issue_size_shares: null, registrar_name: null, expected_allotment_date: null, expected_listing_date: null, face_value: null };
const s2 = ipoSummary(bare);
assert.ok(!/TBA|—|undefined|null/.test(s2), s2);
const f2 = ipoFaqs(bare);
assert.ok(f2.every(([q, a]) => !/TBA|—|undefined|null/.test(q + a)), JSON.stringify(f2));

// Closed SME issue with final dates: past tense, no apply question.
const closed = { ...base, board: 'sme', status: 'closed', allotment_date: '2026-12-12', issue_price: 130 };
const f3 = ipoFaqs(closed);
assert.ok(f3.some(([q, a]) => q.includes('allotment date') && a.startsWith('Allotment was on 12 Dec 2026')));
assert.ok(!f3.some(([q]) => q.startsWith('How do I apply')));
assert.ok(f3.some(([, a]) => a.includes('is an SME IPO')));
console.log('seo: all checks pass');

// Hindi versions: same data rules.
import { dayHi, ipoFaqsHi, ipoSummaryHi } from './ipo.hi.ts';
assert.equal(dayHi('2026-12-11'), '11 दिसंबर 2026');
assert.equal(dayHi(null), null);
const sh = ipoSummaryHi(base);
assert.match(sh, /11 दिसंबर 2026 शाम 5 बजे तक/);
assert.match(sh, /एक लॉट में 115 शेयर हैं और कम से कम निवेश ₹14,950 है/);
assert.ok(!/TBA|—|undefined|null/.test(ipoSummaryHi(bare)), ipoSummaryHi(bare));
assert.ok(ipoFaqsHi(bare).every(([q, a]) => !/TBA|—|undefined|null/.test(q + a)));
assert.equal(ipoFaqsHi(base).length, ipoFaqs(base).length);
console.log('seo (hindi): all checks pass');
