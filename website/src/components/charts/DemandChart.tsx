// Demand by investor category from GET /ipos/{id}/subscription (real NSE data, no made-up numbers).
import { useCallback } from 'react';
import { RefreshCw } from 'lucide-react';
import type { Subscription } from '../../types/api';
import { getSubscription } from '../../lib/api/ipos';
import { useLive } from '../../lib/api/useLive';
import { dateTime, num, shares } from '../../lib/utils/format';
import Chart, { type Tokens } from './Chart';
import { t as tr } from '../../lib/i18n/lang';

const NAMES: Record<string, string> = { QIB: 'Qualified institutions (QIB)', NII: 'Non-institutional (HNI)', RETAIL: 'Retail', EMP: 'Employees', SHA: 'Shareholders', POL: 'Policyholders' };
const nameOf = (c: string, sub: string | null) => (NAMES[c] ?? c) + (sub && sub !== 'IND' ? ` · ${sub}` : '');

export default function DemandChart({ ipoId, status }: { ipoId: string; status: string }) {
  const { data, loading, error, reload } = useLive<Subscription | null>(null, (s) => getSubscription(ipoId, s), [ipoId]);
  const rows = data?.categories ?? [];

  const config = useCallback(
    (t: Tokens) => ({
      type: 'bar' as const,
      data: {
        labels: rows.map((r) => tr(nameOf(r.category, r.sub_category))),
        datasets: [{ label: tr('Shares bid for'), data: rows.map((r) => r.quantity), backgroundColor: t.acc, borderRadius: 6, maxBarThickness: 28 }],
      },
      options: {
        indexAxis: 'y' as const,
        responsive: true,
        maintainAspectRatio: false,
        plugins: {
          legend: { display: false },
          tooltip: { callbacks: { label: (c: any) => ` ${num(c.raw)} shares · ${num(rows[c.dataIndex].bid_count)} bids` } },
        },
        scales: {
          x: { grid: { color: t.line }, ticks: { callback: (v: any) => shares(Number(v)) } },
          y: { grid: { display: false }, ticks: { color: t.tx } },
        },
      },
    }),
    [rows],
  );

  return (
    <section className="card p-6" aria-labelledby="demand-h">
      <div className="flex items-start justify-between gap-4">
        <div>
          <h2 id="demand-h" className="text-lg font-semibold">Demand by investor category</h2>
          <p className="text-sm text-mut mt-1">
            {data?.captured_at ? `Shares bid for on NSE, updated ${dateTime(data.captured_at)}.` : 'Shares bid for on NSE.'}
          </p>
        </div>
        <button onClick={reload} className="btn-ghost btn-sm" aria-label="Refresh demand"><RefreshCw className={`size-4 ${loading ? 'animate-spin' : ''}`} /></button>
      </div>
      <div className="mt-5">
        {loading && !data ? (
          <div className="skel h-[220px]" />
        ) : error ? (
          <p className="rounded-xl bg-negbg text-neg px-4 py-3 text-sm">Couldn't load demand: {error}</p>
        ) : rows.length === 0 ? (
          <div className="rounded-xl border border-dashed border-line px-5 py-8 text-center">
            <p className="font-medium">{status === 'upcoming' ? 'Bidding has not started yet' : 'No demand data yet'}</p>
            <p className="text-sm text-mut mt-1">Category-wise bids appear here once NSE publishes them for this IPO.</p>
          </div>
        ) : (
          <>
            <Chart config={config} label={`Shares bid for by category: ${rows.map((r) => `${nameOf(r.category, r.sub_category)} ${num(r.quantity)}`).join(', ')}`} height={Math.max(160, rows.length * 44)} />
            <table className="mt-5 w-full text-sm">
              <caption className="sr-only">Demand by category</caption>
              <thead className="text-mut text-left"><tr><th className="py-2 font-medium">Category</th><th className="py-2 font-medium text-right">Shares bid</th><th className="py-2 font-medium text-right">Bids</th></tr></thead>
              <tbody>
                {rows.map((r) => (
                  <tr key={r.category + r.sub_category} className="border-t border-line">
                    <td className="py-2">{nameOf(r.category, r.sub_category)}</td>
                    <td className="py-2 text-right num">{num(r.quantity)}</td>
                    <td className="py-2 text-right num">{num(r.bid_count)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </>
        )}
      </div>
    </section>
  );
}
