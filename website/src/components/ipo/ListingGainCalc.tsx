// Listing gain calculator: pick a recent IPO (fills issue price, lot and, once listed, the listing
// price) or type the numbers. Everything is worked out in the browser.
import { useMemo, useState } from 'react';
import { calcGain } from '../../lib/ipo/gain';

export interface GainOption { id: string; name: string; issue: number; lot: number; listing?: number; close?: number }

// Whole rupees stay whole (₹5,428); paise always show two digits (₹43.40).
const inr = (n: number) => `₹${new Intl.NumberFormat('en-IN', Number.isInteger(n) ? {} : { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(n)}`;
const signed = (n: number, s: string) => `${n > 0 ? '+' : n < 0 ? '−' : ''}${s}`;

const TEXT = {
  en: {
    pick: 'Pick an IPO (optional)', manual: 'Type my own numbers', issue: 'Issue price (₹ per share)', lot: 'Shares in one lot', lots: 'Lots allotted',
    sell: 'Listing or selling price (₹)', useOpen: 'Listing price', useClose: 'Day 1 close',
    shares: 'Shares', invested: 'Money paid', value: 'Value at this price', gain: 'Profit or loss', loss: 'Loss',
    tax: 'Estimated tax if sold within a year (20%)', after: 'After that tax', fill: 'Enter the issue price, lot size, lots and price to see your gain.',
    note: 'Before brokerage, exchange charges and DP fees. Tax shown is an estimate (short-term capital gain at 20%, before surcharge and cess); it is not tax advice.',
  },
  hi: {
    pick: 'IPO चुनें (ज़रूरी नहीं)', manual: 'ख़ुद नंबर डालें', issue: 'इश्यू प्राइस (₹ प्रति शेयर)', lot: 'एक लॉट में शेयर', lots: 'कितने लॉट मिले',
    sell: 'लिस्टिंग या बेचने का भाव (₹)', useOpen: 'लिस्टिंग भाव', useClose: 'पहले दिन बंद',
    shares: 'शेयर', invested: 'लगाया पैसा', value: 'इस भाव पर क़ीमत', gain: 'फ़ायदा या नुक़सान', loss: 'नुक़सान',
    tax: 'एक साल के अंदर बेचने पर अनुमानित टैक्स (20%)', after: 'टैक्स के बाद', fill: 'फ़ायदा देखने के लिए इश्यू प्राइस, लॉट साइज़, लॉट और भाव डालें।',
    note: 'ब्रोकरेज, एक्सचेंज शुल्क और DP फ़ीस से पहले। टैक्स सिर्फ़ अनुमान है (शॉर्ट-टर्म कैपिटल गेन 20%, सरचार्ज और सेस से पहले); यह टैक्स सलाह नहीं है।',
  },
};

export default function ListingGainCalc({ options, lang = 'en' }: { options: GainOption[]; lang?: 'en' | 'hi' }) {
  const T = TEXT[lang];
  const first = options.find((o) => o.listing);
  const [pick, setPick] = useState(first?.id ?? '');
  const [issue, setIssue] = useState(first ? String(first.issue) : '');
  const [lot, setLot] = useState(first ? String(first.lot) : '');
  const [lots, setLots] = useState('1');
  const [sell, setSell] = useState(first?.listing ? String(first.listing) : '');
  const o = options.find((x) => x.id === pick);

  const choose = (id: string) => {
    setPick(id);
    const x = options.find((y) => y.id === id);
    if (!x) return;
    setIssue(String(x.issue));
    setLot(String(x.lot));
    setSell(x.listing ? String(x.listing) : '');
  };
  const g = useMemo(() => calcGain({ issue: +issue, lot: +lot, lots: +lots, sell: +sell }), [issue, lot, lots, sell]);
  const tone = g ? (g.gain > 0 ? 'text-pos' : g.gain < 0 ? 'text-neg' : '') : '';

  const field = (id: string, label: string, v: string, set: (s: string) => void, step = 'any') => (
    <div>
      <label htmlFor={id} className="label">{label}</label>
      <input id={id} className="field num" type="number" inputMode="decimal" min="0" step={step} value={v} onChange={(e) => (set(e.target.value), id !== 'g-lots' && id !== 'g-sell' && setPick(''))} />
    </div>
  );

  return (
    <div className="grid gap-6 lg:grid-cols-[1fr_1fr] items-start">
      <div className="card p-5 md:p-6 space-y-4">
        <div>
          <label htmlFor="g-ipo" className="label">{T.pick}</label>
          <select id="g-ipo" className="field" value={pick} onChange={(e) => choose(e.target.value)}>
            <option value="">{T.manual}</option>
            {options.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
          </select>
        </div>
        <div className="grid grid-cols-2 gap-4">
          {field('g-issue', T.issue, issue, setIssue)}
          {field('g-lot', T.lot, lot, setLot, '1')}
          {field('g-lots', T.lots, lots, setLots, '1')}
          {field('g-sell', T.sell, sell, setSell)}
        </div>
        {o?.listing && (
          <div className="flex flex-wrap gap-2 text-sm">
            <button type="button" className={`chip border px-3 py-1.5 ${+sell === o.listing ? 'border-acc text-acc bg-tint' : 'border-line text-mut'}`} onClick={() => setSell(String(o.listing))}>{T.useOpen} {inr(o.listing)}</button>
            {o.close && <button type="button" className={`chip border px-3 py-1.5 ${+sell === o.close ? 'border-acc text-acc bg-tint' : 'border-line text-mut'}`} onClick={() => setSell(String(o.close))}>{T.useClose} {inr(o.close)}</button>}
          </div>
        )}
      </div>

      <div className="card p-5 md:p-6" aria-live="polite">
        {!g ? (
          <p className="text-mut">{T.fill}</p>
        ) : (
          <>
            <div className="text-sm text-mut">{g.gain < 0 ? T.loss : T.gain}</div>
            <div className={`mt-1 text-4xl font-bold num ${tone}`}>{signed(g.gain, inr(Math.abs(g.gain)))}</div>
            <div className={`num font-semibold ${tone}`}>{signed(g.pct, `${Math.abs(g.pct)}%`)}</div>
            <dl className="mt-5 divide-y divide-line text-[15px]">
              {[[T.shares, new Intl.NumberFormat('en-IN').format(g.shares)], [T.invested, inr(g.invested)], [T.value, inr(g.value)]].map(([k, v]) => (
                <div key={k} className="flex justify-between gap-4 py-2"><dt className="text-mut">{k}</dt><dd className="num font-medium whitespace-nowrap">{v}</dd></div>
              ))}
              {g.gain > 0 && (
                <>
                  <div className="flex justify-between gap-4 py-2"><dt className="text-mut">{T.tax}</dt><dd className="num font-medium whitespace-nowrap">−{inr(g.tax)}</dd></div>
                  <div className="flex justify-between gap-4 py-2"><dt className="text-mut">{T.after}</dt><dd className="num font-semibold text-pos whitespace-nowrap">+{inr(g.afterTax)}</dd></div>
                </>
              )}
            </dl>
            <p className="mt-4 text-xs text-mut">{T.note}</p>
          </>
        )}
      </div>
    </div>
  );
}
