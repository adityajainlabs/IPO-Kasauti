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
      className="m-auto w-[min(640px,calc(100vw-24px))] max-h-[90dvh] rounded-2xl border border-line bg-surf text-tx p-0 backdrop:bg-black/60" aria-labelledby="app-h">
      <div className="p-6 md:p-8">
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
            <div className={`mt-5 rounded-xl px-4 py-3 ${toneCls[s.tone]}`}>
              <div className="font-semibold">{s.label}</div>
              <div className="text-sm mt-0.5">{s.detail}</div>
            </div>

            <ol className="mt-6 space-y-0" aria-label="Application progress">
              {steps(a).map((st, i, all) => (
                <li key={i} className="flex gap-3">
                  <div className="flex flex-col items-center">
                    <span className={`grid size-6 place-items-center rounded-full ${st.bad ? 'bg-neg text-white' : st.done ? 'bg-pos text-white' : 'border-2 border-bar'}`}>
                      {st.bad ? <X className="size-3.5" /> : st.done ? <Check className="size-3.5" /> : null}
                    </span>
                    {i < all.length - 1 && <span className={`w-0.5 flex-1 min-h-6 ${st.done ? 'bg-pos' : 'bg-bar'}`} />}
                  </div>
                  <div className="pb-5">
                    <div className={st.done || st.bad ? 'font-medium' : 'text-mut'}>{st.label}</div>
                    {'when' in st && st.when && <div className="text-xs text-mut">{dateTime(st.when as string)}</div>}
                  </div>
                </li>
              ))}
            </ol>

            <dl className="grid grid-cols-2 gap-4 text-sm border-t border-line pt-5">
              <div><dt className="text-mut">Amount</dt><dd className="num font-semibold">{rupees(a.amount)}</dd></div>
              <div><dt className="text-mut">NSE category</dt><dd className="font-semibold">{a.ca_code}</dd></div>
              <div><dt className="text-mut">PAN</dt><dd className="num font-semibold">{a.pan_masked}</dd></div>
              <div><dt className="text-mut">UPI</dt><dd className="font-semibold break-all">{a.upi ?? a.upi_masked}</dd></div>
              {a.nse.dp_verification && <div><dt className="text-mut">Demat check</dt><dd className="font-semibold capitalize">{a.nse.dp_verification}{a.nse.dp_ver_reason ? `: ${a.nse.dp_ver_reason}` : ''}</dd></div>}
              {a.nse.checked_at && <div><dt className="text-mut">Last checked with NSE</dt><dd className="font-semibold">{dateTime(a.nse.checked_at)}</dd></div>}
            </dl>

            <table className="mt-5 w-full text-sm">
              <caption className="text-left text-mut mb-1">Bids</caption>
              <thead className="text-mut text-left"><tr><th className="py-1.5 font-medium">#</th><th className="py-1.5 font-medium text-right">Shares</th><th className="py-1.5 font-medium text-right">Price</th><th className="py-1.5 font-medium text-right">Amount</th><th className="py-1.5 font-medium text-right">NSE ref.</th></tr></thead>
              <tbody>
                {a.bids.map((b) => (
                  <tr key={b.bid_no} className="border-t border-line">
                    <td className="py-1.5">{b.bid_no}</td>
                    <td className="py-1.5 text-right num">{num(b.quantity)}</td>
                    <td className="py-1.5 text-right num">{b.at_cut_off ? 'Cut-off' : rupees(b.price)}</td>
                    <td className="py-1.5 text-right num">{rupees(b.amount)}</td>
                    <td className="py-1.5 text-right num text-mut">{b.bid_reference_number ?? '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>

            <div className="mt-6 rounded-xl bg-surf2 p-4">
              <div className="font-medium">Allotment</div>
              <p className="text-sm text-mut mt-1">
                {a.allotment.status === 'allotted' && `Allotted ${num(a.allotment.allotted_quantity)} shares at ${rupees(a.allotment.price)} (${rupees(a.allotment.amount)}).`}
                {a.allotment.status === 'not_allotted' && 'Not allotted this time. The blocked amount is released by your bank.'}
                {a.allotment.status === 'not_available' && 'Not out yet. It usually comes one working day after the IPO closes.'}
              </p>
              <p className="text-xs text-mut mt-2">Listing gain: coming soon, once we have real listing prices.</p>
              {allotOpen && a.allotment.status === 'not_available' && (
                <button className="btn-ghost btn-sm mt-3" onClick={checkAllotment} disabled={!!busy}>
                  {busy === 'allot' && <Loader2 className="size-4 animate-spin" />} Check allotment now
                </button>
              )}
            </div>

            <div className="mt-6 flex flex-wrap gap-3">
              {ipo && <a href={ipoHref(ipo)} className="btn-ghost btn-sm">IPO details</a>}
              {a.status === 'queued' && <button className="btn-ghost btn-sm text-neg" onClick={cancel} disabled={!!busy}>Cancel pre-application</button>}
            </div>
          </>
        )}
      </div>
    </dialog>
  );
}
