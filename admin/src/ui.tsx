import { Check, CircleAlert, CircleCheck, Copy, Moon, Search, Sun, X } from 'lucide-react'
import { useCallback, useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { toggleTheme, useTheme } from './theme'

/** Ek API call ka haal: data, loading, error, aur dobara chalane ka reload. */
export function useLoad<T>(fn: () => Promise<T>, deps: unknown[]) {
  const [state, set] = useState<{ data?: T; error?: string; loading: boolean }>({ loading: true })
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const run = useCallback(fn, deps)
  const reload = useCallback(() => {
    let live = true
    set((s) => ({ ...s, loading: true, error: undefined }))
    run().then(
      (data) => live && set({ data, loading: false }),
      (e: Error) => live && set((s) => ({ ...s, error: e.message, loading: false })),
    )
    return () => {
      live = false
    }
  }, [run])
  useEffect(() => reload(), [reload])
  return { ...state, reload }
}

const IST = 'Asia/Kolkata'
const dt = new Intl.DateTimeFormat('en-IN', { dateStyle: 'medium', timeStyle: 'short', timeZone: IST })
const dOnly = new Intl.DateTimeFormat('en-IN', { day: 'numeric', month: 'short', year: 'numeric', timeZone: IST })
const tOnly = new Intl.DateTimeFormat('en-IN', { timeStyle: 'short', timeZone: IST })
export const when = (iso: string | null | undefined) => (iso ? dt.format(new Date(iso)) : '—')
const dShort = new Intl.DateTimeFormat('en-IN', { day: 'numeric', month: 'short', timeZone: IST })
/** Isi saal ki tareekh me saal nahi dikhate. */
export const day = (iso: string | null | undefined) => {
  if (!iso) return '—'
  const d = new Date(iso)
  return (d.getFullYear() === new Date().getFullYear() ? dShort : dOnly).format(d)
}
export const clock = (iso: string | null | undefined) => (iso ? tOnly.format(new Date(iso)) : '')
export const rupees = (n: number | null | undefined) =>
  n == null ? '—' : '₹' + n.toLocaleString('en-IN', { maximumFractionDigits: 2 })
export const num = (n: number | null | undefined) => (n == null ? '—' : n.toLocaleString('en-IN'))

const reducedMotion = () => matchMedia('(prefers-reduced-motion: reduce)').matches

/** Koi overlay (popover, sheet, palette) khula ho to page ke shortcuts chup rahein. */
export const layerOpen = () => !!document.querySelector('[data-layer]')

/** List ka keyboard: ↑/↓ row badlo, Enter inspector kholo, Esc band karo. ids = dikh rahi rows, usi kram me. */
export function useListNav(ids: string[], open: string | null, setOpen: (id: string | null) => void) {
  const [cursor, setCursor] = useState(-1)
  const key = ids.join()
  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      if (layerOpen() || e.metaKey || e.ctrlKey || e.altKey) return
      const t = e.target as HTMLElement
      if (e.key === 'Escape' && open) return setOpen(null)
      if (t.closest('input, select, textarea, [role="radiogroup"]')) return
      if ((e.key === 'ArrowDown' || e.key === 'ArrowUp') && ids.length) {
        e.preventDefault()
        const next = Math.max(0, Math.min(ids.length - 1, cursor + (e.key === 'ArrowDown' ? 1 : -1)))
        setCursor(next)
        if (open) setOpen(ids[next])
        document.getElementById('row-' + ids[next])?.scrollIntoView({ block: 'nearest' })
      } else if (e.key === 'Enter' && ids[cursor] && !t.closest('button, a, summary')) {
        setOpen(ids[cursor])
      }
    }
    addEventListener('keydown', on)
    return () => removeEventListener('keydown', on)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, cursor, open, setOpen])
  /** Ek row ke props: id, focus, select. */
  const row = (id: string, n: number) => ({
    id: 'row-' + id, tabIndex: 0, 'aria-selected': open === id, className: n === cursor ? 'cursor' : undefined,
    onClick: () => { setCursor(n); setOpen(id) }, onFocus: () => setCursor(n),
  })
  return { cursor, setCursor, row }
}

// ---------- Status pill ----------
const tone: Record<string, string> = {
  submitted: 'green', success: 'green', open: 'green', S: 'green',
  pending: 'amber', submitting: 'amber', P: 'amber', upcoming: 'amber',
  failed: 'red', F: 'red',
  queued: 'blue', running: 'blue',
  dry: 'plain',
}

