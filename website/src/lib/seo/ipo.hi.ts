// Hindi versions of the IPO page summary and FAQs (see ipo.ts). Same rules: only the IPO's own data,
// missing values are left out, never guessed.
import type { IpoDetail } from '../../types/api';
import { band, crore, issueValue, num, rupees } from '../utils/format.ts';

const MONTHS = ['जनवरी', 'फ़रवरी', 'मार्च', 'अप्रैल', 'मई', 'जून', 'जुलाई', 'अगस्त', 'सितंबर', 'अक्टूबर', 'नवंबर', 'दिसंबर'];

/** "2026-12-11" → "11 दिसंबर 2026". */
export function dayHi(s: string | null | undefined): string | null {
  const m = s?.match(/^(\d{4})-(\d{2})-(\d{2})/);
  return m ? `${Number(m[3])} ${MONTHS[Number(m[2]) - 1]} ${m[1]}` : null;
}
const board = (x: IpoDetail) => (x.board === 'sme' ? 'SME' : 'मेनबोर्ड');
const reg = (x: IpoDetail) => x.registrar_name ?? x.registrar;

export function ipoSummaryHi(x: IpoDetail): string {
  const name = `${x.company_name} IPO`;
  const open = dayHi(x.open_date), close = dayHi(x.close_date);
  const allot = dayHi(x.allotment_date) ?? dayHi(x.expected_allotment_date);
  const list = dayHi(x.listing_date) ?? dayHi(x.expected_listing_date);
  const size = issueValue(x.issue_size_shares, x.price_max);
  const out: string[] = [];

  if (x.status === 'upcoming') out.push(open && close ? `${name} ${open} को खुलेगा और ${close} को बंद होगा।` : `${name} आने वाला है; बोली की तारीख़ें अभी घोषित नहीं हुई हैं।`);
  else if (x.status === 'open') out.push(close ? `${name} में ${close} शाम 5 बजे तक बोली लगाई जा सकती है${open ? ` (यह ${open} को खुला था)` : ''}।` : `${name} में अभी बोली लगाई जा सकती है।`);
  else if (x.status === 'listed') out.push(`${name} बंद हो चुका है${list ? ` और शेयर ${list} को लिस्ट हुए` : ' और शेयर लिस्ट हो चुके हैं'}।`);
  else out.push(close ? `${name} में बोली ${close} को बंद हुई।` : `${name} में बोली बंद हो चुकी है।`);

  if (x.price_min != null || x.price_max != null) out.push(`प्राइस बैंड ${band(x.price_min, x.price_max)} प्रति शेयर है${x.face_value ? ` (फ़ेस वैल्यू ${rupees(x.face_value)})` : ''}।`);
  if (x.issue_price != null) out.push(`फ़ाइनल इश्यू प्राइस ${rupees(x.issue_price)} है।`);
  if (x.lot_size) out.push(`एक लॉट में ${num(x.lot_size)} शेयर हैं${x.min_investment ? ` और कम से कम निवेश ${rupees(x.min_investment)} है` : ''}।`);
  out.push(`यह ${board(x)} इश्यू है${size ? `, लगभग ${crore(size)} का` : ''}।`);
  if (x.status === 'upcoming' || x.status === 'open') {
    if (allot) out.push(`अलॉटमेंट ${allot} को${list ? ` और लिस्टिंग ${list} को` : ''} होने की उम्मीद है।`);
  } else if (x.status !== 'listed' && allot) out.push(`अलॉटमेंट ${allot} को ${x.allotment_date ? 'हुआ' : 'होने की उम्मीद है'}${list ? `, लिस्टिंग ${list} को ${x.listing_date ? 'हुई' : 'होने की उम्मीद है'}` : ''}।`);
  if (reg(x)) out.push(`रजिस्ट्रार ${reg(x)} है।`);
  return out.join(' ');
}

