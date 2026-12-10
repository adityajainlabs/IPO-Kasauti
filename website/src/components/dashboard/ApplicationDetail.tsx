// One application in a dialog: fresh status from the server, timeline, bids, allotment, cancel (queued only).
import { useEffect, useRef, useState } from 'react';
import { Check, X, RefreshCw, Loader2 } from 'lucide-react';
import type { Application, IpoSummary } from '../../types/api';
import { cancelApplication, getAllotment, getApplication } from '../../lib/api/ipos';
import { friendlyError } from '../../lib/api/client';
import { statusText, steps, toneCls } from '../../lib/apply/status';
import { dateTime, num, rupees } from '../../lib/utils/format';
import { toast } from '../../lib/utils/toast';
import { ipoHref } from '../ipo/bits';

export default function ApplicationDetail({ id, ipo, onClose, onChange }: { id: string; ipo?: IpoSummary; onClose: () => void; onChange: (a: Application) => void }) {
  const ref = useRef<HTMLDialogElement>(null);
  const [a, setA] = useState<Application | null>(null);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState<'' | 'load' | 'allot' | 'cancel'>('load');

  const load = () => {
    setBusy('load');
    getApplication(id)
      .then((x) => (setA(x), onChange(x), setErr('')))
      .catch((e) => setErr(friendlyError(e)))
      .finally(() => setBusy(''));
  };
  useEffect(() => {
    ref.current?.showModal();
    load();
  }, [id]);

  const checkAllotment = async () => {
    if (!a) return;
    setBusy('allot');
    try {
      const allotment = await getAllotment(a.id);
      const next = { ...a, allotment };
      setA(next);
      onChange(next);
      toast(allotment.status === 'not_available' ? 'Allotment is not out yet' : 'Allotment updated', 'info');
    } catch (e) {
      toast(friendlyError(e), 'error');
    } finally {
      setBusy('');
    }
  };
  const cancel = async () => {
    if (!a || !confirm('Cancel this pre-application? Nothing has been sent to NSE yet.')) return;
    setBusy('cancel');
    try {
      const x = await cancelApplication(a.id);
      setA(x);
      onChange(x);
      toast('Pre-application cancelled', 'ok');
    } catch (e) {
      toast(friendlyError(e), 'error');
    } finally {
      setBusy('');
    }
  };

  const s = a && statusText(a);
  const allotOpen = a && a.status === 'submitted' && !a.dry_run;
  return (
    <dialog ref={ref} onClose={onClose} onClick={(e) => e.target === ref.current && ref.current?.close()}
      className="m-auto w-[min(640px,calc(100vw-24px))] max-h-[96dvh] sm:max-h-[90dvh] rounded-2xl border border-line bg-surf text-tx p-0 backdrop:bg-black/60" aria-labelledby="app-h">
      <div className="p-5 md:p-6">
        <div className="flex items-start justify-between gap-4">
          <div>
            <h2 id="app-h" className="text-xl font-semibold">{ipo?.company_name ?? a?.symbol ?? 'Application'}</h2>
            <p className="text-sm text-mut mt-1 num">{a?.application_number}</p>
          </div>
          <div className="flex gap-2">
            <button className="btn-ghost btn-sm" onClick={load} aria-label="Refresh status" disabled={!!busy}><RefreshCw className={`size-4 ${busy === 'load' ? 'animate-spin' : ''}`} /></button>
            <button className="btn-ghost btn-sm" onClick={() => ref.current?.close()} aria-label="Close"><X className="size-4" /></button>
          </div>
        </div>

        {err && <p role="alert" className="mt-4 rounded-xl bg-negbg text-neg px-4 py-3 text-sm">{err}</p>}
        {!a && !err && <div className="skel h-64 mt-6" />}
        {a && s && (
          <>
            {a.dry_run && <p className="mt-4 rounded-xl bg-warnbg text-warn px-4 py-2 text-sm font-medium">Test application: not sent to NSE.</p>}
            <div className={`mt-4 rounded-xl px-4 py-2.5 ${toneCls[s.tone]}`}>
              <div className="font-semibold">{s.label}</div>
              <div className="text-sm mt-0.5">{s.detail}</div>
            </div>

            {/* Steps side by side, so the whole dialog fits without scrolling. */}
            <ol className="mt-5 grid grid-cols-4 gap-2" aria-label="Application progress">
              {steps(a).map((st, i, all) => (
                <li key={i} className="relative text-center">
                  {i < all.length - 1 && <span className={`absolute top-3 left-1/2 w-full h-0.5 ${st.done ? 'bg-pos' : 'bg-bar'}`} aria-hidden />}
                  <span className={`relative mx-auto grid size-6 place-items-center rounded-full ${st.bad ? 'bg-neg text-white' : st.done ? 'bg-pos text-white' : 'border-2 border-bar bg-surf'}`}>
                    {st.bad ? <X className="size-3.5" /> : st.done ? <Check className="size-3.5" /> : null}
                  </span>
                  <div className={`mt-1.5 text-xs leading-snug ${st.done || st.bad ? 'font-medium' : 'text-mut'}`}>{st.label}</div>
                  {'when' in st && st.when && <div className="text-[11px] text-mut">{dateTime(st.when as string)}</div>}
                </li>
              ))}
            </ol>

            <dl className="mt-5 grid grid-cols-2 sm:grid-cols-3 gap-x-4 gap-y-3 text-sm border-t border-line pt-4">
              <div><dt className="text-mut">Amount</dt><dd className="num font-semibold">{rupees(a.amount)}</dd></div>
              <div><dt className="text-mut">PAN</dt><dd className="num font-semibold">{a.pan_masked}</dd></div>
              {a.nse.dp_verification && <div><dt className="text-mut">Demat check</dt><dd className="font-semibold capitalize">{a.nse.dp_verification}{a.nse.dp_ver_reason ? `: ${a.nse.dp_ver_reason}` : ''}</dd></div>}
              <div className="col-span-2 sm:col-span-3"><dt className="text-mut">UPI</dt><dd className="font-semibold break-all">{a.upi ?? a.upi_masked}</dd></div>
              <div className="col-span-2 sm:col-span-3">
                <dt className="text-mut">{a.bids.length > 1 ? 'Bids' : 'Bid'}</dt>
                {a.bids.map((b) => (
                  <dd key={b.bid_no} className="font-semibold num">
                    {`${num(b.quantity)} shares at ${b.at_cut_off ? 'cut-off' : rupees(b.price)}`}
                    {b.bid_reference_number && <span className="font-normal text-mut">{` (NSE ref. ${b.bid_reference_number})`}</span>}
                  </dd>
                ))}
              </div>
            </dl>

            <div className="mt-4 flex flex-wrap items-center gap-x-3 gap-y-2 rounded-xl bg-surf2 px-4 py-3 text-sm">
              <span className="font-medium">Allotment</span>
              <span className="text-mut">
                {a.allotment.status === 'allotted' && `Allotted ${num(a.allotment.allotted_quantity)} shares at ${rupees(a.allotment.price)} (${rupees(a.allotment.amount)}).`}
                {a.allotment.status === 'not_allotted' && 'Not allotted this time. The blocked amount is released by your bank.'}
                {a.allotment.status === 'not_available' && 'Not out yet. It usually comes one working day after the IPO closes.'}
              </span>
              {allotOpen && a.allotment.status === 'not_available' && (
                <button className="btn-ghost btn-sm" onClick={checkAllotment} disabled={!!busy}>
                  {busy === 'allot' && <Loader2 className="size-4 animate-spin" />} Check now
                </button>
              )}
            </div>

            <div className="mt-4 flex flex-wrap gap-3">
              {ipo && <a href={ipoHref(ipo)} className="btn-ghost btn-sm">IPO details</a>}
              {a.status === 'queued' && <button className="btn-ghost btn-sm text-neg" onClick={cancel} disabled={!!busy}>Cancel pre-application</button>}
            </div>
          </>
        )}
      </div>
    </dialog>
  );
}
