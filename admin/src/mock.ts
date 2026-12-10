// Sirf local preview ke liye (VITE_MOCK=1 ke saath `npm run dev`). Saara data nakli hai; production build me ye file nahi jaati.
import type { App, AppDetail, Audit, Ipo, JobRun, JobsOverview, User } from './api'

const MOCK_MARK = 'MOCK-PREVIEW-DATA'
const now = Date.now()
const ago = (min: number) => new Date(now - min * 60000).toISOString()

const ipos: Ipo[] = [
  ['Saffron Kettle Foods Ltd', 'SAFFRONK', 'open'], ['Nimbus Rail Components Ltd', 'NIMBUSRL', 'open'], ['Banyan Solar Grid Ltd', 'BANYANSG', 'open'],
  ['Peacock Looms Ltd', 'PEACOCKL', 'upcoming'], ['Tamarind Health Labs Ltd', 'TAMARIND', 'closed'],
].map(([company_name, symbol, status], i) => ({
  id: `00000000-0000-4000-8000-00000000000${i + 1}`, company_name, symbol, status, open_date: '2026-12-08', close_date: '2026-12-11',
  application_number_prefix: null, effective_prefix: `9${i}`, real_applications: 40 - i * 7, submitted_applications: 30 - i * 6, queued_applications: i,
  series: i < 2 ? { start: '90000001', end: '90001000', next: '90000041', total: 1000, used: 40, remaining: 960 } : null, logo_url: null, company_website: null,
}))

const people = ['Meera Kulkarni', 'Arjun Bhatt', 'Farah Siddiqui', 'Dev Malhotra', 'Lakshmi Iyer', 'Kabir Anand', 'Tanvi Deshpande', 'Rohan Pillai', 'Isha Chatterjee', 'Vikram Sethi', 'Naina Kapoor', 'Om Trivedi']
const statuses = ['submitted', 'submitted', 'submitted', 'pending', 'submitted', 'failed', 'queued', 'submitted', 'cancelled', 'submitted', 'submitting', 'submitted', 'failed', 'submitted']
const failReasons = ['Invalid UPI ID', 'PAN and DP ID do not match', 'Duplicate application for this PAN']

const apps: App[] = Array.from({ length: 137 }, (_, n) => {
  const ipo = ipos[n % 4 === 3 ? 4 : n % 3]
  const name = people[n % people.length]
  const status = statuses[n % statuses.length]
  const lots = 1 + (n % 4)
  const amount = lots * [14850, 14960, 14700][n % 3]
  const sent = status === 'submitted' || status === 'pending' || (status === 'cancelled' && n % 2 === 0) || (status === 'failed' && n % 2 === 0)
  const created = 7 + n * 43
  const first = name.split(' ')[0].toLowerCase()
  return {
    id: `10000000-0000-4000-8000-${String(n).padStart(12, '0')}`, user_id: `20000000-0000-4000-8000-${String(n % people.length).padStart(12, '0')}`,
    user_email: `${first}@example.com`, user_name: name, ipo_id: ipo.id, company_name: ipo.company_name, symbol: ipo.symbol!,
    application_number: `9${n % 3}${String(41 - (n % 41)).padStart(6, '0')}${n % 10}`, status, dry_run: n % 17 === 9, ca_code: 'RETAIL', amount, quantity: lots * 30,
    pan_masked: 'XXXXXX' + String(1000 + ((n * 37) % 9000)) .slice(0, 3) + 'KFPZQ'[n % 5], upi_masked: `${first.slice(0, 2)}****@okmock`,
    fail_code: status === 'failed' && !sent ? 'nse_rejected' : null, queued_for: status === 'queued' ? '2026-12-11' : null, sent_at: sent ? ago(created - 2) : null,
    nse_status: sent ? (status === 'failed' ? 'failed' : 'success') : null, nse_reason_code: status === 'failed' ? 30 + (n % 3) : null,
    nse_reason: status === 'failed' ? failReasons[n % 3] : status === 'pending' ? 'Waiting for the investor to approve the UPI mandate' : null,
    nse_checked_at: sent ? ago(Math.max(1, created - 30)) : null, dp_ver_status: sent ? (status === 'failed' ? 'F' : status === 'pending' ? 'P' : 'S') : null, dp_ver_reason: null,
    upi_payment_status: status === 'submitted' ? 1 : null, upi_pay_reason: null, upi_amt_blocked: status === 'submitted' && n % 5 !== 0 ? amount : null,
    allotted_quantity: status === 'submitted' && ipo.status === 'closed' ? (n % 2 ? 30 : 0) : null, allotment_price: status === 'submitted' && ipo.status === 'closed' ? 495 : null,
    allotment_checked_at: status === 'submitted' && ipo.status === 'closed' ? ago(90) : null, cancel_requested_at: status === 'cancelled' ? ago(created - 20) : null,
    created_at: ago(created), updated_at: ago(Math.max(1, created - 30)),
  }
})

const detail = (a: App): AppDetail => ({
  ...a,
  bids: [{
    bid_no: 1, activity_type: 'new', bid_reference_number: a.sent_at ? '26120900' + a.application_number.slice(-4) : null, quantity: a.quantity ?? 30, at_cut_off: true, price: null,
    amount: a.amount, status: a.sent_at ? (a.status === 'failed' ? 'failed' : 'success') : null, reason_code: null, reason: null, remark: 'mock-' + a.application_number.slice(-4),
  }],
  events: [
    { id: 1, kind: 'created', http_status: null, payload: {}, created_at: a.created_at },
    ...(a.sent_at ? [{ id: 2, kind: 'nse_submit', http_status: 200, payload: { symbol: a.symbol, status: a.nse_status, note: MOCK_MARK }, created_at: a.sent_at }] : []),
    ...(a.nse_checked_at ? [{ id: 3, kind: 'nse_status', http_status: 200, payload: { appdpstatus: a.dp_ver_status, apppaystatus: a.upi_payment_status }, created_at: a.nse_checked_at }] : []),
  ],
})

