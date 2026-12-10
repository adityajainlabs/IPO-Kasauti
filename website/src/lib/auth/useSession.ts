import { useEffect, useState } from 'react';
import type { Session } from '@supabase/supabase-js';
import { onSession } from './session';

/** undefined = still checking, null = signed out. */
export function useSession() {
  const [s, setS] = useState<Session | null | undefined>(undefined);
  useEffect(() => onSession(setS), []);
  return s;
}
