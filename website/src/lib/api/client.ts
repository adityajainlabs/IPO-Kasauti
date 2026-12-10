// HTTP for the IPOLagao API. In the browser it calls /api/v1 on the same site (Cloudflare
// forwards it to api.ipolagao.com); at build time it calls API_BASE_URL directly.
import { accessToken, refreshSession } from '../auth/session';
import { DEMO, demoFetch } from '../demo';

export interface FieldError { field: string; code: string; message?: string }

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message = '',
    public fields: FieldError[] = [],
    public requestId?: string,
  ) {
    super(message || code);
  }
}

const base = () => (import.meta.env.SSR ? `${import.meta.env.API_BASE_URL ?? 'https://api.ipolagao.com'}/api/v1` : '/api/v1');

interface Opts { method?: string; body?: unknown; auth?: boolean; headers?: Record<string, string>; signal?: AbortSignal }

/** One API call. Returns `data` from the envelope, or throws ApiError. */
export async function api<T>(path: string, o: Opts = {}): Promise<T> {
  if (DEMO && o.auth) return demoFetch<T>(path, o.method ?? 'GET', o.body);
  let res = await send(path, o);
  // Token can expire while the tab sleeps: refresh once and retry (docs/api.md).
  if (res.status === 401 && o.auth && (await refreshSession())) res = await send(path, o);
  return read<T>(res);
}

/** Like api(), but also gives the status (201/202 for apply). */
export async function apiWithStatus<T>(path: string, o: Opts = {}): Promise<{ status: number; data: T }> {
  if (DEMO && o.auth) return { status: 201, data: await demoFetch<T>(path, o.method ?? 'GET', o.body) };
  let res = await send(path, o);
  if (res.status === 401 && o.auth && (await refreshSession())) res = await send(path, o);
  return { status: res.status, data: await read<T>(res) };
}

async function send(path: string, o: Opts) {
  const headers: Record<string, string> = { Accept: 'application/json', ...o.headers };
  if (o.body !== undefined) headers['Content-Type'] = 'application/json';
  if (o.auth) {
    const t = await accessToken();
    if (!t) throw new ApiError(401, 'unauthorized', 'Sign in again.');
    headers.Authorization = `Bearer ${t}`;
  }
  try {
    return await fetch(base() + path, {
      method: o.method ?? 'GET',
      headers,
      body: o.body === undefined ? undefined : JSON.stringify(o.body),
      signal: o.signal,
    });
  } catch (e) {
    if ((e as Error).name === 'AbortError') throw e;
    throw new ApiError(0, 'network');
  }
}

async function read<T>(res: Response): Promise<T> {
  let j: any = null;
  try {
    j = await res.json();
  } catch {
    /* empty or not JSON */
  }
  if (res.ok && j && 'data' in j) return j.data as T;
  const e = j?.error;
  const fields: FieldError[] = Array.isArray(e?.details)
    ? e.details.map((d: any) => ({
        field: d.field ?? (Array.isArray(d.loc) ? d.loc.slice(1).join('.') : ''),
        code: d.code ?? d.type ?? '',
        message: d.message,
      }))
    : [];
  throw new ApiError(res.status, e?.code ?? 'unknown', e?.message ?? '', fields, e?.request_id);
}

/** One clear line for the user (same codes and words as app/lib/api/errors.dart). */
export function friendlyError(e: unknown): string {
  if (!(e instanceof ApiError)) return 'Something went wrong. Please try again.';
  const k = `${e.status}:${e.code}`;
  const byCode: Record<string, string> = {
    '403:sign_in_not_allowed': 'Only a verified Google account can sign in. Please sign in with Google again.',
    '403:apply_disabled': 'Applying through IPOLagao is not enabled for your account yet.',
    '403:cancel_disabled': 'Cancelling is not available yet.',
    '409:application_exists': 'This PAN already has an application in this IPO.',
    '409:cannot_cancel': "This application can't be cancelled right now. Please try again in a minute.",
    '409:no_allotment': 'Allotment can be checked only for applications that reached NSE.',
    '422:idempotency_key_reused': 'The form changed after the last try. Please submit again.',
    '500:application_number_unavailable': "We couldn't create your application. Nothing was sent to NSE. Please contact support.",
    '503:auth_not_configured': "This isn't set up on our server yet. Please contact support.",
  };
  if (byCode[k]) return byCode[k];
  if (e.status === 409 && e.code === 'cancel_rejected' && e.message) return e.message;
  if (e.status === 401) return 'Please sign in again.';
  if (e.status === 404) return 'Not found.';
  if (e.status === 422) return e.fields.length ? 'Please check the highlighted fields.' : e.message || 'Please check the details and try again.';
  if (e.status === 0 && e.code === 'network') return "Couldn't reach IPOLagao. Check your internet and try again.";
  if (e.status === 0 || e.status === 429 || e.status === 503) return 'Please try again in a little while.';
  return 'Something went wrong. Please try again.';
}
