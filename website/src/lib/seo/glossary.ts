// IPO glossary: every term in English and Hindi, shown on /glossary/ and /hi/glossary/ (DefinedTermSet data)
// and listed in /llms.txt. Keep facts general, Indian-market and in line with the guides in guides.ts.
// Nothing here is investment advice.

export const GLOSSARY_UPDATED = '2026-12-12';

interface Text {
  term: string;
  /** First sentence answers "what is X" on its own (what search engines and AI assistants quote). */
  def: string;
  example?: string;
}
export interface Term {
  id: string; // anchor: /glossary/#id
  group: GroupId;
  en: Text;
  hi: Text;
  /** Guide slug in guides.ts with more detail. */
  guide?: string;
}

export type GroupId = 'basics' | 'docs' | 'categories' | 'applying' | 'after' | 'grey';
export const GROUPS: Record<GroupId, { en: string; hi: string }> = {
  basics: { en: 'IPO basics', hi: 'IPO की बुनियादी बातें' },
  docs: { en: 'Documents and the people behind an IPO', hi: 'दस्तावेज़ और IPO से जुड़े लोग' },
  categories: { en: 'Investor categories', hi: 'निवेशकों की कैटेगरी' },
  applying: { en: 'Applying', hi: 'आवेदन करना' },
  after: { en: 'After the IPO closes', hi: 'IPO बंद होने के बाद' },
  grey: { en: 'Unofficial market words', hi: 'अनौपचारिक बाज़ार के शब्द' },
};

