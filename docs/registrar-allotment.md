# Registrar se allotment status (Bigshare): saar, baad ke feature ke liye

Phase 0 spike `spikes/phase0/check_bigshare_allotment.py` (ab repo se hataya gaya) ka saar. Koi
code ya data nahi bacha. Koi PAN, cookie ya secret yahan nahi.

> **Niyam ka takraav:** abhi project ka niyam "data sirf NSE eIPO APIs se, scraping bilkul nahi"
> hai (`CLAUDE.md`). Registrar ki public website se status lena us niyam ke bahar hai. Ye feature
> shuru karne se pehle project owner ka faisla, registrar ki terms of use ki jaanch, aur ho sake to
> registrar se likhit API/anumati chahiye. Hamare apne member code ki applications ka allotment NSE
> `allotment/fetch` se pehle se aata hai (`cmd/allotment`); ye sirf doosre brokers se lagi
> applications ke public tracker ke liye tha.

## Flow (spike ke waqt, Phase 0)

1. **Company list:** `GET https://ipo.bigshareonline.com/ipo_status.html` (normal browser
   User-Agent). HTML me `<select id="ddlCompany">` ke `<option value="<company_id>">Company naam</option>`.
   `value` khaali ya `0` = placeholder. Company id ek chhota number hai (jaise `610`), hamare
   `ipos.id` / NSE symbol se koi seedha rishta nahi: naam se milana padega.
2. **Status:** `POST https://ipo.bigshareonline.com/Data.aspx/FetchIpodetails`
   - Headers: `Content-Type: application/json; charset=utf-8`, `Referer: <upar wala page>`.
   - Body (JSON, sab string):
     ```json
     {"Applicationno": "", "Company": "<company_id>", "SelectionType": "PN",
      "PanNo": "<PAN>", "txtcsdl": "", "txtDPID": "", "txtClId": "", "ddlType": "", "lang": "en"}
     ```
     `SelectionType: "PN"` = PAN se. Page par application number aur DP/client id se dhoondhne ke
     option bhi hain (`Applicationno`, `txtDPID`, `txtClId`); unke `SelectionType` code spike me nahi jaanche gaye.
   - Jawab: ASP.NET style `{"d": {...}}`. `d` me `Status`, `Message`, `MatchCount`, aur match par
     `Records[]` (ya `d` khud ek record) jisme `Name`, `APPLIED`, `ALLOTED`.
   - `Status` ke maane (page ki apni JS se): `OK`, `NOTFOUND`, `RATELIMIT` (30 s ruko),
     `WARMING` (10 s ruko; allotment ke din data load ho raha).
3. **Captcha:** spike ke waqt is flow me **captcha nahi tha**: sirf page + JSON POST. Iske badle
   server-side rate limit (`RATELIMIT`) aur `WARMING` status the. Registrar sites aksar badalti hain;
   asli kaam se pehle dobara jaanchna zaroori.
4. Dummy PAN (`ABCDE1234F`) par `NOTFOUND` aata tha: is tarah bina asli PAN ke flow jaancha gaya.

## Agar kabhi banaya jaaye (soch)

- PAN user ka sensitive data hai: request me hi bheja jaaye, kabhi log/store nahi (apply jaisa
  niyam). Jawab me naam aata hai: wo bhi log me nahi.
- Ek user ke liye on-demand, cache chhota; bulk/automatic polling nahi (rate limit + terms).
- `RATELIMIT` / `WARMING` par backoff; HTML/JSON ka dhancha badle to saaf error, galat "not allotted" kabhi nahi.
- KFin, MUFG Intime (Link Intime) ke flow alag hain; `registrars` table (`database.md` §12) me har
  IPO ka registrar pehle se hai.
