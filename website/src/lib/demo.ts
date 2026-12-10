// Demo mode (PUBLIC_DEMO=true), the website's version of the app's MOCK=true build.
// Only sign-in, /me and /applications are faked, in this tab's sessionStorage. IPO data stays real.
// Every demo application has dry_run: true, so the UI labels it "Demo: not sent to NSE".
// Never on in a production build.
import type { Session } from '@supabase/supabase-js';
import type { Application, ApplyBody } from '../types/api';

export const DEMO = import.meta.env.PUBLIC_DEMO === 'true';

const KEY = 'ipolagao.demo';
const load = (): { signedIn: boolean; apps: Application[] } => {
  try {
    return JSON.parse(sessionStorage.getItem(KEY) ?? '') ?? { signedIn: false, apps: [] };
  } catch {
    return { signedIn: false, apps: [] };
  }
};
const save = (s: ReturnType<typeof load>) => sessionStorage.setItem(KEY, JSON.stringify(s));

export const demoSession = {
  get(): Session | null {
    if (!load().signedIn) return null;
    return {
      access_token: 'demo',
      refresh_token: 'demo',
      expires_in: 3600,
      token_type: 'bearer',
      user: { id: 'demo', email: 'demo@ipolagao.com', user_metadata: { full_name: 'Demo investor' } },
    } as unknown as Session;
  },
  signIn() {
    save({ ...load(), signedIn: true });
  },
  signOut() {
    sessionStorage.removeItem(KEY);
  },
};

const mask = (u: string) => u.replace(/^(.{2}).*(@.*)$/, '$1***$2');

export async function demoFetch<T>(path: string, method: string, body: unknown): Promise<T> {
  await new Promise((r) => setTimeout(r, 400));
  const s = load();
  const { ApiError } = await import('./api/client'); // lazy: client imports this file
  if (!s.signedIn) throw new ApiError(401, 'unauthorized');
  if (path === '/me') return { user_id: 'demo', email_masked: 'de***@ipolagao.com', can_apply: true, is_admin: false } as T;
  if (path === '/applications' && method === 'GET') return s.apps as T;
  if (path === '/applications' && method === 'POST') {
    const b = body as ApplyBody;
    const now = new Date().toISOString();
    const ipo = await fetch(`/api/v1/ipos/${b.ipo_id}`).then((r) => r.json()).then((j) => j.data).catch(() => null);
    const amount = Math.max(...b.bids.map((x) => x.quantity * (x.price ?? ipo?.price_max ?? 0)));
    const app: Application = {
      id: crypto.randomUUID(),
      application_number: 'DEMO' + String(Date.now()).slice(-12),
      ipo_id: b.ipo_id,
      symbol: ipo?.symbol ?? '—',
      status: 'submitted',
      queued_for: null,
      message: null,
      fail_code: null,
      dry_run: true,
      category: 'IND',
      ca_code: amount > 200000 ? 'NIB' : ipo?.board === 'sme' ? 'INDIV' : 'RETAIL',
      amount,
      pan_masked: 'XXXXXX' + b.investor.pan.slice(6),
      upi_masked: mask(b.investor.upi),
      upi: null,
      nse: { status: null, reason_code: null, reason: null, dp_verification: null, dp_ver_reason: null, upi_payment_status: null, upi_amount_blocked: null, payment_state: null, checked_at: null },
      cancel_requested_at: null,
      allotment: { status: 'not_available', allotted_quantity: null, price: null, amount: null, checked_at: null, dry_run: true },
      bids: b.bids.map((x, i) => ({ bid_no: i + 1, quantity: x.quantity, at_cut_off: x.at_cut_off, price: x.price ?? null, amount: x.quantity * (x.price ?? ipo?.price_max ?? 0), bid_reference_number: null, status: null, reason: null })),
      created_at: now,
      updated_at: now,
    };
    if (s.apps.some((a) => a.ipo_id === app.ipo_id && a.pan_masked === app.pan_masked && a.status !== 'cancelled' && a.status !== 'failed')) {
      throw new ApiError(409, 'application_exists');
    }
    save({ ...s, apps: [app, ...s.apps] });
    return app as T;
  }
  const m = path.match(/^\/applications\/([^/]+)(\/(cancel|allotment))?$/);
  const a = m && s.apps.find((x) => x.id === m[1]);
  if (!a) throw new ApiError(404, 'not_found');
  if (m![3] === 'allotment') return a.allotment as T;
  if (m![3] === 'cancel') {
    if (a.status !== 'queued') throw new ApiError(403, 'cancel_disabled');
    a.status = 'cancelled';
    save(s);
  }
  return a as T;
}
