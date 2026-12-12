// Profile: Google account, apply access (/me), saved investors, settings, log out.
import { useEffect, useState } from 'react';
import { Bell, LogOut, Pencil, Trash2, UserPlus, Moon } from 'lucide-react';
import type { Me } from '../../types/api';
import { getMe } from '../../lib/api/ipos';
import { friendlyError } from '../../lib/api/client';
import { profileOf, signOut } from '../../lib/auth/session';
import { maskPan, maskUpi, type Investor } from '../../lib/apply/rules';
import { investors, onStore } from '../../lib/utils/local';
import { toast } from '../../lib/utils/toast';
import RequireAuth from '../common/RequireAuth';
import InvestorForm from '../forms/InvestorForm';
import InstallApp from '../common/InstallApp';

export default function Profile() {
  return <RequireAuth what="see your profile">{(s) => <Inner p={profileOf(s)} />}</RequireAuth>;
}

function Inner({ p }: { p: ReturnType<typeof profileOf> }) {
  const [me, setMe] = useState<Me | null>(null);
  const [meErr, setMeErr] = useState('');
  const [list, setList] = useState<Investor[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [loadErr, setLoadErr] = useState('');
  const [edit, setEdit] = useState<Investor | 'new' | null>(null);
  const [theme, setTheme] = useState('dark');

  useEffect(() => {
    getMe().then(setMe).catch((e) => setMeErr(friendlyError(e)));
    const sync = () => setList(investors.all());
    sync();
    investors.load().then(() => setLoaded(true)).catch((e) => (setLoadErr(friendlyError(e)), setLoaded(true)));
    setTheme(document.documentElement.dataset.theme ?? 'dark');
    return onStore(sync);
  }, []);

  const setT = (t: string) => {
    setTheme(t);
    document.documentElement.dataset.theme = t;
    localStorage.setItem('theme', t);
    window.dispatchEvent(new Event('ipolagao:theme'));
  };

  return (
    <div className="grid gap-6 grid-cols-[minmax(0,1fr)] lg:grid-cols-[340px_1fr] items-start">
      <div className="space-y-6">
        <section className="card p-6">
          <div className="flex items-center gap-4">
            <div className="grid size-14 place-items-center rounded-full bg-tint text-acc text-xl font-bold overflow-hidden">
              {p?.photo ? <img src={p.photo} alt="" referrerPolicy="no-referrer" className="size-full object-cover" /> : (p?.name ?? '?')[0]}
            </div>
            <div className="min-w-0">
              <h2 className="font-semibold text-lg truncate">{p?.name ?? 'Your account'}</h2>
              <p className="text-sm text-mut truncate">{p?.email ?? me?.email_masked}</p>
            </div>
          </div>
          <div className="mt-5 rounded-xl bg-surf2 px-4 py-3 text-sm">
            {meErr ? <span className="text-neg">{meErr}</span> : !me ? 'Checking…' : me.can_apply ? <span className="text-pos font-medium">Applying is enabled for your account.</span> : <span className="text-warn">Applying is not enabled for your account yet.</span>}
          </div>
          <p className="mt-3 text-xs text-mut">Signed in with Google. Same account as the IPOLagao app.</p>
          <button className="btn-ghost w-full mt-5" onClick={() => signOut()}><LogOut className="size-4" /> Log out</button>
        </section>

        <section className="card p-6">
          <h2 className="font-semibold">Use it like an app</h2>
          <p className="mt-1 text-sm text-mut">Add IPOLagao to your home screen or desktop. It opens in its own window.</p>
          <div className="mt-3"><InstallApp compact /></div>
        </section>

        <section className="card p-6">
          <h2 className="font-semibold flex items-center gap-2"><Moon className="size-4 text-mut" aria-hidden /> Appearance</h2>
          <div className="mt-3 flex gap-2" role="radiogroup" aria-label="Theme">
            {['dark', 'light'].map((t) => (
              <button key={t} role="radio" aria-checked={theme === t} onClick={() => setT(t)}
                className={`flex-1 rounded-xl border px-3 py-2.5 font-medium capitalize cursor-pointer ${theme === t ? 'border-acc bg-tint text-acc' : 'border-line'}`}>{t}</button>
            ))}
          </div>
        </section>

        <section className="card p-6">
          <h2 className="font-semibold flex items-center gap-2"><Bell className="size-4 text-mut" aria-hidden /> Notifications</h2>
          <p className="mt-2 text-sm text-mut">The bell at the top shows alerts while you use the site: UPI mandates to approve, allotments, and IPOs you watch opening or closing.</p>
          <p className="mt-2 text-sm text-mut">Phone push alerts are coming soon (the server can't send them yet). For now use <b>Remind</b> on an IPO page to add its dates to your calendar, and check My applications for mandate and allotment.</p>
        </section>
      </div>

      <section className="card p-6 md:p-8" aria-labelledby="inv-h">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 id="inv-h" className="text-xl font-semibold">Saved PANs</h2>
            <p className="text-sm text-mut mt-1">You and your family. Saved to your account, encrypted; the same list shows in the app.</p>
          </div>
          {!edit && <button className="btn-cta btn-sm" onClick={() => setEdit('new')}><UserPlus className="size-4" /> Add PAN</button>}
        </div>

        {edit ? (
          <div className="mt-6">
            <InvestorForm start={edit === 'new' ? undefined : edit} onDone={() => (setEdit(null), toast('PAN saved', 'ok'))} onCancel={() => setEdit(null)} />
          </div>
        ) : !loaded ? (
          <div className="mt-6 skel h-20" aria-busy="true" />
        ) : loadErr && list.length === 0 ? (
          <p className="mt-6 rounded-xl bg-negbg text-neg px-4 py-3 text-sm" role="alert">Couldn't load your saved PANs: {loadErr}</p>
        ) : list.length === 0 ? (
          <div className="mt-6 rounded-xl border border-dashed border-line p-8 text-center text-mut">No PAN saved yet. Add yours and your family's to apply faster.</div>
        ) : (
          <ul className="mt-6 divide-y divide-line">
            {list.map((x) => (
              <li key={x.id} className="flex items-center gap-4 py-4">
                <div className="grid size-10 place-items-center rounded-full bg-surf2 font-semibold">{x.name[0]}</div>
                <div className="flex-1 min-w-0">
                  <div className="font-medium">{x.name}</div>
                  <div className="text-sm text-mut num truncate">{maskPan(x.pan)} · {x.depository} ••••{x.boId.slice(-4)} · {maskUpi(x.upi)}</div>
                </div>
                <button className="btn-ghost btn-sm" aria-label={`Edit ${x.name}`} onClick={() => setEdit(x)}><Pencil className="size-4" /></button>
                <button className="btn-ghost btn-sm text-neg" aria-label={`Delete ${x.name}`} onClick={() => {
                  if (confirm(`Remove ${x.name}'s PAN from your account?`)) {
                    investors.remove(x.id).then(() => toast('PAN removed', 'ok'), (e) => toast(friendlyError(e), 'error'));
                  }
                }}><Trash2 className="size-4" /></button>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}
