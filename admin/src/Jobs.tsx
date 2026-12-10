import { History as HistoryIcon, Play, RefreshCw } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { api, type JobCard, type JobRun, type JobRunList, type JobsOverview } from './api'
import { Badge, EmptyState, ErrorBox, Inspector, Page, Skeleton, confirmSheet, num, useListNav, when } from './ui'

const TITLE: Record<string, string> = { sync: 'Sync', holidays: 'Holidays', allotment: 'Allotment' }
const ABOUT: Record<string, string> = {
  sync: 'IPO list and dates from NSE.',
  holidays: 'NSE holidays, then estimated allotment and listing dates.',
  allotment: 'Allotment results for submitted applications.',
}
const CONFIRM: Record<string, string> = {
  sync: 'This fetches the IPO list from NSE now and updates the database.',
  holidays: 'This fetches the NSE holiday list again and recalculates estimated dates.',
  allotment: 'This asks NSE for allotment results now. NSE allows this call once in 15 minutes, so a run shortly after another one is skipped.',
}
const JOBS = ['sync', 'holidays', 'allotment']
const STATUSES = ['running', 'success', 'failed', 'skipped']

/** "4m 12s" / "38s". */
function span(secs: number) {
  const s = Math.max(0, Math.round(secs))
  return s < 60 ? `${s}s` : `${Math.floor(s / 60)}m ${s % 60}s`
}

function took(r: JobRun) {
  if (!r.finished_at) return 'running'
  const ms = new Date(r.finished_at).getTime() - new Date(r.started_at).getTime()
  return ms < 1000 ? `${ms} ms` : span(ms / 1000)
}

/** summary jsonb -> "created 2 · updated 1". */
function summary(s: JobRun['summary']) {
  if (!s) return '—'
  const parts = Object.entries(s).filter(([, v]) => v !== false && v !== null && v !== '')
  return parts.length ? parts.map(([k, v]) => `${k.replace(/_/g, ' ')}${v === true ? '' : ' ' + String(v)}`).join(' · ') : '—'
}

/** Run now kyon band hai (tooltip). */
function why(c: JobCard, o: JobsOverview) {
  switch (c.blocked) {
    case 'running': return 'This job is running right now.'
    case 'busy': return 'Another job is running. Only one job runs at a time.'
    case 'cooldown': return `Run manually a moment ago. Available again in ${span(c.cooldown_seconds)}.`
    case 'nse_login_failed':
      return `NSE login has failed (failure counter ${o.session.failure_counter}). Manual runs stay blocked until the credentials are checked on the server and the counter is cleared.`
    default: return ''
  }
}

function Tile({ title, badge, about, children, action }: { title: string; badge?: ReactNode; about?: string; children: ReactNode; action?: ReactNode }) {
  return (
    <section className="card tile">
      <div className="tilehead"><h2>{title}</h2>{badge}</div>
      {about && <p className="sub">{about}</p>}
      <dl className="facts">{children}</dl>
      {action && <div className="tileact">{action}</div>}
    </section>
  )
}

const Fact = ({ k, children }: { k: string; children: ReactNode }) => <div><dt>{k}</dt><dd>{children}</dd></div>

