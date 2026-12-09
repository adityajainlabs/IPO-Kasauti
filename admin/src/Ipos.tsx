import { useState } from 'react'
import { api, ApiError, type Ipo } from './api'
import { Badge, ErrorBox, Page, num } from './ui'

export function Ipos({ ipos, error, loading, reload, showApps }: {
  ipos: Ipo[]; error?: string; loading: boolean; reload: () => void; showApps: (ipoId: string) => void
}) {
  const [edit, setEdit] = useState<Ipo | null>(null)
  return (
    <Page title="IPOs, logos and number series" actions={<button onClick={reload} disabled={loading}>{loading ? 'Loading…' : 'Refresh'}</button>}>
      <p className="sub lead">
        Set the application number range the merchant banker gave for each IPO. Every new application takes the next
        number, and the same number goes to NSE as the application number and in the bid remark.
      </p>
      {error && <ErrorBox message={error} onRetry={reload} />}
      <div className="card tablewrap">
        <table>
          <thead>
            <tr>
              <th>IPO</th><th>Status</th><th>Bidding</th><th className="r">Applications</th><th className="r">Submitted</th>
              <th className="r">Queued</th><th>Number series</th><th className="r">Used</th><th>Next number</th><th></th>
            </tr>
          </thead>
          <tbody>
            {ipos.map((i) => (
              <tr key={i.id} className="static">
                <td>
                  <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
                    {i.logo_url && <img src={i.logo_url} alt="" width={28} height={28} style={{ objectFit: 'contain', borderRadius: 6, flex: 'none' }} />}
                    <div>{i.company_name}<div className="sub">{i.symbol ?? 'No symbol yet'}</div></div>
                  </div>
                </td>
                <td><Badge value={i.status} /></td>
                <td className="nowrap">{i.open_date ?? '—'} to {i.close_date ?? '—'}</td>
                <td className="r"><button className="link" onClick={() => showApps(i.id)}>{num(i.real_applications)}</button></td>
                <td className="r">{num(i.submitted_applications)}</td>
                <td className="r">{num(i.queued_applications)}</td>
                <td className="mono">
                  {i.series ? `${i.series.start} – ${i.series.end}` : <span className="sub">None · prefix {i.effective_prefix ?? '—'}</span>}
                </td>
                <td className="r">
                  {i.series && (
                    <>
                      {num(i.series.used)} / {num(i.series.total)}
                      <div className="bar"><span style={{ width: `${Math.min(100, (100 * i.series.used) / i.series.total)}%` }} /></div>
                    </>
                  )}
                </td>
                <td className="mono">{i.series ? i.series.next ?? <Badge value="failed" label="used up" /> : '—'}</td>
                <td className="r"><button onClick={() => setEdit(i)}>Edit</button></td>
              </tr>
            ))}
            {ipos.length === 0 && <tr className="empty"><td colSpan={10}>{loading ? 'Loading…' : 'No IPOs yet.'}</td></tr>}
          </tbody>
        </table>
      </div>
      {edit && <Numbering ipo={edit} onClose={() => setEdit(null)} onSaved={() => { setEdit(null); reload() }} />}
    </Page>
  )
}

const LOGO_TYPES = ['image/png', 'image/jpeg', 'image/webp', 'image/svg+xml']
const LOGO_MAX = 500 * 1024

/** Ek IPO ki series, prefix, logo aur website badalne ka dialog. */
function Numbering({ ipo, onClose, onSaved }: { ipo: Ipo; onClose: () => void; onSaved: () => void }) {
  const [start, setStart] = useState(ipo.series?.start ?? '')
  const [end, setEnd] = useState(ipo.series?.end ?? '')
  const [prefix, setPrefix] = useState(ipo.application_number_prefix ?? '')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [website, setWebsite] = useState(ipo.company_website ?? '')
  const clean = (v: string) => v.toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, 16)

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
    if (what === 'remove' && !confirm(`Remove the number series for ${ipo.company_name}? New applications go back to the prefix numbering.`)) return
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
      setBusy(false)
    }
  }

  return (
    <div className="overlay center" onClick={onClose}>
      <div className="modal" onClick={(e) => e.stopPropagation()} role="dialog" aria-label="IPO settings">
        <h2>{ipo.company_name}</h2>
        {error && <ErrorBox message={error} />}
        <h3>Logo</h3>
        <div className="row">
          {ipo.logo_url && <img src={ipo.logo_url} alt="Current logo" width={48} height={48} style={{ objectFit: 'contain', borderRadius: 8 }} />}
          <label>PNG, JPG, WebP or SVG, up to 500 KB
            <input type="file" accept={LOGO_TYPES.join(',')} onChange={(e) => pick(e.target.files?.[0] ?? null)} />
          </label>
          <button className="primary" disabled={busy || !file} onClick={() => run('logo')}>{ipo.logo_url ? 'Replace logo' : 'Upload logo'}</button>
        </div>
        <h3>Company website</h3>
        <div className="row">
          <label>Website
            <input value={website} onChange={(e) => setWebsite(e.target.value)} placeholder="https://www.example.com" maxLength={200} />
          </label>
          <button disabled={busy || website.trim() === (ipo.company_website ?? '')} onClick={() => run('website')}>
            {website.trim() ? 'Save website' : 'Remove website'}
          </button>
        </div>
        <h3>Number series</h3>
        <p className="sub">Changes apply to new applications only. Numbers already given out never change.</p>
        <div className="row">
          <label>First number<input className="mono" value={start} onChange={(e) => setStart(clean(e.target.value))} placeholder="JBL121690001" /></label>
          <label>Last number<input className="mono" value={end} onChange={(e) => setEnd(clean(e.target.value))} placeholder="JBL121691001" /></label>
        </div>
        <div className="row">
          <button className="primary" disabled={busy || !start || !end} onClick={() => run('series')}>Save series</button>
          {ipo.series && <button className="danger" disabled={busy} onClick={() => run('remove')}>Remove series</button>}
        </div>
        <h3>Prefix (used when there is no series, or it runs out)</h3>
        <div className="row">
          <label>Prefix
            <input className="mono" value={prefix} onChange={(e) => setPrefix(e.target.value.toUpperCase().replace(/[^A-Z]/g, '').slice(0, 4))}
              placeholder={ipo.effective_prefix ?? 'Default'} />
          </label>
          <button disabled={busy || prefix === (ipo.application_number_prefix ?? '')} onClick={() => run('prefix')}>
            {prefix ? 'Save prefix' : 'Use default prefix'}
          </button>
        </div>
        <div className="row end"><button onClick={onClose}>Close</button></div>
      </div>
    </div>
  )
}
