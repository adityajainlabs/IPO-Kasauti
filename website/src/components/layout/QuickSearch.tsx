// Quick search: Ctrl+K / ⌘K or "/" from any page. IPOs by name or symbol, plus shortcuts to pages.
import { useEffect, useMemo, useRef, useState } from 'react';
import { CalendarDays, Calculator, GitCompare, LayoutDashboard, Moon, Search, User, BadgeCheck } from 'lucide-react';
import type { IpoSummary } from '../../types/api';
import { liveIpos } from '../../lib/api/ipos';
import { band } from '../../lib/utils/format';
import { IpoLogo, StatusBadge, ipoHref } from '../ipo/bits';
import { navigate } from 'astro:transitions/client';

type Item = { key: string; label: string; hint?: string; href?: string; run?: () => void; ipo?: IpoSummary; icon?: typeof Search };

const PAGES: Item[] = [
  { key: 'p-dash', label: 'My applications', href: '/dashboard/', icon: LayoutDashboard },
  { key: 'p-cal', label: 'IPO calendar', href: '/calendar/', icon: CalendarDays },
  { key: 'p-plan', label: 'Money planner', hint: 'How much gets blocked, and when', href: '/planner/', icon: Calculator },
  { key: 'p-cmp', label: 'Compare IPOs', href: '/compare/', icon: GitCompare },
  { key: 'p-allot', label: 'Check allotment', href: '/allotment/', icon: BadgeCheck },
  { key: 'p-prof', label: 'Profile and investors', href: '/profile/', icon: User },
  {
    key: 'p-theme', label: 'Switch light or dark theme', icon: Moon,
    run: () => document.getElementById('theme')?.click(),
  },
];

const ORDER: Record<string, number> = { open: 0, upcoming: 1, closed: 2, listed: 3, archived: 4 };

export default function QuickSearch() {
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState('');
  const [ipos, setIpos] = useState<IpoSummary[]>([]);
  const [sel, setSel] = useState(0);
  const ref = useRef<HTMLDialogElement>(null);
  const input = useRef<HTMLInputElement>(null);

  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      const typing = /INPUT|TEXTAREA|SELECT/.test((e.target as HTMLElement).tagName);
      if ((e.key === 'k' && (e.metaKey || e.ctrlKey)) || (e.key === '/' && !typing)) {
        e.preventDefault();
        setOpen(true);
      }
    };
    const btn = () => setOpen(true);
    window.addEventListener('keydown', key);
    window.addEventListener('ipolagao:search', btn);
    return () => (window.removeEventListener('keydown', key), window.removeEventListener('ipolagao:search', btn));
  }, []);

  useEffect(() => {
    if (!open) return;
    ref.current?.showModal();
    setQ('');
    setSel(0);
    setTimeout(() => input.current?.focus());
    if (!ipos.length) liveIpos().then(setIpos).catch(() => {});
  }, [open]);

  const items = useMemo<Item[]>(() => {
    const s = q.trim().toLowerCase();
    const found = ipos
      .filter((x) => !s || x.company_name.toLowerCase().includes(s) || x.symbol.toLowerCase().includes(s))
      .sort((a, b) => ORDER[a.status] - ORDER[b.status] || a.company_name.localeCompare(b.company_name))
      .slice(0, s ? 8 : 5)
      .map((x) => ({ key: x.id, label: x.company_name, href: ipoHref(x), ipo: x }));
    const pages = PAGES.filter((p) => !s || p.label.toLowerCase().includes(s));
    return [...found, ...pages];
  }, [q, ipos]);

  const go = (it: Item) => {
    ref.current?.close();
    if (it.run) it.run();
    else if (it.href) navigate(it.href);
  };
  const onKey = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') (e.preventDefault(), setSel((i) => Math.min(items.length - 1, i + 1)));
    if (e.key === 'ArrowUp') (e.preventDefault(), setSel((i) => Math.max(0, i - 1)));
    if (e.key === 'Enter' && items[sel]) (e.preventDefault(), go(items[sel]));
  };
  useEffect(() => {
    document.getElementById(`qs-${sel}`)?.scrollIntoView({ block: 'nearest' }); // newer browsers return a Promise here: keep it out of React's cleanup
  }, [sel]);

  return (
    <dialog ref={ref} onClose={() => setOpen(false)} onClick={(e) => e.target === ref.current && ref.current?.close()}
      className="mx-auto mt-[12vh] w-[min(600px,calc(100vw-24px))] rounded-2xl border border-line bg-surf text-tx p-0 backdrop:bg-black/60 backdrop:backdrop-blur-sm" aria-label="Search">
      <div className="flex items-center gap-3 border-b border-line px-4">
        <Search className="size-5 text-mut" aria-hidden />
        <input ref={input} value={q} onChange={(e) => (setQ(e.target.value), setSel(0))} onKeyDown={onKey}
          placeholder="Search IPOs or pages" className="h-14 flex-1 bg-transparent outline-none text-[17px]"
          role="combobox" aria-expanded="true" aria-controls="qs-list" aria-activedescendant={`qs-${sel}`} />
        <kbd className="hidden sm:block rounded-md border border-line px-1.5 text-xs text-mut">Esc</kbd>
      </div>
      <ul id="qs-list" role="listbox" className="max-h-[55vh] overflow-y-auto p-2">
        {items.length === 0 && <li className="px-3 py-8 text-center text-mut">{`Nothing matches “${q}”.`}</li>}
        {items.map((it, i) => {
          const I = it.icon;
          const first = i === 0 || !!items[i - 1].ipo !== !!it.ipo;
          return (
            <li key={it.key} role="presentation">
              {first && <div className="px-3 pt-2 pb-1 text-xs font-medium text-mut">{it.ipo ? 'IPOs' : 'Go to'}</div>}
              <div id={`qs-${i}`} role="option" aria-selected={sel === i} onMouseMove={() => setSel(i)} onClick={() => go(it)}
                className={`flex items-center gap-3 rounded-xl px-3 py-2.5 cursor-pointer ${sel === i ? 'bg-surf2' : ''}`}>
                {it.ipo ? <IpoLogo x={it.ipo} size={32} /> : I && <span className="grid size-8 place-items-center rounded-lg bg-surf2 text-mut"><I className="size-4" /></span>}
                <span className="flex-1 min-w-0">
                  <span className="block truncate font-medium">{it.label}</span>
                  <span className="block text-sm text-mut truncate">{it.ipo ? `${it.ipo.symbol} · ${band(it.ipo.price_min, it.ipo.price_max)}` : it.hint}</span>
                </span>
                {it.ipo && <StatusBadge s={it.ipo.status} />}
              </div>
            </li>
          );
        })}
      </ul>
      <div className="flex gap-4 border-t border-line px-4 py-2.5 text-xs text-mut">
        <span>↑↓ to move</span><span>Enter to open</span><span className="ml-auto">Ctrl K or / anywhere</span>
      </div>
    </dialog>
  );
}
