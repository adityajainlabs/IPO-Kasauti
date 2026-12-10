// After a deploy: tell IndexNow search engines (Bing, Yandex, and the AI search that uses Bing)
// which pages exist, so new IPO pages get crawled fast. Run: node scripts/indexnow.mjs
// The key file public/<key>.txt proves we own ipolagao.com.
import { readFileSync, readdirSync } from 'node:fs';

const key = readdirSync('public').find((f) => /^[0-9a-f]{32}\.txt$/.test(f))?.slice(0, -4);
if (!key) throw new Error('IndexNow key file missing in public/');
const urlList = [...readFileSync('dist/sitemap-0.xml', 'utf8').matchAll(/<loc>([^<]+)<\/loc>/g)].map((m) => m[1]);
const res = await fetch('https://api.indexnow.org/indexnow', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json; charset=utf-8' },
  body: JSON.stringify({ host: 'ipolagao.com', key, keyLocation: `https://ipolagao.com/${key}.txt`, urlList }),
});
console.log(`IndexNow: ${res.status} for ${urlList.length} URLs`);
if (res.status >= 300) process.exit(1);
