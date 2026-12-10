import { useEffect, useState } from 'react'
import { api, type App, type AppDetail, type AppList, type Ipo } from './api'
import { Badge, ErrorBox, Page, num, rupees, useLoad, when } from './ui'

const STATUSES = ['', 'queued', 'submitting', 'pending', 'submitted', 'failed', 'cancelled']
const PAGE = 50
const DP: Record<string, string> = { P: 'Pending', S: 'Verified', F: 'Failed' }

const listPath = (f: { ipo: string; user: string; status: string; q: string }, limit: number, offset: number) =>
  '/admin/applications?' +
  new URLSearchParams({ ipo_id: f.ipo, user_id: f.user, status: f.status, q: f.q, limit: String(limit), offset: String(offset) })

/** Naam, warna email, warna user id ka shuru. */
const who = (a: App) => a.user_name ?? a.user_email ?? a.user_id.slice(0, 8)

/** NSE/queue ne jo wajah di; na ho to khaali. */
const reason = (a: App) => a.nse_reason ?? a.fail_code?.replaceAll('_', ' ') ?? ''

export function Applications({ ipos, ipo, user, setFilter }: { ipos: Ipo[]; ipo: string; user: string; setFilter: (ipo: string, user: string) => void }) {
  const [status, setStatus] = useState('')
  const [typed, setTyped] = useState('')
  const [q, setQ] = useState('')
  const [page, setPage] = useState(0)
  const [open, setOpen] = useState<string | null>(null)
  const [exporting, setExporting] = useState(false)

  useEffect(() => setPage(0), [ipo, user, status, q])
  const list = useLoad(() => api<AppList>(listPath({ ipo, user, status, q }, PAGE, page * PAGE)), [ipo, user, status, q, page])
  const d = list.data
  const all = d ? Object.values(d.counts).reduce((a, b) => a + b, 0) : 0
  const pages = d ? Math.max(1, Math.ceil(d.total / PAGE)) : 1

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
    } catch (e) {
      alert((e as Error).message)
    } finally {
      setExporting(false)
    }
  }

  return (
    <Page
      title="Applications"
      actions={
        <>
          <button onClick={list.reload} disabled={list.loading}>{list.loading ? 'Loading…' : 'Refresh'}</button>
          <button onClick={exportCsv} disabled={exporting || !d?.total}>{exporting ? 'Exporting…' : 'Export CSV'}</button>
        </>
      }
    >
      <div className="filters">
        <select value={ipo} onChange={(e) => setFilter(e.target.value, user)} aria-label="IPO">
          <option value="">All IPOs</option>
          {ipos.map((i) => (
            <option key={i.id} value={i.id}>{i.company_name}{i.symbol ? ` (${i.symbol})` : ''}</option>
          ))}
        </select>
        <form onSubmit={(e) => { e.preventDefault(); setQ(typed.trim()) }} className="row">
          <input
            value={typed}
            onChange={(e) => setTyped(e.target.value.replace(/[^A-Za-z0-9&_-]/g, '').slice(0, 16))}
            placeholder="Application number, symbol or last 4 of PAN"
            aria-label="Search"
          />
          <button type="submit">Search</button>
          {q && <button type="button" className="link" onClick={() => { setTyped(''); setQ('') }}>Clear</button>}
        </form>
      </div>

      {user && (
        <p className="sub lead">
          Showing one user: <strong>{d?.items[0] ? `${who(d.items[0])}${d.items[0].user_name && d.items[0].user_email ? ` (${d.items[0].user_email})` : ''}` : user}</strong>{' '}
          <button className="link" onClick={() => setFilter(ipo, '')}>Show all users</button>
        </p>
      )}

      <div className="tabs" role="tablist">
        {STATUSES.map((s) => (
          <button key={s} role="tab" aria-selected={status === s} className={status === s ? 'on' : ''} onClick={() => setStatus(s)}>
            {s || 'All'} <span className="count">{d ? num(s ? d.counts[s] ?? 0 : all) : ''}</span>
          </button>
        ))}
      </div>

      {list.error && <ErrorBox message={list.error} onRetry={list.reload} />}
      <div className="card tablewrap">
        <table>
          <thead>
            <tr>
              <th>Application no.</th><th>User</th><th>IPO</th><th>Status</th><th className="r">Qty</th><th className="r">Amount</th>
              <th>PAN</th><th>UPI</th><th>DP check</th><th className="r">Allotted</th><th>Applied</th>
            </tr>
          </thead>
          <tbody>
            {d?.items.map((a) => (
              <tr key={a.id} onClick={() => setOpen(a.id)} tabIndex={0} onKeyDown={(e) => e.key === 'Enter' && setOpen(a.id)}>
                <td className="mono">{a.application_number}</td>
                <td>{who(a)}{a.user_name && a.user_email && <div className="sub">{a.user_email}</div>}</td>
                <td>{a.symbol}<div className="sub">{a.company_name}</div></td>
                <td>
                  <Badge value={a.status} /> {a.dry_run && <Badge value="dry" label="dry run" />}
                  {reason(a) && a.status !== 'submitted' && <div className="sub">{reason(a)}</div>}
                </td>
                <td className="r">{num(a.quantity)}</td>
                <td className="r">{rupees(a.amount)}</td>
                <td className="mono">{a.pan_masked}</td>
                <td>{a.upi_masked}</td>
                <td>{a.dp_ver_status && !a.dry_run ? <Badge value={a.dp_ver_status} label={DP[a.dp_ver_status]} /> : '—'}</td>
                <td className="r">{num(a.allotted_quantity)}</td>
                <td className="nowrap">{when(a.created_at)}</td>
              </tr>
            ))}
            {d && d.items.length === 0 && (
              <tr className="empty"><td colSpan={11}>No applications match these filters.</td></tr>
            )}
            {!d && list.loading && <tr className="empty"><td colSpan={11}>Loading…</td></tr>}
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
      {open && <Detail id={open} onClose={() => setOpen(null)} onChanged={list.reload} />}
    </Page>
  )
}

