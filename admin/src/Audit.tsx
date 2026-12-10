import { api, type Audit as Row, type Ipo } from './api'
import { ErrorBox, Page, useLoad, when } from './ui'

export function Audit({ ipos }: { ipos: Ipo[] }) {
  const log = useLoad(() => api<Row[]>('/admin/audit?limit=200'), [])
  const name = (id: string | null) => ipos.find((i) => i.id === id)?.company_name ?? id ?? '—'
  return (
    <Page title="Audit log" actions={<button onClick={log.reload} disabled={log.loading}>Refresh</button>}>
      <p className="sub lead">Every change to a prefix, number series, logo or website, and every admin cancel, refresh and manual job run, newest first. Rows can never be edited or deleted.</p>
      {log.error && <ErrorBox message={log.error} onRetry={log.reload} />}
      <div className="card tablewrap">
        <table>
          <thead><tr><th>When</th><th>Admin</th><th>Action</th><th>IPO</th><th>Before</th><th>After</th></tr></thead>
          <tbody>
            {log.data?.map((r) => (
              <tr key={r.id} className="static">
                <td className="nowrap">{when(r.at)}</td><td>{r.admin_email}</td><td className="mono">{r.action}</td>
                <td>{name(r.ipo_id)}</td><td className="mono">{r.old_value ?? 'default'}</td><td className="mono">{r.new_value ?? 'default'}</td>
              </tr>
            ))}
            {log.data?.length === 0 && <tr className="empty"><td colSpan={6}>No changes yet.</td></tr>}
            {!log.data && log.loading && <tr className="empty"><td colSpan={6}>Loading…</td></tr>}
          </tbody>
        </table>
      </div>
    </Page>
  )
}
