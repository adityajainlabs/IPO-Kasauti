import { useCallback, useEffect, useState } from 'react';
import { friendlyError } from './client';

/** Start from build-time data, then fetch fresh data in the browser. */
export function useLive<T>(initial: T, load: (signal: AbortSignal) => Promise<T>, deps: unknown[] = []) {
  const [data, setData] = useState<T>(initial);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [n, setN] = useState(0);
  useEffect(() => {
    const ac = new AbortController();
    setLoading(true);
    load(ac.signal)
      .then((d) => {
        setData(d);
        setError(null);
      })
      .catch((e) => !ac.signal.aborted && setError(friendlyError(e)))
      .finally(() => !ac.signal.aborted && setLoading(false));
    return () => ac.abort();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [n, ...deps]);
  const reload = useCallback(() => setN((x) => x + 1), []);
  return { data, loading, error, reload };
}