function Detail({ id, onClose, onChanged }: { id: string; onClose: () => void; onChanged: () => void }) {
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
    if (name === 'cancel' && !confirm(`Cancel application ${a?.application_number}? If it is already at NSE, the bids are withdrawn there. This cannot be undone.`)) return
    setBusy(name)
    setFailed('')
    try {
      await api<AppDetail>(`/admin/applications/${id}/${name}`, { method: 'POST' })
      if (name === 'refresh') setWait(60)
    } catch (e) {
      setFailed((e as Error).message)
    } finally {
      setBusy('')
      one.reload()
      onChanged()
    }
  }
  useEffect(() => {
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    addEventListener('keydown', esc)
    return () => removeEventListener('keydown', esc)
  }, [onClose])

  const rows: [string, React.ReactNode][] = a
    ? [
        ['User', a.user_name ?? '—'],
        ['User email', a.user_email ?? '—'],
        ['IPO', `${a.company_name} (${a.symbol})`],
        ['Category', a.ca_code],
        ['Amount', rupees(a.amount)],
        ['PAN', a.pan_masked],
        ['UPI', a.upi_masked],
        ['NSE status', a.nse_status ?? '—'],
        ['NSE reason', a.nse_reason ? `${a.nse_reason}${a.nse_reason_code != null ? ` (${a.nse_reason_code})` : ''}` : '—'],
        ['Fail code', a.fail_code ?? '—'],
        ['DP verification', a.dp_ver_status ? `${DP[a.dp_ver_status]}${a.dp_ver_reason ? ` · ${a.dp_ver_reason}` : ''}` : '—'],
        ['UPI mandate', a.upi_payment_status != null ? `${a.upi_payment_status}${a.upi_pay_reason ? ` · ${a.upi_pay_reason}` : ''}` : '—'],
        ['UPI amount blocked', rupees(a.upi_amt_blocked)],
        ['Allotment', a.allotted_quantity != null ? `${num(a.allotted_quantity)} shares at ${rupees(a.allotment_price)}` : '—'],
        ['Queued for', a.queued_for ?? '—'],
        ['Sent to NSE', when(a.sent_at)],
        ['Last NSE check', when(a.nse_checked_at)],
        ['Cancel requested', when(a.cancel_requested_at)],
        ['Applied', when(a.created_at)],
        ['Updated', when(a.updated_at)],
        ['User ID', <span className="mono small">{a.user_id}</span>],
      ]
    : []

  return (
    <div className="overlay" onClick={onClose}>
      <aside className="drawer" onClick={(e) => e.stopPropagation()} role="dialog" aria-label="Application detail">
        <header className="pagehead">
          <div>
            <h2 className="mono">{a?.application_number ?? 'Application'}</h2>
            {a && <><Badge value={a.status} /> {a.dry_run && <Badge value="dry" label="dry run" />}</>}
          </div>
          <div className="row">
            {a && !a.dry_run && (a.status === 'pending' || a.status === 'submitted') && (
              <span title={wait > 0 ? `Refreshed just now. Available again in ${wait}s (once a minute per application).` : 'Ask NSE for the latest status of this application.'}>
                <button onClick={() => act('refresh')} disabled={!!busy || wait > 0}>
                  {busy === 'refresh' ? 'Checking…' : wait > 0 ? `Refresh from NSE (${wait}s)` : 'Refresh from NSE'}
                </button>
              </span>
            )}
            {a && (a.status === 'queued' || a.status === 'submitted') && (
              <button className="danger" onClick={() => act('cancel')} disabled={!!busy}>{busy === 'cancel' ? 'Cancelling…' : 'Cancel application'}</button>
            )}
            <button onClick={onClose}>Close</button>
          </div>
        </header>
        {failed && <ErrorBox message={failed} />}
        {one.error && <ErrorBox message={one.error} onRetry={one.reload} />}
        {!a && one.loading && <p className="sub">Loading…</p>}
        {a && (
          <>
            <dl className="kv">
              {rows.map(([k, v]) => (
                <div key={k}><dt>{k}</dt><dd>{v}</dd></div>
              ))}
            </dl>
            <h3>Bids</h3>
            <div className="card tablewrap">
              <table>
                <thead>
                  <tr><th>#</th><th className="r">Qty</th><th className="r">Price</th><th className="r">Amount</th><th>NSE bid ref</th><th>Remark</th><th>Status</th></tr>
                </thead>
                <tbody>
                  {a.bids.map((b) => (
                    <tr key={b.bid_no} className="static">
                      <td>{b.bid_no}</td>
                      <td className="r">{num(b.quantity)}</td>
                      <td className="r">{b.at_cut_off ? 'Cut-off' : rupees(b.price)}</td>
                      <td className="r">{rupees(b.amount)}</td>
                      <td className="mono">{b.bid_reference_number ?? '—'}</td>
                      <td className="mono">{b.remark ?? '—'}</td>
                      <td>{b.status ? <Badge value={b.status} /> : '—'}{b.reason && <div className="sub">{b.reason}</div>}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <h3>History</h3>
            {a.events.length === 0 && <p className="sub">No events recorded.</p>}
            <ol className="events">
              {a.events.map((e) => (
                <li key={e.id}>
                  <div className="row">
                    <strong>{e.kind}</strong>
                    {e.http_status != null && <span className="sub">HTTP {e.http_status}</span>}
                    <span className="sub grow r">{when(e.created_at)}</span>
                  </div>
                  {Object.keys(e.payload).length > 0 && <pre>{JSON.stringify(e.payload, null, 2)}</pre>}
                </li>
              ))}
            </ol>
          </>
        )}
      </aside>
    </div>
  )
}