export function ipoFaqsHi(x: IpoDetail): [string, string][] {
  const n = `${x.company_name} IPO`;
  const open = dayHi(x.open_date), close = dayHi(x.close_date);
  const allot = dayHi(x.allotment_date) ?? dayHi(x.expected_allotment_date);
  const list = dayHi(x.listing_date) ?? dayHi(x.expected_listing_date);
  const r = reg(x);
  const future = x.status === 'upcoming';
  const f: [string, string][] = [];

  if (open && close) f.push([`${n} कब खुलेगा और कब बंद होगा?`, `${n} ${open} को ${future ? 'खुलेगा' : 'खुला'} और ${close} को ${future || x.status === 'open' ? 'बंद होगा' : 'बंद हुआ'}। UPI मैंडेट आख़िरी दिन शाम 5 बजे तक मंज़ूर करना ज़रूरी है।`]);
  if (x.price_min != null || x.price_max != null) f.push([`${n} का प्राइस बैंड क्या है?`, `प्राइस बैंड ${band(x.price_min, x.price_max)} प्रति शेयर है।${x.issue_price != null ? ` फ़ाइनल इश्यू प्राइस ${rupees(x.issue_price)} है।` : ' रिटेल निवेशक कट-ऑफ़ प्राइस पर बोली लगा सकते हैं, जो फ़ाइनल इश्यू प्राइस होता है।'}`]);
  if (x.lot_size) f.push([`${n} का लॉट साइज़ और कम से कम निवेश कितना है?`, `एक लॉट में ${num(x.lot_size)} शेयर हैं।${x.min_investment ? ` कम से कम निवेश ${rupees(x.min_investment)} है${x.board === 'sme' ? ', क्योंकि SME IPO में न्यूनतम आवेदन बड़ा होता है' : ' (ऊपरी प्राइस पर)'}।` : ''} रिटेल निवेशक ₹2 लाख तक आवेदन कर सकते हैं।`]);
  if (allot) f.push([`${n} का अलॉटमेंट कब है?`, `अलॉटमेंट ${allot} को ${x.allotment_date ? 'हुआ' : 'होने की उम्मीद है'}।${r ? ` अलॉटमेंट स्टेटस रजिस्ट्रार ${r} की वेबसाइट पर PAN या एप्लिकेशन नंबर से देखें, या IPOLagao से आवेदन किया हो तो "मेरे आवेदन" में।` : ''}`]);
  if (list) f.push([`${n} कब लिस्ट होगा?`, `लिस्टिंग ${list} को ${x.listing_date ? 'हुई' : 'होने की उम्मीद है'}। अलॉट हुए शेयर लिस्टिंग से पहले डीमैट अकाउंट में आ जाते हैं।`]);
  if (r) f.push([`${n} का रजिस्ट्रार कौन है?`, `${r} रजिस्ट्रार है। वही अलॉटमेंट तय करता है और अलॉटमेंट स्टेटस पेज चलाता है।`]);
  f.push([`${n} मेनबोर्ड है या SME?`, x.board === 'sme' ? `${n} एक SME IPO है। SME इश्यू एक्सचेंज के SME प्लेटफ़ॉर्म पर लिस्ट होते हैं और आमतौर पर इनमें मेनबोर्ड से बड़ा न्यूनतम आवेदन लगता है।` : `${n} एक मेनबोर्ड IPO है। रिटेल निवेशक ₹2 लाख तक बोली लगा सकते हैं, कट-ऑफ़ प्राइस पर भी।`]);
  if (x.status === 'open' || x.status === 'upcoming') f.push([`${n} में UPI से आवेदन कैसे करें?`, `IPOLagao पर Google से लॉग इन करें, हर निवेशक का PAN, डीमैट अकाउंट और UPI ID जोड़ें, लॉट चुनें और पुष्टि करें। आवेदन NSE को जाता है, और आप अपने UPI ऐप में मैंडेट मंज़ूर करके रकम ब्लॉक करते हैं। रकम सिर्फ़ शेयर अलॉट होने पर कटती है।`]);
  return f;
}
