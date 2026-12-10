// Login: the same Supabase project and Google provider as the app (app/lib/auth/supabase_auth.dart).
// The Supabase JS client keeps the session in this browser and refreshes the token itself.
// Tokens are never logged or put in a URL.
import type { SupabaseClient, Session } from '@supabase/supabase-js';
import { DEMO, demoSession } from '../demo';

let client: Promise<SupabaseClient> | null = null;

function sb() {
  if (import.meta.env.SSR) throw new Error('auth is browser-only');
  client ??= import('@supabase/supabase-js').then(({ createClient }) =>
    createClient(import.meta.env.PUBLIC_SUPABASE_URL, import.meta.env.PUBLIC_SUPABASE_ANON_KEY, {
      auth: { flowType: 'pkce', persistSession: true, autoRefreshToken: true, detectSessionInUrl: true },
    }),
  );
  return client;
}

export interface Profile { name: string | null; email: string | null; photo: string | null }

export function profileOf(s: Session | null): Profile | null {
  const u = s?.user;
  if (!u) return null;
  const m = (u.user_metadata ?? {}) as Record<string, unknown>;
  const text = (v: unknown) => (typeof v === 'string' && v.trim() ? v.trim() : null);
  const photo = text(m.avatar_url) ?? text(m.picture);
  return { name: text(m.full_name) ?? text(m.name), email: text(u.email), photo: photo?.startsWith('https://') ? photo : null };
}

export async function currentSession(): Promise<Session | null> {
  if (DEMO) return demoSession.get();
  const { data } = await (await sb()).auth.getSession();
  return data.session;
}

export async function accessToken(): Promise<string | null> {
  return (await currentSession())?.access_token ?? null;
}

export async function refreshSession(): Promise<boolean> {
  if (DEMO) return demoSession.get() != null;
  const c = await sb();
  if (!(await c.auth.getSession()).data.session) return false;
  const { data, error } = await c.auth.refreshSession();
  return !error && data.session != null;
}

/** Google login. Comes back to `next` on this site (must be in Supabase's Redirect URLs). */
export async function signInWithGoogle(next = '/dashboard/') {
  if (DEMO) {
    demoSession.signIn();
    location.assign(next);
    return;
  }
  const redirectTo = new URL(next, location.origin).toString();
  const { error } = await (await sb()).auth.signInWithOAuth({ provider: 'google', options: { redirectTo, queryParams: { prompt: 'select_account' } } });
  if (error) throw error;
}

export async function signOut() {
  if (DEMO) demoSession.signOut();
  else await (await sb()).auth.signOut();
  location.assign('/');
}

/** Calls back on every sign-in / sign-out / refresh. Returns an unsubscribe function. */
export function onSession(cb: (s: Session | null) => void): () => void {
  if (DEMO) {
    cb(demoSession.get());
    return () => {};
  }
  let off = () => {};
  sb().then((c) => {
    c.auth.getSession().then(({ data }) => cb(data.session));
    off = c.auth.onAuthStateChange((_e, s) => cb(s)).data.subscription.unsubscribe;
  });
  return () => off();
}
