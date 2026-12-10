import { useSyncExternalStore } from 'react'

export type Theme = 'light' | 'dark'

const mq = matchMedia('(prefers-color-scheme: dark)')
const subs = new Set<() => void>()

function saved(): Theme | null {
  try {
    const t = localStorage.getItem('theme')
    return t === 'light' || t === 'dark' ? t : null
  } catch {
    return null
  }
}

let choice = saved()
const current = (): Theme => choice ?? (mq.matches ? 'dark' : 'light')

function apply() {
  document.documentElement.dataset.theme = current()
  // Browser chrome ka rang bhi toggle ke saath chale.
  document.querySelectorAll('meta[name="theme-color"]').forEach((m) => m.setAttribute('content', current() === 'dark' ? '#000000' : '#F6F6F6'))
  subs.forEach((f) => f())
}
mq.addEventListener('change', apply)
apply()

/** Toggle: choice yaad rakho; system jaisa hi ho to choice hata do (phir system follow hota hai). */
export function toggleTheme() {
  const next: Theme = current() === 'dark' ? 'light' : 'dark'
  choice = next === (mq.matches ? 'dark' : 'light') ? null : next
  try {
    if (choice) localStorage.setItem('theme', choice)
    else localStorage.removeItem('theme')
  } catch {
    // private mode: sirf is tab ke liye
  }
  apply()
}

export function useTheme(): Theme {
  return useSyncExternalStore((f) => {
    subs.add(f)
    return () => subs.delete(f)
  }, current)
}
