import type { Calendar, IpoDetail, IpoStatus, IpoSummary, Me, Application, ApplyBody, Allotment, Subscription } from '../../types/api';
import { api, apiWithStatus } from './client';

/** Every IPO with these statuses (follows next_cursor). */
export async function listIpos(status: IpoStatus[] = ['open', 'upcoming', 'closed', 'listed'], signal?: AbortSignal) {
  const out: IpoSummary[] = [];
  let cursor = '';
  for (let page = 0; page < 20; page++) {
    const q = new URLSearchParams({ status: status.join(','), limit: '100' });
    if (cursor) q.set('cursor', cursor);
    const d = await api<{ items: IpoSummary[]; next_cursor: string | null }>(`/ipos?${q}`, { signal });
    out.push(...d.items);
    if (!d.next_cursor) break;
    cursor = d.next_cursor;
  }
  return out;
}

export const getIpo = (id: string, signal?: AbortSignal) => api<IpoDetail>(`/ipos/${encodeURIComponent(id)}`, { signal });
export const getSubscription = (id: string, signal?: AbortSignal) =>
  api<Subscription>(`/ipos/${encodeURIComponent(id)}/subscription`, { signal });
export const getCalendar = (signal?: AbortSignal) => api<Calendar>('/calendar', { signal });

// Signed-in calls.
export const getMe = () => api<Me>('/me', { auth: true });
export const listApplications = () => api<Application[]>('/applications', { auth: true });
export const getApplication = (id: string) => api<Application>(`/applications/${encodeURIComponent(id)}`, { auth: true });
export const getAllotment = (id: string) => api<Allotment>(`/applications/${encodeURIComponent(id)}/allotment`, { auth: true });
export const cancelApplication = (id: string) => api<Application>(`/applications/${encodeURIComponent(id)}/cancel`, { method: 'POST', auth: true });

/** POST /applications. Same idempotency key on retry = the same application, never a second one. */
export const submitApplication = (body: ApplyBody, idemKey: string) =>
  apiWithStatus<Application>('/applications', { method: 'POST', auth: true, body, headers: { 'Idempotency-Key': idemKey } });

/** Browser: one shared IPO list fetch per page, for every island that needs it. */
let live: Promise<IpoSummary[]> | null = null;
export const liveIpos = () => (live ??= listIpos().catch((e) => ((live = null), Promise.reject(e))));
