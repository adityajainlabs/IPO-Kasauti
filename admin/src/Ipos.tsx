import { Building2, ExternalLink, ImageUp, RefreshCw, Settings2 } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { api, ApiError, type Ipo } from './api'
import { Avatar, EmptyState, ErrorBox, Inspector, Page, Pill, SearchField, Skeleton, confirmSheet, layerOpen, num, toast } from './ui'

export function Ipos({ ipos, error, loading, reload, showApps }: {
  ipos: Ipo[]; error?: string; loading: boolean; reload: () => void; showApps: (ipoId: string) => void
}) {
  const [edit, setEdit] = useState<string | null>(null)
  const [f, setF] = useState('')
  const sel = ipos.find((i) => i.id === edit)
  const shown = ipos.filter((i) => `${i.company_name} ${i.symbol ?? ''}`.toLowerCase().includes(f.trim().toLowerCase()))

  useEffect(() => {
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && !layerOpen() && setEdit(null)
    addEventListener('keydown', esc)
    return () => removeEventListener('keydown', esc)
  }, [])

  return (
    <Page title="IPOs & series"
      actions={<button className="icon" onClick={reload} disabled={loading} aria-label="Refresh" title="Refresh"><RefreshCw size={16} /></button>}
      inspector={sel && (
        <Inspector label="IPO settings" title={sel.company_name} onClose={() => setEdit(null)}>
          {/* Save ke baad naya data aaye to form usi se dobara bane. */}
          <Settings key={[sel.id, sel.logo_url, sel.company_website, sel.application_number_prefix, sel.series?.start, sel.series?.end].join('|')} ipo={sel} onSaved={reload} />
        </Inspector>
      )}>
      <p className="sub lead">
        Set the application number range the merchant banker gave for each IPO. Every new application takes the next
        number, and the same number goes to NSE as the application number and in the bid remark.
      </p>
      <div className="controls">
        <SearchField label="Find an IPO" placeholder="Company or symbol" value={f} onChange={setF} onSubmit={() => undefined} onClear={() => setF('')} />
      </div>
      {error && <ErrorBox message={error} onRetry={reload} />}
      <div className="ipogrid" aria-busy={loading}>
        {shown.map((i) => (
          <article key={i.id} className={`card ipocard${edit === i.id ? ' on' : ''}`}>
            <header>
              <Avatar name={i.symbol ?? i.company_name} src={i.logo_url} size={44} square />
              <div className="t">
                <h2 title={i.company_name}>{i.company_name}</h2>
                <div className="sub">{i.symbol ?? 'No symbol yet'}</div>
              </div>
              <Pill value={i.status} />
            </header>
            <div className="sub">Bidding {i.open_date ?? '—'} to {i.close_date ?? '—'}</div>
            <dl className="stats">
              <div><dt>Applications</dt><dd><button className="link" onClick={() => showApps(i.id)} aria-label={`${num(i.real_applications)} applications, view them`}>{num(i.real_applications)}</button></dd></div>
              <div><dt>Submitted</dt><dd>{num(i.submitted_applications)}</dd></div>
              <div><dt>Queued</dt><dd>{num(i.queued_applications)}</dd></div>
            </dl>
            <div className="series">
              {i.series ? (
                <>
                  <div className="row"><span className="mono">{i.series.start} – {i.series.end}</span><span className="grow" /><span className="sub">{num(i.series.used)} / {num(i.series.total)} used</span></div>
                  <div className="bar" role="progressbar" aria-label="Series used" aria-valuemin={0} aria-valuemax={i.series.total} aria-valuenow={i.series.used}>
                    <span style={{ width: `${Math.min(100, (100 * i.series.used) / i.series.total)}%` }} />
                  </div>
                  <div className="sub">Next number {i.series.next ? <span className="mono">{i.series.next}</span> : <Pill value="failed" label="used up" />}</div>
                </>
              ) : (
                <div className="sub">No number series · prefix <span className="mono">{i.effective_prefix ?? '—'}</span></div>
              )}
            </div>
            <footer>
              {i.company_website && <a className="sub ext" href={i.company_website} target="_blank" rel="noreferrer noopener"><ExternalLink size={13} />Website</a>}
              <span className="grow" />
              <button onClick={() => setEdit(i.id)} aria-label={`Settings for ${i.company_name}`}><Settings2 size={15} />Settings</button>
            </footer>
          </article>
        ))}
        {ipos.length === 0 && loading && Array.from({ length: 6 }, (_, k) => (
          <div key={k} className="card ipocard"><header><Skeleton w={44} h={44} /><div className="t"><Skeleton w={150} h={14} /></div></header><Skeleton h={12} /><Skeleton w="60%" h={12} /><Skeleton h={12} /></div>
        ))}
      </div>
      {!loading && shown.length === 0 && (
        <div className="card"><EmptyState icon={<Building2 size={24} />} title={ipos.length ? 'No IPO matches' : 'No IPOs yet'} body={ipos.length ? 'Try another company or symbol.' : 'IPOs appear here after the next sync.'} /></div>
      )}
    </Page>
  )
}

const LOGO_TYPES = ['image/png', 'image/jpeg', 'image/webp', 'image/svg+xml']
const LOGO_MAX = 500 * 1024
const SAVED = { series: 'Number series saved', remove: 'Number series removed', prefix: 'Prefix saved', logo: 'Logo uploaded', website: 'Website saved' }

