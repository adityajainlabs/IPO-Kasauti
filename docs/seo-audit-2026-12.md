# IPOLagao: SEO, GEO, AEO, performance and security audit (December 2026)

Branch `seo-audit`. Preview: https://seo-audit.ipolagao-web.pages.dev (Cloudflare marks previews `noindex`).
Nothing on ipolagao.com, the server, Supabase or Play Console was changed by this audit; go-live steps are in section K.

## A. Architecture (verified)

- **Website** `website/`: Astro 7 static site, React islands, Tailwind 4. Pages are built from the live API at build
  time and refreshed in the browser. Hosted on Cloudflare Pages project `ipolagao-web`; `functions/api/[[path]].js`
  proxies `/api/*` to `api.ipolagao.com`, so no CORS is needed.
- **API** `backend-go/`: Go (chi + Huma) behind nginx on the Ubuntu server, pgx pool to Supabase Postgres.
  Supabase JWT (RS256/ES256, Google only, verified email). Background sync and allotment via systemd timers.
- **Database**: two roles. `ipo_api` reads only the `ipo_public` and `ipo_subscription_latest` views; `ipo_app`
  handles applications. RLS is on for every table, and anon/authenticated are revoked. PAN, demat and UPI are
  stored encrypted (AES-256-GCM), with only the last 4 PAN digits, an HMAC and a masked UPI in clear.
