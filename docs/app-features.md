# IPOLagao app: kya live hai, kya "Coming soon"

Niyam: jo feature backend me abhi nahi bana, app me **"Coming soon"** card (`ComingSoonCard`) dikhta
hai. Nakli ya sample data kabhi asli jaisa nahi dikhta; sample data sirf `MOCK=true` build me aata
hai (upar "Sample data" banner ke saath).

On/off ek jagah se: `app/lib/features.dart` (`kFeatures`). Backend aate hi flag `true` karein aur
us feature ka asli data jodein.

## Live (asli backend se)

| Feature | Backend |
|---|---|
| IPO list: Upcoming / Open / Closed / Listed, Mainboard/SME, search, cursor pagination, pull-to-refresh | `GET /api/v1/ipos` |
| IPO detail: price band, lot, min bid, min investment, issue size, face value, registrar, open/close | `GET /api/v1/ipos/{id}` |
| Anumaanit (estimated) allotment aur listing date, "Est." label ke saath | `expected_allotment_date`, `expected_listing_date` |
| Fresh issue vs OFS: data ho to dikhta hai, warna Coming soon | `fresh_issue_*`, `ofs_*` |
| Lead managers: data ho to dikhta hai, warna section chhupa | `lead_managers` |
| Calendar (mahina / hafta), har din ke events | `GET /api/v1/calendar` |
| Demand meter: data aaye to QIB/NII/Retail bars, khaali ho to "Subscription data coming soon" | `GET /api/v1/ipos/{id}/subscription` |
| Google login (Supabase), session restore, logout (Supabase + Google); setup: `docs/google-login-setup.md` | Supabase Auth, `GET /api/v1/me` |
| Apply (UPI): 201 submitted, 202 queued (pre-apply), 422 field errors, app lock | `POST /api/v1/applications` |
| Meri applications, detail, cancel (server allow kare tab) | `GET/POST /api/v1/applications...` |
| Apni (IPOLagao se lagi) application ka allotment | `GET /api/v1/applications/{id}/allotment` |
| Family PANs: sirf phone me (secure storage), apply ke waqt hi server par jaate hain | — (sirf device) |
| "Remind me": local notifications (khulna, aakhri din, anumaanit allotment/listing) | — (sirf device) |

## Coming soon (backend kaam ka intezaar)

| Feature | Flag | Kis backend kaam ka intezaar |
|---|---|---|
| RHP summary (English + Hindi) | `rhpSummary` | RHP se business / use of funds / risks nikaal kar API me dena |
| Financial health (3 saal revenue / profit / karz) | `financials` | RHP ke restated financials ka data aur API field |
| Checklist score ("7 me se X checks") | `checklistScore` | Upar ke financials + promoter holding + PE data, aur score ka endpoint |
| Listing price / listing gain | `listingGain` | Asli listing data ka source (abhi `listed` sirf anumaan par lagta hai) |
| Doosre broker se lagaye IPO ka allotment | `otherBrokerAllotment` | Registrar (KFin, MUFG Intime, Bigshare ...) se PAN-wise allotment ka backend |
| Server push notifications | `pushNotifications` | FCM token register karne ka endpoint aur server se bhejna. Tab tak local reminders chalte hain |
| Hindi bhasha | `hindi` | Backend nahi: `app_hi.arb` me naye strings ka anuvaad, phir flag on |
| Subscription data | — (data par) | NSE category-wise data ka sync; endpoint hai, data aate hi bars apne aap dikhenge |

## Abhi app me nahi (sirf note)

- **iPhone build aur Sign in with Apple**: V1 sirf Android hai. iOS par App Store ke niyam ke hisaab se
  Google login ke saath "Sign in with Apple" bhi dena padega (Supabase Apple provider + Apple Developer
  account). UI me abhi iska kuch nahi.