export const terms: Term[] = [
  // ---- basics
  {
    id: 'ipo', group: 'basics', guide: 'what-is-an-ipo',
    en: { term: 'IPO (initial public offering)', def: 'An IPO is when a company sells its shares to the public for the first time and then lists them on a stock exchange such as NSE or BSE. Investors apply during a 3-day window and the shares start trading a few working days after it closes.' },
    hi: { term: 'IPO (इनिशियल पब्लिक ऑफ़रिंग)', def: 'IPO तब होता है जब कोई कंपनी पहली बार अपने शेयर आम लोगों को बेचती है और फिर उन्हें NSE या BSE जैसे स्टॉक एक्सचेंज पर लिस्ट करती है। निवेशक 3 दिन के अंदर आवेदन करते हैं और IPO बंद होने के कुछ कामकाजी दिन बाद शेयरों में ट्रेडिंग शुरू होती है।' },
  },
  {
    id: 'mainboard-ipo', group: 'basics', guide: 'mainboard-vs-sme-ipo',
    en: { term: 'Mainboard IPO', def: 'A mainboard IPO is a larger issue that lists on the main NSE and BSE platforms. The minimum application is one lot, usually around ₹14,000 to ₹15,000.' },
    hi: { term: 'मेनबोर्ड IPO', def: 'मेनबोर्ड IPO बड़ा इश्यू होता है जो NSE और BSE के मुख्य प्लेटफ़ॉर्म पर लिस्ट होता है। कम से कम एक लॉट के लिए आवेदन करना होता है, जो आमतौर पर ₹14,000 से ₹15,000 के आसपास होता है।' },
  },
  {
    id: 'sme-ipo', group: 'basics', guide: 'mainboard-vs-sme-ipo',
    en: { term: 'SME IPO', def: 'An SME IPO is a smaller company\'s issue that lists on the exchanges\' SME platforms, NSE Emerge or BSE SME. The minimum application is much larger, usually two lots worth more than ₹2 lakh, and the shares often trade less.' },
    hi: { term: 'SME IPO', def: 'SME IPO छोटी कंपनी का इश्यू होता है जो एक्सचेंज के SME प्लेटफ़ॉर्म, NSE Emerge या BSE SME, पर लिस्ट होता है। इसमें कम से कम आवेदन काफ़ी बड़ा होता है, आमतौर पर दो लॉट जिनकी क़ीमत ₹2 लाख से ज़्यादा हो, और शेयरों में ट्रेडिंग अक्सर कम होती है।' },
  },
  {
    id: 'book-building', group: 'basics', guide: 'what-is-an-ipo',
    en: { term: 'Book building', def: 'Book building is the way most Indian IPOs are priced: the company announces a price band, investors bid within it, and the final price is fixed from the bids after the issue closes.' },
    hi: { term: 'बुक बिल्डिंग', def: 'बुक बिल्डिंग वह तरीका है जिससे भारत में ज़्यादातर IPO की क़ीमत तय होती है: कंपनी प्राइस बैंड बताती है, निवेशक उसके अंदर बोली लगाते हैं, और इश्यू बंद होने के बाद बोलियों के आधार पर फ़ाइनल प्राइस तय होता है।' },
  },
  {
    id: 'fixed-price-issue', group: 'basics',
    en: { term: 'Fixed price issue', def: 'A fixed price issue has one price announced in advance instead of a price band, so every applicant pays the same known price. Some SME IPOs use it.' },
    hi: { term: 'फ़िक्स्ड प्राइस इश्यू', def: 'फ़िक्स्ड प्राइस इश्यू में प्राइस बैंड की जगह पहले से एक ही क़ीमत तय होती है, इसलिए हर आवेदक वही क़ीमत देता है। कुछ SME IPO इस तरीके से आते हैं।' },
  },
  {
    id: 'price-band', group: 'basics',
    en: { term: 'Price band', def: 'The price band is the range within which you can bid for an IPO share, for example ₹120 to ₹127. The upper price can be at most 20% above the lower price.', example: 'Price band ₹120–₹127: you may bid at any price in this range, or at the cut-off price if you are a retail investor.' },
    hi: { term: 'प्राइस बैंड', def: 'प्राइस बैंड वह दायरा है जिसके अंदर आप IPO के शेयर के लिए बोली लगा सकते हैं, जैसे ₹120 से ₹127। ऊपरी क़ीमत निचली क़ीमत से ज़्यादा से ज़्यादा 20% ऊपर हो सकती है।', example: 'प्राइस बैंड ₹120–₹127: आप इस दायरे में किसी भी क़ीमत पर बोली लगा सकते हैं, या रिटेल निवेशक हों तो कट-ऑफ़ प्राइस पर।' },
  },
  {
    id: 'lot-size', group: 'basics', guide: 'ipo-application-limits',
    en: { term: 'Lot size', def: 'The lot size is the fixed number of shares you must apply for in one go; you can only apply in whole lots. Minimum investment = lot size × upper price of the band.', example: 'Lot size 118 shares, upper price ₹127: one lot costs 118 × ₹127 = ₹14,986.' },
    hi: { term: 'लॉट साइज़', def: 'लॉट साइज़ शेयरों की वह तय संख्या है जिसके लिए एक बार में आवेदन करना होता है; आवेदन सिर्फ़ पूरे लॉट में होता है। कम से कम निवेश = लॉट साइज़ × प्राइस बैंड की ऊपरी क़ीमत।', example: 'लॉट साइज़ 118 शेयर, ऊपरी क़ीमत ₹127: एक लॉट = 118 × ₹127 = ₹14,986।' },
  },
  {
    id: 'issue-size', group: 'basics',
    en: { term: 'Issue size', def: 'The issue size is the total amount the IPO raises, usually given in crore rupees. It is the fresh issue plus the offer for sale.' },
    hi: { term: 'इश्यू साइज़', def: 'इश्यू साइज़ वह कुल रक़म है जो IPO से जुटाई जाती है, आमतौर पर करोड़ रुपये में बताई जाती है। यह फ़्रेश इश्यू और ऑफ़र फ़ॉर सेल को मिलाकर होती है।' },
  },
  {
    id: 'fresh-issue', group: 'basics', guide: 'what-is-an-ipo',
    en: { term: 'Fresh issue', def: 'A fresh issue is new shares created and sold by the company; the money goes to the company, for example to grow the business or repay debt.' },
    hi: { term: 'फ़्रेश इश्यू', def: 'फ़्रेश इश्यू में कंपनी नए शेयर बनाकर बेचती है; पैसा कंपनी को मिलता है, जैसे कारोबार बढ़ाने या क़र्ज़ चुकाने के लिए।' },
  },
  {
    id: 'ofs', group: 'basics', guide: 'what-is-an-ipo',
    en: { term: 'OFS (offer for sale)', def: 'An offer for sale is when existing shareholders, such as promoters or early investors, sell some of their shares in the IPO; the money goes to them, not to the company.', example: 'An issue of ₹1,000 crore with ₹300 crore fresh issue and ₹700 crore OFS: only ₹300 crore reaches the company.' },
    hi: { term: 'OFS (ऑफ़र फ़ॉर सेल)', def: 'ऑफ़र फ़ॉर सेल में मौजूदा शेयरधारक, जैसे प्रमोटर या शुरुआती निवेशक, IPO में अपने कुछ शेयर बेचते हैं; पैसा उन्हें मिलता है, कंपनी को नहीं।', example: '₹1,000 करोड़ का इश्यू जिसमें ₹300 करोड़ फ़्रेश इश्यू और ₹700 करोड़ OFS है: कंपनी तक सिर्फ़ ₹300 करोड़ पहुँचते हैं।' },
  },
  {
    id: 'face-value', group: 'basics',
    en: { term: 'Face value', def: 'Face value is the nominal value of one share written in the company\'s records, often ₹1, ₹2 or ₹10. It is not the price you pay; the IPO price is face value plus a premium.' },
    hi: { term: 'फ़ेस वैल्यू', def: 'फ़ेस वैल्यू एक शेयर की काग़ज़ी क़ीमत है जो कंपनी के रिकॉर्ड में लिखी होती है, अक्सर ₹1, ₹2 या ₹10। यह वह क़ीमत नहीं है जो आप देते हैं; IPO की क़ीमत फ़ेस वैल्यू और प्रीमियम को मिलाकर होती है।' },
  },
  {
    id: 'demat-account', group: 'basics',
    en: { term: 'Demat account', def: 'A demat account holds your shares in electronic form with NSDL or CDSL. You need one in your own name to apply for an IPO, because allotted shares are credited to it.' },
    hi: { term: 'डीमैट अकाउंट', def: 'डीमैट अकाउंट आपके शेयर इलेक्ट्रॉनिक रूप में NSDL या CDSL के पास रखता है। IPO में आवेदन के लिए अपने नाम का डीमैट अकाउंट ज़रूरी है, क्योंकि अलॉट हुए शेयर उसी में आते हैं।' },
  },

  // ---- documents and people
  {
    id: 'drhp', group: 'docs',
    en: { term: 'DRHP (draft red herring prospectus)', def: 'The DRHP is the first draft of the IPO offer document that a company files with SEBI. It describes the business, finances, risks and plans, but not yet the price or dates.' },
    hi: { term: 'DRHP (ड्राफ़्ट रेड हेरिंग प्रॉस्पेक्टस)', def: 'DRHP IPO के ऑफ़र डॉक्यूमेंट का पहला ड्राफ़्ट है जो कंपनी SEBI में जमा करती है। इसमें कारोबार, वित्तीय स्थिति, जोखिम और योजनाएँ होती हैं, पर अभी क़ीमत या तारीख़ें नहीं होतीं।' },
  },
  {
    id: 'rhp', group: 'docs',
    en: { term: 'RHP (red herring prospectus)', def: 'The RHP is the offer document published just before the IPO opens, with the issue size, dates and objects of the issue; the price band is announced alongside it. It is the document to read before you apply. After the price is fixed, the final version is called the prospectus.' },
    hi: { term: 'RHP (रेड हेरिंग प्रॉस्पेक्टस)', def: 'RHP वह ऑफ़र डॉक्यूमेंट है जो IPO खुलने से ठीक पहले जारी होता है, जिसमें इश्यू साइज़, तारीख़ें और पैसे का इस्तेमाल लिखा होता है; प्राइस बैंड इसके साथ घोषित होता है। आवेदन से पहले यही डॉक्यूमेंट पढ़ना चाहिए। क़ीमत तय होने के बाद इसका फ़ाइनल रूप प्रॉस्पेक्टस कहलाता है।' },
  },
  {
    id: 'objects-of-the-issue', group: 'docs',
    en: { term: 'Objects of the issue', def: 'The objects of the issue are what the company says it will do with the money from the fresh issue, such as building a plant, repaying loans or general corporate purposes. They are listed in the RHP.' },
    hi: { term: 'इश्यू का उद्देश्य (ऑब्जेक्ट्स ऑफ़ द इश्यू)', def: 'इश्यू का उद्देश्य बताता है कि कंपनी फ़्रेश इश्यू के पैसे का क्या करेगी, जैसे फ़ैक्ट्री बनाना, क़र्ज़ चुकाना या सामान्य कॉर्पोरेट कामकाज। यह RHP में लिखा होता है।' },
  },
  {
    id: 'promoter', group: 'docs',
    en: { term: 'Promoter', def: 'A promoter is the person or group that founded or controls the company, named as promoter in the offer document. A part of the promoters\' shares is locked in after listing.' },
    hi: { term: 'प्रमोटर', def: 'प्रमोटर वह व्यक्ति या समूह है जिसने कंपनी शुरू की या जो उसे नियंत्रित करता है, और जिसका नाम ऑफ़र डॉक्यूमेंट में प्रमोटर के रूप में होता है। लिस्टिंग के बाद प्रमोटरों के शेयरों का एक हिस्सा लॉक-इन रहता है।' },
  },
  {
    id: 'lead-manager', group: 'docs',
    en: { term: 'Book running lead manager (BRLM)', def: 'The book running lead manager is the SEBI-registered merchant banker that manages the IPO for the company: it prepares the offer document, markets the issue and runs the book building.' },
    hi: { term: 'बुक रनिंग लीड मैनेजर (BRLM)', def: 'बुक रनिंग लीड मैनेजर SEBI में रजिस्टर्ड मर्चेंट बैंकर है जो कंपनी के लिए IPO संभालता है: ऑफ़र डॉक्यूमेंट तैयार करता है, इश्यू की मार्केटिंग करता है और बुक बिल्डिंग चलाता है।' },
  },
  {
    id: 'registrar', group: 'docs', guide: 'ipo-allotment-status',
    en: { term: 'Registrar', def: 'The registrar is the company that processes all IPO applications and decides the allotment, for example KFin Technologies, MUFG Intime (formerly Link Intime) or Bigshare. You check your allotment status on the registrar\'s website.' },
    hi: { term: 'रजिस्ट्रार', def: 'रजिस्ट्रार वह कंपनी है जो IPO के सभी आवेदनों को प्रोसेस करती है और अलॉटमेंट तय करती है, जैसे KFin Technologies, MUFG Intime (पहले Link Intime) या Bigshare। अलॉटमेंट स्टेटस रजिस्ट्रार की वेबसाइट पर देखा जाता है।' },
  },
  {
    id: 'anchor-investor', group: 'docs',
    en: { term: 'Anchor investor', def: 'Anchor investors are large institutions, such as mutual funds and insurance companies, who buy part of the QIB portion one working day before the IPO opens. Their shares are locked in: half for 30 days and half for 90 days after allotment.' },
    hi: { term: 'एंकर निवेशक', def: 'एंकर निवेशक बड़े संस्थान होते हैं, जैसे म्यूचुअल फ़ंड और बीमा कंपनियाँ, जो IPO खुलने से एक कामकाजी दिन पहले QIB हिस्से का कुछ भाग ख़रीदते हैं। उनके शेयर लॉक-इन रहते हैं: आधे 30 दिन और आधे अलॉटमेंट के 90 दिन बाद तक।' },
  },
  {
    id: 'market-maker', group: 'docs', guide: 'mainboard-vs-sme-ipo',
    en: { term: 'Market maker', def: 'A market maker is a broker that must keep buying and selling an SME company\'s shares after listing, so that investors can trade them. SME IPOs have a market maker for at least three years.' },
    hi: { term: 'मार्केट मेकर', def: 'मार्केट मेकर वह ब्रोकर है जिसे लिस्टिंग के बाद SME कंपनी के शेयर लगातार ख़रीदने और बेचने होते हैं, ताकि निवेशक उनमें ट्रेड कर सकें। SME IPO में कम से कम तीन साल तक मार्केट मेकर होता है।' },
  },

  // ---- investor categories
  {
    id: 'retail-investor', group: 'categories', guide: 'ipo-cut-off-price-retail-hni',
    en: { term: 'Retail investor (RII)', def: 'A retail individual investor applies for up to ₹2 lakh in an IPO, worked out at the upper end of the price band. Retail investors can bid at the cut-off price and, in oversubscribed issues, get one lot by lottery.' },
    hi: { term: 'रिटेल निवेशक (RII)', def: 'रिटेल निवेशक किसी IPO में ₹2 लाख तक का आवेदन करता है, जो प्राइस बैंड की ऊपरी क़ीमत पर गिना जाता है। रिटेल निवेशक कट-ऑफ़ प्राइस पर बोली लगा सकते हैं और ज़्यादा सब्सक्रिप्शन होने पर लॉटरी से एक लॉट पाते हैं।' },
  },
  {
    id: 'nii-hni', group: 'categories', guide: 'ipo-cut-off-price-retail-hni',
    en: { term: 'NII / HNI (non-institutional investor)', def: 'A non-institutional investor, often called HNI, is an individual or company that applies for more than ₹2 lakh. Small NII (sNII) is above ₹2 lakh up to ₹10 lakh; big NII (bNII) is above ₹10 lakh. NIIs must bid at a price, not at cut-off.' },
    hi: { term: 'NII / HNI (नॉन-इंस्टीट्यूशनल निवेशक)', def: 'नॉन-इंस्टीट्यूशनल निवेशक, जिसे अक्सर HNI कहते हैं, वह व्यक्ति या कंपनी है जो ₹2 लाख से ज़्यादा का आवेदन करती है। स्मॉल NII (sNII) ₹2 लाख से ऊपर ₹10 लाख तक, और बिग NII (bNII) ₹10 लाख से ऊपर। NII को क़ीमत बतानी होती है, कट-ऑफ़ पर बोली नहीं लगती।' },
  },
  {
    id: 'qib', group: 'categories',
    en: { term: 'QIB (qualified institutional buyer)', def: 'QIBs are large regulated institutions such as mutual funds, banks, insurance companies and foreign portfolio investors. In most mainboard IPOs up to half of the issue is kept for them.' },
    hi: { term: 'QIB (क्वालिफ़ाइड इंस्टीट्यूशनल बायर)', def: 'QIB बड़े नियमन वाले संस्थान होते हैं, जैसे म्यूचुअल फ़ंड, बैंक, बीमा कंपनियाँ और विदेशी पोर्टफ़ोलियो निवेशक। ज़्यादातर मेनबोर्ड IPO में इश्यू का आधा हिस्सा तक इनके लिए रखा जाता है।' },
  },
  {
    id: 'reservation', group: 'categories',
    en: { term: 'Reservation (quota)', def: 'Reservation is the share of an IPO kept for each investor category. In most mainboard IPOs it is up to 50% for QIBs, at least 15% for NIIs and at least 35% for retail investors; some issues also keep a small quota for employees or shareholders of a listed parent company.' },
    hi: { term: 'रिज़र्वेशन (कोटा)', def: 'रिज़र्वेशन IPO का वह हिस्सा है जो हर निवेशक कैटेगरी के लिए रखा जाता है। ज़्यादातर मेनबोर्ड IPO में QIB के लिए 50% तक, NII के लिए कम से कम 15% और रिटेल के लिए कम से कम 35%; कुछ इश्यू कर्मचारियों या लिस्टेड पैरेंट कंपनी के शेयरधारकों के लिए छोटा कोटा भी रखते हैं।' },
  },
  {
    id: 'shareholder-quota', group: 'categories',
    en: { term: 'Shareholder quota', def: 'A shareholder quota is a part of an IPO kept for people who hold shares of the listed parent or group company on a set date. Eligible investors can apply in this category as well as in the retail or NII category.' },
    hi: { term: 'शेयरधारक कोटा', def: 'शेयरधारक कोटा IPO का वह हिस्सा है जो उन लोगों के लिए रखा जाता है जिनके पास तय तारीख़ पर लिस्टेड पैरेंट या ग्रुप कंपनी के शेयर हैं। पात्र निवेशक इस कैटेगरी में और रिटेल या NII कैटेगरी में भी आवेदन कर सकते हैं।' },
  },

  // ---- applying
  {
    id: 'asba', group: 'applying', guide: 'asba-vs-upi-ipo-application',
    en: { term: 'ASBA (application supported by blocked amount)', def: 'ASBA means the application money stays in your bank account and is only blocked; it is debited only for the shares you are allotted. Every IPO application in India works this way, whether you apply through net banking or UPI.' },
    hi: { term: 'ASBA (एप्लिकेशन सपोर्टेड बाय ब्लॉक्ड अमाउंट)', def: 'ASBA का मतलब है कि आवेदन का पैसा आपके बैंक अकाउंट में ही रहता है, बस ब्लॉक होता है; कटता सिर्फ़ उतना है जितने शेयर अलॉट हों। भारत में हर IPO आवेदन ऐसे ही होता है, चाहे नेट बैंकिंग से करें या UPI से।' },
  },
  {
    id: 'upi-mandate', group: 'applying', guide: 'how-to-apply-for-ipo-with-upi',
    en: { term: 'UPI mandate', def: 'A UPI mandate is the request that appears in your UPI app after you apply for an IPO; approving it blocks the money in your bank account. It must be approved by 5 PM on the IPO\'s last day, and UPI can be used for bids up to ₹5 lakh.' },
    hi: { term: 'UPI मैंडेट', def: 'UPI मैंडेट वह रिक्वेस्ट है जो IPO में आवेदन के बाद आपके UPI ऐप में आती है; इसे मंज़ूर करने पर बैंक अकाउंट में पैसा ब्लॉक हो जाता है। इसे IPO के आख़िरी दिन शाम 5 बजे तक मंज़ूर करना होता है, और UPI से ₹5 लाख तक की बोली लग सकती है।' },
  },
  {
    id: 'bid', group: 'applying',
    en: { term: 'Bid', def: 'A bid is your application for a number of lots at a price within the price band. One application can carry up to three bids at different prices; only one can be allotted.' },
    hi: { term: 'बोली (बिड)', def: 'बोली प्राइस बैंड के अंदर किसी क़ीमत पर कुछ लॉट के लिए आपका आवेदन है। एक आवेदन में अलग-अलग क़ीमतों पर तीन तक बोलियाँ हो सकती हैं; अलॉटमेंट सिर्फ़ एक पर होता है।' },
  },
  {
    id: 'cut-off-price', group: 'applying', guide: 'ipo-cut-off-price-retail-hni',
    en: { term: 'Cut-off price', def: 'Bidding at the cut-off price means you agree to buy at whatever final price is set within the band; the upper price is blocked, and any difference is released. Only retail investors and some reserved categories can bid at cut-off.' },
    hi: { term: 'कट-ऑफ़ प्राइस', def: 'कट-ऑफ़ प्राइस पर बोली का मतलब है कि बैंड के अंदर जो भी फ़ाइनल क़ीमत तय हो, आप उसी पर ख़रीदने को तैयार हैं; ऊपरी क़ीमत ब्लॉक होती है और फ़र्क़ का पैसा छूट जाता है। कट-ऑफ़ पर सिर्फ़ रिटेल निवेशक और कुछ रिज़र्व कैटेगरी बोली लगा सकती हैं।' },
  },
  {
    id: 'one-application-per-pan', group: 'applying', guide: 'ipo-application-limits',
    en: { term: 'One application per PAN', def: 'Each PAN can make only one application in an IPO category; extra applications with the same PAN are rejected. Family members can each apply with their own PAN, demat account and bank account or UPI ID.' },
    hi: { term: 'एक PAN, एक आवेदन', def: 'हर PAN से किसी IPO की एक कैटेगरी में सिर्फ़ एक आवेदन हो सकता है; उसी PAN से और आवेदन रिजेक्ट हो जाते हैं। परिवार का हर सदस्य अपने PAN, डीमैट अकाउंट और बैंक अकाउंट या UPI ID से अलग आवेदन कर सकता है।' },
  },

  // ---- after closing
  {
    id: 'subscription', group: 'after',
    en: { term: 'Subscription (times subscribed)', def: 'Subscription shows how many shares were applied for compared with the shares on offer, given as "times". Above 1× means more demand than shares; it is reported separately for each investor category.', example: 'Retail portion 25× subscribed: retail investors applied for 25 times the shares kept for them.' },
    hi: { term: 'सब्सक्रिप्शन (कितने गुना)', def: 'सब्सक्रिप्शन बताता है कि जितने शेयर ऑफ़र हुए, उनके मुक़ाबले कितने शेयरों के लिए आवेदन आए, "गुना" में। 1 गुना से ऊपर का मतलब शेयरों से ज़्यादा माँग; यह हर निवेशक कैटेगरी के लिए अलग बताया जाता है।', example: 'रिटेल हिस्सा 25 गुना सब्सक्राइब: रिटेल निवेशकों ने अपने लिए रखे शेयरों के 25 गुना के लिए आवेदन किया।' },
  },
  {
    id: 'oversubscription', group: 'after',
    en: { term: 'Oversubscription', def: 'An IPO is oversubscribed when applications are for more shares than are on offer. Then not everyone gets shares: in the retail category the registrar gives one lot to as many applicants as possible by lottery.' },
    hi: { term: 'ओवरसब्सक्रिप्शन', def: 'जब ऑफ़र से ज़्यादा शेयरों के लिए आवेदन आते हैं, तो IPO ओवरसब्सक्राइब होता है। तब सबको शेयर नहीं मिलते: रिटेल कैटेगरी में रजिस्ट्रार लॉटरी से ज़्यादा से ज़्यादा आवेदकों को एक-एक लॉट देता है।' },
  },
  {
    id: 'basis-of-allotment', group: 'after', guide: 'ipo-allotment-status',
    en: { term: 'Basis of allotment', def: 'The basis of allotment is the rule the registrar uses to decide who gets how many shares, finalised one working day after the IPO closes (T+1) together with the stock exchange.' },
    hi: { term: 'बेसिस ऑफ़ अलॉटमेंट', def: 'बेसिस ऑफ़ अलॉटमेंट वह नियम है जिससे रजिस्ट्रार तय करता है कि किसे कितने शेयर मिलेंगे; यह IPO बंद होने के एक कामकाजी दिन बाद (T+1) स्टॉक एक्सचेंज के साथ तय होता है।' },
  },
  {
    id: 'allotment-status', group: 'after', guide: 'ipo-allotment-status',
    en: { term: 'Allotment status', def: 'Allotment status tells you whether you got shares in an IPO. You can check it on the registrar\'s website, on BSE or NSE with your PAN or application number, usually from the evening of T+1.' },
    hi: { term: 'अलॉटमेंट स्टेटस', def: 'अलॉटमेंट स्टेटस बताता है कि IPO में आपको शेयर मिले या नहीं। इसे रजिस्ट्रार की वेबसाइट, BSE या NSE पर PAN या एप्लिकेशन नंबर से देखा जा सकता है, आमतौर पर T+1 की शाम से।' },
  },
  {
    id: 'unblocking', group: 'after',
    en: { term: 'Funds unblocking (refund)', def: 'Funds unblocking is when the blocked money for shares you did not get is released in your bank account, by T+2. Because the money was only blocked, nothing is "refunded" — it simply becomes usable again.' },
    hi: { term: 'पैसा अनब्लॉक होना (रिफ़ंड)', def: 'जिन शेयरों का अलॉटमेंट नहीं हुआ, उनका ब्लॉक पैसा T+2 तक आपके बैंक अकाउंट में छूट जाता है। पैसा सिर्फ़ ब्लॉक था, इसलिए "रिफ़ंड" नहीं होता — वह फिर से इस्तेमाल के लिए उपलब्ध हो जाता है।' },
  },
  {
    id: 't-plus-3', group: 'after', guide: 'what-is-an-ipo',
    en: { term: 'T+3 listing', def: 'T+3 is the IPO timeline in India: T is the closing day, allotment is fixed on T+1, shares and unblocked money reach investors on T+2, and the shares list on T+3, all counted in working days.' },
    hi: { term: 'T+3 लिस्टिंग', def: 'T+3 भारत में IPO की समय-सीमा है: T आख़िरी दिन है, T+1 को अलॉटमेंट तय होता है, T+2 को शेयर और अनब्लॉक पैसा निवेशकों तक पहुँचता है, और T+3 को शेयर लिस्ट होते हैं; सब कामकाजी दिनों में गिना जाता है।' },
  },
  {
    id: 'listing-day', group: 'after',
    en: { term: 'Listing day', def: 'Listing day is when IPO shares start trading on the exchange. The opening price is found in a special pre-open session in the morning, and normal trading in the shares starts at 10 AM.' },
    hi: { term: 'लिस्टिंग का दिन', def: 'लिस्टिंग का दिन वह है जब IPO के शेयरों में एक्सचेंज पर ट्रेडिंग शुरू होती है। सुबह एक ख़ास प्री-ओपन सेशन में खुलने की क़ीमत तय होती है, और सुबह 10 बजे से सामान्य ट्रेडिंग शुरू होती है।' },
  },
  {
    id: 'listing-gain', group: 'after',
    en: { term: 'Listing gain', def: 'Listing gain is the profit (or loss) on the first trading day: the difference between the listing price and the issue price, usually given as a percentage.', example: 'Issue price ₹127, lists at ₹150: listing gain = (150 − 127) ÷ 127 ≈ 18%. On one lot of 118 shares that is about ₹2,714 before charges.' },
    hi: { term: 'लिस्टिंग गेन', def: 'लिस्टिंग गेन पहले ट्रेडिंग दिन का मुनाफ़ा (या नुक़सान) है: लिस्टिंग प्राइस और इश्यू प्राइस का फ़र्क़, आमतौर पर प्रतिशत में।', example: 'इश्यू प्राइस ₹127, लिस्टिंग ₹150 पर: लिस्टिंग गेन = (150 − 127) ÷ 127 ≈ 18%। 118 शेयर के एक लॉट पर यह ख़र्च से पहले लगभग ₹2,714 है।' },
  },
  {
    id: 'lock-in', group: 'after',
    en: { term: 'Lock-in period', def: 'A lock-in period is the time during which some shareholders cannot sell their shares after listing, such as anchor investors (30 and 90 days) and promoters (at least 18 months for their minimum holding). Shares you get as a retail investor have no lock-in.' },
    hi: { term: 'लॉक-इन अवधि', def: 'लॉक-इन अवधि वह समय है जिसमें लिस्टिंग के बाद कुछ शेयरधारक अपने शेयर नहीं बेच सकते, जैसे एंकर निवेशक (30 और 90 दिन) और प्रमोटर (अपनी न्यूनतम हिस्सेदारी के लिए कम से कम 18 महीने)। रिटेल निवेशक के रूप में मिले शेयरों पर कोई लॉक-इन नहीं होता।' },
  },

  // ---- grey market (explained, not shown on IPOLagao)
  {
    id: 'gmp', group: 'grey',
    en: { term: 'GMP (grey market premium)', def: 'GMP is the unofficial extra price at which some people say IPO shares are being traded before listing. It is not regulated by SEBI, not published by any exchange and often wrong, which is why IPOLagao does not show it.', example: 'Issue price ₹127 and a reported GMP of ₹20 suggests an expected listing near ₹147, but the actual listing can be very different.' },
    hi: { term: 'GMP (ग्रे मार्केट प्रीमियम)', def: 'GMP वह अनौपचारिक अतिरिक्त क़ीमत है जिस पर, कहा जाता है, लिस्टिंग से पहले IPO के शेयरों का सौदा हो रहा है। यह SEBI के नियमन में नहीं है, कोई एक्सचेंज इसे जारी नहीं करता और यह अक्सर ग़लत निकलता है, इसलिए IPOLagao इसे नहीं दिखाता।', example: 'इश्यू प्राइस ₹127 और बताया गया GMP ₹20 हो तो लिस्टिंग ₹147 के आसपास होने का अंदाज़ा लगाया जाता है, पर असली लिस्टिंग बहुत अलग हो सकती है।' },
  },
  {
    id: 'kostak', group: 'grey',
    en: { term: 'Kostak rate', def: 'Kostak is an unofficial grey-market deal where someone pays a fixed amount for your IPO application before allotment, whether or not you get shares. Such deals are unregulated and risky, and you have no legal protection.' },
    hi: { term: 'कोस्टक रेट', def: 'कोस्टक ग्रे मार्केट का अनौपचारिक सौदा है जिसमें कोई अलॉटमेंट से पहले आपके IPO आवेदन के लिए तय रक़म देता है, चाहे शेयर मिलें या नहीं। ऐसे सौदे नियमन से बाहर और जोखिम भरे हैं, और इनमें आपको कोई क़ानूनी सुरक्षा नहीं मिलती।' },
  },
  {
    id: 'subject-to-sauda', group: 'grey',
    en: { term: 'Subject to sauda', def: 'Subject to sauda is an unofficial grey-market deal for an IPO application that pays only if the application gets an allotment. Like GMP and kostak, it is unregulated and has no legal protection.' },
    hi: { term: 'सब्जेक्ट टू सौदा', def: 'सब्जेक्ट टू सौदा IPO आवेदन का अनौपचारिक ग्रे मार्केट सौदा है, जिसमें पैसा तभी मिलता है जब आवेदन पर अलॉटमेंट हो। GMP और कोस्टक की तरह यह भी नियमन से बाहर है और इसमें कोई क़ानूनी सुरक्षा नहीं है।' },
  },
];
