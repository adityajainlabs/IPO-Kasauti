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
}

export const guides: Guide[] = [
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
  },
];
