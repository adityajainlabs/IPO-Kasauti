// "Remind me" on the web: a calendar file with the IPO's dates (the app uses local notifications).
import type { IpoSummary } from '../../types/api';

const d = (s: string) => s.replaceAll('-', '');
const esc = (s: string) => s.replace(/[\\,;]/g, (m) => `\\${m}`);

export function ipoIcs(x: IpoSummary, url: string) {
  const ev = [
    ['Opens', x.open_date],
    ['Last day to apply', x.close_date],
    ['Allotment (est.)', x.expected_allotment_date],
    ['Listing (est.)', x.expected_listing_date],
  ].filter(([, v]) => v) as [string, string][];
  const stamp = new Date().toISOString().replace(/[-:]/g, '').slice(0, 15) + 'Z';
  const body = ev.map(([what, on]) => [
    'BEGIN:VEVENT',
    `UID:${x.id}-${d(on)}-${what.length}@ipolagao.com`,
    `DTSTAMP:${stamp}`,
    `DTSTART;VALUE=DATE:${d(on)}`,
    `SUMMARY:${esc(`${x.company_name} IPO: ${what}`)}`,
    `URL:${url}`,
    'END:VEVENT',
  ].join('\r\n'));
  return ['BEGIN:VCALENDAR', 'VERSION:2.0', 'PRODID:-//IPOLagao//IPO dates//EN', ...body, 'END:VCALENDAR'].join('\r\n');
}

export function downloadIcs(x: IpoSummary) {
  const blob = new Blob([ipoIcs(x, location.href)], { type: 'text/calendar' });
  const a = Object.assign(document.createElement('a'), { href: URL.createObjectURL(blob), download: `${x.symbol.toLowerCase()}-ipo.ics` });
  a.click();
  URL.revokeObjectURL(a.href);
}
