import { StrictMode, useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { api, auth, configError, type Ipo, type Me } from './api'
import { Applications } from './Applications'
import { Audit } from './Audit'
import { Ipos } from './Ipos'
import { Jobs } from './Jobs'
import { ErrorBox, useLoad } from './ui'
import { Users } from './Users'
import './styles.css'

const NAV = [['applications', 'Applications'], ['users', 'Users'], ['ipos', 'IPOs & series'], ['jobs', 'Jobs'], ['audit', 'Audit log']] as const

/** #/applications?ipo=<id>&user=<id> jaisa chhota hash router. */
function useRoute() {
  const read = () => {
    const [path, query = ''] = location.hash.replace(/^#\/?/, '').split('?')
    const p = new URLSearchParams(query)
    return { page: NAV.some((n) => n[0] === path) ? path : 'applications', ipo: p.get('ipo') ?? '', user: p.get('user') ?? '' }
  }
  const [route, set] = useState(read)
  useEffect(() => {
    const on = () => set(read())
    addEventListener('hashchange', on)
    return () => removeEventListener('hashchange', on)
  }, [])
  return route
}

function Shell({ me }: { me: Me }) {
  const route = useRoute()
  const ipos = useLoad(() => api<Ipo[]>('/admin/ipos?limit=500'), [])
  const list = ipos.data ?? []
  return (
    <div className="shell">
      <nav className="side">
        <div className="brand">IPOLagao <span>Admin</span></div>
        {NAV.map(([key, label]) => (
          <a key={key} href={`#/${key}`} className={route.page === key ? 'on' : ''} aria-current={route.page === key ? 'page' : undefined}>
            {label}
          </a>
        ))}
        <div className="grow" />
        <div className="sub small">{me.email_masked}</div>
        <button onClick={() => auth.signOut()}>Log out</button>
      </nav>
      <main>
        {route.page === 'applications' && (
          <Applications ipos={list} ipo={route.ipo} user={route.user}
            setFilter={(ipo, user) => (location.hash = '#/applications?' + new URLSearchParams({ ...(ipo && { ipo }), ...(user && { user }) }))} />
        )}
        {route.page === 'ipos' && (
          <Ipos ipos={list} error={ipos.error} loading={ipos.loading} reload={ipos.reload}
            showApps={(id) => (location.hash = `#/applications?ipo=${id}`)} />
        )}
        {route.page === 'users' && <Users showApps={(id) => (location.hash = `#/applications?user=${id}`)} />}
        {route.page === 'jobs' && <Jobs />}
        {route.page === 'audit' && <Audit ipos={list} />}
      </main>
    </div>
  )
}

function Root() {
  const [signedIn, setSignedIn] = useState<boolean | null>(null)
  useEffect(() => {
    void auth.signedIn().then(setSignedIn)
    return auth.onChange(setSignedIn)
  }, [])

  if (configError) return <Gate title="Not configured" body={`Set ${configError} in .env.local and rebuild.`} />
  if (signedIn === null) return <Gate title="IPOLagao Admin" body="Loading…" />
  if (!signedIn) {
    return (
      <Gate title="IPOLagao Admin" body="Sign in with an admin Google account.">
        <button className="primary" onClick={() => auth.signIn()}>Continue with Google</button>
      </Gate>
    )
  }
  return <SignedIn />
}

function SignedIn() {
  const me = useLoad(() => api<Me>('/me'), [])
  if (me.error) return <Gate title="IPOLagao Admin"><ErrorBox message={me.error} onRetry={me.reload} /></Gate>
  if (!me.data) return <Gate title="IPOLagao Admin" body="Loading…" />
  if (!me.data.is_admin) {
    return (
      <Gate title="Not an admin" body={`${me.data.email_masked} is not on the admin list. Ask the owner to add it to ADMIN_EMAILS on the server.`}>
        <button onClick={() => auth.signOut()}>Log out</button>
      </Gate>
    )
  }
  return <Shell me={me.data} />
}

function Gate({ title, body, children }: { title: string; body?: string; children?: React.ReactNode }) {
  return (
    <div className="gate">
      <div className="card">
        <h1>{title}</h1>
        {body && <p className="sub">{body}</p>}
        {children}
      </div>
    </div>
  )
}

createRoot(document.getElementById('root')!).render(<StrictMode><Root /></StrictMode>)