/** Ek IPO ki series, prefix, logo aur website badalne ka form (inspector me). */
function Settings({ ipo, onSaved }: { ipo: Ipo; onSaved: () => void }) {
  const [start, setStart] = useState(ipo.series?.start ?? '')
  const [end, setEnd] = useState(ipo.series?.end ?? '')
  const [prefix, setPrefix] = useState(ipo.application_number_prefix ?? '')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [over, setOver] = useState(false)
  const [website, setWebsite] = useState(ipo.company_website ?? '')
  const input = useRef<HTMLInputElement>(null)
  const clean = (v: string) => v.toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, 16)
  const preview = useMemo(() => (file ? URL.createObjectURL(file) : null), [file])
  useEffect(() => () => { if (preview) URL.revokeObjectURL(preview) }, [preview])

  function pick(f: File | null) {
    setError('')
    if (f && !LOGO_TYPES.includes(f.type)) {
      setError('The logo must be a PNG, JPG, WebP or SVG file.')
      f = null
    } else if (f && f.size > LOGO_MAX) {
      setError('The logo must be 500 KB or smaller.')
      f = null
    }
    setFile(f)
  }

  async function run(what: 'series' | 'remove' | 'prefix' | 'logo' | 'website') {
    if (what === 'remove' && !(await confirmSheet({
      title: `Remove the number series for ${ipo.company_name}?`, body: 'New applications go back to the prefix numbering.', confirm: 'Remove series', danger: true,
    }))) return
    setBusy(true)
    setError('')
    try {
      if (what === 'logo') {
        await api(`/admin/ipos/${ipo.id}/logo`, { method: 'PUT', file: file! })
      } else if (what === 'website') {
        await api(`/admin/ipos/${ipo.id}/website`, { method: 'PUT', body: { company_website: website.trim() || null } })
      } else if (what === 'prefix') {
        await api(`/admin/ipos/${ipo.id}/settings`, { method: 'PUT', body: { application_number_prefix: prefix || null } })
      } else {
        const body = what === 'remove' ? { start: null, end: null } : { start, end }
        await api(`/admin/ipos/${ipo.id}/series`, { method: 'PUT', body })
      }
      toast(SAVED[what])
      if (what === 'logo') setFile(null)
      onSaved()
    } catch (e) {
      const invalid = e instanceof ApiError && e.status === 422
      setError(
        !invalid ? (e as Error).message
          : what === 'logo' ? 'This file is not a valid PNG, JPG, WebP or SVG image. SVG files with scripts are not accepted.'
          : what === 'website' ? 'Enter the full address starting with https://, like https://www.example.com.'
          : what === 'prefix' ? 'A prefix is 1 to 4 capital letters, like KAS.'
          : 'Use the same letters and the same number of digits in both, at most 16 characters, with the last number not below the first. Example: JBL121690001 and JBL121691001.',
      )
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="form">
      {error && <ErrorBox message={error} />}
      <h3>Logo</h3>
      <div className={`dropzone${over ? ' over' : ''}`}
        onDragOver={(e) => { e.preventDefault(); setOver(true) }} onDragLeave={() => setOver(false)}
        onDrop={(e) => { e.preventDefault(); setOver(false); pick(e.dataTransfer.files?.[0] ?? null) }}>
        <Avatar name={ipo.symbol ?? ipo.company_name} src={preview ?? ipo.logo_url} size={64} square />
        <div className="t">
          <div className="strong">{file ? file.name : 'Drop a logo here'}</div>
          <div className="sub">{file ? `${Math.max(1, Math.round(file.size / 1024))} KB · preview, not uploaded yet` : 'PNG, JPG, WebP or SVG, up to 500 KB'}</div>
          <div className="row">
            <button onClick={() => input.current?.click()}><ImageUp size={15} />Choose file</button>
            {file && <button className="ghost" onClick={() => pick(null)}>Discard</button>}
          </div>
        </div>
        <input ref={input} className="sr" type="file" tabIndex={-1} aria-label="Logo file" accept={LOGO_TYPES.join(',')}
          onChange={(e) => { pick(e.target.files?.[0] ?? null); e.target.value = '' }} />
      </div>
      <button className="primary" disabled={busy || !file} onClick={() => run('logo')}>{ipo.logo_url ? 'Replace logo' : 'Upload logo'}</button>

      <h3>Company website</h3>
      <label>Website
        <input value={website} onChange={(e) => setWebsite(e.target.value)} placeholder="https://www.example.com" maxLength={200} inputMode="url" />
      </label>
      <button disabled={busy || website.trim() === (ipo.company_website ?? '')} onClick={() => run('website')}>
        {website.trim() ? 'Save website' : 'Remove website'}
      </button>

      <h3>Number series</h3>
      <p className="sub">Changes apply to new applications only. Numbers already given out never change.</p>
      <div className="pair">
        <label>First number<input className="mono" value={start} onChange={(e) => setStart(clean(e.target.value))} placeholder="JBL121690001" /></label>
        <label>Last number<input className="mono" value={end} onChange={(e) => setEnd(clean(e.target.value))} placeholder="JBL121691001" /></label>
      </div>
      <div className="row">
        <button className="primary" disabled={busy || !start || !end} onClick={() => run('series')}>Save series</button>
        {ipo.series && <button className="danger" disabled={busy} onClick={() => run('remove')}>Remove series</button>}
      </div>

      <h3>Prefix</h3>
      <p className="sub">Used when there is no series, or it runs out.</p>
      <label>Prefix
        <input className="mono" value={prefix} onChange={(e) => setPrefix(e.target.value.toUpperCase().replace(/[^A-Z]/g, '').slice(0, 4))}
          placeholder={ipo.effective_prefix ?? 'Default'} />
      </label>
      <button disabled={busy || prefix === (ipo.application_number_prefix ?? '')} onClick={() => run('prefix')}>
        {prefix ? 'Save prefix' : 'Use default prefix'}
      </button>
    </div>
  )
}
