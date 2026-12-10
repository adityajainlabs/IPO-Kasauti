import { createClient } from '@supabase/supabase-js'

const env = import.meta.env
const API = String(env.VITE_API_BASE ?? '').replace(/\/+$/, '')
// Sirf `npm run dev` me: backend ka AUTH_DEV_TOKEN. Production build me kabhi nahi.
const devToken: string | undefined = env.DEV ? env.VITE_DEV_TOKEN : undefined

export const configError = [
  !API && 'VITE_API_BASE',
  !devToken && !env.VITE_SUPABASE_URL && 'VITE_SUPABASE_URL',
  !devToken && !env.VITE_SUPABASE_ANON_KEY && 'VITE_SUPABASE_ANON_KEY',
].filter(Boolean).join(', ')

const supabase = devToken || configError ? null : createClient(env.VITE_SUPABASE_URL, env.VITE_SUPABASE_ANON_KEY)

export const auth = {
  async signedIn() {
    return devToken ? true : !!(await supabase?.auth.getSession())?.data.session
  },
  onChange(cb: (signedIn: boolean) => void) {
    const sub = supabase?.auth.onAuthStateChange((_e, session) => cb(!!session))
    return () => sub?.data.subscription.unsubscribe()
  },
  signIn: () => supabase?.auth.signInWithOAuth({ provider: 'google', options: { redirectTo: location.origin } }),
  signOut: () => supabase?.auth.signOut(),
}

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) {
    super(message)
  }
}

/** file: body me file ke bytes jaate hain (JSON nahi), Content-Type = file ki kism. */
export async function api<T>(path: string, init?: { method?: string; body?: unknown; file?: File }): Promise<T> {
  const token = devToken ?? (await supabase?.auth.getSession())?.data.session?.access_token
  let res: Response
  try {
    res = await fetch(`${API}/api/v1${path}`, {
      method: init?.method ?? 'GET',
      headers: {
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
        ...(init?.file ? { 'Content-Type': init.file.type } : init?.body !== undefined ? { 'Content-Type': 'application/json' } : {}),
      },
      body: init?.file ?? (init?.body !== undefined ? JSON.stringify(init.body) : undefined),
    })
  } catch {
    throw new ApiError(0, 'network', 'Could not reach the server. Check your connection and try again.')
  }
  const json = await res.json().catch(() => null)
  if (!res.ok) {
    if (res.status === 401) void auth.signOut()
    const e = json?.error
    throw new ApiError(res.status, e?.code ?? 'error', e?.message ?? `Request failed (HTTP ${res.status}).`)
  }
  return json.data as T
}

export type Me = { email_masked: string; is_admin: boolean }

export type Series = { start: string; end: string; next: string | null; total: number; used: number; remaining: number }

export type Ipo = {
  id: string
  company_name: string
  symbol: string | null
  status: string
  open_date: string | null
  close_date: string | null
  application_number_prefix: string | null
  effective_prefix: string | null
  real_applications: number
  submitted_applications: number
  queued_applications: number
  series: Series | null
  logo_url: string | null
  company_website: string | null
}

export type App = {
  id: string
  user_id: string
  user_email: string | null
  user_name: string | null
  ipo_id: string
  company_name: string
  symbol: string
  application_number: string
  status: string
  dry_run: boolean
  ca_code: string
  amount: number
  quantity: number | null
  pan_masked: string
  upi_masked: string
  fail_code: string | null
  queued_for: string | null
  sent_at: string | null
  nse_status: string | null
  nse_reason_code: number | null
  nse_reason: string | null
  nse_checked_at: string | null
  dp_ver_status: string | null
  dp_ver_reason: string | null
  upi_payment_status: number | null
  upi_pay_reason: string | null
  upi_amt_blocked: number | null
  allotted_quantity: number | null
  allotment_price: number | null
  allotment_checked_at: string | null
  cancel_requested_at: string | null
  created_at: string
  updated_at: string
}

export type Bid = {
  bid_no: number
  activity_type: string
  bid_reference_number: string | null
  quantity: number
  at_cut_off: boolean
  price: number | null
  amount: number
  status: string | null
  reason_code: number | null
  reason: string | null
  remark: string | null
}

export type AppEvent = { id: number; kind: string; http_status: number | null; payload: Record<string, unknown>; created_at: string }

export type AppDetail = App & { bids: Bid[]; events: AppEvent[] }

export type AppList = { items: App[]; total: number; counts: Record<string, number> }

export type User = {
  id: string
  email: string | null
  name: string | null
  created_at: string | null
  last_sign_in_at: string | null
  applications: number
  submitted: number
  last_applied_at: string | null
}

export type UserList = { items: User[]; total: number }

export type Audit = {
  id: number
  at: string
  admin_email: string
  action: string
  ipo_id: string | null
  old_value: string | null
  new_value: string | null
}

export type JobRun = {
  id: string
  job: string
  trigger: 'schedule' | 'manual'
  triggered_by: string | null
  started_at: string
  finished_at: string | null
  status: 'running' | 'success' | 'failed' | 'skipped'
  summary: Record<string, unknown> | null
  error: string | null
}

export type JobCard = {
  job: string
  manual: boolean
  running: boolean
  schedule: string
  next_at: string | null
  last: JobRun | null
  cooldown_seconds: number
  blocked: '' | 'running' | 'busy' | 'cooldown' | 'nse_login_failed'
}

export type JobsOverview = {
  now: string
  manual_cooldown_seconds: number
  jobs: JobCard[]
  reconciler: { enabled: boolean; watching: number; every_seconds: number; last_tick_at: string | null; last_checked: number; last_settled: number }
  queue: { enabled: boolean; queued: number; next_send_on: string | null }
  session: { last_login_at: string | null; logins_today: number; failures_24h: number; failure_counter: number; manual_blocked: boolean }
}

export type JobRunList = { items: JobRun[]; next_cursor: string | null }
