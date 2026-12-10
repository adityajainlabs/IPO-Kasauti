import { Activity, RefreshCw } from 'lucide-react'
import { useMemo } from 'react'
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { api, type App, type AppList, type Ipo } from './api'
import { Avatar, EmptyState, ErrorBox, KpiCard, Page, Pill, Skeleton, clock, day, num, rupees, useLoad } from './ui'

const MAX = 1000
const DAYS = 14
const STATUS: [string, string, string][] = [
  ['submitted', 'Submitted', 'var(--pos)'], ['pending', 'Pending', 'var(--warn)'], ['submitting', 'Submitting', 'var(--warn)'],
  ['queued', 'Queued', 'var(--info)'], ['failed', 'Failed', 'var(--neg)'], ['cancelled', 'Cancelled', 'var(--mut)'],
]

const istDay = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Kolkata' }) // YYYY-MM-DD
const label = new Intl.DateTimeFormat('en-IN', { day: 'numeric', month: 'short', timeZone: 'Asia/Kolkata' })

/** Wahi list API jo Applications page use karta hai: sabse naye MAX applications, 200 ki kishton me. */
async function latest() {
  const items: App[] = []
  let total = 0
  let counts: Record<string, number> = {}
  for (let off = 0; off < MAX; off += 200) {
    const r = await api<AppList>('/admin/applications?' + new URLSearchParams({ ipo_id: '', user_id: '', status: '', q: '', limit: '200', offset: String(off) }))
    items.push(...r.items)
    total = r.total
    counts = r.counts
    if (items.length >= r.total || r.items.length === 0) break
  }
  return { items, total, counts }
}

