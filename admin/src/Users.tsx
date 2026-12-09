import { useEffect, useState } from 'react'
import { api, type UserList } from './api'
import { ErrorBox, Page, num, useLoad, when } from './ui'

const PAGE = 50

export function Users({ showApps }: { showApps: (userId: string) => void }) {
  const [typed, setTyped] = useState('')
  const [q, setQ] = useState('')
  const [page, setPage] = useState(0)
  useEffect(() => setPage(0), [q])
  const list = useLoad(
    () => api<UserList>('/admin/users?' + new URLSearchParams({ q, limit: String(PAGE), offset: String(page * PAGE) })),
    [q, page],
  )
  const d = list.data
  return (
    <Page title="Users" actions={<button onClick={list.reload} disabled={list.loading}>{list.loading ? 'Loading…' : 'Refresh'}</button>}>
      <p className="sub lead">Everyone who has signed in, most recent applicants first. Click a user to see their applications.</p>
      <div className="filters">
        <form onSubmit={(e) => { e.preventDefault(); setQ(typed.trim()) }} className="row">
          <input
            value={typed}
            onChange={(e) => setTyped(e.target.value.replace(/[^A-Za-z0-9@.+ -]/g, '').slice(0, 64))}
            placeholder="Name or email"
            aria-label="Search users"
          />
          <button type="submit">Search</button>
          {q && <button type="button" className="link" onClick={() => { setTyped(''); setQ('') }}>Clear</button>}
        </form>
      </div>
      {list.error && <ErrorBox message={list.error} onRetry={list.reload} />}
      <div className="card tablewrap">
        <table>
          <thead>
            <tr>
              <th>Name</th><th>Email</th><th className="r">Applications</th><th className="r">Submitted</th>
              <th>Last applied</th><th>Last sign-in</th><th>Joined</th>
            </tr>
          </thead>
          <tbody>
            {d?.items.map((u) => (
              <tr key={u.id} onClick={() => showApps(u.id)} tabIndex={0} onKeyDown={(e) => e.key === 'Enter' && showApps(u.id)}>
                <td>{u.name ?? '—'}</td>
                <td>{u.email ?? '—'}</td>
                <td className="r">{num(u.applications)}</td>
                <td className="r">{num(u.submitted)}</td>
                <td className="nowrap">{when(u.last_applied_at)}</td>
                <td className="nowrap">{when(u.last_sign_in_at)}</td>
                <td className="nowrap">{when(u.created_at)}</td>
              </tr>
            ))}
            {d && d.items.length === 0 && <tr className="empty"><td colSpan={7}>No users match.</td></tr>}
            {!d && list.loading && <tr className="empty"><td colSpan={7}>Loading…</td></tr>}
          </tbody>
        </table>
      </div>
      {d && d.total > PAGE && (
        <div className="pager">
          <span>{num(page * PAGE + 1)}–{num(Math.min(d.total, (page + 1) * PAGE))} of {num(d.total)}</span>
          <button disabled={page === 0} onClick={() => setPage(page - 1)}>Previous</button>
          <button disabled={(page + 1) * PAGE >= d.total} onClick={() => setPage(page + 1)}>Next</button>
        </div>
      )}
    </Page>
  )
}
