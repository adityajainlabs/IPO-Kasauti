import { useCallback, useEffect, useState, type ReactNode } from 'react'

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

const dt = new Intl.DateTimeFormat('en-IN', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Asia/Kolkata' })
export const when = (iso: string | null | undefined) => (iso ? dt.format(new Date(iso)) : '—')
export const rupees = (n: number | null | undefined) =>
  n == null ? '—' : '₹' + n.toLocaleString('en-IN', { maximumFractionDigits: 2 })
export const num = (n: number | null | undefined) => (n == null ? '—' : n.toLocaleString('en-IN'))

const tone: Record<string, string> = {
  submitted: 'pos', success: 'pos', open: 'pos', S: 'pos',
  failed: 'neg', F: 'neg',
  queued: 'acc', submitting: 'acc', pending: 'acc', P: 'acc', upcoming: 'acc',
  running: 'info',
}

export function Badge({ value, label }: { value: string; label?: string }) {
  return <span className={`badge ${tone[value] ?? ''}`}>{label ?? value}</span>
}

export function ErrorBox({ message, onRetry }: { message: string; onRetry?: () => void }) {
  return (
    <div className="error" role="alert">
      <span>{message}</span>
      {onRetry && <button className="link" onClick={onRetry}>Try again</button>}
    </div>
  )
}

export function Page({ title, actions, children }: { title: string; actions?: ReactNode; children: ReactNode }) {
  return (
    <>
      <header className="pagehead">
        <h1>{title}</h1>
        <div className="row">{actions}</div>
      </header>
      {children}
    </>
  )
}
