// Apply for an IPO: investors and category -> bid -> review -> passkey -> POST /applications per investor -> status.
// Several investors (family) = one passkey check, then one application each, like the app.
// The server checks everything again and decides; the screen shows only what the server answered.
import { useEffect, useMemo, useRef, useState } from 'react';
import { Check, Fingerprint, Minus, Plus, Pencil, UserPlus, AlertTriangle, Loader2, RotateCw } from 'lucide-react';
import type { Application, IpoDetail, Me } from '../../types/api';
import { ApiError, friendlyError } from '../../lib/api/client';
import { getIpo, getMe, submitApplication } from '../../lib/api/ipos';
import { MSG, RETAIL_LIMIT, RE, amountOf, applyBody, checkBid, checkInvestor, fieldKey, maskPan, maskUpi, minLots, newIdemKey, perShare, type Bid, type Category, type Investor } from '../../lib/apply/rules';
import { unlock } from '../../lib/apply/passkey';
import { statusText, toneCls } from '../../lib/apply/status';
import { investors, onStore } from '../../lib/utils/local';
import { toast } from '../../lib/utils/toast';
import { band, day, num, rupees } from '../../lib/utils/format';
import { IpoLogo, StatusBadge, ipoHref } from '../ipo/bits';
import InvestorForm from './InvestorForm';
import RequireAuth from '../common/RequireAuth';
import { L, useHi } from '../../lib/i18n/lang';

const STEPS = ['PANs', 'Bid', 'Review'] as const;
type Outcome = { app: Application } | { err: string; retry: boolean };
const ready = (p: Investor) => Object.keys(checkInvestor(p)).length === 0;

export default function ApplyFlow() {
  return <RequireAuth what="apply for this IPO">{() => <Flow />}</RequireAuth>;
}

