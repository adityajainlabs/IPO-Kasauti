import { RefreshCw, ScrollText } from 'lucide-react'
import { useState } from 'react'
import { api, type Audit as Row, type Ipo } from './api'
import { EmptyState, ErrorBox, Inspector, Page, Skeleton, useListNav, useLoad, when } from './ui'

export function Audit({ ipos }: { ipos: Ipo[] }) {
  const log = useLoad(() => api<Row[]>('/admin/audit?limit=200'), [])
  const [open, setOpen] = useState<string | null>(null)
  const name = (id: string | null) => ipos.find((i) => i.id === id)?.company_name ?? id ?? '—'
  const nav = useListNav(log.data?.map((r) => String(r.id)) ?? [], open, setOpen)
  const sel = log.data?.find((r) => String(r.id) === open)
  return (
    <Page title="Audit log"
      actions={<button className="icon" onClick={log.reload} disabled={log.loading} aria-label="Refresh" title="Refresh"><RefreshCw size={16} /></button>}
      inspector={sel && (
        <Inspector label="Audit entry" title={<span className="mono">{sel.action}</span>} onClose={() => setOpen(null)}>
          <dl className="kv">
            <div><dt>When</dt><dd>{when(sel.at)}</dd></div>
            <div><dt>Admin</dt><dd>{sel.admin_email}</dd></div>
            <div><dt>Action</dt><dd className="mono">{sel.action}</dd></div>
            <div><dt>IPO</dt><dd>{name(sel.ipo_id)}</dd></div>
          </dl>
          <h3>Before</h3>
          <pre className="value">{sel.old_value ?? 'default'}</pre>
          <h3>After</h3>
          <pre className="value">{sel.new_value ?? 'default'}</pre>
        </Inspector>
      )}>
      <p className="sub lead">Every change to a prefix, number series, logo or website, and every admin cancel, refresh and manual job run, newest first. Rows can never be edited or deleted.</p>
      {log.error && <ErrorBox message={log.error} onRetry={log.reload} />}
      <div className="card sticky" aria-busy={log.loading}>
        <table>
          <thead><tr><th>When</th><th className="c-who">Admin</th><th>Action</th><th>IPO</th><th className="c-ids">Before</th><th className="c-ids">After</th></tr></thead>
          <tbody>
            {log.data?.map((r, n) => (
              <tr key={r.id} {...nav.row(String(r.id), n)}>
                <td className="nowrap">{when(r.at)}</td><td className="c-who">{r.admin_email}</td><td className="mono">{r.action}</td>
                <td>{name(r.ipo_id)}</td><td className="mono c-ids clip">{r.old_value ?? 'default'}</td><td className="mono c-ids clip">{r.new_value ?? 'default'}</td>
              </tr>
            ))}
            {!log.data && log.loading && Array.from({ length: 8 }, (_, i) => (
              <tr key={i} className="static">
                <td><Skeleton w={120} /></td><td className="c-who"><Skeleton w={130} /></td><td><Skeleton w={90} /></td>
                <td><Skeleton w={150} /></td><td className="c-ids"><Skeleton w={70} /></td><td className="c-ids"><Skeleton w={70} /></td>
              </tr>
            ))}
            {log.data?.length === 0 && (
              <tr className="static"><td colSpan={6}><EmptyState icon={<ScrollText size={24} />} title="No changes yet" body="Admin actions are recorded here." /></td></tr>
            )}
          </tbody>
        </table>
      </div>
    </Page>
  )
}
