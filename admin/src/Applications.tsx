import { Ban, Check, ChevronDown, ChevronsUpDown, CircleAlert, Clock, Download, Inbox, RefreshCw, X } from 'lucide-react'
import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { api, type App, type AppDetail, type AppList, type Ipo } from './api'
import {
  Avatar, CopyButton, EmptyState, ErrorBox, Inspector, KpiCard, Page, Pill, Popover, SearchField, Segmented, Skeleton,
  clock, confirmSheet, day, num, rupees, toast, useListNav, useLoad, when,
} from './ui'

const STATUSES = ['', 'queued', 'submitting', 'pending', 'submitted', 'failed', 'cancelled']
const PAGE = 50
const DP: Record<string, string> = { P: 'Pending', S: 'Verified', F: 'Failed' }
const COLS = 7

const listPath = (f: { ipo: string; user: string; status: string; q: string }, limit: number, offset: number) =>
  '/admin/applications?' +
  new URLSearchParams({ ipo_id: f.ipo, user_id: f.user, status: f.status, q: f.q, limit: String(limit), offset: String(offset) })

/** Naam, warna email, warna user id ka shuru. */
const who = (a: App) => a.user_name ?? a.user_email ?? a.user_id.slice(0, 8)

/** NSE/queue ne jo wajah di; na ho to khaali. */
const reason = (a: App) => a.nse_reason ?? a.fail_code?.replaceAll('_', ' ') ?? ''

const cap = (s: string) => s[0].toUpperCase() + s.slice(1)

