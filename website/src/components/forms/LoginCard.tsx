import { useEffect, useState } from 'react';
import { signInWithGoogle } from '../../lib/auth/session';
import { useSession } from '../../lib/auth/useSession';
import { DEMO } from '../../lib/demo';

// Only same-site paths, so the login cannot send people to another site.
const safeNext = (n: string | null) => (n && n.startsWith('/') && !n.startsWith('//') ? n : '/dashboard/');

export const Google = () => (
  <svg viewBox="0 0 48 48" className="size-5" aria-hidden>
    <path fill="#FFC107" d="M43.6 20.5H42V20H24v8h11.3C33.7 32.7 29.2 36 24 36c-6.6 0-12-5.4-12-12s5.4-12 12-12c3.1 0 5.8 1.2 7.9 3.1l5.7-5.7C34.1 6.1 29.3 4 24 4 12.9 4 4 12.9 4 24s8.9 20 20 20 20-8.9 20-20c0-1.3-.1-2.4-.4-3.5z" />
    <path fill="#FF3D00" d="m6.3 14.7 6.6 4.8C14.7 15.1 19 12 24 12c3.1 0 5.8 1.2 7.9 3.1l5.7-5.7C34.1 6.1 29.3 4 24 4 16.3 4 9.7 8.3 6.3 14.7z" />
    <path fill="#4CAF50" d="M24 44c5.2 0 9.9-2 13.4-5.2l-6.2-5.2C29.2 35.1 26.7 36 24 36c-5.2 0-9.6-3.3-11.3-8l-6.5 5C9.5 39.6 16.2 44 24 44z" />
    <path fill="#1976D2" d="M43.6 20.5H42V20H24v8h11.3c-.8 2.2-2.2 4.2-4.1 5.6l6.2 5.2C37 39.2 44 34 44 24c0-1.3-.1-2.4-.4-3.5z" />
  </svg>
);

/** Google's own look: white button, coloured G, "Continue with Google". */
export function GoogleButton({ onClick, busy, disabled, className = '' }: { onClick: () => void; busy: boolean; disabled?: boolean; className?: string }) {
  return (
    <button type="button" onClick={onClick} disabled={busy || disabled} className={`btn h-12 px-6 bg-white text-[#1f1f1f] border border-[#dadce0] hover:bg-[#f2f2f2] ${className}`}>
      <Google /> {busy ? 'Opening Google…' : 'Continue with Google'}
    </button>
  );
}

export default function LoginCard() {
  const s = useSession();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const next = typeof location === 'undefined' ? '/dashboard/' : safeNext(new URLSearchParams(location.search).get('next'));

  useEffect(() => {
    if (s) location.replace(next);
  }, [s]);

  const go = async () => {
    setBusy(true);
    setErr('');
    try {
      await signInWithGoogle(next);
    } catch {
      setErr("Couldn't open Google sign-in. Please try again.");
      setBusy(false);
    }
  };

  return (
    <div className="card p-8 md:p-10">
      <h1 className="text-2xl font-bold tracking-tight">Log in to IPOLagao</h1>
      <p className="mt-2 text-mut">One Google account for the website and the app. New here? Logging in creates your account.</p>
      <GoogleButton onClick={go} busy={busy} disabled={s === undefined} className="mt-8 w-full" />
      {err && <p role="alert" className="mt-3 text-sm text-neg">{err}</p>}
      {DEMO && <p className="mt-4 text-sm text-warn">Demo mode: this signs you in as a pretend user, without Google.</p>}
      <p className="mt-8 text-sm text-mut">
        IPOLagao signs in only with Google, so there is no IPOLagao password to create or forget. To recover access, recover your Google account.
        By continuing you agree to the <a href="/privacy/" className="text-acc hover:underline">privacy policy</a>.
      </p>
    </div>
  );
}
