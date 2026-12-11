// Self-check: node scripts/listings.test.mjs
import assert from 'node:assert/strict';
import { addDays, parseBhav, toEntry } from './listings-lib.mjs';

assert.equal(addDays('2026-12-31', 1), '2027-01-01');
assert.equal(addDays('2026-12-09', 2), '2026-12-11');

const head = 'TradDt,BizDt,Sgmt,Src,FinInstrmTp,FinInstrmId,ISIN,TckrSymb,SctySrs,XpryDt,FininstrmActlXpryDt,StrkPric,OptnTp,FinInstrmNm,OpnPric,HghPric,LwPric,ClsPric,LastPric,PrvsClsgPric,UndrlygPric,SttlmPric,OpnIntrst,ChngInOpnIntrst,TtlTradgVol,TtlTrfVal,TtlNbOfTxsExctd,SsnId,NewBrdLotQty,Rmks,Rsvd1,Rsvd2,Rsvd3,Rsvd4';
const csv = [
  head,
  '2026-12-11,2026-12-11,CM,NSE,STK,767455,INE05GT01023,INTEGRIS,EQ,,,,,INTEGRIS MEDTECH LIMITED,480.00,526.80,480.00,503.55,504.30,473.00,,503.52,,,14913408,7485538733.35,231452,F1,1,,,,,',
  '2026-12-11,2026-12-11,CM,NSE,STK,767468,INE2HP701016,SBTAPES,ST,,,,,SHREE BALAJEE TAPES N P L,114.00,119.70,114.00,119.70,119.70,114.00,,119.70,,,1197600,136861560.00,526,F1,1200,,,,,',
  '2026-12-11,2026-12-11,CM,NSE,STK,1,INE000000000,SOMEBOND,N1,,,,,A BOND,100,100,100,100,100,100,,100,,,1,1,1,F1,1,,,,,',
].join('\r\n');
const rows = parseBhav(csv);
assert.deepEqual(rows.get('INTEGRIS'), { open: 480, high: 526.8, low: 480, close: 503.55, prev: 473 });
assert.equal(rows.get('SBTAPES').close, 119.7); // SME series ST is kept
assert.equal(rows.has('SOMEBOND'), false); // bonds and other series are not
assert.throws(() => parseBhav('a,b\n1,2'), /column/);

const x = { symbol: 'INTEGRIS', company_name: 'Integris Medtech Limited', board: 'mainboard', lot_size: 31, issue_price: null, price_max: 473 };
assert.deepEqual(toEntry(x, rows.get('INTEGRIS'), '2026-12-11'), { symbol: 'INTEGRIS', name: 'Integris Medtech Limited', board: 'mainboard', lot: 31, date: '2026-12-11', issue: 473, open: 480, high: 526.8, low: 480, close: 503.55 });
assert.equal(toEntry(x, { ...rows.get('INTEGRIS'), prev: 0 }, '2026-12-11').issue, 473); // falls back to the band
console.log('listings script: all checks pass');
