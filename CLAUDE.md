# IPO Kasauti
- Backend sirf Go: backend-go/ (chi v5, Huma v2, pgx v5, slog). Database Supabase Postgres.
  Flutter app doosri team bana rahi hai; hum sirf API dete hain.
- Data sirf NSE eIPO member APIs se aata hai. Scraping bilkul nahi. scrapers/ aur backend/
  (Python) hatne wale hain: unme naya kaam nahi, unka code Go me mat lana, aur abhi unhe
  delete bhi mat karna (production cron abhi scrapers/ se chalta hai).
- Secrets, .env, aur NSE ke PDF kabhi commit nahi. Password, token, PAN, UPI kabhi log ya
  error message me nahi.
- API sirf public views padhe (ipo_public jaise), tables nahi. supabase/migrations/20261202*
  ko kabhi dobara mat chalana ya badalna; naya badlaav = nayi migration.
- Har badlaav ke saath tests (go test ./..., httptest). go vet clean.
- Error format: internal/apierr ka envelope. Config: internal/config ka pattern (Secret type).
- Comments chhote, Hinglish chalega.
- NSE (UAT ya production) se judne wala koi bhi command, test ya script user se poochhe bina
  kabhi mat chalana. .env me asli credentials ho sakte hain.
- Env variables ke naam: NSE_MEMBER, NSE_LOGIN_ID, NSE_PASSWORD, EIPO_ENV, EIPO_BASE_URL.
