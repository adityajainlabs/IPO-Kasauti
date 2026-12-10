import { Activity, Building2, FileText, LayoutDashboard, LogOut, ScrollText, Search, Users as UsersIcon, type LucideIcon } from 'lucide-react'
import { auth, type Me } from './api'
import { BRAND, Logo } from './brand'
import { Avatar, num } from './ui'

export const NAV: readonly (readonly [string, string, LucideIcon])[] = [
  ['overview', 'Overview', LayoutDashboard],
  ['applications', 'Applications', FileText],
  ['ipos', 'IPOs & series', Building2],
  ['users', 'Users', UsersIcon],
  ['jobs', 'Jobs', Activity],
  ['audit', 'Audit log', ScrollText],
]

export const isMac = /Mac|iPhone|iPad/.test(navigator.platform)

/** inFlight: queued + submitting + pending applications (jin par nazar rakhni hai). */
export function Sidebar({ page, me, inFlight, onSearch }: { page: string; me: Me; inFlight: number | undefined; onSearch: () => void }) {
  return (
    <aside className="sidebar">
      <div className="brandrow">
        <Logo size={34} />
        <div>
          <b>{BRAND}</b>
          <small>Admin console</small>
        </div>
      </div>
      <button className="kbtn" onClick={onSearch} aria-label="Search and commands" aria-keyshortcuts={isMac ? 'Meta+K' : 'Control+K'}>
        <Search size={15} />
        <span>Search</span>
        <kbd>{isMac ? '⌘K' : 'Ctrl K'}</kbd>
      </button>
      <nav className="nav" aria-label="Pages">
        {NAV.map(([key, label, Icon]) => (
          <a key={key} href={`/${key}`} aria-current={page === key ? 'page' : undefined} title={label}>
            <Icon size={18} />
            <span>{label}</span>
            {key === 'applications' && !!inFlight && (
              <i className="badge-n" style={{ fontStyle: 'normal' }} title={`${num(inFlight)} queued or pending`} aria-label={`${num(inFlight)} queued or pending`}>{num(inFlight)}</i>
            )}
          </a>
        ))}
      </nav>
      <div className="grow" />
      <div className="admincard">
        <Avatar name={me.email_masked} size={30} />
        <div className="who">
          <b title={me.email_masked}>{me.email_masked}</b>
          <small>Admin</small>
        </div>
        <button className="icon ghost" onClick={() => auth.signOut()} aria-label="Log out" title="Log out"><LogOut size={17} /></button>
      </div>
    </aside>
  )
}
