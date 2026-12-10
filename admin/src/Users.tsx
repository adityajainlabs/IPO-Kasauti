import { ArrowRight, RefreshCw, Users as UsersIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { api, type AppList, type User, type UserList } from './api'
import { Avatar, CopyButton, EmptyState, ErrorBox, Inspector, Page, Pill, SearchField, Skeleton, day, num, rupees, useListNav, useLoad, when } from './ui'

const PAGE = 50
const label = (u: User) => u.name ?? u.email ?? u.id.slice(0, 8)

export function Users({ showApps }: { showApps: (userId: string) => void }) {
  const [typed, setTyped] = useState('')
  const [q, setQ] = useState('')
  const [page, setPage] = useState(0)
  const [open, setOpen] = useState<string | null>(null)
  useEffect(() => setPage(0), [q])
  const list = useLoad(
    () => api<UserList>('/admin/users?' + new URLSearchParams({ q, limit: String(PAGE), offset: String(page * PAGE) })),
    [q, page],
  )
  const d = list.data
  const nav = useListNav(d?.items.map((u) => u.id) ?? [], open, setOpen)
  const { setCursor } = nav
  useEffect(() => setCursor(-1), [q, page, setCursor])
  const sel = d?.items.find((u) => u.id === open)

  return (
    <Page title="Users"
      actions={<button className="icon" onClick={list.reload} disabled={list.loading} aria-label="Refresh list" title="Refresh list"><RefreshCw size={16} /></button>}
      inspector={sel && (
        <Inspector label="User detail" title={label(sel)} onClose={() => setOpen(null)}>
          <UserDetail key={sel.id} u={sel} showApps={showApps} />
        </Inspector>
      )}>
      <p className="sub lead">Everyone who has signed in, most recent applicants first. Select a user to see their details and applications.</p>
      <div className="controls">
        <SearchField label="Search users" placeholder="Name or email" value={typed}
          onChange={(v) => setTyped(v.replace(/[^A-Za-z0-9@.+ -]/g, '').slice(0, 64))}
          onSubmit={() => setQ(typed.trim())} onClear={() => { setTyped(''); setQ('') }} />
      </div>
      {list.error && <ErrorBox message={list.error} onRetry={list.reload} />}
      <div className="card sticky" aria-busy={list.loading}>
        <table>
          <thead>
            <tr>
              <th>User</th><th className="r">Applications</th><th className="r">Submitted</th>
              <th className="c-when">Last applied</th><th className="c-ids">Last sign-in</th><th className="c-dp">Joined</th>
            </tr>
          </thead>
          <tbody>
            {d?.items.map((u, n) => (
              <tr key={u.id} {...nav.row(u.id, n)}>
                <td className="c-app">
                  <div className="cell">
                    <Avatar name={label(u)} size={32} />
                    <div className="t"><div className="strong">{u.name ?? '—'}</div><div className="sub">{u.email ?? '—'}</div></div>
                  </div>
                </td>
                <td className="r">{num(u.applications)}</td>
                <td className="r">{num(u.submitted)}</td>
                <td className="c-when nowrap">{when(u.last_applied_at)}</td>
                <td className="c-ids nowrap">{when(u.last_sign_in_at)}</td>
                <td className="c-dp nowrap">{day(u.created_at)}</td>
              </tr>
            ))}
            {!d && list.loading && Array.from({ length: 8 }, (_, i) => (
              <tr key={i} className="static">
                <td><div className="cell"><Skeleton w={32} h={32} /><div className="t"><Skeleton w={140} /><br /><Skeleton w={110} h={10} /></div></div></td>
                <td className="r"><Skeleton w={24} /></td><td className="r"><Skeleton w={24} /></td>
                <td className="c-when"><Skeleton w={110} /></td><td className="c-ids"><Skeleton w={110} /></td><td className="c-dp"><Skeleton w={70} /></td>
              </tr>
            ))}
            {d && d.items.length === 0 && (
              <tr className="static"><td colSpan={6}>
                <EmptyState icon={<UsersIcon size={24} />} title={q ? 'No users match' : 'No users yet'} body={q ? 'Try another name or email.' : 'They show up here after they sign in.'}
                  action={q ? <button onClick={() => { setTyped(''); setQ('') }}>Clear search</button> : undefined} />
              </td></tr>
            )}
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

function UserDetail({ u, showApps }: { u: User; showApps: (userId: string) => void }) {
  // Wahi applications list API, is user ke sabse naye 5.
  const apps = useLoad(() => api<AppList>('/admin/applications?' + new URLSearchParams({ ipo_id: '', user_id: u.id, status: '', q: '', limit: '5', offset: '0' })), [u.id])
  return (
    <>
      <div className="insp-hero">
        <Avatar name={label(u)} size={48} />
        <div className="grow" style={{ minWidth: 0 }}>
          <div className="strong">{u.name ?? '—'}</div>
          <div className="sub">{u.email ?? '—'}</div>
        </div>
      </div>
      <div className="insp-actions">
        <button className="primary" onClick={() => showApps(u.id)}>View applications<ArrowRight size={15} /></button>
      </div>
      <h3>Activity</h3>
      <dl className="kv">
        <div><dt>Applications</dt><dd>{num(u.applications)}</dd></div>
        <div><dt>Submitted</dt><dd>{num(u.submitted)}</dd></div>
        <div><dt>Last applied</dt><dd>{when(u.last_applied_at)}</dd></div>
        <div><dt>Last sign-in</dt><dd>{when(u.last_sign_in_at)}</dd></div>
        <div><dt>Joined</dt><dd>{when(u.created_at)}</dd></div>
        <div><dt>User ID</dt><dd><span className="appno mono small">{u.id}<CopyButton text={u.id} label="Copy user ID" /></span></dd></div>
      </dl>
      <h3>Latest applications</h3>
      {apps.error && <ErrorBox message={apps.error} onRetry={apps.reload} />}
      {!apps.data && apps.loading && <p><Skeleton h={14} /></p>}
      {apps.data?.items.length === 0 && <p className="sub">No applications yet.</p>}
      <ul className="activity tight">
        {apps.data?.items.map((a) => (
          <li key={a.id}>
            <a href={`/applications?open=${a.id}`}>
              <span className="t">
                <span className="strong">{a.company_name}</span>
                <span className="sub"><span className="mono">{a.application_number}</span> · {rupees(a.amount)}</span>
              </span>
              <Pill value={a.status} />
            </a>
          </li>
        ))}
      </ul>
    </>
  )
}