export function Applications({ ipos, ipo, user, openId, setFilter }: {
  ipos: Ipo[]
  ipo: string
  user: string
  /** Command palette se: ye application seedha inspector me kholo. */
  openId: string
  /** replace: history me nayi entry nahi (Back button phansta nahi). */
  setFilter: (ipo: string, user: string, replace?: boolean) => void
}) {
  const [status, setStatus] = useState('')
  const [typed, setTyped] = useState('')
  const [q, setQ] = useState('')
  const [page, setPage] = useState(0)
  const [open, setOpen] = useState<string | null>(null)
  const [exporting, setExporting] = useState(false)

  useEffect(() => setPage(0), [ipo, user, status, q])
  const list = useLoad(() => api<AppList>(listPath({ ipo, user, status, q }, PAGE, page * PAGE)), [ipo, user, status, q, page])
  const d = list.data
  const nav = useListNav(d?.items.map((a) => a.id) ?? [], open, setOpen)
  const { setCursor } = nav
  useEffect(() => setCursor(-1), [ipo, user, status, q, page, setCursor])
  const c = d?.counts
  const all = c ? Object.values(c).reduce((a, b) => a + b, 0) : 0
  const pages = d ? Math.max(1, Math.ceil(d.total / PAGE)) : 1
  const logos = useMemo(() => new Map(ipos.map((i) => [i.id, i.logo_url])), [ipos])
  const picked = ipos.find((i) => i.id === ipo)

  useEffect(() => {
    if (!openId) return
    setOpen(openId)
    setFilter(ipo, user, true) // URL se open= hata do, taaki wahi application dobara bhi khul sake
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [openId])

  async function exportCsv() {
    setExporting(true)
    try {
      const rows: App[] = []
      // 200 ki kishton me; 20,000 par ruk jao (browser ke liye kaafi).
      for (let off = 0; off < 20000; off += 200) {
        const r = await api<AppList>(listPath({ ipo, user, status, q }, 200, off))
        rows.push(...r.items)
        if (rows.length >= r.total || r.items.length === 0) break
      }
      const cols: [string, (a: App) => unknown][] = [
        ['Application number', (a) => a.application_number], ['Symbol', (a) => a.symbol], ['Company', (a) => a.company_name],
        ['User name', (a) => a.user_name], ['User email', (a) => a.user_email], ['Status', (a) => a.status], ['Dry run', (a) => (a.dry_run ? 'yes' : 'no')], ['Quantity', (a) => a.quantity],
        ['Amount', (a) => a.amount], ['PAN', (a) => a.pan_masked], ['UPI', (a) => a.upi_masked],
        ['NSE status', (a) => a.nse_status], ['Reason', reason], ['DP verification', (a) => DP[a.dp_ver_status ?? ''] ?? ''],
        ['UPI amount blocked', (a) => a.upi_amt_blocked], ['Allotted quantity', (a) => a.allotted_quantity],
        ['Applied at', (a) => a.created_at],
      ]
      const cell = (v: unknown) => `"${String(v ?? '').replaceAll('"', '""')}"`
      const csv = [cols.map((c) => cell(c[0])), ...rows.map((a) => cols.map((c) => cell(c[1](a))))].map((r) => r.join(',')).join('\n')
      const link = document.createElement('a')
      link.href = URL.createObjectURL(new Blob([csv], { type: 'text/csv' }))
      link.download = `applications-${new Date().toISOString().slice(0, 10)}.csv`
      link.click()
      URL.revokeObjectURL(link.href)
      toast(`Exported ${num(rows.length)} applications`)
    } catch (e) {
      toast((e as Error).message, 'error')
    } finally {
      setExporting(false)
    }
  }

  const filtered = !!(ipo || user || status || q)
  const clearAll = () => {
    setStatus('')
    setTyped('')
    setQ('')
    if (ipo || user) setFilter('', '')
  }
  const openRow = d?.items.find((a) => a.id === open)

  return (
    <Page
      title="Applications"
      actions={
        <>
          <button className="icon" onClick={list.reload} disabled={list.loading} aria-label="Refresh list" title="Refresh list"><RefreshCw size={16} /></button>
          <button onClick={exportCsv} disabled={exporting || !d?.total}><Download size={16} />{exporting ? 'Exporting…' : 'Export CSV'}</button>
        </>
      }
      inspector={
        open && (
          <Inspector label="Application detail" onClose={() => setOpen(null)}
            title={openRow ? <span className="mono">{openRow.application_number}</span> : 'Application'}>
            <Detail key={open} id={open} logo={(id) => logos.get(id)} onChanged={list.reload} />
          </Inspector>
        )
      }
    >
      <div className="kpis">
        <KpiCard label="Applications" value={c && all} hint={picked ? picked.symbol ?? picked.company_name : 'All IPOs'} />
        <KpiCard label="Submitted" value={c && (c.submitted ?? 0)} color="var(--pos)" hint="Accepted by NSE" />
        <KpiCard label="In progress" value={c && (c.queued ?? 0) + (c.submitting ?? 0) + (c.pending ?? 0)} color="var(--warn)"
          hint={c ? `${num(c.queued ?? 0)} queued · ${num((c.pending ?? 0) + (c.submitting ?? 0))} pending` : undefined} />
        <KpiCard label="Failed" value={c && (c.failed ?? 0)} color="var(--neg)" hint="Rejected or not sent" />
        <KpiCard label="Cancelled" value={c && (c.cancelled ?? 0)} color="var(--mut)" hint="Withdrawn" />
      </div>

      <div className="controls">
        <Segmented label="Status" value={status} onChange={setStatus}
          options={STATUSES.map((s) => ({ value: s, label: s ? cap(s) : 'All', count: c ? num(s ? c[s] ?? 0 : all) : undefined }))} />
      </div>
      <div className="controls">
        <SearchField label="Search applications" placeholder="Application number, symbol or last 4 of PAN" value={typed}
          onChange={(v) => setTyped(v.replace(/[^A-Za-z0-9&_-]/g, '').slice(0, 16))}
          onSubmit={() => setQ(typed.trim())}
          onClear={() => { setTyped(''); setQ('') }} />
        <Popover label="Filter by IPO" className="picker"
          trigger={<>{picked && <Avatar name={picked.symbol ?? picked.company_name} src={picked.logo_url} size={20} square />}<span>{picked ? picked.company_name : 'All IPOs'}</span><ChevronsUpDown size={14} /></>}>
          {(close) => <IpoOptions ipos={ipos} value={ipo} pick={(id) => { close(); setFilter(id, user) }} />}
        </Popover>
      </div>

      {user && (
        <span className="chip">
          Investor: {d?.items[0] ? `${who(d.items[0])}${d.items[0].user_name && d.items[0].user_email ? ` (${d.items[0].user_email})` : ''}` : user.slice(0, 8)}
          <button className="icon sm ghost" onClick={() => setFilter(ipo, '')} aria-label="Show all users" title="Show all users"><X size={13} /></button>
        </span>
      )}

      {list.error && <ErrorBox message={list.error} onRetry={list.reload} />}
      <div className="card sticky" aria-busy={list.loading}>
        <table>
          <thead>
            <tr>
              <th>IPO · Application no.</th><th className="c-who">Investor</th><th>Status</th><th className="r">Amount</th>
              <th className="c-ids">PAN · UPI</th><th className="c-dp">DP check</th><th className="c-when">Applied</th>
            </tr>
          </thead>
          <tbody>
            {d?.items.map((a, n) => (
              <tr key={a.id} {...nav.row(a.id, n)}>
                <td className="c-app">
                  <div className="cell">
                    <Avatar name={a.symbol || a.company_name} src={logos.get(a.ipo_id)} size={36} square />
                    <div className="t">
                      <div className="strong">{a.company_name}</div>
                      <span className="appno mono">{a.application_number}<CopyButton text={a.application_number} label="Copy application number" /></span>
                    </div>
                  </div>
                </td>
                <td className="c-who two"><div>{who(a)}</div>{a.user_name && a.user_email && <div className="sub">{a.user_email}</div>}</td>
                <td>
                  <Pill value={a.status} /> {a.dry_run && <Pill value="dry" label="dry run" />}
                  {reason(a) && a.status !== 'submitted' && <div className="sub reason">{reason(a)}</div>}
                </td>
                <td className="r nowrap"><div className="amount">{rupees(a.amount)}</div><div className="sub">{a.quantity != null ? `${num(a.quantity)} shares` : '—'}</div></td>
                <td className="c-ids nowrap"><div className="mono">{a.pan_masked}</div><div className="sub">{a.upi_masked}</div></td>
                <td className="c-dp">{a.dp_ver_status && !a.dry_run ? <Pill value={a.dp_ver_status} label={DP[a.dp_ver_status]} /> : <span className="sub">—</span>}</td>
                <td className="c-when nowrap"><div>{day(a.created_at)}</div><div className="sub">{clock(a.created_at)}</div></td>
              </tr>
            ))}
            {!d && list.loading && Array.from({ length: 8 }, (_, i) => (
              <tr key={i} className="static">
                <td><div className="cell"><Skeleton w={36} h={36} /><div className="t"><Skeleton w={150} /><br /><Skeleton w={96} h={10} /></div></div></td>
                <td className="c-who"><Skeleton w={110} /></td><td><Skeleton w={78} h={20} /></td><td className="r"><Skeleton w={70} /></td>
                <td className="c-ids"><Skeleton w={90} /></td><td className="c-dp"><Skeleton w={64} h={20} /></td><td className="c-when"><Skeleton w={80} /></td>
              </tr>
            ))}
            {d && d.items.length === 0 && (
              <tr className="static">
                <td colSpan={COLS}>
                  <EmptyState icon={<Inbox size={24} />} title={filtered ? 'No applications match' : 'No applications yet'}
                    body={filtered ? 'Try another status, IPO or search.' : 'They show up here as soon as investors apply.'}
                    action={filtered ? <button onClick={clearAll}>Clear filters</button> : undefined} />
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
      {d && d.total > 0 && (
        <div className="pager">
          <span>{num(page * PAGE + 1)}–{num(Math.min(d.total, (page + 1) * PAGE))} of {num(d.total)}</span>
          <button disabled={page === 0} onClick={() => setPage(page - 1)}>Previous</button>
          <button disabled={page + 1 >= pages} onClick={() => setPage(page + 1)}>Next</button>
        </div>
      )}
    </Page>
  )
}

function IpoOptions({ ipos, value, pick }: { ipos: Ipo[]; value: string; pick: (id: string) => void }) {
  const [f, setF] = useState('')
  const shown = ipos.filter((i) => `${i.company_name} ${i.symbol ?? ''}`.toLowerCase().includes(f.trim().toLowerCase()))
  /** ↑/↓ se options ke beech focus. */
  const step = (e: React.KeyboardEvent<HTMLDivElement>) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    const els = [...e.currentTarget.querySelectorAll<HTMLElement>('input, [role="option"]')]
    els[Math.max(0, Math.min(els.length - 1, els.indexOf(document.activeElement as HTMLElement) + (e.key === 'ArrowDown' ? 1 : -1)))]?.focus()
  }
  return (
    <div onKeyDown={step}>
      <input autoFocus value={f} onChange={(e) => setF(e.target.value)} placeholder="Find an IPO" aria-label="Find an IPO"
        onKeyDown={(e) => e.key === 'Enter' && shown.length > 0 && pick(shown[0].id)} />
      <div className="options" role="listbox" aria-label="IPO">
        {!f && (
          <button role="option" aria-selected={!value} onClick={() => pick('')}>All IPOs{!value && <Check size={15} className="check" />}</button>
        )}
        {shown.map((i) => (
          <button key={i.id} role="option" aria-selected={value === i.id} onClick={() => pick(i.id)}>
            <Avatar name={i.symbol ?? i.company_name} src={i.logo_url} size={24} square />
            <span>{i.company_name}{i.symbol && <span className="sub"> · {i.symbol}</span>}</span>
            {value === i.id && <Check size={15} className="check" />}
          </button>
        ))}
        {shown.length === 0 && <div className="none">No IPO matches.</div>}
      </div>
    </div>
  )
}

type Step = { name: string; state: 'done' | 'now' | 'todo' | 'bad' | 'off'; at?: string | null; note?: string }

/** Order ka safar: Queued → Submitted → Payment blocked → Allotted, ya beech me Failed / Cancelled. */
function timeline(a: AppDetail): Step[] {
  const steps: Step[] = [{ name: 'Queued', state: 'done', at: a.created_at, note: a.queued_for ? `Queued for ${a.queued_for}` : a.dry_run ? 'Dry run, not sent to NSE' : undefined }]
  const sent = !!a.sent_at || a.status === 'submitted'
  const blocked = (a.upi_amt_blocked ?? 0) > 0
  const why = reason(a) || undefined
  if (a.status === 'failed') {
    if (sent) steps.push({ name: 'Sent to NSE', state: 'done', at: a.sent_at })
    steps.push({ name: 'Failed', state: 'bad', at: a.updated_at, note: why })
    return steps
  }
  if (a.status === 'cancelled') {
    if (sent) steps.push({ name: 'Submitted', state: 'done', at: a.sent_at })
    if (blocked) steps.push({ name: 'Payment blocked', state: 'done', note: `${rupees(a.upi_amt_blocked)} blocked on UPI` })
    steps.push({ name: 'Cancelled', state: 'off', at: a.cancel_requested_at ?? a.updated_at, note: why })
    return steps
  }
  const allotted = a.allotted_quantity != null
  const rest: Step[] = [
    { name: 'Submitted', state: a.status === 'submitted' ? 'done' : 'todo', at: a.sent_at, note: a.status === 'submitted' ? undefined : sent ? 'Sent, waiting for NSE to confirm' : undefined },
    { name: 'Payment blocked', state: blocked ? 'done' : 'todo', note: blocked ? `${rupees(a.upi_amt_blocked)} blocked on UPI` : a.upi_pay_reason ?? undefined },
    {
      name: allotted && a.allotted_quantity === 0 ? 'Not allotted' : 'Allotted', state: allotted ? (a.allotted_quantity === 0 ? 'off' : 'done') : 'todo', at: allotted ? a.allotment_checked_at : undefined,
      note: allotted && a.allotted_quantity ? `${num(a.allotted_quantity)} shares at ${rupees(a.allotment_price)}` : undefined,
    },
  ]
  const next = rest.find((s) => s.state === 'todo')
  if (next) next.state = 'now'
  return [...steps, ...rest]
}

const stepIcon: Record<Step['state'], ReactNode> = {
  done: <Check size={13} strokeWidth={2.6} />, now: <Clock size={12} />, todo: null, bad: <X size={13} strokeWidth={2.6} />, off: <Ban size={12} />,
}

function Detail({ id, logo, onChanged }: { id: string; logo: (ipoId: string) => string | null | undefined; onChanged: () => void }) {
  const one = useLoad(() => api<AppDetail>(`/admin/applications/${id}`), [id])
  const a = one.data
  const [busy, setBusy] = useState('')
  const [failed, setFailed] = useState('')
  // NSE se refresh: ek application par ek minute me ek baar (server bhi yahi rokta hai).
  const [wait, setWait] = useState(0)
  useEffect(() => {
    if (wait <= 0) return
    const t = setTimeout(() => setWait((w) => w - 1), 1000)
    return () => clearTimeout(t)
  }, [wait])

  /** refresh = NSE se dobara poochho; cancel = user ki taraf se cancel. */
  async function act(name: 'refresh' | 'cancel') {
    if (name === 'cancel' && !(await confirmSheet({
      title: `Cancel application ${a?.application_number}?`,
      body: 'If it is already at NSE, the bids are withdrawn there. This cannot be undone.',
      confirm: 'Cancel application', danger: true,
    }))) return
    setBusy(name)
    setFailed('')
    try {
      await api<AppDetail>(`/admin/applications/${id}/${name}`, { method: 'POST' })
      if (name === 'refresh') setWait(60)
      toast(name === 'refresh' ? 'Status refreshed from NSE' : 'Cancel request sent')
    } catch (e) {
      setFailed((e as Error).message)
    } finally {
      setBusy('')
      one.reload()
      onChanged()
    }
  }

  if (!a) {
    return (
      <>
        {one.error && <ErrorBox message={one.error} onRetry={one.reload} />}
        {one.loading && (
          <div aria-busy="true">
            <div className="insp-hero"><Skeleton w={48} h={48} /><div className="grow"><Skeleton w="70%" h={16} /><br /><Skeleton w="40%" /></div></div>
            {Array.from({ length: 7 }, (_, i) => <p key={i}><Skeleton h={14} /></p>)}
          </div>
        )}
      </>
    )
  }

  const why = a.nse_reason ? `${a.nse_reason}${a.nse_reason_code != null ? ` (${a.nse_reason_code})` : ''}` : a.fail_code?.replaceAll('_', ' ')
  const groups: [string, [string, ReactNode][]][] = [
    ['Investor', [
      ['Name', a.user_name ?? '—'],
      ['Email', a.user_email ?? '—'],
      ['PAN', <span className="mono">{a.pan_masked}</span>],
      ['UPI', a.upi_masked],
      ['Category', a.ca_code],
      ['User ID', <span className="mono small">{a.user_id}</span>],
    ]],
    ['NSE', [
      ['NSE status', a.nse_status ?? '—'],
      ['NSE reason', a.nse_reason ? `${a.nse_reason}${a.nse_reason_code != null ? ` (${a.nse_reason_code})` : ''}` : '—'],
      ['Fail code', a.fail_code ?? '—'],
      ['DP verification', a.dp_ver_status ? `${DP[a.dp_ver_status]}${a.dp_ver_reason ? ` · ${a.dp_ver_reason}` : ''}` : '—'],
      ['UPI mandate', a.upi_payment_status != null ? `${a.upi_payment_status}${a.upi_pay_reason ? ` · ${a.upi_pay_reason}` : ''}` : '—'],
      ['UPI amount blocked', rupees(a.upi_amt_blocked)],
      ['Allotment', a.allotted_quantity != null ? `${num(a.allotted_quantity)} shares at ${rupees(a.allotment_price)}` : '—'],
    ]],
    ['Dates', [
      ['Applied', when(a.created_at)],
      ['Queued for', a.queued_for ?? '—'],
      ['Sent to NSE', when(a.sent_at)],
      ['Last NSE check', when(a.nse_checked_at)],
      ['Cancel requested', when(a.cancel_requested_at)],
      ['Updated', when(a.updated_at)],
    ]],
  ]
  const canRefresh = !a.dry_run && (a.status === 'pending' || a.status === 'submitted')
  const canCancel = a.status === 'queued' || a.status === 'submitted'

  return (
    <>
      <div className="insp-hero">
        <Avatar name={a.symbol || a.company_name} src={logo(a.ipo_id)} size={48} square />
        <div className="grow" style={{ minWidth: 0 }}>
          <div className="strong">{a.company_name} <span className="sub">{a.symbol}</span></div>
          <span className="appno mono">{a.application_number}<CopyButton text={a.application_number} label="Copy application number" /></span>
        </div>
      </div>
      <div className="row">
        <span className="big">{rupees(a.amount)}</span>
        {a.quantity != null && <span className="sub">{num(a.quantity)} shares</span>}
        <span className="grow" />
        <Pill value={a.status} /> {a.dry_run && <Pill value="dry" label="dry run" />}
      </div>

      {(canRefresh || canCancel) && (
        <div className="insp-actions">
          {canRefresh && (
            <span title={wait > 0 ? `Refreshed just now. Available again in ${wait}s (once a minute per application).` : 'Ask NSE for the latest status of this application.'}>
              <button onClick={() => act('refresh')} disabled={!!busy || wait > 0}>
                <RefreshCw size={15} />
                {busy === 'refresh' ? 'Checking…' : wait > 0 ? `Refresh from NSE (${wait}s)` : 'Refresh from NSE'}
              </button>
            </span>
          )}
          {canCancel && (
            <button className="danger" onClick={() => act('cancel')} disabled={!!busy}>{busy === 'cancel' ? 'Cancelling…' : 'Cancel application'}</button>
          )}
        </div>
      )}
      {failed && <div style={{ marginTop: 12 }}><ErrorBox message={failed} /></div>}
      {one.error && <div style={{ marginTop: 12 }}><ErrorBox message={one.error} onRetry={one.reload} /></div>}

      {why && a.status !== 'submitted' && (
        <div className={`callout${a.status === 'failed' ? ' red' : ''}`}>
          <CircleAlert size={17} />
          <div><b>NSE reason</b>{why}</div>
        </div>
      )}

      <h3>Timeline</h3>
      <ol className="timeline">
        {timeline(a).map((s) => (
          <li key={s.name} className={s.state}>
            <span className="dot">{stepIcon[s.state]}</span>
            <div>
              <div className="name">{s.name}</div>
              {s.note && <div className="sub">{s.note}</div>}
            </div>
            {s.at && <time dateTime={s.at}>{when(s.at)}</time>}
          </li>
        ))}
      </ol>

      {groups.map(([name, rows]) => (
        <section key={name}>
          <h3>{name}</h3>
          <dl className="kv">
            {rows.map(([k, v]) => (
              <div key={k}><dt>{k}</dt><dd>{v}</dd></div>
            ))}
          </dl>
        </section>
      ))}

      <h3>Bids</h3>
      <div className="bids">
        <table>
          <thead>
            <tr><th>#</th><th className="r">Qty</th><th className="r">Price</th><th className="r">Amount</th><th>NSE bid ref</th><th>Remark</th><th>Status</th></tr>
          </thead>
          <tbody>
            {a.bids.map((b) => (
              <tr key={b.bid_no} className="static">
                <td>{b.bid_no}</td>
                <td className="r">{num(b.quantity)}</td>
                <td className="r nowrap">{b.at_cut_off ? 'Cut-off' : rupees(b.price)}</td>
                <td className="r nowrap">{rupees(b.amount)}</td>
                <td className="mono">{b.bid_reference_number ?? '—'}</td>
                <td className="mono">{b.remark ?? '—'}</td>
                <td>{b.status ? <Pill value={b.status} /> : '—'}{b.reason && <div className="sub">{b.reason}</div>}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <h3>History</h3>
      {a.events.length === 0 && <p className="sub">No events recorded.</p>}
      <ol className="events">
        {a.events.map((e) => {
          const head = (
            <>
              <b>{e.kind}</b>
              {e.http_status != null && <span className="sub">HTTP {e.http_status}</span>}
              <span className="sub grow r">{when(e.created_at)}</span>
            </>
          )
          return (
            <li key={e.id}>
              {Object.keys(e.payload).length > 0 ? (
                <details>
                  <summary>{head}<ChevronDown size={14} /></summary>
                  <pre>{JSON.stringify(e.payload, null, 2)}</pre>
                </details>
              ) : (
                <div className="row" style={{ flexWrap: 'nowrap' }}>{head}</div>
              )}
            </li>
          )
        })}
      </ol>
    </>
  )
}
