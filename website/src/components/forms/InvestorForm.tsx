// Add or edit a saved investor (PAN, demat, UPI). Same rules as the app's Saved PANs screen.
import { useState } from 'react';
import { MSG, checkInvestor, type Investor } from '../../lib/apply/rules';
import { investors } from '../../lib/utils/local';

const blank = (): Investor => ({ id: crypto.randomUUID(), name: '', pan: '', depository: 'NSDL', dpId: '', boId: '', upi: '' });

export default function InvestorForm({ start, onDone, onCancel }: { start?: Investor; onDone: (p: Investor) => void; onCancel?: () => void }) {
  const [p, setP] = useState<Investor>(start ?? blank());
  const [errs, setErrs] = useState<Record<string, string>>({});
  const set = (k: keyof Investor, v: string) => setP((o) => ({ ...o, [k]: v }));

  const save = (e: React.FormEvent) => {
    e.preventDefault();
    const clean: Investor = {
      ...p,
      name: p.name.trim().replace(/\s+/g, ' '),
      pan: p.pan.trim().toUpperCase(),
      dpId: p.depository === 'NSDL' ? (p.dpId ?? '').trim().toUpperCase() : undefined,
      boId: p.boId.replace(/\s/g, ''),
      upi: p.upi.trim(),
    };
    const e2 = checkInvestor(clean, investors.all());
    setErrs(e2);
    if (Object.keys(e2).length) {
      document.getElementById(`inv-${Object.keys(e2)[0]}`)?.focus();
      return;
    }
    investors.upsert(clean);
    onDone(clean);
  };

  const F = ({ k, label, hint, className = '', ...rest }: { k: keyof Investor; label: string; hint?: string } & React.InputHTMLAttributes<HTMLInputElement>) => (
    <div>
      <label htmlFor={`inv-${k}`} className="label">{label}</label>
      <input
        id={`inv-${k}`}
        className={`field ${className} ${errs[k] ? '!border-neg' : ''}`}
        value={(p[k] as string) ?? ''}
        onChange={(e) => set(k, k === 'pan' ? e.target.value.toUpperCase().replace(/[^A-Z0-9]/g, '') : e.target.value)}
        aria-invalid={!!errs[k]}
        aria-describedby={errs[k] ? `inv-${k}-err` : hint ? `inv-${k}-hint` : undefined}
        autoComplete="off"
        spellCheck={false}
        {...rest}
      />
      {errs[k] ? <p id={`inv-${k}-err`} className="mt-1 text-sm text-neg">{MSG[errs[k]] ?? errs[k]}</p> : hint && <p id={`inv-${k}-hint`} className="mt-1 text-xs text-mut">{hint}</p>}
    </div>
  );

  return (
    <form onSubmit={save} noValidate className="grid gap-4 sm:grid-cols-2">
      {F({ k: 'name', label: 'Name as on PAN', placeholder: 'Asha Verma' })}
      {F({ k: 'pan', label: 'PAN', placeholder: 'ABCPE1234F', maxLength: 10, autoCapitalize: 'characters', className: 'font-semibold tracking-[0.2em] placeholder:tracking-[0.2em] placeholder:font-normal' })}
      <fieldset className="sm:col-span-2">
        <legend className="label">Demat account</legend>
        <div className="flex gap-2">
          {(['NSDL', 'CDSL'] as const).map((d) => (
            <label key={d} className={`flex-1 cursor-pointer rounded-xl border px-4 py-3 text-center font-medium ${p.depository === d ? 'border-acc bg-tint text-acc' : 'border-line'}`}>
              <input type="radio" name="dep" value={d} checked={p.depository === d} onChange={() => set('depository', d)} className="sr-only" /> {d}
            </label>
          ))}
        </div>
        <p className="mt-1 text-xs text-mut">NSDL demat IDs start with IN; CDSL ones are 16 digits.</p>
      </fieldset>
      {p.depository === 'NSDL' && F({ k: 'dpId', label: 'DP ID', placeholder: 'IN301234', maxLength: 8 })}
      {F({ k: 'boId', label: p.depository === 'NSDL' ? 'Client ID' : 'BO ID', placeholder: p.depository === 'NSDL' ? '12345678' : '1234567812345678', inputMode: 'numeric', maxLength: p.depository === 'NSDL' ? 8 : 16 })}
      <div className={p.depository === 'NSDL' ? 'sm:col-span-2' : ''}>
        {F({ k: 'upi', label: 'UPI ID', placeholder: 'name@okhdfc', inputMode: 'email', hint: "The mandate request goes to this UPI ID. Use one in this investor's name." })}
      </div>
      <p className="sm:col-span-2 text-xs text-mut">Saved only in this browser. IPOLagao receives these details only inside an application you submit.</p>
      <div className="sm:col-span-2 flex gap-3 justify-end">
        {onCancel && <button type="button" className="btn-ghost" onClick={onCancel}>Cancel</button>}
        <button type="submit" className="btn-cta">Save investor</button>
      </div>
    </form>
  );
}
