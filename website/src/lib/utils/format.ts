// Number and date formats in the Indian style (same as app/lib/format.dart).

const inrFmt = new Intl.NumberFormat('en-IN', { maximumFractionDigits: 0 });
const inr2Fmt = new Intl.NumberFormat('en-IN', { maximumFractionDigits: 2 });

export const num = (n: number | null | undefined) => (n == null ? '—' : inrFmt.format(n));
export const rupees = (n: number | null | undefined) => (n == null ? '—' : `₹${inr2Fmt.format(n)}`);

/** ₹ in crore, like "₹718 Cr". */
export function crore(n: number | null | undefined) {
  if (n == null) return '—';
  const c = n / 1e7;
  return `₹${new Intl.NumberFormat('en-IN', { maximumFractionDigits: c < 100 ? 1 : 0 }).format(c)} Cr`;
}

/** Shares in lakh/crore words: 3.23 Cr shares. */
export function shares(n: number | null | undefined) {
  if (n == null) return '—';
  if (n >= 1e7) return `${(n / 1e7).toFixed(2)} Cr`;
  if (n >= 1e5) return `${(n / 1e5).toFixed(2)} L`;
  return inrFmt.format(n);
}

export const band = (lo: number | null, hi: number | null) =>
  lo == null && hi == null ? 'TBA' : lo === hi || lo == null ? rupees(hi) : `₹${num(lo)} – ${num(hi)}`;

/** Approx issue size in ₹: shares × upper price. */
export const issueValue = (sharesN: number | null, hi: number | null) => (sharesN != null && hi != null ? sharesN * hi : null);

const IST = 'Asia/Kolkata';
/** "10 Dec" (or "10 Dec 2026" with year). Dates from the API are plain YYYY-MM-DD. */
export function day(d: string | null | undefined, year = false) {
  if (!d) return 'TBA';
  const dt = new Date(d.length === 10 ? `${d}T00:00:00+05:30` : d);
  return dt.toLocaleDateString('en-IN', { day: 'numeric', month: 'short', ...(year ? { year: 'numeric' } : {}), timeZone: IST });
}
export function dateTime(d: string | null | undefined) {
  if (!d) return '—';
  return new Date(d).toLocaleString('en-IN', { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit', timeZone: IST });
}

/** Today in India as YYYY-MM-DD. */
export const todayIST = () => new Date().toLocaleDateString('en-CA', { timeZone: IST });

export function daysBetween(a: string, b: string) {
  return Math.round((Date.parse(b) - Date.parse(a)) / 86400000);
}

export const slugOf = (symbol: string) => symbol.toLowerCase().replace(/[^a-z0-9-]+/g, '-');
export const boardLabel = (b: string) => (b === 'sme' ? 'SME' : 'Mainboard');
export const statusLabel: Record<string, string> = {
  open: 'Open', upcoming: 'Upcoming', closed: 'Closed', listed: 'Listed', archived: 'Archived',
};

/** YYYY-MM-DD plus n days. */
export const addDaysIso = (d: string, n: number) => new Date(Date.parse(`${d}T00:00:00Z`) + n * 86400000).toISOString().slice(0, 10);
