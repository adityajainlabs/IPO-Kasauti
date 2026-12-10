# IPOLagao website (ipolagao.com)

Astro + TypeScript + Tailwind, with React islands for the interactive parts and Chart.js for charts.
It uses the same API (`api.ipolagao.com`) and the same Supabase Google login as the app.

## Run

```bash
cd website
cp .env.example .env   # fill in the Supabase URL and anon key (public values, same as the app)
npm install
npm run dev            # http://localhost:4321, /api goes to api.ipolagao.com
```

- `npm run build`: static site in `dist/`. IPO pages are made from the live API at build time,
  so rebuild daily (or on new IPOs) to get pages for new IPOs. Pages refresh their data in the browser.
- `npm test`: apply rules, alert rules and Hindi rules. `npm run check`: type check.
- `PUBLIC_DEMO=true npm run build`: demo build for showing the site locally. Login and
  applications are pretend and never sent to NSE; IPO data stays live. Never deploy this.

## Deploy (Cloudflare Pages)

Build command `npm run build`, output `dist`, root `website`. `functions/api/[[path]].js` forwards
`/api/*` to the API, so the browser never needs CORS.

Before real login works on the site, add `https://ipolagao.com/**` to Supabase → Auth → Redirect URLs.

## Where things are

- `src/pages`: one file per page (`ipos/[slug].astro` = one page per IPO).
- `src/components`: by feature (`ipo`, `forms`, `dashboard`, `charts`, `layout`, `common`).
- `src/lib/api`: API calls. `src/lib/apply`: apply rules (same checks as the app and the server),
  passkey, status wording. `src/lib/auth`: Supabase session. `src/lib/i18n`: Hindi (हिं / EN switch).
- PAN, demat and UPI of saved investors stay in the browser (localStorage), like the app keeps them on the phone.
