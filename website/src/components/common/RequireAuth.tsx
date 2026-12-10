// Protected content: shows a sign-in prompt to signed-out visitors (the API checks the token too).
import { useState, type ReactNode } from 'react';
import type { Session } from '@supabase/supabase-js';
import { LogIn } from 'lucide-react';
import { useSession } from '../../lib/auth/useSession';
import { signInWithGoogle } from '../../lib/auth/session';
import { GoogleButton } from '../forms/LoginCard';

export default function RequireAuth({ children, what }: { children: (s: Session) => ReactNode; what: string }) {
  const s = useSession();
  const [busy, setBusy] = useState(false);
  if (s === undefined) return <div className="skel h-64" aria-label="Loading" />;
  if (!s) {
    const next = location.pathname + location.search;
    // Straight to Google's account chooser; the /login/ page is only a fallback.
    const go = () => {
      setBusy(true);
      signInWithGoogle(next).catch(() => location.assign(`/login/?next=${encodeURIComponent(next)}`));
    };
    return (
      <div className="card p-6 sm:p-10 text-center max-w-lg mx-auto">
        <LogIn className="size-8 text-acc mx-auto" aria-hidden />
        <h2 className="mt-4 text-xl font-semibold">{`Log in to ${what}`}</h2>
        <p className="mt-2 text-mut">Use the same Google account as the IPOLagao app.</p>
        <GoogleButton onClick={go} busy={busy} className="mt-6 w-full sm:w-auto" />
      </div>
    );
  }
  return <>{children(s)}</>;
}
