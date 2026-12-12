// Evergreen guides for the questions people search about IPOs in India. Rendered by
// src/pages/guides/[slug].astro (page, Article and FAQPage data) and listed in /llms.txt.
// Keep every fact general and checkable; nothing here is investment advice.

export interface Guide {
  slug: string;
  title: string;
  description: string;
  updated: string; // YYYY-MM-DD
  answer: string; // the short answer shown first
  sections: { h: string; p?: string[]; steps?: string[]; list?: string[] }[];
  faqs: [string, string][];
  /** Official pages a reader can check the facts against. */
  sources?: { name: string; url: string }[];
}

export const SRC = {
  sebiInvestor: { name: 'SEBI investor website', url: 'https://investor.sebi.gov.in/' },
  sebiUpiApps: { name: 'SEBI: mobile apps for using UPI in public issues', url: 'https://www.sebi.gov.in/sebiweb/other/OtherAction.do?doRecognisedFpi=yes&intmId=43' },
  sebiUpiBanks: { name: 'SEBI: banks eligible as issuer banks for UPI', url: 'https://www.sebi.gov.in/sebiweb/other/OtherAction.do?doRecognisedFpi=yes&intmId=40' },
  sebiAsbaBanks: { name: 'SEBI: banks offering the direct ASBA facility', url: 'https://www.sebi.gov.in/sebiweb/other/OtherAction.do?doRecognisedFpi=yes&intmId=34' },
  nseIpos: { name: 'NSE: current and upcoming issues', url: 'https://www.nseindia.com/market-data/all-upcoming-issues-ipo' },
  bseAllotment: { name: 'BSE: status of issue application', url: 'https://www.bseindia.com/investors/appli_check.aspx' },
};

