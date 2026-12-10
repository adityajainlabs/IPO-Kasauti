// Chart.js in a React island. Colours come from the page's CSS tokens and follow the theme switch.
import { useEffect, useRef } from 'react';
import type { ChartConfiguration } from 'chart.js';

export const tokens = () => {
  const c = getComputedStyle(document.documentElement);
  const v = (n: string) => c.getPropertyValue(n).trim();
  return { tx: v('--tx'), mut: v('--mut'), line: v('--line'), acc: v('--acc'), pos: v('--pos'), bar: v('--bar'), surf: v('--surf'), cta: v('--cta') };
};
export type Tokens = ReturnType<typeof tokens>;

interface Props {
  config: (t: Tokens) => ChartConfiguration;
  label: string;
  height?: number;
}

export default function Chart({ config, label, height = 260 }: Props) {
  const ref = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    let chart: import('chart.js').Chart | null = null;
    let dead = false;
    const draw = async () => {
      const { Chart: C, registerables } = await import('chart.js');
      if (dead || !ref.current) return;
      C.register(...registerables);
      const t = tokens();
      C.defaults.font.family = 'Inter, system-ui, sans-serif';
      C.defaults.color = t.mut;
      C.defaults.borderColor = t.line;
      if (matchMedia('(prefers-reduced-motion: reduce)').matches) C.defaults.animation = false;
      chart?.destroy();
      chart = new C(ref.current, config(t));
    };
    draw();
    window.addEventListener('ipolagao:theme', draw);
    return () => {
      dead = true;
      window.removeEventListener('ipolagao:theme', draw);
      chart?.destroy();
    };
  }, [config]);
  return (
    <div style={{ height }} className="relative">
      <canvas ref={ref} role="img" aria-label={label} className="block max-w-full" />
    </div>
  );
}
