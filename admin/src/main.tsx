import '@fontsource-variable/inter'
import { StrictMode, Suspense, lazy, useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { api, auth, configError, type AppList, type Ipo, type Me } from './api'
import { Applications } from './Applications'
import { Audit } from './Audit'
import { BRAND, Logo } from './brand'
import { CommandPalette } from './CommandPalette'
import { Ipos } from './Ipos'
import { Jobs } from './Jobs'
import { HOME, navigate, onPage, rememberWanted, takeWanted, useRoute } from './router'
import { Sidebar } from './Sidebar'
import './theme'
import { ConfirmHost, ErrorBox, Page, Skeleton, Toaster, useLoad } from './ui'
import { Users } from './Users'
import './styles.css'

// Chart library (recharts) bhaari hai; sirf Overview kholne par aaye.
const Overview = lazy(() => import('./Overview').then((m) => ({ default: m.Overview })))

function Shell({ me }: { me: Me }) {
  const route = useRoute()
  const ipos = useLoad(() => api<Ipo[]>('/admin/ipos?limit=500'), [])
  const list = ipos.data ?? []
  // Sidebar badge: wahi list API, sirf counts ke liye.
  const counts = useLoad(
    () => api<AppList>('/admin/applications?' + new URLSearchParams({ ipo_id: '', user_id: '', status: '', q: '', limit: '1', offset: '0' })),
    [route.page],
  )
  const c = counts.data?.counts
  const [palette, setPalette] = useState(false)
  // '/', '/login' (login ke baad) ya galat path: sahi page par bhejo. Login se pehle wala page yaad ho to wahi.
  useEffect(() => {
    if (!onPage()) navigate(location.pathname === '/' || route.login ? takeWanted() : HOME, true)
  }, [route.page, route.login])
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && !e.altKey && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setPalette((v) => !v)
      }
    }
    addEventListener('keydown', key)
    return () => removeEventListener('keydown', key)
  }, [])

  return (
    <div className="app">
      <Sidebar page={route.page} me={me} inFlight={c && (c.queued ?? 0) + (c.submitting ?? 0) + (c.pending ?? 0)} onSearch={() => setPalette(true)} />
      {route.page === 'overview' && (
        <Suspense fallback={<Page title="Overview"><Skeleton h={120} /></Page>}>
          <Overview ipos={list} />
        </Suspense>
      )}
      {route.page === 'applications' && (
        <Applications ipos={list} ipo={route.ipo} user={route.user} openId={route.open}
          setFilter={(ipo, user, replace) => {
            const q = new URLSearchParams({ ...(ipo && { ipo }), ...(user && { user }) }).toString()
            navigate('/applications' + (q ? '?' + q : ''), replace)
          }} />
      )}
      {route.page === 'ipos' && (
        <Ipos ipos={list} error={ipos.error} loading={ipos.loading} reload={ipos.reload}
          showApps={(id) => navigate(`/applications?ipo=${id}`)} />
      )}
      {route.page === 'users' && <Users showApps={(id) => navigate(`/applications?user=${id}`)} />}
      {route.page === 'jobs' && <Jobs />}
      {route.page === 'audit' && <Audit ipos={list} />}
      {palette && <CommandPalette ipos={list} onClose={() => setPalette(false)} />}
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
  if (signedIn === null) return <Gate loading />
  if (!signedIn) return <Login />
  return <SignedIn />
}

/** Login page (/login). Jo page chahiye tha use yaad rakhta hai, Google se laut kar wahin jaate hain. */
function Login() {
  useEffect(() => {
    rememberWanted()
    navigate('/login', true)
  }, [])
  return (
    <Gate title={`${BRAND} Admin`} body="Sign in with an admin Google account.">
      <button className="primary" onClick={() => auth.signIn()}>Continue with Google</button>
    </Gate>
  )
}

function SignedIn() {
  const me = useLoad(() => api<Me>('/me'), [])
  if (me.error) return <Gate title={`${BRAND} Admin`}><ErrorBox message={me.error} onRetry={me.reload} /></Gate>
  if (!me.data) return <Gate loading />
  if (!me.data.is_admin) {
    return (
      <Gate title="Not an admin" body={`${me.data.email_masked} is not on the admin list. Ask the owner to add it to ADMIN_EMAILS on the server.`}>
        <button onClick={() => auth.signOut()}>Log out</button>
      </Gate>
    )
  }
  return <Shell me={me.data} />
}

function Gate({ title, body, loading, children }: { title?: string; body?: string; loading?: boolean; children?: React.ReactNode }) {
  return (
    <div className="gate">
      <div className="card" aria-busy={loading || undefined}>
        <Logo size={56} />
        {loading ? (
          <>
            <h1><Skeleton w={160} h={22} /></h1>
            <Skeleton w={220} h={12} />
            <span className="sr" role="status">Loading</span>
          </>
        ) : (
          <>
            <h1>{title}</h1>
            {body && <p className="sub">{body}</p>}
            {children}
          </>
        )}
      </div>
    </div>
  )
}

function start() {
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <Root />
      <Toaster />
      <ConfirmHost />
    </StrictMode>,
  )
}

// VITE_MOCK=1 sirf `npm run dev` me: nakli data (src/mock.ts). Production build me ye shaakha hi nahi rehti.
if (import.meta.env.DEV && import.meta.env.VITE_MOCK) void import('./mock').then(start)
else start()