const users: User[] = people.map((name, n) => ({
  id: `20000000-0000-4000-8000-${String(n).padStart(12, '0')}`, email: `${name.split(' ')[0].toLowerCase()}@example.com`, name, created_at: ago(9000 + n * 700), last_sign_in_at: ago(30 + n * 90),
  applications: apps.filter((a) => a.user_name === name).length, submitted: apps.filter((a) => a.user_name === name && a.status === 'submitted').length, last_applied_at: ago(7 + n * 43),
}))

const run = (job: string, n: number, status: JobRun['status']): JobRun => ({
  id: `30000000-0000-4000-8000-00000000000${n}`, job, trigger: n % 2 ? 'schedule' : 'manual', triggered_by: n % 2 ? null : 'a***@example.com', started_at: ago(n * 55),
  finished_at: ago(n * 55 - 1), status, summary: { checked: 12, changed: n }, error: status === 'failed' ? 'mock failure' : null,
})
const jobs: JobsOverview = {
  now: new Date(now).toISOString(), manual_cooldown_seconds: 300,
  jobs: ['sync', 'allotment'].map((job, i) => ({ job, manual: true, running: false, schedule: 'Every 30 minutes, 09:00 to 19:00 IST', next_at: ago(-20), last: run(job, i + 1, 'success'), cooldown_seconds: 0, blocked: '' })),
  reconciler: { enabled: true, watching: 3, every_seconds: 60, last_tick_at: ago(1), last_checked: 3, last_settled: 1 },
  queue: { enabled: true, queued: apps.filter((a) => a.status === 'queued').length, next_send_on: '2026-12-11' },
  session: { last_login_at: ago(42), logins_today: 3, failures_24h: 0, failure_counter: 0, manual_blocked: false },
}
const audit: Audit[] = Array.from({ length: 6 }, (_, n) => ({
  id: n + 1, at: ago(200 + n * 600), admin_email: 'a***@example.com', action: n % 2 ? 'series.set' : 'prefix.set', ipo_id: ipos[n % 3].id, old_value: null, new_value: n % 2 ? '90000001-90001000' : `9${n}`,
}))

function handle(path: string, q: URLSearchParams, method: string): unknown {
  if (path === '/me') return { email_masked: 'a***@example.com', is_admin: true }
  if (path === '/admin/ipos') return ipos
  if (path === '/admin/users') return { items: users, total: users.length }
  if (path === '/admin/audit') return audit
  if (path === '/admin/jobs') return jobs
  if (path === '/admin/jobs/runs') return { items: [1, 2, 3, 4].map((n) => run(n % 2 ? 'sync' : 'allotment', n, n === 3 ? 'failed' : 'success')), next_cursor: null }
  if (path === '/admin/applications') {
    const term = (q.get('q') ?? '').toLowerCase()
    const base = apps.filter((a) =>
      (!q.get('ipo_id') || a.ipo_id === q.get('ipo_id')) && (!q.get('user_id') || a.user_id === q.get('user_id')) &&
      (!term || a.application_number.includes(term) || a.symbol.toLowerCase().includes(term) || a.pan_masked.toLowerCase().endsWith(term)))
    const counts: Record<string, number> = {}
    for (const a of base) counts[a.status] = (counts[a.status] ?? 0) + 1
    const rows = base.filter((a) => !q.get('status') || a.status === q.get('status'))
    const off = Number(q.get('offset') ?? 0)
    return { items: rows.slice(off, off + Number(q.get('limit') ?? 50)), total: rows.length, counts }
  }
  const im = path.match(/^\/admin\/ipos\/([^/]+)\/(logo|website|settings|series)$/)
  if (im && method === 'PUT') return ipos.find((i) => i.id === im[1])
  if (/^\/admin\/jobs\/[a-z]+\/run$/.test(path) && method === 'POST') return { run_id: '30000000-0000-4000-8000-000000000001', job: path.split('/')[3] }
  const m = path.match(/^\/admin\/applications\/([^/]+)(\/(refresh|cancel))?$/)
  const a = m && apps.find((x) => x.id === m[1])
  if (a) {
    if (m[3] === 'cancel' && method === 'POST') Object.assign(a, { status: 'cancelled', cancel_requested_at: new Date().toISOString() })
    if (m[3] === 'refresh' && method === 'POST') a.nse_checked_at = new Date().toISOString()
    return detail(a)
  }
  return undefined
}

const real = window.fetch.bind(window)
window.fetch = async (input, init) => {
  const url = new URL(typeof input === 'string' ? input : input instanceof URL ? input.href : input.url, location.href)
  const at = url.pathname.indexOf('/api/v1/')
  if (at < 0) return real(input, init)
  await new Promise((r) => setTimeout(r, 250))
  const data = handle(url.pathname.slice(at + 7), url.searchParams, init?.method ?? 'GET')
  const body = data === undefined ? { error: { code: 'not_found', message: `Mock has no ${url.pathname}` } } : { data }
  return new Response(JSON.stringify(body), { status: data === undefined ? 404 : 200, headers: { 'Content-Type': 'application/json' } })
}
console.info(`[${MOCK_MARK}] API calls are answered with fake data.`)
