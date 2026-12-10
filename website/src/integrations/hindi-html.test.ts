// Self-check: node --experimental-strip-types src/integrations/hindi-html.test.ts
import assert from 'node:assert/strict';
import { hindiHtml } from './hindi-html.ts';

const out = hindiHtml(`<!doctype html><html><head><title>IPO calendar</title></head><body>
<nav><a href="/ipos/">IPOs</a><a href="/calendar/">Calendar</a><a href="/privacy/">Privacy policy</a></nav>
<h2>Important dates</h2><input placeholder="Search company or symbol">
<astro-island ssr><a href="/ipos/">IPO details</a><span>Important dates</span></astro-island>
<p data-no-t>Important dates <b>Lot size</b></p><script>const a = "Important dates";</script>
<p>Tom &amp; Jerry</p></body></html>`);
assert.match(out, /<title>IPO calendar<\/title>/, 'head untouched');
assert.match(out, /href="\/hi\/ipos\/"[^>]*>IPO/, 'IPO list link goes to Hindi');
assert.match(out, /href="\/hi\/calendar\/">कैलेंडर/, 'calendar link and text');
assert.match(out, /href="\/privacy\/">प्राइवेसी पॉलिसी/, 'page without Hindi copy keeps its link');
assert.match(out, /<h2>ज़रूरी तारीख़ें<\/h2>/);
assert.match(out, /placeholder="[^"A-Za-z]*[^"]*"/);
assert.ok(!/placeholder="Search company or symbol"/.test(out), 'placeholder translated');
assert.match(out, /<astro-island ssr><a href="\/ipos\/">IPO details<\/a><span>Important dates<\/span><\/astro-island>/, 'islands untouched');
assert.match(out, /<p data-no-t>Important dates <b>Lot size<\/b><\/p>/, 'data-no-t untouched');
assert.match(out, /const a = "Important dates"/, 'scripts untouched');
assert.match(out, /<p>Tom &amp; Jerry<\/p>/, 'untranslated text kept as is');
console.log('hindi html: all checks pass');
