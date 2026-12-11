// Before each build: save the listing-day prices of newly listed IPOs into src/data/listings.json.
// Source: NSE's public end-of-day file (bhavcopy) for the listing day: open, high, low, close, and
// the previous close, which on listing day is the final issue price. The API keeps listed IPOs only for
// a few days, so this file is the history; the deploy workflow commits it back to main.
// Never fails the build: if NSE or the API does not answer, the file is left as it is.
// Run: node scripts/listings.mjs
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { addDays, parseBhav, toEntry } from './listings-lib.mjs';

const FILE = 'src/data/listings.json';
// Latest NSE close of every saved listing, rewritten on every build (not kept in git).
const PRICES = 'src/data/prices.json';
const API = `${process.env.API_BASE_URL ?? 'https://api.ipolagao.com'}/api/v1`;
const today = new Date(Date.now() + 5.5 * 3600e3).toISOString().slice(0, 10); // IST

const tmp = mkdtempSync(join(tmpdir(), 'bhav-'));
const bhav = new Map(); // date -> Map(symbol -> row) | null
async function bhavFor(date) {
  if (bhav.has(date)) return bhav.get(date);
  let rows = null;
  try {
    const url = `https://nsearchives.nseindia.com/content/cm/BhavCopy_NSE_CM_0_0_0_${date.replaceAll('-', '')}_F_0000.csv.zip`;
    const res = await fetch(url, { headers: { 'User-Agent': 'Mozilla/5.0 (compatible; ipolagao-build)' }, signal: AbortSignal.timeout(30000) });
    if (res.ok) {
      const zip = join(tmp, `${date}.zip`);
      writeFileSync(zip, Buffer.from(await res.arrayBuffer()));
      rows = parseBhav(execFileSync('unzip', ['-p', zip], { maxBuffer: 64 << 20 }).toString('utf8'));
    } // 404: holiday, weekend or not published yet
  } catch (e) {
    console.warn(`[listings] NSE file for ${date} unavailable: ${e?.message ?? e}`);
  }
  bhav.set(date, rows);
  return rows;
}

try {
  const saved = JSON.parse(readFileSync(FILE, 'utf8'));
  const have = new Set(saved.map((l) => l.symbol));
  const res = await fetch(`${API}/ipos?status=listed,closed&limit=100`, { signal: AbortSignal.timeout(30000) });
  if (!res.ok) throw new Error(`API ${res.status}`);
  const ipos = (await res.json()).data.items;
  let added = 0;
  for (const x of ipos) {
    const due = x.listing_date ?? x.expected_listing_date;
    if (have.has(x.symbol) || !x.close_date || !due || due > today) continue;
    // The first trading day the symbol appears after the issue closed is its listing day
    // (looks a week past the expected date in case the listing was delayed).
    const last = addDays(due, 7) < today ? addDays(due, 7) : today;
    for (let d = addDays(x.close_date, 1); d <= last; d = addDays(d, 1)) {
      const row = (await bhavFor(d))?.get(x.symbol);
      if (!row) continue;
      saved.push(toEntry(x, row, d));
      have.add(x.symbol);
      added++;
      console.log(`[listings] ${x.symbol} listed ${d}: issue ${row.prev}, open ${row.open}, close ${row.close}`);
      break;
    }
  }
  if (added) {
    saved.sort((a, b) => b.date.localeCompare(a.date) || a.symbol.localeCompare(b.symbol));
    writeFileSync(FILE, `${JSON.stringify(saved, null, 1)}\n`);
  }
  console.log(`[listings] ${added} new, ${saved.length} in total`);

  // Latest close: the newest NSE file in the last 7 days.
  for (let i = 0, d = today; i < 8; i++, d = addDays(d, -1)) {
    const rows = await bhavFor(d);
    if (!rows) continue;
    const close = Object.fromEntries(saved.filter((l) => rows.has(l.symbol)).map((l) => [l.symbol, rows.get(l.symbol).close]));
    writeFileSync(PRICES, `${JSON.stringify({ date: d, close })}\n`);
    console.log(`[listings] latest prices from ${d} for ${Object.keys(close).length} listings`);
    break;
  }
} catch (e) {
  console.warn(`[listings] skipped, keeping the saved file: ${e?.message ?? e}`);
} finally {
  rmSync(tmp, { recursive: true, force: true });
}
