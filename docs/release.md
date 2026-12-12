# Android release (Play Store)

App: **IPO Lagao**, applicationId `com.ipolagao.app`. V1 sirf Android.

## Ek baar ki taiyaari

### 1. Prod config: `app/env/prod.json` (gitignored)

`dev.json` se copy karein (koi value screen par nahi aati):

```powershell
cd app   # repo ki jad se
python -I -c "import json,pathlib; d=json.loads(pathlib.Path('env/dev.json').read_text()); d.update(MOCK='false', API_BASE_URL='https://api.ipolagao.com'); pathlib.Path('env/prod.json').write_text(json.dumps(d,indent=2)+'\n')"
```

Ya `env/prod.example.json` copy karke bharein. Zaroori: `SUPABASE_URL`, `SUPABASE_ANON_KEY`
(anon/publishable, kabhi service_role nahi), `GOOGLE_WEB_CLIENT_ID`. `MOCK` hamesha `"false"`.

### 2. Upload keystore (repo ke BAHAR)

Bana hua hai (`<you>` = aapka Windows user; asli path sirf `key.properties` me, jo gitignored hai):

| File | Kya |
|---|---|
| `C:\Users\<you>\ipo-secrets\ipolagao-release.jks` | upload key, alias `upload`, RSA 4096, PKCS12, 10000 din |
| `C:\Users\<you>\ipo-secrets\keystore-password.txt` | uska password (32 akshar, random) |

`app/android/key.properties` (gitignored; namuna `key.properties.example`) sirf in dono files ka
path rakhta hai. Password kisi aur jagah nahi. `key.properties` na ho to release build ruk kar
saaf error deta hai; debug build par asar nahi.

Naye machine par: keystore aur password file wahan copy karein, `key.properties.example` ko
`key.properties` banakar paths theek karein.

> **Chetavani: keystore + password ka backup abhi lein.** Do alag jagah (jaise password manager
> me password, aur encrypted USB / cloud vault me `.jks`). Repo, email ya chat me kabhi nahi.
> Play App Signing on ho to upload key khone par Play Console se "upload key reset" ho sakta hai
> (kuch din lagte hain); bina Play App Signing ke key kho gayi to app ka update kabhi nahi ho
> sakta.

Fingerprints (Google Cloud ke Android OAuth client ke liye; ye secret nahi):

```powershell
& "C:\Program Files\Android\Android Studio\jbr\bin\keytool.exe" -list -v -alias upload `
  -keystore C:\Users\<you>\ipo-secrets\ipolagao-release.jks `
  -storepass:file C:\Users\<you>\ipo-secrets\keystore-password.txt | Select-String "SHA1|SHA256"
```

Play App Signing me Google apni **app signing key** se dobara sign karta hai. Play se install hui
app ke Google login ke liye Play Console → Test and release → App integrity → App signing key
certificate ka SHA-1 bhi ek Android OAuth client me jodein (`docs/google-login-setup.md`).
Matlab Android clients teen: debug, upload (ye keystore), Play app signing.

## Build

```powershell
cd app   # repo ki jad se
flutter pub get
flutter analyze; flutter test

# Play Store ke liye
flutter build appbundle --release --dart-define-from-file=env/prod.json `
  --obfuscate --split-debug-info=build/symbols
# Seedha phone par test ke liye
flutter build apk --release --dart-define-from-file=env/prod.json `
  --obfuscate --split-debug-info=build/symbols
```

Nateeja:

- `build/app/outputs/bundle/release/app-release.aab` → Play Console
- `build/app/outputs/flutter-apk/app-release.apk` → `adb install -r ...apk`

Release me: R8 minify + resource shrink (`android/app/proguard-rules.pro`), Dart obfuscation,
cleartext HTTP band, Android backup band, API/Supabase ke debug log band (`kDebugMode`).

**Debug symbols**: `build/symbols` (gitignored) har release ke saath sambhal kar rakhein, warna
crash stack trace padh nahi paayenge:

```powershell
$v = "1.0.0+1"
Copy-Item -Recurse build\symbols "C:\Users\<you>\ipo-secrets\symbols\$v"
# crash trace padhna:
flutter symbolize -i trace.txt -d "C:\Users\<you>\ipo-secrets\symbols\$v\app.android-arm64.symbols"
```

Play Console me `.aab` ke saath R8 mapping (`build/app/outputs/mapping/release/mapping.txt`)
bhi upload karein (App bundle explorer → Downloads → ReTrace mapping) taaki Android crash reports
padhne laayak hon.

## Version badhana

`app/pubspec.yaml`: `version: <versionName>+<versionCode>`.

