import { useEffect, useState } from 'react';
import { CircleCheck, CircleAlert, Info, X } from 'lucide-react';
import type { ToastKind } from '../../lib/utils/toast';

interface T { id: number; text: string; kind: ToastKind }

export default function Toaster() {
  const [list, setList] = useState<T[]>([]);
  useEffect(() => {
    let n = 0;
    const on = (e: Event) => {
      const t = { id: ++n, ...(e as CustomEvent).detail } as T;
      setList((l) => [...l.slice(-2), t]);
      setTimeout(() => setList((l) => l.filter((x) => x.id !== t.id)), 5000);
    };
    window.addEventListener('ipolagao:toast', on);
    return () => window.removeEventListener('ipolagao:toast', on);
  }, []);
  const Icon = { ok: CircleCheck, error: CircleAlert, info: Info };
  const color = { ok: 'text-pos', error: 'text-neg', info: 'text-acc' };
  return (
    <div aria-live="polite" className="fixed bottom-20 md:bottom-4 inset-x-0 z-50 flex flex-col items-center gap-2 px-4 pointer-events-none">
      {list.map((t) => {
        const I = Icon[t.kind];
        return (
          <div key={t.id} role="status" className="pointer-events-auto card flex items-center gap-3 px-4 py-3 text-sm max-w-md w-full">
            <I className={`size-5 shrink-0 ${color[t.kind]}`} aria-hidden />
            <span className="flex-1">{t.text}</span>
            <button aria-label="Close" className="text-mut hover:text-tx cursor-pointer" onClick={() => setList((l) => l.filter((x) => x.id !== t.id))}>
              <X className="size-4" />
            </button>
          </div>
        );
      })}
    </div>
  );
}
