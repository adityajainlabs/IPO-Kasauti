import { Building2, FileText, Search, SunMoon, type LucideIcon } from 'lucide-react'
import { Fragment, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { api, type App, type AppList, type Ipo } from './api'
import { navigate } from './router'
import { NAV } from './Sidebar'
import { toggleTheme } from './theme'
import { Pill } from './ui'

type Item = { key: string; group: string; icon: LucideIcon; text: ReactNode; hint?: ReactNode; run: () => void }

/** Spotlight jaisa: pages, IPO symbol, application number. */
export function CommandPalette({ ipos, onClose }: { ipos: Ipo[]; onClose: () => void }) {
  const [typed, setTyped] = useState('')
  const [apps, setApps] = useState<App[]>([])
  const [at, setAt] = useState(0)
  const list = useRef<HTMLUListElement>(null)
  const q = typed.trim().toLowerCase()
  // Wahi niyam jo Applications ki search me hai.
  const term = typed.replace(/[^A-Za-z0-9&_-]/g, '').slice(0, 16)

  useEffect(() => {
    const back = document.activeElement as HTMLElement | null
    return () => back?.focus?.()
  }, [])

  useEffect(() => {
    setApps([])
    if (term.length < 3) return
    let live = true
    const t = setTimeout(() => {
      api<AppList>('/admin/applications?' + new URLSearchParams({ ipo_id: '', user_id: '', status: '', q: term, limit: '6', offset: '0' })).then(
        (r) => live && setApps(r.items),
        () => undefined,
      )
    }, 250)
    return () => {
      live = false
      clearTimeout(t)
    }
  }, [term])

  const items = useMemo<Item[]>(() => {
    const go = (to: string) => () => navigate(to)
    const out: Item[] = NAV.filter(([, label]) => label.toLowerCase().includes(q)).map(([key, label, icon]) => ({ key: 'p' + key, group: 'Pages', icon, text: label, run: go(`/${key}`) }))
    if (q) {
      for (const i of ipos.filter((i) => (i.symbol ?? '').toLowerCase().includes(q) || i.company_name.toLowerCase().includes(q)).slice(0, 6)) {
        out.push({ key: 'i' + i.id, group: 'IPOs', icon: Building2, text: i.company_name, hint: i.symbol, run: go(`/applications?ipo=${i.id}`) })
      }
      for (const a of apps) {
        out.push({
          key: 'a' + a.id, group: 'Applications', icon: FileText,
          text: <><span className="mono">{a.application_number}</span> · {a.symbol}</>,
          hint: <Pill value={a.status} />, run: go(`/applications?open=${a.id}`),
        })
      }
    }
    if ('theme light dark'.includes(q)) out.push({ key: 'theme', group: 'Actions', icon: SunMoon, text: 'Switch light / dark theme', run: toggleTheme })
    return out
  }, [q, ipos, apps])

  useEffect(() => setAt(0), [q])
  useEffect(() => {
    // Naye Chromium me scrollIntoView Promise deta hai; effect se use wapas mat karo.
    list.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' })
  }, [at])

  const pick = (i: Item | undefined) => {
    if (!i) return
    onClose()
    i.run()
  }

  let group = ''
  return createPortal(
    <div className="backdrop top" data-layer onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="palette" role="dialog" aria-modal="true" aria-label="Search and commands"
        onKeyDown={(e) => {
          if (e.key === 'Escape') onClose()
          else if (e.key === 'ArrowDown') { e.preventDefault(); setAt((n) => Math.min(items.length - 1, n + 1)) }
          else if (e.key === 'ArrowUp') { e.preventDefault(); setAt((n) => Math.max(0, n - 1)) }
          else if (e.key === 'Enter') { e.preventDefault(); pick(items[at]) }
          else if (e.key === 'Tab') e.preventDefault()
        }}>
        <div className="q">
          <Search size={19} />
          <input autoFocus value={typed} onChange={(e) => setTyped(e.target.value.slice(0, 40))} placeholder="Search pages, symbol or application number"
            role="combobox" aria-expanded="true" aria-controls="palette-list" aria-activedescendant={items[at] ? 'pal-' + items[at].key : undefined} aria-label="Search" />
        </div>
        <ul id="palette-list" role="listbox" ref={list} aria-label="Results">
          {items.map((i, n) => {
            const head = i.group !== group && (group = i.group)
            return (
              <Fragment key={i.key}>
                {head && <li className="grp" role="presentation">{head}</li>}
                <li id={'pal-' + i.key} role="option" aria-selected={n === at} onMouseMove={() => setAt(n)} onClick={() => pick(i)}>
                  <i.icon size={17} />
                  <span>{i.text}</span>
                  {i.hint && <span className="sub">{i.hint}</span>}
                </li>
              </Fragment>
            )
          })}
          {items.length === 0 && <li className="none" role="presentation">Nothing matches “{typed.trim()}”.</li>}
        </ul>
      </div>
    </div>,
    document.body,
  )
}