export function Jobs() {
  const [o, setO] = useState<JobsOverview>()
  const [error, setError] = useState('')
  const [sel, setSel] = useState<JobRun | null>(null)
  const [starting, setStarting] = useState('')
  const [notice, setNotice] = useState<{ tone: 'pos' | 'neg' | ''; text: string }>()
  const watch = useRef<{ job: string; id: string } | undefined>(undefined)
  const [fast, setFast] = useState(false)
  const [historyKey, setHistoryKey] = useState(0)

  const load = useCallback(async () => {
    try {
      const data = await api<JobsOverview>('/admin/jobs')
      setO(data)
      setError('')
      const w = watch.current
      const last = w && data.jobs.find((j) => j.job === w.job)?.last
      if (w && last && last.id === w.id && last.status !== 'running') {
        watch.current = undefined
        setNotice({
          tone: last.status === 'failed' ? 'neg' : last.status === 'success' ? 'pos' : '',
          text: `${TITLE[w.job]} ${last.status} in ${took(last)}. ${last.error ?? summary(last.summary)}`,
        })
        setHistoryKey((k) => k + 1)
      }
      setFast(!!watch.current || data.jobs.some((j) => j.running))
    } catch (e) {
      setError((e as Error).message)
    }
  }, [])

  // Run ke baad / kuch chal raha ho: har 5 s. Warna har 30 s.
  useEffect(() => {
    void load()
    const t = setInterval(() => void load(), fast ? 5000 : 30000)
    return () => clearInterval(t)
  }, [load, fast])

  async function run(c: JobCard) {
    if (!(await confirmSheet({
      title: `Run ${TITLE[c.job]} now?`,
      body: CONFIRM[c.job],
      note: `It runs in the background on the current NSE session and is written to the audit log. The same job cannot be run by hand again for ${span(o?.manual_cooldown_seconds ?? 300)}.`,
      confirm: `Run ${TITLE[c.job]}`, cancel: 'Cancel',
    }))) return
    setStarting(c.job)
    setNotice(undefined)
    try {
      const r = await api<{ run_id: string; job: string }>(`/admin/jobs/${c.job}/run`, { method: 'POST' })
      watch.current = { job: c.job, id: r.run_id }
      setFast(true)
      setNotice({ tone: '', text: `${TITLE[c.job]} started. This page checks every 5 seconds.` })
    } catch (e) {
      setNotice({ tone: 'neg', text: (e as Error).message })
    } finally {
      setStarting('')
      void load()
    }
  }

  return (
    <Page title="Jobs"
      actions={<button className="icon" onClick={() => void load()} aria-label="Refresh" title="Refresh"><RefreshCw size={16} /></button>}
      inspector={sel && (
        <Inspector label="Job run" title={`${TITLE[sel.job] ?? sel.job} run`} onClose={() => setSel(null)}>
          <div className="row" style={{ marginBottom: 14 }}><Badge value={sel.status} /><span className="sub">{took(sel)}</span></div>
          <dl className="kv">
            <div><dt>Job</dt><dd>{TITLE[sel.job] ?? sel.job}</dd></div>
            <div><dt>Trigger</dt><dd>{sel.trigger}</dd></div>
            <div><dt>By</dt><dd>{sel.triggered_by ?? '—'}</dd></div>
            <div><dt>Started (IST)</dt><dd>{when(sel.started_at)}</dd></div>
            <div><dt>Finished (IST)</dt><dd>{when(sel.finished_at)}</dd></div>
            <div><dt>Took</dt><dd>{took(sel)}</dd></div>
            <div><dt>Run ID</dt><dd className="mono small">{sel.id}</dd></div>
          </dl>
          {sel.error && <><h3>Error</h3><div className="callout red"><div>{sel.error}</div></div></>}
          <h3>Summary</h3>
          {sel.summary ? <pre className="value">{JSON.stringify(sel.summary, null, 2)}</pre> : <p className="sub">No summary recorded.</p>}
        </Inspector>
      )}>
      <p className="sub lead">
        Background work that talks to NSE. Sync, Holidays and Allotment can be run by hand; they use the session that is already
        logged in. The reconciler and the queue sender only run on their own.
      </p>
      {error && <ErrorBox message={error} onRetry={() => void load()} />}
      {notice && <div className={`notice ${notice.tone}`} role="status">{notice.text}</div>}
      {!o && !error && (
        <div className="tiles" aria-busy="true">
          {Array.from({ length: 6 }, (_, i) => <section key={i} className="card tile"><Skeleton w="40%" h={16} /><p /><Skeleton h={12} /><p /><Skeleton h={12} /><p /><Skeleton w="70%" h={12} /></section>)}
        </div>
      )}
      {o && (
        <div className="tiles">
          {o.jobs.map((c) => {
            const reason = why(c, o)
            const off = !!reason || !!starting
            return (
              <Tile key={c.job} title={TITLE[c.job] ?? c.job} about={ABOUT[c.job]}
                badge={c.running ? <Badge value="running" /> : c.last ? <Badge value={c.last.status} /> : <Badge value="none" label="never run" />}
                action={c.manual && (
                  <span title={reason}>
                    <button onClick={() => void run(c)} disabled={off}><Play size={14} />{starting === c.job ? 'Starting…' : c.running ? 'Running…' : 'Run now'}</button>
                  </span>
                )}>
                <Fact k="Last run">{c.last ? `${when(c.last.started_at)} · ${c.last.trigger}` : '—'}</Fact>
                <Fact k="Took">{c.last ? took(c.last) : '—'}</Fact>
                <Fact k="Result">{c.last ? (c.last.error ?? summary(c.last.summary)) : '—'}</Fact>
                <Fact k="Next">{c.next_at ? when(c.next_at) : c.job === 'holidays' ? 'with sync, once a day' : '—'}</Fact>
                {c.schedule && <Fact k="Schedule (IST)">{c.schedule}</Fact>}
              </Tile>
            )
          })}
          <Tile title="Reconciler" about="Re-checks pending and submitted applications with NSE." badge={<Badge value={o.reconciler.enabled ? 'success' : 'none'} label={o.reconciler.enabled ? 'on' : 'off'} />}>
            <Fact k="Watching">{num(o.reconciler.watching)} applications</Fact>
            <Fact k="Last tick">{when(o.reconciler.last_tick_at)}</Fact>
            <Fact k="Last tick checked">{o.reconciler.last_tick_at ? `${o.reconciler.last_checked} (settled ${o.reconciler.last_settled})` : '—'}</Fact>
            <Fact k="Every">{span(o.reconciler.every_seconds)}</Fact>
          </Tile>
          <Tile title="Queue" about="Applications placed outside bidding hours, sent when the IPO opens." badge={<Badge value={o.queue.enabled ? 'success' : 'none'} label={o.queue.enabled ? 'on' : 'off'} />}>
            <Fact k="Queued">{num(o.queue.queued)}</Fact>
            <Fact k="Next send">{o.queue.next_send_on ?? '—'}</Fact>
          </Tile>
          <Tile title="NSE session" about="One login is shared by the API and all jobs."
            badge={o.session.manual_blocked ? <Badge value="failed" label="login failed" /> : <Badge value="success" label="ok" />}>
            <Fact k="Last login">{when(o.session.last_login_at)}</Fact>
            <Fact k="Logins today">{o.session.logins_today}</Fact>
            <Fact k="Failed logins, 24 h">{o.session.failures_24h}</Fact>
            <Fact k="Failure counter">{o.session.failure_counter}</Fact>
          </Tile>
        </div>
      )}

      <History reloadKey={historyKey} sel={sel} setSel={setSel} />

    </Page>
  )
}

