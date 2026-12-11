// Pure helpers for scripts/listings.mjs (tested in scripts/listings.test.mjs).

/** YYYY-MM-DD plus n days. */
export const addDays = (d, n) => new Date(Date.parse(`${d}T00:00:00Z`) + n * 864e5).toISOString().slice(0, 10);

/** NSE CM bhavcopy (UDiFF CSV) -> Map(symbol -> prices), equity rows only (EQ, BE, BZ and SME series SM, ST). */
export function parseBhav(csv) {
  const [head, ...lines] = csv.trim().split(/\r?\n/);
  const col = Object.fromEntries(head.split(',').map((h, i) => [h, i]));
  const need = ['TckrSymb', 'SctySrs', 'FinInstrmTp', 'OpnPric', 'HghPric', 'LwPric', 'ClsPric', 'PrvsClsgPric'];
  for (const h of need) if (!(h in col)) throw new Error(`bhavcopy column ${h} missing`);
  const out = new Map();
  for (const line of lines) {
    const c = line.split(',');
    if (c[col.FinInstrmTp] !== 'STK' || !['EQ', 'BE', 'BZ', 'SM', 'ST'].includes(c[col.SctySrs])) continue;
    const n = (k) => Number(c[col[k]]);
    out.set(c[col.TckrSymb], { open: n('OpnPric'), high: n('HghPric'), low: n('LwPric'), close: n('ClsPric'), prev: n('PrvsClsgPric') });
  }
  return out;
}

/** One saved listing: what the site needs even after the API has dropped the IPO. */
export function toEntry(x, row, date) {
  return {
    symbol: x.symbol,
    name: x.company_name,
    board: x.board,
    lot: x.lot_size,
    date,
    // On listing day NSE's "previous close" is the final issue price.
    issue: row.prev > 0 ? row.prev : (x.issue_price ?? x.price_max),
    open: row.open,
    high: row.high,
    low: row.low,
    close: row.close,
  };
}