export const guides: Guide[] = [
  {
    slug: 'what-is-an-ipo',
    title: 'What is an IPO? A simple guide for Indian investors',
    description: 'What an IPO (initial public offering) is, how a book-built IPO works in India, mainboard vs SME, who can apply, and the timeline from bidding to listing.',
    updated: '2026-12-11',
    answer: 'An IPO (initial public offering) is when a company sells its shares to the public for the first time and then lists them on a stock exchange such as NSE or BSE. In India most IPOs are book built: the company announces a price band, investors bid for 3 working days, the final price is fixed, shares are allotted, and they start trading about three working days after the issue closes.',
    sections: [
      { h: 'Why companies launch an IPO', list: [
        'Fresh issue: the company sells new shares and keeps the money, for example to grow or repay debt.',
        'Offer for sale (OFS): existing shareholders sell some of their shares; the money goes to them, not to the company.',
        'Many IPOs combine both. The offer document (RHP) says how the money will be used.',
      ] },
      { h: 'How a book-built IPO works', steps: [
        'The company files its offer document with SEBI and announces the price band, lot size and dates.',
        'Bidding stays open for a few working days. You bid for one or more lots at a price within the band, or at the cut-off price if you are a retail investor.',
        'After bidding closes, the final issue price is fixed and the registrar decides the allotment, by lottery for retail investors when the issue is oversubscribed.',
        'Allotted shares reach your demat account and the shares list on the exchange.',
      ] },
      { h: 'Timeline after the IPO closes', list: [
        'T (closing day): last day to bid and to approve the UPI mandate, by 5 PM.',
        'T+1: basis of allotment is finalised.',
        'T+2: shares credited to demat accounts; money for unallotted shares released.',
        'T+3: listing day, when the shares start trading.',
      ] },
      { h: 'Who can apply', p: [
        'Any resident individual with a PAN, a demat account and a bank account or UPI ID in their own name can apply. Each PAN can make one application per IPO.',
      ] },
      { h: 'Mainboard and SME IPOs', p: [
        'Mainboard IPOs list on the main NSE and BSE platforms and need a minimum application of one lot. SME IPOs are smaller, list on NSE Emerge or BSE SME, and need a larger minimum application. See the guide on mainboard vs SME IPOs for details.',
      ] },
    ],
    faqs: [
      ['Is applying for an IPO the same as buying shares?', 'No. You apply, and the registrar decides who gets shares. In popular IPOs many applicants get none.'],
      ['Do I need a demat account for an IPO?', 'Yes. Allotted shares are credited to a demat account with NSDL or CDSL in your name.'],
      ['Can I sell IPO shares on the listing day?', 'Yes, once the shares list and start trading on the exchange, you can sell them like any other shares.'],
      ['Where can I see upcoming IPOs?', 'On the IPOLagao IPO list and calendar, and on the exchanges\' own issue pages.'],
    ],
    sources: [SRC.sebiInvestor, SRC.nseIpos],
  },
  {
    slug: 'asba-vs-upi-ipo-application',
    title: 'ASBA vs UPI: two ways to pay for an IPO application',
    description: 'How the ASBA (net banking) and UPI ways of applying for an IPO differ: where you apply, the ₹5 lakh UPI limit, deadlines and who should use which.',
    updated: '2026-12-11',
    answer: 'Every IPO application in India is paid through ASBA (Application Supported by Blocked Amount): your bank blocks the money and debits it only for shares allotted. You can do this through your bank\'s net banking (ASBA via net banking) or through a UPI mandate that you approve in a UPI app. UPI can be used for bids up to ₹5 lakh; above that, apply through your bank\'s ASBA facility.',
    sections: [
      { h: 'Side by side', list: [
        'Where you apply: ASBA via net banking is in your bank\'s website or app; UPI is through a broker or an app like IPOLagao, with a mandate in your UPI app.',
        'Amount: ASBA via net banking has no UPI limit; UPI works for bids up to ₹5 lakh.',
        'Who uses it: UPI suits retail and smaller bids; larger HNI bids above ₹5 lakh use ASBA via net banking.',
        'What happens to the money: in both, it is blocked, not debited, until allotment.',
        'Deadline: UPI mandates must be approved by 5 PM on the closing day; banks set their own cut-off times for net banking ASBA.',
      ] },
      { h: 'How the UPI route works', steps: [
        'You submit the application with your UPI ID through a broker or an app.',
        'The application goes to the exchange, and the sponsor bank sends a mandate request to your UPI app.',
        'You approve the mandate; your bank blocks the amount.',
        'After allotment, the amount for allotted shares is debited and the rest is released.',
      ] },
      { h: 'Which UPI apps and banks work', p: [
        'Only UPI apps and banks listed by SEBI for public issues can be used. The lists are on SEBI\'s website (linked below). Use a UPI ID linked to a bank account in the investor\'s own name.',
      ] },
    ],
    faqs: [
      ['Is ASBA better than UPI?', 'Neither is better; both block the money in your account. UPI is quicker for bids up to ₹5 lakh, and ASBA via net banking is needed above that.'],
      ['Can I use someone else\'s UPI ID for my IPO application?', 'Use a UPI ID linked to the investor\'s own bank account. Each investor applies with their own PAN, demat account and UPI ID.'],
      ['What if I do not approve the UPI mandate?', 'If the mandate is not approved by 5 PM on the closing day, the application is not considered for allotment.'],
    ],
    sources: [SRC.sebiUpiApps, SRC.sebiUpiBanks, SRC.sebiAsbaBanks],
  },
  {
    slug: 'ipo-application-limits',
    title: 'IPO application limits: retail, HNI, UPI and one PAN rule',
    description: 'The limits that apply when you apply for an IPO in India: one application per PAN, the ₹2 lakh retail limit, HNI categories, the ₹5 lakh UPI limit and minimum lots.',
    updated: '2026-12-11',
    answer: 'You can make one application per PAN in an IPO. Retail investors can bid up to ₹2 lakh; bids above that fall in the non-institutional (HNI) category. UPI can be used for bids up to ₹5 lakh. The minimum is one lot on mainboard IPOs, and a larger minimum application on SME IPOs.',
    sections: [
      { h: 'The limits at a glance', list: [
        'One application per PAN per IPO. Duplicate applications with the same PAN are rejected.',
        'Retail individual investor: total bid up to ₹2 lakh, worked out at the upper end of the price band. Can bid at the cut-off price.',
        'Small non-institutional investor (sNII): above ₹2 lakh and up to ₹10 lakh. Must bid at a price.',
        'Big non-institutional investor (bNII): above ₹10 lakh. Must bid at a price.',
        'UPI: usable for bids up to ₹5 lakh; above that, apply through your bank\'s ASBA facility.',
        'Minimum: one lot on mainboard IPOs; SME IPOs need a larger minimum application, usually two lots worth more than ₹2 lakh.',
      ] },
      { h: 'Applying for your family', p: [
        'Each family member can apply with their own PAN, demat account and UPI ID. IPOLagao sends a separate application for each investor you choose, and each one follows the limits above.',
      ] },
      { h: 'Reserved categories', p: [
        'Some IPOs have reserved portions, for example for employees or for shareholders of a parent company. The offer document lists any such reservation and its rules.',
      ] },
    ],
    faqs: [
      ['How many lots can a retail investor apply for?', 'As many lots as fit within ₹2 lakh at the upper end of the price band.'],
      ['Does applying for more lots improve my chance of allotment?', 'Not in oversubscribed mainboard IPOs: retail allotment gives one lot to as many applicants as possible by lottery.'],
      ['Can I apply from two apps with the same PAN?', 'No. Only one application per PAN counts; the others are rejected as duplicates.'],
    ],
    sources: [SRC.sebiInvestor, SRC.sebiUpiApps],
  },
  {
    slug: 'how-to-apply-for-ipo-with-upi',
    title: 'How to apply for an IPO with UPI',
    description: 'Step by step: what you need, how the UPI mandate works, the 5 PM deadline, and what happens after you apply for an IPO in India.',
    updated: '2026-12-10',
    answer: 'To apply for an IPO with UPI you need a PAN, a demat account and a UPI ID in the same person\'s name. Choose the IPO and the number of lots, submit the application, and approve the UPI mandate in your UPI app before 5 PM on the day the IPO closes. Your bank blocks the amount and debits it only for the shares you are allotted.',
    sections: [
      { h: 'What you need', list: [
        'A PAN card. Individual investors apply with their own PAN; the 4th letter of an individual PAN is P.',
        'A demat account with NSDL or CDSL, in the same name as the PAN.',
        'A UPI ID linked to a bank account in the investor\'s own name. UPI can be used for IPO bids up to ₹5 lakh.',
      ] },
      { h: 'Steps on IPOLagao', steps: [
        'Open the IPO list and pick an IPO that is open, or upcoming to pre-apply.',
        'Log in with Google and add the investor: name as on PAN, PAN, demat account details and UPI ID. You can add family members too.',
        'Choose the number of lots. Retail investors can bid at the cut-off price.',
        'Confirm with your device\'s fingerprint, face or PIN. The application then goes to NSE.',
        'Open your UPI app and approve the mandate request to block the amount.',
      ] },
      { h: 'The UPI mandate and the 5 PM deadline', p: [
        'After NSE accepts your application, the sponsor bank sends a mandate request to your UPI app. Approving it blocks the bid amount in your bank account; the money does not leave your account yet.',
        'Approve the mandate by 5 PM on the closing day of the IPO. An application whose mandate is not approved in time is not considered for allotment.',
      ] },
      { h: 'What happens after you apply', list: [
        'T (closing day): bidding ends.',
        'T+1: the registrar finalises the basis of allotment.',
        'T+2: allotted shares are credited to demat accounts, and blocked money for shares not allotted is released.',
        'T+3: the shares list on the exchange.',
      ] },
    ],
    faqs: [
      ['Can I apply for an IPO without a demat account?', 'No. Allotted shares are credited to a demat account, so you need one with NSDL or CDSL in your own name.'],
      ['Can I use my family member\'s UPI ID?', 'Use a UPI ID linked to the investor\'s own bank account. Each investor applies with their own PAN, demat account and UPI ID.'],
      ['How many applications can I make in one IPO?', 'One application per PAN per IPO. A second application with the same PAN is treated as a duplicate and rejected.'],
      ['Is money deducted when I apply?', 'No. The amount is only blocked. It is debited for the shares you are allotted, and the rest is released.'],
    ],
    sources: [SRC.sebiUpiApps, SRC.sebiUpiBanks, SRC.nseIpos],
  },
  {
    slug: 'ipo-allotment-status',
    title: 'How to check IPO allotment status',
    description: 'When IPO allotment comes out, where to check it with your PAN or application number, and what happens to your money if you do not get shares.',
    updated: '2026-12-10',
    answer: 'IPO allotment is usually finalised one working day after the IPO closes (T+1). Check it on the registrar\'s website by choosing the IPO and entering your PAN, application number or demat account number. If you applied with IPOLagao, the status also shows in My applications.',
    sections: [
      { h: 'Where to check', steps: [
        'Find the registrar of the IPO. It is shown on each IPO page on IPOLagao.',
        'Open the registrar\'s allotment status page. The Allotment page on IPOLagao links to each registrar, such as MUFG Intime (Link Intime), KFin Technologies and Bigshare Services.',
        'Choose the IPO, then search with your PAN, application number or DP/client ID.',
      ] },
      { h: 'When it comes out', p: [
        'Under SEBI\'s T+3 timeline the basis of allotment is finalised on T+1, usually in the evening. Shares are credited and unused money is released on T+2, and listing is on T+3. Dates move if there is a holiday.',
      ] },
      { h: 'If you get shares', list: [
        'The amount for the allotted shares is debited from the blocked money.',
        'The shares appear in your demat account before listing day; your depository usually sends an SMS or email.',
      ] },
      { h: 'If you do not get shares', list: [
        'The blocked amount is released by your bank, usually on T+2.',
        'In popular mainboard IPOs, retail allotment is by lottery: as many applicants as possible get one lot, so many applicants get none.',
      ] },
    ],
    faqs: [
      ['Why does my allotment status say "not found"?', 'Allotment may not be finalised yet, or the details entered do not match. Check again after the evening of T+1, and use the PAN or application number you applied with.'],
      ['How long does the refund take if I am not allotted?', 'There is no refund to wait for: the money was only blocked. The bank releases the block, usually on T+2.'],
      ['Can I check allotment on IPOLagao?', 'Yes, for applications made with IPOLagao, in My applications. For other applications, use the registrar links on the Allotment page.'],
    ],
    sources: [SRC.bseAllotment, SRC.sebiInvestor],
  },
  {
    slug: 'ipo-cut-off-price-retail-hni',
    title: 'IPO cut-off price, retail and HNI limits explained',
    description: 'What bidding at the cut-off price means, who can do it, the ₹2 lakh retail limit, and how small and big HNI categories work in Indian IPOs.',
    updated: '2026-12-10',
    answer: 'Bidding at the cut-off price means you agree to buy at whatever final price the company sets within the price band. Only retail individual investors (bids up to ₹2 lakh) and some reserved categories can bid at cut-off; HNI bids above ₹2 lakh must state a price.',
    sections: [
      { h: 'Cut-off price', p: [
        'In a book-built IPO the company announces a price band, such as ₹123 to ₹130. The final issue price is fixed after bidding closes, usually at the top of the band.',
        'A cut-off bid blocks money at the upper end of the band. If the final price is lower, you pay the lower price and the difference is released.',
      ] },
      { h: 'Categories by amount', list: [
        'Retail individual investor (RII): total bid up to ₹2 lakh. Can bid at cut-off.',
        'Small non-institutional investor (sNII or small HNI): above ₹2 lakh and up to ₹10 lakh. Must bid at a price.',
        'Big non-institutional investor (bNII or big HNI): above ₹10 lakh. Must bid at a price.',
      ] },
      { h: 'How retail allotment works', p: [
        'When the retail portion is oversubscribed, the registrar tries to give the minimum bid lot to as many retail applicants as possible, chosen by lottery. Applying for more lots does not raise your chance of getting the first lot.',
      ] },
    ],
    faqs: [
      ['Should I bid at the cut-off price?', 'Bidding at cut-off avoids your bid being rejected for being below the final price. IPOLagao does not give investment advice; read the offer document before you apply.'],
      ['Can HNI investors bid at cut-off?', 'No. Non-institutional (HNI) bids above ₹2 lakh must state a price within the price band.'],
      ['What is the maximum a retail investor can apply for?', 'Up to ₹2 lakh per IPO per PAN, worked out at the upper end of the price band.'],
    ],
    sources: [SRC.sebiInvestor, SRC.nseIpos],
  },
  {
    slug: 'mainboard-vs-sme-ipo',
    title: 'Mainboard vs SME IPO: what is the difference?',
    description: 'How SME IPOs differ from mainboard IPOs in India: size, minimum application, where they list, and the extra risks to know before applying.',
    updated: '2026-12-10',
    answer: 'Mainboard IPOs are larger issues that list on the main NSE and BSE platforms, with a minimum application of one lot, usually around ₹14,000 to ₹15,000. SME IPOs are smaller issues that list on the exchanges\' SME platforms (NSE Emerge and BSE SME), need a much larger minimum application, and usually trade less.',
    sections: [
      { h: 'Key differences', list: [
        'Size: SME issues are much smaller than mainboard issues.',
        'Minimum application: one lot on mainboard IPOs; SME IPOs need a larger minimum application, usually two lots worth more than ₹2 lakh.',
        'Where they list: mainboard on NSE and BSE; SME on NSE Emerge or BSE SME.',
        'Category: on SME IPOs individual investors apply in the individual category rather than as retail at cut-off.',
        'Trading: SME shares trade in lots and usually with fewer buyers and sellers, so they can be harder to sell.',
      ] },
      { h: 'Before applying to an SME IPO', p: [
        'Read the offer document for the company\'s financials, promoters and risks. SME issues are smaller and less liquid, so prices can move sharply. IPOLagao shows every SME IPO with its minimum investment so you can see the amount up front.',
      ] },
    ],
    faqs: [
      ['Is an SME IPO riskier than a mainboard IPO?', 'SME companies are smaller and their shares usually trade less, which can make them harder to sell and more volatile. Read the offer document before applying.'],
      ['Why is the minimum investment in SME IPOs so high?', 'SME IPOs are designed for investors who can commit a larger amount, so the minimum application is set much higher than one mainboard lot.'],
      ['Can I apply for SME IPOs with UPI?', 'Yes. UPI can be used for IPO bids up to ₹5 lakh, including SME IPOs within that amount.'],
    ],
    sources: [SRC.nseIpos, SRC.sebiInvestor],
  },
  {
    slug: 'apply-ipo-for-family-multiple-pan',
    title: 'How to apply for an IPO for your family (multiple PANs and demat accounts)',
    description: 'Apply for the same IPO for your spouse, parents and children: one application per PAN, each with their own demat account and UPI ID, why it raises the family\'s chance of allotment, and how to do it in one go.',
    updated: '2026-12-12',
    answer: 'Each family member can apply for the same IPO with their own PAN, their own demat account and a UPI ID or bank account in their own name. One PAN can make only one application per IPO, so a family of four can make four applications. In an oversubscribed mainboard IPO each retail application is a separate entry in the allotment lottery, so more family applications mean more chances that someone in the family gets a lot. On IPOLagao you add each member once and apply for all of them together.',
    sections: [
      { h: 'What each family member needs', list: [
        'Their own PAN. One application per PAN per IPO; a second application with the same PAN is rejected as a duplicate.',
        'Their own demat account with NSDL or CDSL, held in the same name as the PAN (as first holder if the account is joint).',
        'A UPI ID or bank account in their own name. The money must come from the applicant\'s own account; an application paid from someone else\'s account can be rejected.',
        'Enough balance in each member\'s own bank account for their bid, blocked until allotment.',
      ] },
      { h: 'Why applying for the whole family helps', p: [
        'When the retail portion of a mainboard IPO is oversubscribed, the registrar gives one minimum lot to as many applicants as possible, chosen by lottery. Applying for more lots from one PAN does not raise the chance of getting that first lot, but each separate PAN is a separate entry.',
        'Example: if the retail portion is 20 times subscribed, roughly 1 in 20 applicants may get a lot. Four family members applying separately have four entries instead of one. Allotment is still not guaranteed.',
      ] },
      { h: 'How to apply for the family on IPOLagao', steps: [
        'Log in with Google and open Profile.',
        'Add each family member once: name as on PAN, PAN, demat account details (DP ID and client ID, or BO ID) and their own UPI ID.',
        'Open an IPO that is open (or upcoming, to pre-apply) and tap Apply.',
        'Tick the family members to apply for and choose the number of lots; the same bid is made for each member. Retail investors can bid at the cut-off price.',
        'Confirm once with your device\'s fingerprint, face or PIN. One application per member goes to NSE.',
        'Each member gets a UPI mandate request in their own UPI app. Each one must approve it before 5 PM on the closing day.',
      ] },
      { h: 'Rules to keep in mind', list: [
        'Several demat accounts with the same PAN still allow only one application per IPO.',
        'A minor can apply only through a demat account and bank account in the minor\'s own name, operated by a parent or guardian.',
        'An HUF with its own PAN and demat account can apply as a separate applicant.',
        'Retail limit: each PAN can bid up to ₹2 lakh. UPI works for bids up to ₹5 lakh.',
        'If a member does not approve their UPI mandate by 5 PM on the last day, only that member\'s application drops out; the others are not affected.',
      ] },
    ],
    faqs: [
      ['Can I apply for an IPO for my wife or parents from my account?', 'No. Each person applies with their own PAN, their own demat account and a UPI ID or bank account in their own name. You can submit all of their applications together on IPOLagao, but each one approves the payment in their own UPI app.'],
      ['Can I use my UPI ID to pay for my family\'s IPO applications?', 'No. The UPI ID must be linked to the applicant\'s own bank account. Applications paid from a third party\'s account can be rejected.'],
      ['Does applying from more PANs increase the chance of allotment?', 'In oversubscribed mainboard IPOs, yes: each retail application is a separate entry in the lottery, so more genuine family applications mean more chances that someone gets a lot. Allotment is never guaranteed.'],
      ['Can I apply twice in the same IPO with two demat accounts?', 'No. Only one application per PAN is allowed in an IPO, whatever the number of demat accounts. The second one is rejected as a duplicate.'],
      ['Can a minor apply for an IPO?', 'Yes, through a demat account and a bank account in the minor\'s own name, operated by a parent or guardian.'],
    ],
    sources: [SRC.sebiInvestor, SRC.sebiUpiApps, SRC.nseIpos],
  },
  {
    slug: 'tax-on-ipo-listing-gains',
    title: 'Tax on IPO listing gains: how much and how to work it out',
    description: 'How IPO gains are taxed in India: 20% on shares sold within 12 months, 12.5% above ₹1.25 lakh after that, cess and surcharge, setting off losses and reporting in your ITR.',
    updated: '2026-12-13',
    answer: 'IPO shares sold within 12 months of allotment, including on listing day, give a short-term capital gain taxed at 20%, plus 4% health and education cess (and surcharge on high incomes). Held for more than 12 months, the gain is long-term: the first ₹1.25 lakh of such gains in a year is tax-free and the rest is taxed at 12.5%. A loss can be set off against capital gains and carried forward for 8 years if you file your return on time.',
    sections: [
      { h: 'Short term or long term', list: [
        'The holding period starts on the allotment date and ends on the date you sell.',
        'Sold within 12 months: short-term capital gain (STCG). Listing-day sales are always short term.',
        'Held for more than 12 months: long-term capital gain (LTCG).',
      ] },
      { h: 'Tax rates', list: [
        'Short term: 20% of the gain, plus 4% health and education cess, so about 20.8%. Surcharge applies only on high incomes.',
        'Long term: no tax on the first ₹1.25 lakh of long-term gains on listed shares in a financial year; 12.5% on the rest, plus cess.',
        'These rates apply to listed shares sold on the exchange, where securities transaction tax (STT) is paid on the sale.',
      ] },
      { h: 'Example', p: [
        '2 lots of 118 shares at ₹127, sold at ₹150 on listing day: gain = 236 × (₹150 − ₹127) = ₹5,428. Tax at 20% = ₹1,085.60, plus 4% cess = ₹43.42, so about ₹1,129 in all, leaving about ₹4,299. Brokerage and exchange charges reduce the gain a little further.',
      ] },
      { h: 'Losses', list: [
        'A short-term loss can be set off against both short-term and long-term capital gains in the same year.',
        'Unused losses can be carried forward for 8 years, but only if you file your income tax return by the due date.',
      ] },
      { h: 'Reporting in your return', list: [
        'Report the sale in the capital gains schedule of your income tax return (ITR-2, or ITR-3 if you have business income).',
        'Your broker\'s capital gains statement and the annual information statement (AIS) on the income tax portal list your sales.',
        'If the tax due for the year is more than ₹10,000 after TDS, advance tax may apply to the gain.',
      ] },
    ],
    faqs: [
      ['Is there tax if I sell IPO shares on listing day?', 'Yes. A listing-day sale is a short-term capital gain, taxed at 20% plus cess.'],
      ['Is there tax if I make a loss on listing?', 'No tax on a loss. You can set it off against other capital gains and carry it forward for 8 years if you file your return on time.'],
      ['Do I pay tax if I do not sell?', 'No. Tax is due only when you sell the shares.'],
      ['What is the tax if I hold for more than a year?', 'The gain is long-term: the first ₹1.25 lakh of long-term gains in a year is tax-free, and the rest is taxed at 12.5% plus cess.'],
    ],
    sources: [{ name: 'Income Tax Department', url: 'https://www.incometaxindia.gov.in/' }],
  },
  {
    slug: 'ipo-refund-not-received-complaint',
    title: 'IPO refund not received or shares not credited: where to complain',
    description: 'What to do if blocked IPO money is not released or allotted shares do not reach your demat: who to contact, the timeline, SEBI compensation for delays, SCORES and SMART ODR.',
    updated: '2026-12-13',
    answer: 'If you were not allotted shares, the blocked money should be released by T+2 (two working days after the IPO closes); allotted shares should reach your demat account by the same day. If not, first contact your bank about the blocked amount and the registrar about the shares, with your PAN and application number. If it is still not solved, complain on SEBI\'s SCORES portal and then SMART ODR. Under SEBI rules the bank must pay ₹100 a day or 15% a year on the amount, whichever is higher, for a delay in unblocking.',
    sections: [
      { h: 'First check', steps: [
        'Check the allotment status on the registrar\'s website or on BSE with your PAN or application number.',
        'Check the IPO timeline: allotment on T+1, money released and shares credited on T+2, listing on T+3 (working days after the close).',
        'Look at your bank statement for the blocked or debited amount, and at your demat holdings for the shares.',
      ] },
      { h: 'Money still blocked', steps: [
        'Contact your bank (the one whose account you used for the UPI mandate or ASBA): branch, customer care or the bank\'s grievance email. Give the IPO name, application number, amount and date.',
        'Also write to the registrar of the IPO; its email is in the offer document and on its website.',
        'Under SEBI rules the bank must unblock by the end of the bank day after the basis of allotment, and pay you ₹100 a day or 15% a year on the application amount, whichever is higher, for each day of delay.',
      ] },
      { h: 'Shares not in your demat', steps: [
        'Write to the registrar with your PAN, application number, DP ID and client ID (or BO ID).',
        'Ask your depository participant (broker) to check whether the credit is pending.',
        'If your application was through IPOLagao, write to ipolagao@gmail.com and we will help you follow it up.',
      ] },
      { h: 'If it is still not solved', steps: [
        'Raise a complaint on SEBI\'s SCORES portal (scores.sebi.gov.in) against the company, registrar or bank.',
        'If SCORES does not resolve it, start online dispute resolution on SMART ODR (smartodr.in).',
      ] },
    ],
    faqs: [
      ['How long does an IPO refund take?', 'Money for shares not allotted is released by T+2, two working days after the IPO closes. It was only blocked, so it simply becomes usable again.'],
      ['Who do I contact if my IPO money is still blocked?', 'Your bank first, then the registrar of the IPO. Keep your PAN, application number and the blocked amount ready.'],
      ['Do I get compensation if the refund is late?', 'Yes. SEBI rules require the bank to pay ₹100 a day or 15% a year on the application amount, whichever is higher, for each day of delay in unblocking.'],
      ['Where do I complain to SEBI?', 'On the SCORES portal, scores.sebi.gov.in. If that does not solve it, use SMART ODR, smartodr.in.'],
    ],
    sources: [
      { name: 'SEBI SCORES', url: 'https://scores.sebi.gov.in/' },
      { name: 'SMART ODR', url: 'https://smartodr.in/' },
      SRC.sebiInvestor,
      SRC.bseAllotment,
    ],
  },
];
