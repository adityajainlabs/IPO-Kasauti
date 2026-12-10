// Self-check: node --experimental-strip-types src/lib/utils/alerts.test.ts
import assert from 'node:assert/strict';
import { buildAlerts } from './alerts.ts';

const today = '2026-12-10';
const noon = Date.parse('2026-12-10T12:00:00+05:30');
const ipo = (o: any) => ({ id: 'i', symbol: 'ABC', company_name: 'Abc Ltd', status: 'open', open_date: '2026-12-08', close_date: today, expected_allotment_date: null, ...o });
const app = (o: any) => ({ id: 'a', ipo_id: 'i', symbol: 'ABC', dry_run: false, status: 'submitted', queued_for: null, upi_masked: 'as***@okhdfc', pan_masked: 'XXXXXX234F', nse: { payment_state: 'mandate_pending' }, allotment: { status: 'not_available' }, ...o });

// Closing today, before 5 PM: alert. After 5 PM: none.
assert.equal(buildAlerts([], [ipo({})], [], today, noon).length, 1);
assert.equal(buildAlerts([], [ipo({})], [], today, Date.parse('2026-12-10T17:30:00+05:30')).length, 0);
// Mandate pending: alert; test (dry run) application: none.
assert.ok(buildAlerts([app({})], [], [], today, noon)[0].title.startsWith('Approve the UPI mandate'));
assert.equal(buildAlerts([app({ dry_run: true })], [], [], today, noon).length, 0);
// Watched upcoming opening tomorrow: alert; not watched: none.
const up = ipo({ status: 'upcoming', open_date: '2026-12-11', close_date: '2026-12-13' });
assert.equal(buildAlerts([], [up], ['i'], today, noon)[0].title, 'Watched: Abc Ltd opens tomorrow');
assert.equal(buildAlerts([], [up], [], today, noon).length, 0);
// Allotted: alert.
assert.ok(buildAlerts([app({ nse: { payment_state: 'blocked' }, allotment: { status: 'allotted', allotted_quantity: 42 } })], [], [], today, noon)[0].text.startsWith('42 shares'));
console.log('alerts: all checks pass');