function Flow() {
  const params = useMemo(() => new URLSearchParams(location.search), []);
  const ipoId = params.get('ipo') ?? '';
  const [ipo, setIpo] = useState<IpoDetail | null>(null);
  const [me, setMe] = useState<Me | null>(null);
  const [loadErr, setLoadErr] = useState('');

  const [list, setList] = useState<Investor[]>([]);
  const [picked, setPicked] = useState<string[]>([]);
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<Investor | null>(null);
  const [cat, setCat] = useState<Category>('retail');
  const [bid, setBid] = useState<Bid>({ lots: 1, cutOff: true, price: null });
  const [upis, setUpis] = useState<Record<string, string>>({});
  const [step, setStep] = useState(0);
  const [agree, setAgree] = useState(false);
  const [errs, setErrs] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState<'' | 'lock' | 'send'>('');
  const [sendErr, setSendErr] = useState<string | null>(null);
  const [outcomes, setOutcomes] = useState<Record<string, Outcome> | null>(null);
  const [progress, setProgress] = useState('');
  // Per investor: same form = same key, so a retry never creates a second application.
  const keys = useRef<Record<string, { k: string; sig: string }>>({});
  const h = useHi();
  const heading = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    if (!ipoId) return setLoadErr('No IPO chosen. Pick one from the IPO list.');
    Promise.all([getIpo(ipoId), getMe()])
      .then(([x, m]) => {
        setIpo(x);
        setMe(m);
        const lots = Number(params.get('lots')) || minLots(x);
        setBid((b) => ({ ...b, lots: Math.max(minLots(x), lots) }));
        if (x.price_max && lots * (x.lot_size ?? 1) * x.price_max > RETAIL_LIMIT) setCat('hni');
      })
      .catch((e) => setLoadErr(friendlyError(e)));
    const sync = () => {
      const l = investors.all();
      setList(l);
      setPicked((cur) => {
        const keep = cur.filter((id) => l.some((p) => p.id === id && ready(p)));
        return keep.length ? keep : l.filter(ready).slice(0, 1).map((p) => p.id);
      });
      setUpis((u) => Object.fromEntries(l.map((p) => [p.id, u[p.id] ?? p.upi])));
    };
    sync();
    investors.load().catch((e) => setLoadErr(friendlyError(e)));
    return onStore(sync);
  }, [ipoId]);

  const chosen = list.filter((p) => picked.includes(p.id));
  useEffect(() => {
    heading.current?.focus();
  }, [step]);
  useEffect(() => {
    if (cat === 'hni') setBid((b) => ({ ...b, cutOff: false, price: b.price ?? ipo?.price_max ?? null }));
  }, [cat]);

  if (loadErr) return <ErrorBox text={loadErr} />;
  if (!ipo || !me) return <div className="skel h-96" aria-label="Loading" />;

  const x = ipo;
  if (x.status !== 'open' && x.status !== 'upcoming')
    return <ErrorBox text={`${x.company_name} is ${x.status}; applications are not taken now.`} href={ipoHref(x)} />;

  const amt = amountOf(x, bid);
  const lot = x.lot_size ?? 1;
  const forApply = chosen.map((p) => ({ ...p, upi: (upis[p.id] ?? p.upi).trim() }));

  const checkStep = (s: number) => {
    let e: Record<string, string> = {};
    if (s === 0 && !chosen.length) e.inv = 'required';
    if (s === 1) {
      e = checkBid(x, bid, cat);
      for (const p of forApply) if (p.upi.length > 45 || !RE.upi.test(p.upi)) e[`upi-${p.id}`] = 'invalid_upi';
    }
    setErrs(e);
    return Object.keys(e).length === 0;
  };
  const next = () => checkStep(step) && setStep((s) => s + 1);

  const submit = async () => {
    if (!forApply.length || !agree) return;
    setSendErr(null);
    setBusy('lock');
    const lock = await unlock();
    if (lock !== 'ok') {
      setBusy('');
      if (lock === 'nolock') setSendErr('Set up a screen lock or passkey on this device (fingerprint, face or PIN) to apply. Nothing was sent.');
      else toast('Passkey check cancelled. Nothing was sent.', 'info');
      return;
    }
    setBusy('send');
    const out: Record<string, Outcome> = { ...(outcomes ?? {}) };
    // One at a time: the server's per-user rate limit, and a clear order in the results.
    const todo = forApply.filter((p) => !(out[p.id] && 'app' in out[p.id]));
    for (const [i, p] of todo.entries()) {
      setProgress(todo.length > 1 ? `${i + 1} of ${todo.length}` : '');
      const body = applyBody(x, bid, p);
      const sig = JSON.stringify(body);
      if (keys.current[p.id]?.sig !== sig) keys.current[p.id] = { k: newIdemKey(), sig };
      try {
        const { data } = await submitApplication(body, keys.current[p.id].k);
        out[p.id] = { app: data };
        delete keys.current[p.id];
        if (list.find((q) => q.id === p.id)?.upi !== p.upi) investors.upsert(p).catch(() => {}); // UPI changed here: keep it for next time
      } catch (e) {
        const unknown = e instanceof ApiError && (e.status === 0 || e.status >= 500);
        const text = e instanceof ApiError && e.status === 422 && e.fields.length
          ? e.fields.map((f) => f.message || MSG[f.code] || f.code).join(' ')
          : friendlyError(e);
        out[p.id] = { err: unknown ? `${text} Retrying won't create a second application.` : text, retry: unknown };
      }
      setOutcomes({ ...out });
    }
    setProgress('');
    setBusy('');
  };

  if (outcomes) {
    return <Results x={x} people={forApply} outcomes={outcomes} busy={!!busy} progress={progress} onRetry={submit} />;
  }

  return (
    <div className="grid gap-8 grid-cols-[minmax(0,1fr)] lg:grid-cols-[1fr_340px]">
      <div className="min-w-0">
        <ol className="flex flex-wrap items-center gap-1.5 sm:gap-2 text-sm" aria-label="Steps">
          {STEPS.map((s, i) => (
            <li key={s} className="flex items-center gap-1.5 sm:gap-2" aria-current={i === step ? 'step' : undefined}>
              <span className={`grid size-7 place-items-center rounded-full text-xs font-bold ${i < step ? 'bg-pos text-white' : i === step ? 'bg-acc text-white' : 'bg-surf2 text-mut'}`}>
                {i < step ? <Check className="size-4" /> : i + 1}
              </span>
              <span className={i === step ? 'font-semibold' : 'text-mut'}>{s}</span>
              {i < STEPS.length - 1 && <span className="w-3 sm:w-10 h-px bg-line" aria-hidden />}
            </li>
          ))}
        </ol>

        {!me.can_apply && (
          <div className="mt-6 flex gap-3 rounded-xl bg-warnbg text-warn px-4 py-3 text-sm">
            <AlertTriangle className="size-5 shrink-0" aria-hidden />
            Applying through IPOLagao is not enabled for your account yet. You can fill the form, but it can't be sent.
          </div>
        )}

        <div className="mt-6 card p-6 md:p-8">
          {step === 0 && (
            <section>
              <h2 ref={heading} tabIndex={-1} className="text-xl font-semibold outline-none">Who is applying?</h2>
              {adding || editing ? (
                <div className="mt-5">
                  <InvestorForm
                    start={editing ?? undefined}
                    onDone={(p) => {
                      setPicked((c) => (c.includes(p.id) ? c : [...c, p.id]));
                      setAdding(false);
                      setEditing(null);
                      toast('PAN saved to your account', 'ok');
                    }}
                    onCancel={list.length ? () => (setAdding(false), setEditing(null)) : undefined}
                  />
                </div>
              ) : list.length === 0 ? (
                <div className="mt-5 rounded-xl border border-dashed border-line p-8 text-center">
                  <p className="font-medium">Add a PAN with its demat and UPI</p>
                  <p className="text-sm text-mut mt-1">Saved to your account, for the app and the website.</p>
                  <button className="btn-cta mt-4" onClick={() => setAdding(true)}><UserPlus className="size-4" /> Add PAN</button>
                </div>
              ) : (
                <fieldset className="mt-5">
                  <legend className="text-sm text-mut">Tick everyone applying. Each gets a separate application with their own PAN, demat and UPI.</legend>
                  <div className="mt-3 grid gap-3">
                    {list.map((p) => {
                      const bad = checkInvestor(p);
                      const problem = Object.values(bad)[0];
                      return (
                        <label key={p.id} className={`flex items-center gap-4 rounded-xl border p-4 cursor-pointer transition-colors ${picked.includes(p.id) ? 'border-acc bg-tint/50' : 'border-line hover:border-mut'} ${problem ? 'opacity-70' : ''}`}>
                          <input type="checkbox" className="accent-[var(--acc)] size-4" checked={picked.includes(p.id)} disabled={!!problem}
                            onChange={(e) => setPicked((c) => (e.target.checked ? [...c, p.id] : c.filter((id) => id !== p.id)))} />
                          <span className="flex-1 min-w-0">
                            <span className="block font-medium">{p.name}</span>
                            <span className="block text-sm text-mut num">{maskPan(p.pan)} · {p.depository} · {maskUpi(p.upi)}</span>
                            {problem && <span className="block text-sm text-neg mt-1">{MSG[problem]}</span>}
                          </span>
                          <button type="button" className="btn-ghost btn-sm" aria-label={`Edit ${p.name}`} onClick={(e) => (e.preventDefault(), setEditing(p))}><Pencil className="size-4" /></button>
                        </label>
                      );
                    })}
                  </div>
                  <button className="btn-ghost btn-sm mt-3" onClick={() => setAdding(true)}><UserPlus className="size-4" /> Add another PAN</button>
                  {errs.inv && <p className="mt-2 text-sm text-neg" role="alert">Tick at least one PAN with complete details.</p>}
                  {chosen.length > 1 && <p className="mt-3 text-sm text-acc">{L(h, `${chosen.length} applications, one passkey check.`, `${chosen.length} आवेदन, एक पासकी जाँच।`)}</p>}
                </fieldset>
              )}

              {!adding && !editing && (
                <fieldset className="mt-8">
                  <legend className="font-semibold">Investor category</legend>
                  <div className="mt-3 grid gap-3 sm:grid-cols-2">
                    {([
                      ['retail', x.board === 'sme' ? 'Individual (up to ₹2 lakh)' : 'Retail individual', 'Up to ₹2,00,000. Can bid at cut-off price.'],
                      ['hni', 'HNI / Non-institutional', 'Above ₹2,00,000. Needs a bid price, no cut-off.'],
                    ] as const).map(([k, t, d]) => (
                      <label key={k} className={`rounded-xl border p-4 cursor-pointer ${cat === k ? 'border-acc bg-tint/50' : 'border-line hover:border-mut'}`}>
                        <input type="radio" name="cat" value={k} className="sr-only" checked={cat === k} onChange={() => setCat(k)} />
                        <span className="block font-medium">{t}</span>
                        <span className="block text-sm text-mut mt-1">{d}</span>
                      </label>
                    ))}
                  </div>
                  <p className="mt-2 text-xs text-mut">NSE's category is set from the amount; the server confirms it.</p>
                </fieldset>
              )}
            </section>
          )}

          {step === 1 && (
            <section>
              <h2 ref={heading} tabIndex={-1} className="text-xl font-semibold outline-none">Your bid</h2>
              <div className="mt-6">
                <span className="label" id="lots-l">Number of lots</span>
                <div className="flex items-center gap-3" role="group" aria-labelledby="lots-l">
                  <button className="btn-ghost size-11 p-0" aria-label="One lot less" disabled={bid.lots <= minLots(x)} onClick={() => setBid((b) => ({ ...b, lots: b.lots - 1 }))}><Minus className="size-4" /></button>
                  <input aria-label="Lots" type="number" inputMode="numeric" min={minLots(x)} className="field w-24 text-center num text-lg font-semibold" value={bid.lots}
                    onChange={(e) => setBid((b) => ({ ...b, lots: Math.max(0, Math.floor(+e.target.value || 0)) }))} />
                  <button className="btn-ghost size-11 p-0" aria-label="One lot more" onClick={() => setBid((b) => ({ ...b, lots: b.lots + 1 }))}><Plus className="size-4" /></button>
                  <span className="text-mut text-sm num">= {num(bid.lots * lot)} {L(h, 'shares', 'शेयर')}</span>
                </div>
                {errs.qty && <p className="mt-2 text-sm text-neg" role="alert">{MSG[errs.qty] ?? errs.qty}</p>}
              </div>

              <div className="mt-6">
                <label className={`flex items-center gap-3 ${cat === 'hni' ? 'opacity-60' : 'cursor-pointer'}`}>
                  <input type="checkbox" className="accent-[var(--acc)] size-4" checked={bid.cutOff} disabled={cat === 'hni'}
                    onChange={(e) => setBid((b) => ({ ...b, cutOff: e.target.checked, price: e.target.checked ? null : x.price_max }))} />
                  <span><span className="font-medium">Bid at cut-off price</span><span className="block text-sm text-mut">{L(h, `You pay the final issue price; ${rupees(x.price_max)} a share is blocked.`, `आप अंतिम इश्यू प्राइस देंगे; प्रति शेयर ${rupees(x.price_max)} ब्लॉक होगा।`)}</span></span>
                </label>
                {!bid.cutOff && (
                  <div className="mt-4 max-w-xs">
                    <label htmlFor="price" className="label">Bid price per share (₹)</label>
                    <input id="price" type="number" step="0.01" inputMode="decimal" className={`field num ${errs.price ? '!border-neg' : ''}`} value={bid.price ?? ''}
                      min={x.price_min ?? undefined} max={x.price_max ?? undefined}
                      onChange={(e) => setBid((b) => ({ ...b, price: e.target.value === '' ? null : +e.target.value }))} aria-describedby="price-h" />
                    <p id="price-h" className="mt-1 text-xs text-mut">Price band {band(x.price_min, x.price_max)}</p>
                  </div>
                )}
                {errs.price && <p className="mt-2 text-sm text-neg" role="alert">{MSG[errs.price] ?? errs.price}</p>}
              </div>

              <fieldset className="mt-6">
                <legend className="label">UPI ID for each mandate</legend>
                <div className="grid gap-3">
                  {chosen.map((p) => (
                    <div key={p.id} className="grid sm:grid-cols-[160px_1fr] items-center gap-x-3 gap-y-1">
                      <label htmlFor={`upi-${p.id}`} className="text-sm font-medium truncate">{p.name}</label>
                      <input id={`upi-${p.id}`} className={`field ${errs[`upi-${p.id}`] ? '!border-neg' : ''}`} value={upis[p.id] ?? ''} inputMode="email" autoComplete="off" spellCheck={false}
                        onChange={(e) => setUpis((u) => ({ ...u, [p.id]: e.target.value }))} aria-invalid={!!errs[`upi-${p.id}`]} />
                      {errs[`upi-${p.id}`] && <p className="sm:col-start-2 text-sm text-neg" role="alert">{MSG.invalid_upi}</p>}
                    </div>
                  ))}
                </div>
                <p className="mt-2 text-xs text-mut">Each UPI ID must be in that investor's name. The mandate request arrives in that UPI app.</p>
              </fieldset>
            </section>
          )}

          {step === 2 && forApply.length > 0 && (
            <section>
              <h2 ref={heading} tabIndex={-1} className="text-xl font-semibold outline-none">Check and confirm</h2>
              <dl className="mt-5 divide-y divide-line">
                {[
                  ['IPO', `${x.company_name} (${x.symbol})`],
                  ['Category', cat === 'retail' ? (x.board === 'sme' ? 'Individual' : 'Retail individual') : 'HNI / Non-institutional'],
                  ['Bid (each)', L(h, `${bid.lots} ${bid.lots === 1 ? 'lot' : 'lots'} · ${num(bid.lots * lot)} shares · ${bid.cutOff ? 'at cut-off' : rupees(bid.price)}`, `${bid.lots} लॉट · ${num(bid.lots * lot)} शेयर · ${bid.cutOff ? 'कट-ऑफ़ पर' : rupees(bid.price)}`)],
                ].map(([k, v]) => (
                  <div key={k} className="flex justify-between gap-4 py-3"><dt className="text-mut">{k}</dt><dd className="text-right font-medium num">{v}</dd></div>
                ))}
              </dl>
              <div className="relative mt-4 overflow-x-auto rounded-xl border border-line">
                <table className="w-full text-sm">
                  <thead className="text-left text-mut bg-surf2"><tr><th className="px-3 py-2 font-medium">Investor</th><th className="px-3 py-2 font-medium">Demat</th><th className="px-3 py-2 font-medium">UPI</th><th className="px-3 py-2 font-medium text-right">Blocked</th></tr></thead>
                  <tbody>
                    {forApply.map((p) => (
                      <tr key={p.id} className="border-t border-line">
                        <td className="px-3 py-2.5"><div className="font-medium">{p.name}</div><div className="text-xs text-mut num">{maskPan(p.pan)}</div></td>
                        <td className="px-3 py-2.5 num whitespace-nowrap">{p.depository} ••••{p.boId.slice(-4)}</td>
                        <td className="px-3 py-2.5 break-all">{p.upi}</td>
                        <td className="px-3 py-2.5 text-right num">{rupees(amt)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <div className="mt-4 flex justify-between items-baseline rounded-xl bg-tint px-4 py-3">
                <span className="font-medium">{L(h, `Total to be blocked${forApply.length > 1 ? ` (${forApply.length} applications)` : ''}`, `कुल ब्लॉक राशि${forApply.length > 1 ? ` (${forApply.length} आवेदन)` : ''}`)}</span>
                <span className="num text-xl font-bold text-acc">{rupees((amt ?? 0) * forApply.length)}</span>
              </div>
              {x.status === 'upcoming' && <p className="mt-4 rounded-xl bg-tint text-acc px-4 py-3 text-sm">{L(h, `Bidding opens ${day(x.open_date)}. This is checked now and sent to NSE when bidding opens; the UPI mandate comes that day.`, `बोली ${day(x.open_date)} को खुलेगी। यह अभी जाँचा जाएगा और बोली खुलने पर NSE को भेजा जाएगा; UPI मैंडेट उसी दिन आएगा।`)}</p>}
              <label className="mt-6 flex gap-3 cursor-pointer text-sm">
                <input type="checkbox" className="accent-[var(--acc)] size-4 mt-0.5" checked={agree} onChange={(e) => setAgree(e.target.checked)} />
                <span>{L(h, `I have read the offer document. For each investor above, I authorise IPOLagao to submit this bid to NSE and to request a UPI mandate of ${rupees(amt)} to their UPI ID. I understand that applying does not guarantee allotment.`, `मैंने ऑफ़र डॉक्यूमेंट पढ़ लिया है। ऊपर के हर निवेशक के लिए मैं IPOLagao को यह बोली NSE को भेजने और उनकी UPI ID पर ${rupees(amt)} का UPI मैंडेट माँगने की अनुमति देता/देती हूँ। मैं समझता/समझती हूँ कि आवेदन करने से अलॉटमेंट पक्का नहीं होता।`)}</span>
              </label>
              {sendErr && <div role="alert" className="mt-5 rounded-xl bg-negbg text-neg px-4 py-3 text-sm">{sendErr}</div>}
            </section>
          )}

          {!adding && !editing && (
            <div className="mt-8 flex justify-between gap-3">
              {step > 0 ? <button className="btn-ghost" onClick={() => (setSendErr(null), setStep((s) => s - 1))} disabled={!!busy}>Back</button> : <a href={ipoHref(x)} className="btn-ghost">Cancel</a>}
              {step < 2 ? (
                <button className="btn-cta" onClick={next} disabled={step === 0 && !chosen.length}>Continue</button>
              ) : (
                <button className="btn-cta" onClick={submit} disabled={!agree || !!busy || !me.can_apply}>
                  {busy ? <Loader2 className="size-4 animate-spin" /> : <Fingerprint className="size-4" />}
                  {busy === 'lock' ? 'Waiting for passkey…' : busy === 'send' ? 'Sending to NSE…' : L(h, `Confirm and ${x.status === 'open' ? 'apply' : 'pre-apply'}${forApply.length > 1 ? ` for ${forApply.length}` : ''}`, `पुष्टि करें और ${forApply.length > 1 ? `${forApply.length} के लिए ` : ''}${x.status === 'open' ? 'आवेदन करें' : 'पहले से आवेदन करें'}`)}
                </button>
              )}
            </div>
          )}
        </div>
      </div>

      <aside className="lg:sticky lg:top-24 self-start card p-6">
        <div className="flex items-center gap-3">
          <IpoLogo x={x} />
          <div>
            <div className="font-semibold">{x.company_name}</div>
            <div className="mt-1"><StatusBadge s={x.status} /></div>
          </div>
        </div>
        <dl className="mt-5 space-y-2.5 text-sm">
          <div className="flex justify-between"><dt className="text-mut">Price band</dt><dd className="num">{band(x.price_min, x.price_max)}</dd></div>
          <div className="flex justify-between"><dt className="text-mut">Lot size</dt><dd className="num">{lot} {L(h, 'shares', 'शेयर')}</dd></div>
          <div className="flex justify-between"><dt className="text-mut">Bids close</dt><dd>{day(x.close_date, true)}, 5 PM</dd></div>
          <div className="flex justify-between"><dt className="text-mut">Price per share</dt><dd className="num">{rupees(perShare(x, bid))}</dd></div>
        </dl>
        <div className="mt-5 pt-5 border-t border-line">
          <div className="text-sm text-mut">{L(h, `Amount to be blocked${chosen.length > 1 ? `, ${chosen.length} applications` : ''}`, `ब्लॉक होने वाली राशि${chosen.length > 1 ? `, ${chosen.length} आवेदन` : ''}`)}</div>
          <div className="num text-3xl font-bold mt-1">{rupees((amt ?? 0) * Math.max(1, chosen.length))}</div>
          <div className="text-sm text-mut mt-1">{L(h, `${rupees(amt)} each: ${bid.lots} × ${lot} shares. Debited only for shares allotted.`, `हर एक ${rupees(amt)}: ${bid.lots} × ${lot} शेयर। पैसा सिर्फ़ अलॉट हुए शेयरों का कटेगा।`)}</div>
        </div>
      </aside>
    </div>
  );
}

function ErrorBox({ text, href = '/ipos/' }: { text: string; href?: string }) {
  return (
    <div className="card p-10 text-center max-w-lg mx-auto">
      <AlertTriangle className="size-8 text-neg mx-auto" aria-hidden />
      <p className="mt-4 font-medium">{text}</p>
      <a href={href} className="btn-ghost mt-6">Back to IPOs</a>
    </div>
  );
}

function Results({ x, people, outcomes, busy, progress, onRetry }: { x: IpoDetail; people: Investor[]; outcomes: Record<string, Outcome>; busy: boolean; progress: string; onRetry: () => void }) {
  const h = useRef<HTMLHeadingElement>(null);
  const hi = useHi();
  useEffect(() => {
    h.current?.focus();
  }, []);
  const sent = people.filter((p) => outcomes[p.id] && 'app' in outcomes[p.id]).length;
  const pending = people.filter((p) => !outcomes[p.id]).length;
  const failed = people.length - sent - pending;
  // Only network/server errors can succeed on a retry; a refusal (like an existing application) can't.
  const retryable = people.filter((p) => { const o = outcomes[p.id]; return o && 'err' in o && o.retry; }).length;
  const title = hi
    ? busy ? `भेजा जा रहा है${progress ? ` ${progress.replace(' of ', '/')}` : ''}…` : failed ? `${people.length} में से ${sent} भेजे गए` : people.length > 1 ? `सभी ${people.length} आवेदन भेजे गए` : 'आवेदन भेजा गया'
    : busy ? `Sending${progress ? ` ${progress}` : ''}…` : failed ? `${sent} of ${people.length} sent` : people.length > 1 ? `All ${people.length} applications sent` : 'Application sent';
  return (
    <div className="card p-8 md:p-10 max-w-2xl mx-auto">
      <div className={`inline-flex size-12 items-center justify-center rounded-full ${busy ? 'bg-tint text-acc' : failed ? 'bg-warnbg text-warn' : 'bg-posbg text-pos'}`}>
        {busy ? <Loader2 className="size-6 animate-spin" /> : failed ? <AlertTriangle className="size-6" /> : <Check className="size-6" />}
      </div>
      <h2 ref={h} tabIndex={-1} className="mt-5 text-2xl font-bold outline-none" aria-live="polite">{title}</h2>
      <p className="mt-2 text-mut">{x.company_name}</p>
      <ul className="mt-6 space-y-3">
        {people.map((p) => {
          const o = outcomes[p.id];
          if (!o) return <li key={p.id} className="rounded-xl border border-line px-4 py-3 text-mut">{p.name}: {L(hi, 'waiting…', 'इंतज़ार…')}</li>;
          if ('err' in o) return (
            <li key={p.id} className="rounded-xl bg-negbg px-4 py-3">
              <div className="font-semibold text-neg">{p.name}: {L(hi, 'not sent', 'नहीं भेजा गया')}</div>
              <div className="text-sm text-neg mt-0.5">{o.err}</div>
            </li>
          );
          const s = statusText(o.app);
          return (
            <li key={p.id} className={`rounded-xl px-4 py-3 ${toneCls[s.tone]}`}>
              {o.app.dry_run && <span className="chip bg-warnbg text-warn mb-1.5">Test: not sent to NSE</span>}
              <div className="flex flex-wrap justify-between gap-2"><span className="font-semibold">{p.name} · {s.label}</span><span className="num text-sm">{rupees(o.app.amount)} · {o.app.ca_code}</span></div>
              <div className="text-sm mt-0.5">{s.detail}</div>
              <div className="text-xs mt-1 opacity-80 num">{L(hi, 'Application', 'आवेदन')} {o.app.application_number} · UPI {o.app.upi_masked}</div>
            </li>
          );
        })}
      </ul>
      <p className="mt-6 text-sm text-mut">{L(hi, `Applying does not mean shares are allotted. Allotment is decided after the issue closes${x.expected_allotment_date ? `, expected ${day(x.expected_allotment_date)}` : ''}.`, `आवेदन करने से शेयर अलॉट नहीं हो जाते। इश्यू बंद होने के बाद अलॉटमेंट तय होता है${x.expected_allotment_date ? `, अपेक्षित ${day(x.expected_allotment_date)}` : ''}।`)}</p>
      <div className="mt-8 flex flex-wrap gap-3">
        {retryable > 0 && !busy && <button className="btn-cta" onClick={onRetry}><RotateCw className="size-4" /> {L(hi, `Retry ${retryable === 1 ? 'the one not sent' : `the ${retryable} not sent`}`, `जो ${retryable} नहीं भेजे गए, फिर से भेजें`)}</button>}
        {sent > 0 && <a href="/dashboard/" className={retryable ? 'btn-ghost' : 'btn-cta'}>Track applications</a>}
        <a href="/ipos/?tab=open" className="btn-ghost">Apply for another IPO</a>
      </div>
    </div>
  );
}