- **Server** (read-only check): production mode, dev token not set, 0 API errors in 24 h, 38% disk used.
- **Supabase advisors**:
  - Security: 0 errors. 1 warning (leaked-password check), which doesn't apply to Google-only login.
  - "RLS no policy" on 4 tables is intentional (deny-all; only the server's roles read them).
  - Performance: 0 errors, 0 warnings; 9 "unused index" notes (young database).
- **AI crawlers (Cloudflare, 7 days)**: 570 requests, all allowed:
  - Googlebot 209, Applebot 105, ClaudeBot 88, GPTBot 87, Bingbot 15, PerplexityBot 9.
- **Search engines**:
  - Google Search Console: verified (DNS TXT), sitemaps read successfully (29 URLs before this audit).
  - Bing Webmaster Tools: imported from GSC, sitemap submitted. IndexNow is in use.

## B–G. Findings

| # | Problem | Why it matters | Severity | Fix | Done | Verified by |
|---|---|---|---|---|---|---|
| 1 | Every page loaded 4 Inter TTF (≈150 KB each) + Devanagari TTF; 2 preloaded | Home LCP 10.1 s, IPO page 8.2 s on mobile; Core Web Vitals fail | Critical | Variable WOFF2 split by script (Latin 48 KB), one preload; Hindi uses the phone's Devanagari font | Yes | Lighthouse before/after (M) |
| 2 | `www.ipolagao.com` served a full copy (200) | Duplicate content; split signals | High | Cloudflare redirect rule www → apex (301) | At go-live (K) | `curl -I` |
| 3 | IPO pages only built for open/upcoming/closed/listed | Archived IPOs' pages would vanish → indexed URLs 404 | High | Build pages for archived IPOs too | Yes | Code + build |
| 4 | No automatic rebuild | New IPOs have no page until a manual deploy; stale dates | High | GitHub Actions: 3×/day + on website changes, with guards | Yes (needs token, K) | YAML validated; runs after token |
| 5 | `/_astro/*` cached 4 h, must-revalidate | Slower repeat visits | Medium | `_headers`: 1 year immutable for hashed files, 1 day for /assets | Yes | Preview headers |
| 6 | No HSTS, CSP, X-Frame-Options, Permissions-Policy on the site | Clickjacking/injection hardening; trust | Medium | `_headers` with strict CSP (self, Supabase, Google avatars, Cloudflare analytics) | Yes | Preview headers; 0 CSP errors in browser |
| 7 | Hindi only as an in-browser translation | Google/AI see English only; no Hindi rankings | Medium | Real `/hi/` pages (28): Hindi text in HTML, hreflang, sitemap alternates | Yes | Crawl: 0 broken links, all Hindi pages linked |
| 8 | React error #418 in Hindi mode | Console errors; risk of UI glitches | Medium | Translate islands only after hydration | Yes | Browser console clean on fresh load |
| 9 | Guides lacked sources/author; key topics missing | AEO/E-E-A-T for finance | Medium | 3 new guides (What is an IPO, ASBA vs UPI, Application limits), official sources on all 7, "IPOLagao team" author line, Hindi versions | Yes | Build + links checked (HTTP 200) |
| 10 | No visitor analytics | No traffic/referrer data | Medium | Cloudflare Web Analytics (cookieless) | At go-live (K) | — |
| 11 | robots.txt used only `*` | Ambiguous per-crawler policy | Low | Named groups for search + AI crawlers (all allowed on public pages, GPTBot included as chosen) | Yes | File review |
| 12 | Old icons/fonts cached by the offline helper | Stale assets | Low | Service worker cache v3 | Yes | Code |
| 13 | About/Disclaimer had two `<h1>` | Heading hierarchy | Low | Hidden Hindi copy uses a heading role | Yes | Crawl check |

Already good before this audit:
- 0 broken internal links, unique titles and descriptions, all images have alt text.
- Correct canonical tags, HTTP→HTTPS 301, trailing-slash 308, real 404 status.
- Private pages are noindexed and disallowed.

### Backend proposals (not applied: read-only by your choice)

| Severity | Proposal |
|---|---|
| High | nginx rate limit: `limit_req_zone $binary_remote_addr zone=ipo_api:10m rate=10r/s;` + `limit_req zone=ipo_api burst=40 nodelay; limit_req_status 429;` (stricter zone for `POST /api/v1/applications`). |
| High | Upstream keepalive: `upstream ipo_api { server 127.0.0.1:8000; keepalive 32; }` and `proxy_pass http://ipo_api;` (today every request opens a new connection). |
| High | gzip JSON: `gzip_types application/json application/problem+json; gzip_min_length 1024; gzip_vary on; gzip_proxied any;` (global gzip covers only HTML). |
| Medium | 30 s nginx micro-cache for public GETs (`/api/v1/ipos`, `/calendar`), bypassed when `Authorization` is present. |
| Medium | `Cache-Control: public, max-age=60, stale-while-revalidate=300` on public endpoints (`ipos/handlers.go`, `ipos/calendar.go`). |
| Medium | TLS: `ssl_stapling on; ssl_stapling_verify on;` (session cache already on). |
| Low | Indexes when data grows: `ipos(close_date)` and expression indexes for allotment/listing dates; `pg_trgm` for name search. |
| Low | Merge the subscription `exists` + rows queries into one round trip. |

No private-data leak found. Per-user isolation relies on the Go `WHERE user_id = $1` (policies for `ipo_app` are `using (true)`).

## H. Google Play listing (draft, not applied)

Current state:
- **Name:** "IPO Lagao" (9 of 30 characters).
- **Short description:** "Apply for IPOs with all your family PANs in one tap, through UPI."
- **Full description:**
  - Good structure.
  - Still says "Questions or feedback: iosb13027@gmail.com".
  - No website link.
- **Assets:** 5 phone screenshots, no feature video.
- **Release state:** closed testing (production not yet).
- **Store contact:** website and email updated on 10 Dec 2026.

Proposed (no unsupported claims):
- **App name:** `IPO Lagao: Apply IPO with UPI` (29 characters). It keeps the brand and adds the main search terms.
- **Short description:** `Apply for IPOs with UPI for your whole family. Track allotment and dates.` (75 characters)
- **Full description:** keep the current text, plus three changes:
  - Replace the last line with `Questions or feedback: ipolagao@gmail.com`.
  - Add `Website: https://ipolagao.com (also in Hindi)`.
  - Add a line under "Har IPO, ek nazar mein": `- Hindi and English`.
- **Later:**
  - A feature graphic and one screenshot of the Hindi UI.
  - Android App Links (`/.well-known/assetlinks.json` on ipolagao.com plus an intent filter in the app) so IPO links open in the app. This needs an app release.

## I–J. Files changed (branch `seo-audit`)

- **Fonts and head**
  - `website/src/styles/global.css`: Inter WOFF2 via `@fontsource-variable/inter`; system Devanagari font stack.
  - `website/src/layouts/Base.astro`:
    - Hindi/English `lang`, hreflang, `og:locale`
    - preload Inter Latin
    - language redirect
    - no hide on `/hi/` pages
- **Headers and crawlers**
  - `website/public/_headers`: new (security and cache headers).
  - `website/public/robots.txt`: named crawler groups.
  - `website/public/sw.js`: cache v3.
  - Old `*.ttf` fonts removed from `website/public/assets`.
- **Hindi pages**
  - `website/src/lib/i18n/routes.ts` (+ test): English↔Hindi address rules.
  - `website/src/integrations/hindi-html.ts` (+ test): writes Hindi text into `/hi/` HTML at build.
  - `website/astro.config.mjs`: Hindi build step, sitemap i18n alternates.
  - `website/src/lib/i18n/translate.ts`: hydration-safe in-browser Hindi.
  - `website/src/components/layout/Header.astro`: language button switches address; system font for "हिं".
- **Page views and addresses**
  - `website/src/views/*`: page bodies moved here, now language-aware.
    - Pages: Home, IpoList, Ipo, Calendar, Allotment, Guides, Guide.
  - `website/src/pages/**`: thin English routes, plus `/hi/` routes.
- **Data and content**
  - `website/src/lib/api/build.ts`, `website/src/lib/api/paths.ts`: archived IPOs keep their pages.
  - `website/src/lib/seo/ipo.hi.ts` (+ tests): Hindi IPO summary and FAQs.
  - `website/src/lib/seo/guides.ts`: 3 new guides, sources.
  - `website/src/lib/seo/guides.hi.ts`: Hindi text of all 7 guides.
  - `website/src/lib/seo/when.ts`: Hindi month and year.
- **Components**
  - `website/src/components/ipo/*`: `pre` prop so Hindi pages link to Hindi IPO pages.
  - `website/src/pages/about.astro`, `disclaimer.astro`, `components/common/DocPage.astro`: single `<h1>`.
- **Structured data, AI text, tests**
  - `website/src/views/Home.astro`: WebApplication, Organization description, Hindi FAQ structured data.
  - `website/src/pages/llms.txt.ts`: points to the Hindi pages.
  - `website/package.json`: new tests; Devanagari font package removed.
- **Rebuild job**
  - `.github/workflows/website.yml`: scheduled rebuild and publish with guards.

## K. Go-live steps (need your approval)

1. **Merge** `seo-audit` into `main` and publish to ipolagao.com.
2. **www redirect:** Cloudflare Redirect Rule `www.ipolagao.com/*` → `https://ipolagao.com/${1}` (301).
3. **Cloudflare Web Analytics:** turn it on for the `ipolagao-web` Pages project. It's cookieless; the CSP already allows its beacon.
4. **Automatic rebuild:**
   - **You:** create a Cloudflare API token with the permission *Account → Cloudflare Pages → Edit* (this account only), and add it as the GitHub secret `CLOUDFLARE_API_TOKEN`.
   - **I set these public GitHub variables:** `CLOUDFLARE_ACCOUNT_ID`, `PUBLIC_SUPABASE_URL`, `PUBLIC_SUPABASE_ANON_KEY`.
5. **Play Store listing changes** (section H): apply only after you approve the text.
6. **Backend proposals:** only if you want them; each one is a separate, reviewed server change.

## M. Performance (Lighthouse 12, mobile, simulated 4G, single runs; lab data)

| Page | Before (live) | After (preview) |
|---|---|---|
| Home | 60 · FCP 6.3 s · LCP 10.1 s · 990 KB | 98–100 · FCP 1.0–1.8 s · LCP 1.3–2.1 s · 443 KB |
| IPO list | 97 · LCP 2.3 s · 977 KB | 100 · LCP 1.4 s · 433 KB |
| IPO page | 63 · FCP 5.1 s · LCP 8.2 s · 937 KB | 96 · LCP 2.5 s · 390 KB |
| Guide | 90 · LCP 3.3 s · 912 KB | 100 · LCP 1.4 s · 360 KB |
| Hindi IPO page | — (did not exist) | 98 · LCP 2.2 s · 391 KB |
| Hindi home | — | 95 · LCP 2.6 s |

- **CLS** is 0 to 0.013 everywhere, and **TBT** is 0 to 150 ms.
- **SEO score** on the preview is 69 only because previews carry `x-robots-tag: noindex`. The live site scored 100.
- **INP** needs field data, which will be available in Search Console once traffic builds.

## N. Remaining issues

- `www` still serves a copy until the redirect rule is added (K2).
- The guides' facts are general and dated 10–11 Dec 2026. Review them when SEBI changes limits or timelines.
- Pages without Hindi copies use in-browser Hindi as before: compare, planner, about, privacy, account pages.
- The Hindi pages' header and footer brand words stay in English (IPOLagao, company and registrar names), which is intended.

## O. 30-day SEO / GEO roadmap

- **Week 1:**
  - Go live (K1–K4).
  - In Search Console, request indexing for the home page, `/hi/`, the IPO list and the 7 guides.
  - Apply the Play listing text.
- **Week 2:**
  - Check Search Console → Pages (indexed / not indexed) and Performance (queries at positions 5–20). Improve those pages first.
  - Add "IPOs this week" and SME IPO list pages if those queries appear.
- **Week 3:**
  - Earn genuine mentions: answer IPO questions on Quora and Reddit with links to the matching guide or IPO page.
  - Start a WhatsApp or Telegram channel that posts each new IPO page.
- **Week 4:**
  - Review Cloudflare Web Analytics referrers and AI Crawl Control.
  - Consider the backend High proposals (rate limit, keepalive, JSON gzip) and Android App Links.
