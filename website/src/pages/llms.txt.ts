// /llms.txt: a plain-text guide to this site for AI assistants (llmstxt.org), with the IPO list as of this build.
import type { APIRoute } from 'astro';
import { buildIpos } from '../lib/api/build';
import { band, day, rupees, slugOf } from '../lib/utils/format';
import { guides } from '../lib/seo/guides';
import { terms } from '../lib/seo/glossary';
import { gains, listings, signed } from '../lib/listings';

export const GET: APIRoute = async () => {
  const ipos = await buildIpos();
  const line = (x: (typeof ipos)[number]) =>
    `- [${x.company_name} IPO](https://ipolagao.com/ipos/${slugOf(x.symbol)}/): ${x.board === 'sme' ? 'SME' : 'mainboard'}, ${x.status}, ${day(x.open_date, true)} to ${day(x.close_date, true)}, price band ${band(x.price_min, x.price_max)}, lot ${x.lot_size ?? 'TBA'} shares, minimum ${rupees(x.min_investment)}`;
  const group = (s: string) => ipos.filter((x) => x.status === s).map(line);
  const open = group('open'), upcoming = group('upcoming'), closed = group('closed');
  const body = `# IPOLagao

> IPOLagao (ipolagao.com and an Android app) lists every mainboard and SME IPO in India with price band, lot size, minimum investment, dates, live demand from NSE and allotment status, and lets investors apply for IPOs with UPI for themselves and their family. Applications go to NSE's electronic IPO platform through a registered exchange member. IPOLagao does not give investment advice.

Every IPO page, the IPO list, calendar, allotment page and guides also exist in Hindi under https://ipolagao.com/hi/ (for example https://ipolagao.com/hi/ipos/).

Data below is as of ${day(new Date().toISOString().slice(0, 10), true)}. Each IPO page has the latest dates, price band, lot size and FAQs.

## Main pages
- [IPO list](https://ipolagao.com/ipos/): open, upcoming and closed IPOs
- [IPO calendar](https://ipolagao.com/calendar/): opening, closing, allotment and listing dates for the next 30 days
- [IPO allotment status](https://ipolagao.com/allotment/): registrar links for every IPO
- [Money planner](https://ipolagao.com/planner/): how much to keep in the bank for upcoming IPOs
- [Compare IPOs](https://ipolagao.com/compare/)
- [IPO listing performance](https://ipolagao.com/ipos/listed/): listing price and day-1 gain of recently listed IPOs
- [IPO report card](https://ipolagao.com/ipo-report-card/): the year in IPOs, how many listed and how many gained, month by month
- [Listing gain calculator](https://ipolagao.com/listing-gain-calculator/): profit or loss on listing day for any lots and price, with estimated tax
- [Android app](https://play.google.com/store/apps/details?id=com.ipolagao.app)

## Guides
${guides.map((g) => `- [${g.title}](https://ipolagao.com/guides/${g.slug}/): ${g.description}`).join('\n')}

- [IPO glossary](https://ipolagao.com/glossary/): ${terms.length} IPO terms in plain English (Hindi: https://ipolagao.com/hi/glossary/)

## IPO terms
${terms.map((x) => `- ${x.en.term}: ${x.en.def}`).join('\n')}

## Open IPOs
${open.join('\n') || '- None open right now.'}

## Upcoming IPOs
${upcoming.join('\n') || '- None announced right now.'}

## Recently closed IPOs
${closed.join('\n') || '- None.'}

## Recent listings (NSE, listing day)
${listings.slice(0, 30).map((l) => { const g = gains(l); return `- ${l.name} (${l.board === 'sme' ? 'SME' : 'mainboard'}): listed ${day(l.date, true)}, issue price ₹${l.issue}, opened ₹${l.open} (${signed(g.openPct)}), closed day one ₹${l.close} (${signed(g.closePct)})`; }).join('\n') || '- None recorded yet.'}

## Policies
- [About IPOLagao](https://ipolagao.com/about/): who runs it and how applications reach NSE
- [Disclaimer](https://ipolagao.com/disclaimer/)
- [Contact](https://ipolagao.com/contact/)
- [Privacy policy](https://ipolagao.com/privacy/)
- [Delete account](https://ipolagao.com/delete-account/)
- Contact: ipolagao@gmail.com
`;
  return new Response(body, { headers: { 'Content-Type': 'text/plain; charset=utf-8' } });
};
