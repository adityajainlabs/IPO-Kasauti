// Build-time data: fetched once per build from the live API, then shared by every page.
// Pages render this snapshot (fast, crawlable) and the browser refreshes it on load.
import type { IpoDetail, IpoSummary } from '../../types/api';
import { getIpo, listIpos } from './ipos';

let all: Promise<IpoSummary[]> | null = null;
export const buildIpos = () => (all ??= listIpos().catch((e) => {
  console.warn('[build] IPO list unavailable, building with none:', e?.message ?? e);
  return [];
}));

// Pages are kept for archived IPOs too, so a URL Google has indexed never turns into a 404.
let every: Promise<IpoSummary[]> | null = null;
export const buildAllIpos = () => (every ??= listIpos(['open', 'upcoming', 'closed', 'listed', 'archived']).catch((e) => {
  console.warn('[build] full IPO list unavailable, building with none:', e?.message ?? e);
  return [];
}));

const details = new Map<string, Promise<IpoDetail | null>>();
export const buildIpo = (id: string) => {
  if (!details.has(id)) details.set(id, getIpo(id).catch(() => null));
  return details.get(id)!;
};
