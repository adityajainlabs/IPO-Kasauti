// "Install IPOLagao" button. Chrome/Edge/Android: the browser's own install prompt.
// iPhone/iPad (no prompt in Safari): a short how-to. Hidden once installed.
import { useEffect, useState } from 'react';
import { Download, Share } from 'lucide-react';

type PromptEvent = Event & { prompt: () => Promise<void>; userChoice: Promise<{ outcome: string }> };
// The prompt is caught early by a script in layouts/Base.astro (it can fire before this island loads).
const saved = () => (window as unknown as { __iplInstall?: PromptEvent | null }).__iplInstall ?? null;
const clear = () => ((window as unknown as { __iplInstall?: null }).__iplInstall = null);

export default function InstallApp({ compact = false }: { compact?: boolean }) {
  const [can, setCan] = useState(false);
  const [ios, setIos] = useState(false);
  const [installed, setInstalled] = useState(false);
  const [tip, setTip] = useState(false);

  useEffect(() => {
    setInstalled(matchMedia('(display-mode: standalone)').matches);
    setIos(/iphone|ipad|ipod/i.test(navigator.userAgent));
    setCan(!!saved());
    const on = () => setCan(true);
    const done = () => (setInstalled(true), setCan(false));
    window.addEventListener('ipolagao:installable', on);
    window.addEventListener('appinstalled', done);
    return () => {
      window.removeEventListener('ipolagao:installable', on);
      window.removeEventListener('appinstalled', done);
    };
  }, []);

  if (installed || (!can && !ios)) return null;
  const install = async () => {
    if (ios) return setTip((t) => !t);
    const p = saved();
    await p?.prompt();
    const r = await p?.userChoice;
    if (r?.outcome === 'accepted') setInstalled(true);
    clear();
    setCan(false);
  };
  return (
    <div>
      <button type="button" onClick={install} className={compact ? 'btn-ghost btn-sm' : 'btn-ghost h-12 px-6 text-base'}>
        <Download className="size-4" /> Install IPOLagao
      </button>
      {tip && (
        <p role="status" className="mt-2 text-sm text-mut flex items-center gap-1.5">
          In Safari tap <Share className="size-4 inline" aria-label="Share" /> then “Add to Home Screen”.
        </p>
      )}
    </div>
  );
}
