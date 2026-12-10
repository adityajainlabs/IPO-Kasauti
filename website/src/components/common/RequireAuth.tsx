// Protected content: shows a sign-in prompt to signed-out visitors (the API checks the token too).
import type { ReactNode } from 'react';
import type { Session } from '@supabase/supabase-js';
import { LogIn } from 'lucide-react';
import { useSession } from '../../lib/auth/useSession';

export default function RequireAuth({ children, what }: { children: (s: Session) => ReactNode; what: string }) {
  const s = useSession();
  if (s === undefined) return <div className="skel h-64" aria-label="Loading" />;
  if (!s) {
    const next = encodeURIComponent(location.pathname + location.search);
    return (
      <div className="card p-10 text-center max-w-lg mx-auto">
        <LogIn className="size-8 text-acc mx-auto" aria-hidden />
        <h2 className="mt-4 text-xl font-semibold">{`Log in to ${what}`}</h2>
        <p className="mt-2 text-mut">Use the same Google account as the IPOLagao app.</p>
        <a href={`/login/?next=${next}`} className="btn-cta mt-6">Log in with Google</a>
      </div>
    );
  }
  return <>{children(s)}</>;
}
