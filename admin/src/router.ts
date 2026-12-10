import { useSyncExternalStore } from 'react'

/** Chhota browser-history router: /overview, /applications?ipo=&user=&open=, /ipos, /users, /jobs, /audit, /login. */
export const PAGES = ['overview', 'applications', 'ipos', 'users', 'jobs', 'audit'] as const
export const HOME = '/applications'
const WANT = 'after-login'

// Purane links: #/ipos -> /ipos. Sirf "#/" se shuru hone wala hash; Supabase ka #access_token ya ?code= nahi chhedte.
if (location.hash.startsWith('#/')) history.replaceState(null, '', location.hash.slice(1))

const subs = new Set<() => void>()
const emit = () => subs.forEach((f) => f())
addEventListener('popstate', emit)

export function navigate(to: string, replace = false) {
  if (to === location.pathname + location.search) return
  history[replace ? 'replaceState' : 'pushState'](null, '', to)
  emit()
}

// Apne hi <a href="/..."> par poora page reload nahi; naye tab / modifier keys waise hi chalein.
addEventListener('click', (e) => {
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
  const a = (e.target as Element).closest?.('a')
  const href = a?.getAttribute('href')
  if (!a || !href?.startsWith('/') || href.startsWith('//') || a.target || a.hasAttribute('download')) return
  e.preventDefault()
  navigate(href)
})

const url = () => location.pathname + location.search
const name = () => location.pathname.replace(/^\/+|\/+$/g, '')
/** Abhi ka URL kisi asli page ka hai? */
export const onPage = () => (PAGES as readonly string[]).includes(name())

export function useRoute() {
  const at = useSyncExternalStore((f) => {
    subs.add(f)
    return () => subs.delete(f)
  }, url)
  const [path, query = ''] = at.split('?')
  const name = path.replace(/^\/+|\/+$/g, '')
  const p = new URLSearchParams(query)
  return {
    /** '' = jaana-pehchaana page nahi ('/', '/login', ya galat path). */
    page: (PAGES as readonly string[]).includes(name) ? name : '',
    login: name === 'login',
    ipo: p.get('ipo') ?? '', user: p.get('user') ?? '', open: p.get('open') ?? '',
  }
}

/** Login se pehle jo page chahiye tha, use yaad rakho (Google se laut kar wahin jaana hai). */
export function rememberWanted() {
  try {
    if (onPage()) sessionStorage.setItem(WANT, url())
  } catch {
    // storage band ho to login ke baad HOME
  }
}

export function takeWanted() {
  try {
    const to = sessionStorage.getItem(WANT)
    sessionStorage.removeItem(WANT)
    return to?.startsWith('/') && !to.startsWith('//') ? to : HOME
  } catch {
    return HOME
  }
}
