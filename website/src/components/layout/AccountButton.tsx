import { useEffect, useRef, useState } from 'react';
import { LayoutDashboard, LogOut, User } from 'lucide-react';
import { profileOf, signInWithGoogle, signOut } from '../../lib/auth/session';
import { useSession } from '../../lib/auth/useSession';

export default function AccountButton() {
  const s = useSession();
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    // composedPath, not target: the clicked icon may already be re-rendered away.
    const close = (e: MouseEvent) => ref.current && !e.composedPath().includes(ref.current) && setOpen(false);
    document.addEventListener('click', close);
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false);
    document.addEventListener('keydown', esc);
    return () => {
      document.removeEventListener('keydown', esc);
      document.removeEventListener('click', close);
    };
  }, []);

  if (s === undefined) return <div className="h-9 w-20 skel" aria-hidden />;
  if (!s)
    return (
      <button
        type="button"
        className="inline-flex h-9 shrink-0 items-center whitespace-nowrap rounded-lg bg-cta px-3 text-sm font-semibold text-white hover:bg-cta-h cursor-pointer"
        onClick={() => signInWithGoogle(location.pathname + location.search).catch(() => location.assign(`/login/?next=${encodeURIComponent(location.pathname)}`))}
      >
        Log in
      </button>
    );
  const p = profileOf(s);
  const initial = (p?.name ?? p?.email ?? '?').trim()[0]?.toUpperCase();
  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
        className="grid size-9 place-items-center rounded-full bg-tint text-acc font-semibold overflow-hidden cursor-pointer"
        aria-label="Account menu"
      >
        {p?.photo ? <img src={p.photo} alt="" referrerPolicy="no-referrer" className="size-full object-cover" /> : initial}
      </button>
      {open && (
        <div role="menu" className="absolute right-0 top-11 w-60 card p-2 text-[15px]">
          <div className="px-3 py-2 border-b border-line mb-1">
            <div className="font-semibold truncate">{p?.name ?? 'Signed in'}</div>
            {p?.email && <div className="text-sm text-mut truncate">{p.email}</div>}
          </div>
          <a role="menuitem" href="/dashboard/" className="flex items-center gap-2.5 rounded-lg px-3 py-2 hover:bg-surf2">
            <LayoutDashboard className="size-4 text-mut" /> My applications
          </a>
          <a role="menuitem" href="/profile/" className="flex items-center gap-2.5 rounded-lg px-3 py-2 hover:bg-surf2">
            <User className="size-4 text-mut" /> Profile and investors
          </a>
          <button role="menuitem" type="button" onClick={() => signOut()} className="w-full flex items-center gap-2.5 rounded-lg px-3 py-2 hover:bg-surf2 cursor-pointer text-left">
            <LogOut className="size-4 text-mut" /> Log out
          </button>
        </div>
      )}
    </div>
  );
}
