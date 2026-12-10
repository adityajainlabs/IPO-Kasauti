// Allotment for IPOs applied elsewhere: pick the IPO, get its registrar's own status page.
// Links only; registrar sites are never scraped (docs/registrar-allotment.md).
import { useState } from 'react';
import { ExternalLink } from 'lucide-react';
import type { IpoSummary } from '../../types/api';
import { liveIpos } from '../../lib/api/ipos';
import { useLive } from '../../lib/api/useLive';
import { day } from '../../lib/utils/format';
import { L, useHi } from '../../lib/i18n/lang';

export const REGISTRARS: [string, string, RegExp][] = [
  ['MUFG Intime (Link Intime)', 'https://in.mpms.mufg.com/Initial_Offer/public-issues.html', /intime|link/i],
  ['KFin Technologies', 'https://ipostatus.kfintech.com/', /kfin|karvy/i],
  ['Bigshare Services', 'https://ipo.bigshareonline.com/ipo_status.html', /bigshare/i],
  ['Integrated Registry', 'https://www.integratedregistry.in/RegistrarsToSTA.aspx', /integrated/i],
  ['MAS Services', 'https://www.masserv.com/opt.asp', /\bmas\b/i],
  ['Skyline Financial', 'https://www.skylinerta.com/ipo.php', /skyline/i],
  ['Maashitla Securities', 'https://maashitla.com/allotment-status/public-issues', /maashitla/i],
  ['Purva Sharegistry', 'https://www.purvashare.com/investor-service/ipo-query', /purva/i],
  ['Cameo Corporate', 'https://ipostatus1.cameoindia.com/', /cameo/i],
  ['BSE (any IPO)', 'https://www.bseindia.com/investors/appli_check.aspx', /^$/],
];

export default function AllotmentPicker({ initial }: { initial: IpoSummary[] }) {
  const { data } = useLive(initial, () => liveIpos());
  const [id, setId] = useState('');
  const h = useHi();
  const rows = data.filter((x) => x.status !== 'upcoming').sort((a, b) => (b.expected_allotment_date ?? '').localeCompare(a.expected_allotment_date ?? ''));
  const x = rows.find((r) => r.id === id);
  const reg = x && REGISTRARS.find(([, , re]) => re.test(x.registrar_name ?? ''));

  return (
    <div>
      <label htmlFor="allot-ipo" className="label">IPO</label>
      <select id="allot-ipo" className="field" value={id} onChange={(e) => setId(e.target.value)}>
        <option value="">Choose an IPO</option>
        {rows.map((r) => <option key={r.id} value={r.id}>{r.company_name}</option>)}
      </select>
      {x && (
        <div className="mt-4 rounded-xl bg-surf2 p-4" aria-live="polite">
          <p>
            {L(h, `Registrar: ${x.registrar_name ?? 'not known yet'}. Allotment ${x.expected_allotment_date ? `expected on ${day(x.expected_allotment_date, true)}` : 'date not known yet'}.`,
              `रजिस्ट्रार: ${x.registrar_name ?? 'अभी पता नहीं'}। अलॉटमेंट ${x.expected_allotment_date ? `${day(x.expected_allotment_date, true)} को अपेक्षित` : 'की तारीख़ अभी पता नहीं'}।`)}
          </p>
          {reg ? (
            <a href={reg[1]} target="_blank" rel="noopener" className="btn-cta mt-3">Check on {reg[0]} <ExternalLink className="size-4" /></a>
          ) : (
            <p className="mt-2 text-sm text-mut">Use the registrar's site from the list, or BSE's page for any IPO.</p>
          )}
        </div>
      )}
    </div>
  );
}
