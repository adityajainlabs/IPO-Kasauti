// Self-check: node --experimental-strip-types src/lib/i18n/routes.test.ts
import assert from 'node:assert/strict';
import { enPath, hiPath, isHiPath } from './routes.ts';

assert.equal(hiPath('/'), '/hi/');
assert.equal(hiPath('/ipos/incrdfin'), '/hi/ipos/incrdfin/');
assert.equal(hiPath('/ipos/'), '/hi/ipos/');
assert.equal(hiPath('/guides/ipo-allotment-status/'), '/hi/guides/ipo-allotment-status/');
assert.equal(hiPath('/glossary/'), '/hi/glossary/');
assert.equal(hiPath('/listing-gain-calculator/'), '/hi/listing-gain-calculator/');
assert.equal(hiPath('/ipo-report-card/'), '/hi/ipo-report-card/');
assert.equal(hiPath('/dashboard/'), null);
assert.equal(hiPath('/privacy/'), null);
assert.equal(hiPath('/ipos/a/b/'), null);
assert.equal(hiPath('/ipos/fibe/allotment/'), '/hi/ipos/fibe/allotment/');
assert.equal(enPath('/hi/ipos/incrdfin/'), '/ipos/incrdfin/');
assert.equal(enPath('/hi/'), '/');
assert.ok(isHiPath('/hi/calendar/') && !isHiPath('/history/'));
console.log('routes: all checks pass');