/** IST tareekh (YYYY-MM-DD) -> us din ki shuruaat, RFC 3339. */
const dayStart = (d: string, addDays = 0) => {
  const t = new Date(`${d}T00:00:00+05:30`)
  t.setUTCDate(t.getUTCDate() + addDays)
  return t.toISOString()
}

function History({ reloadKey, sel, setSel }: { reloadKey: number; sel: JobRun | null; setSel: (r: JobRun | null) => void }) {
  const [f, setF] = useState({ job: '', status: '', from: '', to: '' })
  const [rows, setRows] = useState<JobRun[]>()
  const [next, setNext] = useState<string | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  const fetchPage = useCallback(async (cursor: string | null) => {
    const q = new URLSearchParams({ limit: '25' })
    if (f.job) q.set('job', f.job)
    if (f.status) q.set('status', f.status)
    if (f.from) q.set('from', dayStart(f.from))
    if (f.to) q.set('to', dayStart(f.to, 1)) // "to" wala din shaamil
    if (cursor) q.set('cursor', cursor)
    setLoading(true)
    setError('')
    try {
      const page = await api<JobRunList>(`/admin/jobs/runs?${q}`)
      setRows((old) => (cursor && old ? [...old, ...page.items] : page.items))
      setNext(page.next_cursor)
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setLoading(false)
    }
  }, [f])

  useEffect(() => { void fetchPage(null) }, [fetchPage, reloadKey])

  const nav = useListNav(rows?.map((r) => r.id) ?? [], sel?.id ?? null, (id) => setSel(rows?.find((r) => r.id === id) ?? null))
  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF((old) => ({ ...old, [k]: e.target.value }))
  return (
    <>
      <h3>History</h3>
      <div className="filters">
        <label className="field">Job
          <select value={f.job} onChange={set('job')}>
            <option value="">All</option>
            {JOBS.map((j) => <option key={j} value={j}>{TITLE[j]}</option>)}
          </select>
        </label>
        <label className="field">Status
          <select value={f.status} onChange={set('status')}>
            <option value="">All</option>
            {STATUSES.map((s) => <option key={s} value={s}>{s}</option>)}
          </select>
        </label>
        <label className="field">From (IST)<input type="date" value={f.from} max={f.to || undefined} onChange={set('from')} /></label>
        <label className="field">To (IST)<input type="date" value={f.to} min={f.from || undefined} onChange={set('to')} /></label>
        {(f.job || f.status || f.from || f.to) && <button className="link" onClick={() => setF({ job: '', status: '', from: '', to: '' })}>Clear filters</button>}
      </div>
      {error && <ErrorBox message={error} onRetry={() => void fetchPage(null)} />}
      <div className="card tablewrap" aria-busy={loading}>
        <table>
          <thead><tr><th>Started (IST)</th><th>Job</th><th>Trigger</th><th>By</th><th className="r">Took</th><th>Status</th><th>Summary</th><th>Error</th></tr></thead>
          <tbody>
            {rows?.map((r, n) => (
              <tr key={r.id} {...nav.row(r.id, n)}>
                <td className="nowrap">{when(r.started_at)}</td>
                <td>{TITLE[r.job] ?? r.job}</td>
                <td>{r.trigger}</td>
                <td>{r.triggered_by ?? '—'}</td>
                <td className="r nowrap">{took(r)}</td>
                <td><Badge value={r.status} /></td>
                <td className="clip">{summary(r.summary)}</td>
                <td className="clip">{r.error ?? '—'}</td>
              </tr>
            ))}
            {rows?.length === 0 && (
              <tr className="static"><td colSpan={8}><EmptyState icon={<HistoryIcon size={24} />} title="No runs match" body="Try other filters." /></td></tr>
            )}
            {!rows && loading && Array.from({ length: 5 }, (_, i) => (
              <tr key={i} className="static">{Array.from({ length: 8 }, (_, k) => <td key={k}><Skeleton w={k === 0 ? 120 : 60} /></td>)}</tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="pager">
        {rows && <span>{rows.length} shown</span>}
        {next && <button onClick={() => void fetchPage(next)} disabled={loading}>{loading ? 'Loading…' : 'Load more'}</button>}
      </div>
    </>
  )
}