- Har Play upload par **versionCode (+ ke baad) badhana zaroori**: `1.0.0+1` → `1.0.1+2`.
- versionName user ko dikhta hai: bugfix `1.0.1`, naya feature `1.1.0`.
- Ya build par: `flutter build appbundle --build-name=1.0.1 --build-number=2 ...` (pubspec
  bhi badal dein taaki agla build peeche na jaaye).

## Play Store checklist

- [ ] Play Console developer account (one-time fee), app banayein: naam "IPO Lagao", default
      language English (India), App, Free.
- [ ] **Play App Signing** on (default). Pehle upload ka `.aab` isi upload key se signed.
- [ ] Testing → **Internal testing** track: tester emails list, `.aab` upload, release notes,
      roll out. Testers opt-in link se install karein. Naye personal developer accounts ke liye
      production se pehle closed testing (12+ testers, 14 din) zaroori ho sakti hai.
- [ ] Play app signing key ka SHA-1 Google Cloud ke Android OAuth client me (upar dekhein), aur
      Supabase ke Google provider ke Authorized Client IDs me woh client.
- [ ] **Privacy policy URL** (public page, jaise `https://ipolagao.com/privacy`): kya data, kyun,
      kahan jaata hai (NSE), kitne din rehta hai, delete kaise karein, contact.
- [ ] App access: reviewers ke liye login chahiye → test Google account aur steps dein
      (Apply sirf test/dry-run backend par; asli NSE par review apply na kare).
- [ ] Ads: No. Content rating questionnaire. Target audience: 18+.
- [ ] **Financial features** declaration: app IPO application (UPI ASBA) submit karta hai,
      broker/member ki registration details, aur zaroorat ho to SEBI/NSE member ke documents.
- [ ] Store listing: short + full description, icon 512×512, feature graphic 1024×500,
      kam se kam 2 phone screenshots. Placeholder icon (`assets/brand/`) asli design se badlein.
- [ ] Data safety form (neeche).
- [ ] **Account deletion**: Google login se account banta hai, isliye Play ek in-app aur web
      deletion raasta maangta hai. Backend me abhi delete endpoint nahi hai: launch se pehle
      chahiye (ya kam se kam web form + support email jo data hataaye).

### Data safety form (kya bharna hai)

Data **collected** (hamare server tak jaata hai), sab **encrypted in transit** (HTTPS):

| Play category | Kya | Kyun | Shared? | Optional? |
|---|---|---|---|---|
| Personal info → Email address | Google login ka email (server par masked dikhta, account se juda) | Account management, App functionality | Nahi | Required (login ke liye) |
| Personal info → Name | Saved PANs me investor ka naam; application me bhi | App functionality (saved investors, IPO application) | **Haan, NSE ko** (sirf application ka hissa) | Optional (user khud save/apply kare) |
| Financial info → Other financial info | Saved PANs: PAN, UPI ID, demat (DP ID / client / BO ID); application: wahi + bid amount | App functionality (saved investors, IPO application) | **Haan, NSE ko** (sirf application, exchange ke niyam se) | Optional (user khud save/apply kare) |
| Personal info → User IDs | Supabase user id | Account management | Nahi | Required |

Jo **collect nahi** hota: location, contacts, photos, device id, ads id, analytics, crash data
(abhi koi SDK nahi; Crashlytics jaisa kuch jodein to form badlein).

Saved PANs ab account par hain (app 1.2.0 se; `saved_investors`, encrypted; website par bhi wahi list),
isliye "collected" me ginte hain (upar ki do rows). Device par hi rehta hai (collected nahi ginta):
reminder settings, fingerprint/face (`local_auth` sirf haan/na deta hai, biometric data app ko
nahi milta).

Security section:
- Data is encrypted in transit: **Yes** (sirf HTTPS; cleartext band).
- Server par PAN/UPI/demat AES-256-GCM se encrypted (`backend-go/internal/apply/crypto.go`),
  PAN ka lookup HMAC se. Applications ke jawab me sirf masked; saved PANs (`/me/investors`) sirf
  login kiye maalik ko poore (apply ke liye chahiye).
- Users can request data deletion: **Yes** tabhi bharein jab deletion raasta (upar) ban jaaye.
- Data sharing: NSE (exchange) ko application ke liye "shared" ginein. Service providers
  (Supabase hosting) Play ki definition me sharing nahi ginte.

## Har release se pehle

- [ ] `git pull`, `flutter analyze`, `flutter test` green.
- [ ] `pubspec.yaml` me versionCode badha.
- [ ] `env/prod.json` me prod values; `MOCK` false.
- [ ] Build, phone par release APK se login → IPO list → apply (test backend) → logout jaanchein.
- [ ] `build/symbols` aur `mapping.txt` sambhaal kar rakhein.
- [ ] `.aab` Internal testing par, phir aage promote.
