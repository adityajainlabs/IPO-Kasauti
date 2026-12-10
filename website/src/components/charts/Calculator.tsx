// Investment calculator: lots -> shares -> money blocked, against the ₹2 lakh retail limit.
import { useState } from 'react';
import { Minus, Plus } from 'lucide-react';
import type { IpoSummary } from '../../types/api';
import { RETAIL_LIMIT, maxRetailLots, minLots } from '../../lib/apply/rules';
import { num, rupees } from '../../lib/utils/format';
import { L, useHi } from '../../lib/i18n/lang';

export default function Calculator({ x, canApply }: { x: IpoSummary; canApply: boolean }) {
  const lot = x.lot_size ?? 1;
  const hi = x.price_max ?? 0;
  const lo = x.price_min ?? hi;
  const min = minLots(x);
  const retailMax = hi ? Math.max(min, maxRetailLots(x, hi)) : min;
  const top = Math.max(retailMax * 2, min + 5);
  const [lots, setLots] = useState(min);
  const h = useHi();
  const amt = lots * lot * hi;
  const retail = amt <= RETAIL_LIMIT;
  const pct = Math.min(100, (amt / (RETAIL_LIMIT * 2)) * 100);

  if (!hi) return <p className="text-mut text-sm">The calculator needs the price band, which is not announced yet.</p>;

  return (
    <div>
      <div className="flex items-center gap-3">
        <button className="btn-ghost size-11 p-0" aria-label="One lot less" disabled={lots <= min} onClick={() => setLots((l) => Math.max(min, l - 1))}><Minus className="size-4" /></button>
        <label className="flex-1">
          <span className="sr-only">Lots</span>
          <input type="range" min={min} max={top} value={lots} onChange={(e) => setLots(+e.target.value)} className="w-full accent-[var(--acc)]" />
        </label>
        <button className="btn-ghost size-11 p-0" aria-label="One lot more" disabled={lots >= top} onClick={() => setLots((l) => Math.min(top, l + 1))}><Plus className="size-4" /></button>
      </div>
      <dl className="mt-5 grid grid-cols-3 gap-4">
        <div><dt className="text-sm text-mut">Lots</dt><dd className="num text-2xl font-bold mt-1">{lots}</dd></div>
        <div><dt className="text-sm text-mut">Shares</dt><dd className="num text-2xl font-bold mt-1">{num(lots * lot)}</dd></div>
        <div><dt className="text-sm text-mut">Amount blocked</dt><dd className="num text-2xl font-bold mt-1 text-acc">{rupees(amt)}</dd></div>
      </dl>
      <div className="mt-5" aria-hidden>
        <div className="relative h-2 rounded-full bg-surf2 overflow-hidden">
          <div className={`absolute inset-y-0 left-0 rounded-full ${retail ? 'bg-pos' : 'bg-acc'}`} style={{ width: `${pct}%` }} />
          <div className="absolute inset-y-0 left-1/2 w-0.5 bg-tx/60" />
        </div>
        <div className="mt-1.5 flex justify-between text-xs text-mut"><span>₹0</span><span>₹2 lakh retail limit</span><span>₹4 lakh</span></div>
      </div>
      <p className="mt-4 text-sm">
        {retail
          ? L(h, `Fits the Retail category (up to ${retailMax} lots at the upper price).`, `यह रिटेल श्रेणी में आता है (ऊपरी प्राइस पर ${retailMax} लॉट तक)।`)
          : L(h, 'Above ₹2 lakh: this is an HNI (NII) bid, which cannot be at cut-off.', '₹2 लाख से ऊपर: यह HNI (NII) बोली है, जो कट-ऑफ़ पर नहीं लग सकती।')}
        {lo !== hi && <span className="text-mut"> {L(h, `At the lower price ${rupees(lo)} it would be ${rupees(lots * lot * lo)}.`, `निचले प्राइस ${rupees(lo)} पर यह ${rupees(lots * lot * lo)} होगा।`)}</span>}
      </p>
      {canApply && (
        <a href={`/apply/?ipo=${encodeURIComponent(x.id)}&lots=${lots}`} className="btn-cta mt-5 w-full">{L(h, `Apply with ${lots} ${lots === 1 ? 'lot' : 'lots'}`, `${lots} लॉट से आवेदन करें`)}</a>
      )}
    </div>
  );
}
