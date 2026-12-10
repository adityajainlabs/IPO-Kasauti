// Self-check: node --experimental-strip-types src/lib/i18n/hi.test.ts
import assert from 'node:assert/strict';
import { hi } from './hi.ts';

assert.equal(hi('Apply now'), 'अभी आवेदन करें');
assert.equal(hi('  Apply now '), '  अभी आवेदन करें '); // spacing kept
assert.equal(hi('2h 40m left'), '2 घं 40 मि बाकी');
assert.equal(hi('1d 2h left'), '1 दिन 2 घं बाकी');
assert.equal(hi('Opens in 19h 38m'), '19 घं 38 मि में खुलेगा');
assert.equal(hi('Closes 11 Dec'), '11 दिस को बंद होगा');
assert.equal(hi('Allotment 14 Dec (est.)'), 'अलॉटमेंट 14 दिस (अनुमानित)');
assert.equal(hi('9 Dec – 11 Dec'), '9 दिस – 11 दिस'); // months alone
assert.equal(hi('Milestone Gears Limited'), null); // company names untouched
assert.equal(hi('₹14,742'), null);
assert.equal(hi('Watched: Abc Ltd closes today'), 'वॉच: Abc Ltd आज बंद होगा');
assert.equal(hi('Open your UPI app (as***@okhdfc) and approve XXXXXX234F\'s mandate before 5 PM on the last day.'),
  'अपना UPI ऐप (as***@okhdfc) खोलें और आख़िरी दिन शाम 5 बजे से पहले XXXXXX234F का मैंडेट मंज़ूर करें।');
// Output is never a key again, so the page watcher can't loop.
for (const s of ['Apply now', 'Closes 11 Dec', '2h 40m left']) assert.equal(hi(hi(s)!), null);
console.log('hindi: all checks pass');
assert.equal(hi('2.44 Cr shares (₹858 Cr)'), '2.44 करोड़ शेयर (₹858 Cr)');
assert.equal(hi('December 2026'), 'दिसंबर 2026');
assert.equal(hi('\n  Apply   now \n'), '\n  अभी आवेदन करें \n'); // inner spaces don't matter