export function Overview({ ipos }: { ipos: Ipo[] }) {
  const load = useLoad(latest, [])
  const d = load.data
  const logos = useMemo(() => new Map(ipos.map((i) => [i.id, i.logo_url])), [ipos])

  const stats = useMemo(() => {
    if (!d) return undefined
    // Dry run asli application nahi hai; ginti aur rakam me nahi.
    const real = d.items.filter((a) => !a.dry_run)
    const today = istDay.format(new Date())
    const todays = real.filter((a) => istDay.format(new Date(a.created_at)) === today)
    const perDay = new Map<string, number>()
    for (const a of real) {
      const k = istDay.format(new Date(a.created_at))
      perDay.set(k, (perDay.get(k) ?? 0) + 1)
    }
    const days = Array.from({ length: DAYS }, (_, n) => {
      const t = new Date(Date.now() - (DAYS - 1 - n) * 86400000)
      return { day: label.format(t), count: perDay.get(istDay.format(t)) ?? 0 }
    })
    return { todayCount: todays.length, todayAmount: todays.reduce((s, a) => s + a.amount, 0), days }
  }, [d])

  const c = d?.counts
  const all = c ? Object.values(c).reduce((a, b) => a + b, 0) : 0
  const top = c ? Math.max(1, ...STATUS.map(([k]) => c[k] ?? 0)) : 1
  const openIpos = ipos.filter((i) => i.status === 'open').length
  const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches

  return (
    <Page title="Overview"
      actions={<button className="icon" onClick={load.reload} disabled={load.loading} aria-label="Refresh" title="Refresh"><RefreshCw size={16} /></button>}>
      {load.error && <ErrorBox message={load.error} onRetry={load.reload} />}
      <div className="kpis">
        <KpiCard label="Applications today" value={stats?.todayCount} hint="Since midnight IST" />
        <KpiCard label="Amount today" value={stats?.todayAmount} format={rupees} hint="Dry runs not counted" />
        <KpiCard label="Submitted" value={c && (c.submitted ?? 0)} color="var(--pos)" hint="All time, accepted by NSE" />
        <KpiCard label="Failed or cancelled" value={c && (c.failed ?? 0) + (c.cancelled ?? 0)} color="var(--neg)"
          hint={c ? `${num(c.failed ?? 0)} failed · ${num(c.cancelled ?? 0)} cancelled` : undefined} />
        <KpiCard label="Open IPOs" value={ipos.length || d ? openIpos : undefined} hint={`${num(ipos.length)} in the list`} />
      </div>

      <div className="split">
        <section className="card panel" aria-labelledby="ch-day">
          <h2 id="ch-day">Applications per day</h2>
          <p className="sub">Last {DAYS} days, IST</p>
          <div className="chart">
            {!stats ? <Skeleton h={220} /> : (
              <ResponsiveContainer width="100%" height={220}>
                <BarChart data={stats.days} margin={{ top: 8, right: 4, bottom: 0, left: -18 }} accessibilityLayer>
                  <CartesianGrid vertical={false} stroke="var(--line)" />
                  <XAxis dataKey="day" tickLine={false} axisLine={{ stroke: 'var(--line)' }} tick={{ fill: 'var(--mut)', fontSize: 11.5 }} interval="preserveStartEnd" minTickGap={16} />
                  <YAxis allowDecimals={false} tickLine={false} axisLine={false} tick={{ fill: 'var(--mut)', fontSize: 11.5 }} width={48} />
                  <Tooltip cursor={{ fill: 'var(--surf2)' }} isAnimationActive={false}
                    content={({ active, payload }) => active && payload?.[0] ? (
                      <div className="tip"><b>{num(payload[0].payload.count)}</b> applications<span>{payload[0].payload.day}</span></div>
                    ) : null} />
                  <Bar dataKey="count" name="Applications" fill="var(--acc)" radius={[4, 4, 0, 0]} maxBarSize={28} isAnimationActive={!reduced} animationDuration={250} />
                </BarChart>
              </ResponsiveContainer>
            )}
          </div>
          <p className="sub note">Based on the latest {num(MAX)} applications{d && d.total > d.items.length ? ` (of ${num(d.total)})` : ''}.</p>
          {stats && (
            <table className="sr">
              <caption>Applications per day</caption>
              <tbody>{stats.days.map((x) => <tr key={x.day}><th scope="row">{x.day}</th><td>{x.count}</td></tr>)}</tbody>
            </table>
          )}
        </section>

        <section className="card panel" aria-labelledby="ch-status">
          <h2 id="ch-status">Status breakdown</h2>
          <p className="sub">All {c ? num(all) : ''} applications</p>
          <ul className="hbars">
            {STATUS.map(([k, name, color]) => {
              const n = c?.[k] ?? 0
              return (
                <li key={k}>
                  <span className="k"><i style={{ background: color }} />{name}</span>
                  <span className="track"><span style={{ width: c ? `${(100 * n) / top}%` : 0, background: color }} /></span>
                  <span className="v">{c ? num(n) : <Skeleton w={24} />}</span>
                  <span className="p sub">{c && all ? `${Math.round((100 * n) / all)}%` : ''}</span>
                </li>
              )
            })}
          </ul>
        </section>
      </div>

      <section className="card panel" aria-labelledby="recent">
        <h2 id="recent">Recent activity</h2>
        <ul className="activity">
          {d?.items.slice(0, 8).map((a) => (
            <li key={a.id}>
              <a href={`/applications?open=${a.id}`}>
                <Avatar name={a.symbol || a.company_name} src={logos.get(a.ipo_id)} size={32} square />
                <span className="t">
                  <span className="strong">{a.user_name ?? a.user_email ?? a.user_id.slice(0, 8)}</span> applied to {a.company_name}
                  <span className="sub"><span className="mono">{a.application_number}</span> · {rupees(a.amount)}</span>
                </span>
                <Pill value={a.status} />
                <time className="sub" dateTime={a.created_at}>{day(a.created_at)}, {clock(a.created_at)}</time>
              </a>
            </li>
          ))}
          {!d && load.loading && Array.from({ length: 5 }, (_, i) => <li key={i} className="sk"><Skeleton w={32} h={32} /><Skeleton w="45%" /></li>)}
        </ul>
        {d && d.items.length === 0 && <EmptyState icon={<Activity size={24} />} title="Nothing yet" body="New applications show up here." />}
      </section>
    </Page>
  )
}
