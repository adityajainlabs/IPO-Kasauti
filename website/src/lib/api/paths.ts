// Static paths for IPO pages, shared by the English and Hindi routes.
import { buildAllIpos, buildIpo, buildIpos } from './build';
import { slugOf } from '../utils/format';

export async function ipoPaths() {
  const all = await buildIpos();
  const order = { open: 0, upcoming: 1, closed: 2, listed: 3, archived: 4 };
  const out = [];
  for (const s of await buildAllIpos()) {
    const x = await buildIpo(s.id);
    // Other live IPOs to link to (open and upcoming first), so crawlers and readers find them.
    const others = all.filter((o) => o.id !== s.id).sort((a, b) => order[a.status] - order[b.status]).slice(0, 6);
    if (x) out.push({ params: { slug: slugOf(s.symbol) }, props: { x, others } });
  }
  return out;
}