export function Pill({ value, label }: { value: string; label?: string }) {
  return <span className={`pill ${tone[value] ?? ''}`}>{label ?? value}</span>
}
/** Purana naam; purane pages yahi use karte hain. */
export const Badge = Pill

export function ErrorBox({ message, onRetry }: { message: string; onRetry?: () => void }) {
  return (
    <div className="error" role="alert">
      <span>{message}</span>
      {onRetry && <button className="link" onClick={onRetry}>Try again</button>}
    </div>
  )
}

// ---------- Page: bada title jo scroll par toolbar me chala jata hai ----------
export function Page({ title, actions, inspector, children }: { title: string; actions?: ReactNode; inspector?: ReactNode; children: ReactNode }) {
  const scroller = useRef<HTMLDivElement>(null)
  const h1 = useRef<HTMLHeadingElement>(null)
  const [stuck, setStuck] = useState(false)
  const theme = useTheme()
  useEffect(() => {
    const io = new IntersectionObserver(([e]) => setStuck(!e.isIntersecting), { root: scroller.current, rootMargin: '-44px 0px 0px 0px' })
    io.observe(h1.current!)
    return () => io.disconnect()
  }, [])
  return (
    <div className="main">
      <div className="content" ref={scroller}>
        <header className={`toolbar${stuck ? ' stuck' : ''}`}>
          <div className="toolbar-title" aria-hidden="true">{title}</div>
          <div className="toolbar-actions">
            {actions}
            <button className="icon ghost" onClick={toggleTheme} aria-label={theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'} title="Light / dark">
              {theme === 'dark' ? <Sun size={17} /> : <Moon size={17} />}
            </button>
          </div>
        </header>
        <div className="page">
          <h1 className="large-title" ref={h1}>{title}</h1>
          {children}
        </div>
      </div>
      {inspector}
    </div>
  )
}

// ---------- Segmented control ----------
export function Segmented<T extends string>({ options, value, onChange, label }: {
  options: { value: T; label: string; count?: string }[]
  value: T
  onChange: (v: T) => void
  label: string
}) {
  const box = useRef<HTMLDivElement>(null)
  const [thumb, setThumb] = useState<{ x: number; w: number } | null>(null)
  useLayoutEffect(() => {
    const el = box.current!
    const place = () => {
      const on = el.querySelector<HTMLElement>('[aria-checked="true"]')
      if (on) setThumb({ x: on.offsetLeft, w: on.offsetWidth })
    }
    place()
    const ro = new ResizeObserver(place)
    ro.observe(el)
    el.querySelectorAll('button').forEach((b) => ro.observe(b))
    return () => ro.disconnect()
  }, [value, options.length])
  const move = (by: number) => {
    const i = options.findIndex((o) => o.value === value)
    const next = options[(i + by + options.length) % options.length]
    onChange(next.value)
    requestAnimationFrame(() => box.current?.querySelector<HTMLElement>('[aria-checked="true"]')?.focus())
  }
  return (
    <div className="seg" role="radiogroup" aria-label={label} ref={box}
      onKeyDown={(e) => {
        if (e.key === 'ArrowRight') move(1)
        if (e.key === 'ArrowLeft') move(-1)
      }}>
      {thumb && <span className="thumb" style={{ width: thumb.w, transform: `translateX(${thumb.x}px)` }} />}
      {options.map((o) => (
        <button key={o.value} role="radio" aria-checked={o.value === value} tabIndex={o.value === value ? 0 : -1} onClick={() => onChange(o.value)}>
          {o.label}
          {o.count != null && <span className="n">{o.count}</span>}
        </button>
      ))}
    </div>
  )
}

export function Switch({ checked, onChange, label, disabled }: { checked: boolean; onChange: (v: boolean) => void; label: string; disabled?: boolean }) {
  return <button className="switch" role="switch" aria-checked={checked} aria-label={label} disabled={disabled} onClick={() => onChange(!checked)} />
}

export function SearchField({ value, onChange, onSubmit, onClear, placeholder, label }: {
  value: string
  onChange: (v: string) => void
  onSubmit: () => void
  onClear: () => void
  placeholder: string
  label: string
}) {
  return (
    <form className="search" role="search" onSubmit={(e) => { e.preventDefault(); onSubmit() }}>
      <Search size={16} />
      <input type="search" value={value} onChange={(e) => onChange(e.target.value)} placeholder={placeholder} aria-label={label} enterKeyHint="search" />
      {value && (
        <button type="button" className="icon sm ghost clear" aria-label="Clear search" onClick={onClear}><X size={14} /></button>
      )}
    </form>
  )
}

// ---------- Popover ----------
export function Popover({ trigger, label, className, align, children }: {
  trigger: ReactNode
  label: string
  className?: string
  align?: 'right'
  children: (close: () => void) => ReactNode
}) {
  const [open, setOpen] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const btn = useRef<HTMLButtonElement>(null)
  const close = useCallback(() => {
    setOpen(false)
    btn.current?.focus()
  }, [])
  useEffect(() => {
    if (!open) return
    const out = (e: MouseEvent) => !root.current?.contains(e.target as Node) && setOpen(false)
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && close()
    addEventListener('mousedown', out)
    addEventListener('keydown', esc)
    return () => {
      removeEventListener('mousedown', out)
      removeEventListener('keydown', esc)
    }
  }, [open, close])
  return (
    <div className="pop" ref={root}>
      <button ref={btn} className={className} aria-haspopup="dialog" aria-expanded={open} aria-label={label} onClick={() => setOpen(!open)}>{trigger}</button>
      {open && <div className={`pop-panel${align ? ' right' : ''}`} role="dialog" aria-label={label} data-layer>{children(close)}</div>}
    </div>
  )
}

export function Skeleton({ w = '100%', h = 12 }: { w?: number | string; h?: number }) {
  return <span className="skel" style={{ width: w, height: h }} aria-hidden="true" />
}

export function EmptyState({ icon, title, body, action }: { icon: ReactNode; title: string; body?: string; action?: ReactNode }) {
  return (
    <div className="emptystate">
      <div className="ico">{icon}</div>
      <b>{title}</b>
      {body && <span>{body}</span>}
      {action}
    </div>
  )
}

// ---------- Avatar ----------
const initials = (s: string) => s.replace(/[^\p{L}\p{N} ]/gu, ' ').trim().split(/\s+/).slice(0, 2).map((w) => w[0]).join('').toUpperCase() || '?'

export function Avatar({ name, src, size = 32, square }: { name: string; src?: string | null; size?: number; square?: boolean }) {
  const [broken, setBroken] = useState(false)
  useEffect(() => setBroken(false), [src])
  return (
    <span className={`avatar${square ? ' sq' : ''}`} style={{ width: size, height: size, fontSize: size * 0.38 }} aria-hidden="true">
      {src && !broken ? <img src={src} alt="" loading="lazy" onError={() => setBroken(true)} /> : initials(name)}
    </span>
  )
}

// ---------- KPI card (ginti upar chadhti hai) ----------
function useCountUp(target: number) {
  const [shown, setShown] = useState(target)
  const from = useRef(target)
  useEffect(() => {
    const start = from.current
    if (start === target || reducedMotion()) {
      from.current = target
      setShown(target)
      return
    }
    const t0 = performance.now()
    let raf = 0
    const tick = (t: number) => {
      const p = Math.min(1, (t - t0) / 450)
      const v = Math.round(start + (target - start) * (1 - Math.pow(1 - p, 3)))
      from.current = v
      setShown(v)
      if (p < 1) raf = requestAnimationFrame(tick)
    }
    raf = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(raf)
  }, [target])
  return shown
}

export function KpiCard({ label, value, hint, color, format = num }: { label: string; value: number | undefined; hint?: string; color?: string; format?: (n: number) => string }) {
  const shown = useCountUp(value ?? 0)
  return (
    <div className="card kpi">
      <div className="k">{color && <i style={{ background: color }} />}{label}</div>
      <div className="v">{value == null ? <Skeleton w={64} h={24} /> : format(shown)}</div>
      {hint && <div className="h">{hint}</div>}
    </div>
  )
}

// ---------- Toasts ----------
type Toast = { id: number; message: string; kind: 'ok' | 'error' }
let toasts: Toast[] = []
let seq = 0
const toastSubs = new Set<() => void>()
const emit = () => toastSubs.forEach((f) => f())

export function toast(message: string, kind: Toast['kind'] = 'ok') {
  const id = ++seq
  toasts = [...toasts.slice(-2), { id, message, kind }]
  emit()
  setTimeout(() => {
    toasts = toasts.filter((t) => t.id !== id)
    emit()
  }, kind === 'error' ? 6000 : 2600)
}

export function Toaster() {
  const list = useSyncExternalStore((f) => {
    toastSubs.add(f)
    return () => toastSubs.delete(f)
  }, () => toasts)
  return (
    <div className="toasts" role="status" aria-live="polite">
      {list.map((t) => (
        <div key={t.id} className={`toast ${t.kind}`}>
          {t.kind === 'ok' ? <CircleCheck size={17} /> : <CircleAlert size={17} />}
          {t.message}
        </div>
      ))}
    </div>
  )
}

// ---------- Confirm sheet (window.confirm ki jagah) ----------
type Ask = { title: string; body: string; note?: string; confirm: string; cancel?: string; danger?: boolean; done: (ok: boolean) => void }
let ask: Ask | null = null
const askSubs = new Set<() => void>()

export function confirmSheet(o: Omit<Ask, 'done'>) {
  return new Promise<boolean>((resolve) => {
    ask = { ...o, done: resolve }
    askSubs.forEach((f) => f())
  })
}

export function ConfirmHost() {
  const a = useSyncExternalStore((f) => {
    askSubs.add(f)
    return () => askSubs.delete(f)
  }, () => ask)
  const box = useRef<HTMLDivElement>(null)
  const back = useRef<Element | null>(null)
  useEffect(() => {
    if (!a) return
    back.current = document.activeElement
    box.current?.querySelector<HTMLElement>('button')?.focus()
    return () => (back.current as HTMLElement | null)?.focus?.()
  }, [a])
  if (!a) return null
  const finish = (ok: boolean) => {
    ask = null
    askSubs.forEach((f) => f())
    a.done(ok)
  }
  return createPortal(
    <div className="backdrop" data-layer onMouseDown={(e) => e.target === e.currentTarget && finish(false)}>
      <div className="sheet" role="alertdialog" aria-modal="true" aria-labelledby="ask-t" aria-describedby="ask-b" ref={box}
        onKeyDown={(e) => {
          if (e.key === 'Escape') finish(false)
          if (e.key === 'Tab') {
            // Focus do buttons ke beech hi ghoome.
            const b = [...box.current!.querySelectorAll<HTMLElement>('button')]
            e.preventDefault()
            b[(b.indexOf(document.activeElement as HTMLElement) + (e.shiftKey ? b.length - 1 : 1)) % b.length].focus()
          }
        }}>
        <h2 id="ask-t">{a.title}</h2>
        <p id="ask-b">{a.body}</p>
        {a.note && <p className="sub" style={{ marginTop: 8 }}>{a.note}</p>}
        <div className="row">
          <button onClick={() => finish(false)}>{a.cancel ?? 'Keep it'}</button>
          <button className={a.danger ? 'confirm-danger' : 'primary'} onClick={() => finish(true)}>{a.confirm}</button>
        </div>
      </div>
    </div>,
    document.body,
  )
}

// ---------- Copy ----------
export function CopyButton({ text, label }: { text: string; label: string }) {
  const [done, setDone] = useState(false)
  return (
    <button className="icon sm ghost copy" aria-label={label} title={label}
      onClick={async (e) => {
        e.stopPropagation()
        try {
          await navigator.clipboard.writeText(text)
          setDone(true)
          toast('Copied ' + text)
          setTimeout(() => setDone(false), 1200)
        } catch {
          toast('Could not copy. Select the text and copy it yourself.', 'error')
        }
      }}
      onKeyDown={(e) => e.stopPropagation()}>
      {done ? <Check size={14} /> : <Copy size={14} />}
    </button>
  )
}

// ---------- Inspector: right column, chhoti screen par drawer ----------
export function Inspector({ label, title, onClose, children }: { label: string; title: ReactNode; onClose: () => void; children: ReactNode }) {
  return (
    <>
      <div className="scrim" onClick={onClose} />
      <aside className="inspector" aria-label={label}>
        <div className="insp-head">
          <div className="ttl grow">{title}</div>
          <button className="icon ghost" onClick={onClose} aria-label="Close details" title="Close (Esc)"><X size={18} /></button>
        </div>
        <div className="insp-body">{children}</div>
      </aside>
    </>
  )
}
