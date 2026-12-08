# Google login setup (checklist)

App me login sirf **"Continue with Google"** hai: `google_sign_in` (v7) se Google ka ID token,
phir `supabase.auth.signInWithIdToken`. Hamari API ko sirf Supabase ka access token milta hai.
Code: `app/lib/auth/supabase_auth.dart`.

Ye sab dashboard ka kaam hai; **app owner khud karein** (code ya Claude dashboard par kuch nahi karta).
Client secret kabhi repo, app ya chat me nahi.

App ki pehchaan:

| | Value |
|---|---|
| Android package | `com.ipolagao.app` |
| iOS bundle id | `com.ipolagao.app` |
| Supabase callback | `https://<PROJECT-REF>.supabase.co/auth/v1/callback` |

## 1. Google Cloud: OAuth consent screen

- [ ] Google Cloud Console → APIs & Services → **OAuth consent screen** (Google Auth Platform → Branding).
- [ ] User type **External**; app name "IPOLagao", support email, developer contact email.
- [ ] Scopes: sirf `openid`, `email`, `profile` (default). Koi sensitive scope nahi.
- [ ] Testing ke dauran **Test users** me apne Google accounts daalein; launch se pehle **Publish app**.
- [ ] Privacy policy aur home page URL (production ke liye zaroori).

## 2. Google Cloud: teen OAuth client IDs

APIs & Services → Credentials → **Create credentials → OAuth client ID**:

- [ ] **Web application** (ye "server client id" hai)
  - Authorized redirect URI: `https://<PROJECT-REF>.supabase.co/auth/v1/callback`
  - Iska **Client ID** → app ka `GOOGLE_WEB_CLIENT_ID` aur Supabase ka Client ID.
  - Iska **Client secret** → sirf Supabase dashboard me (step 3). Kahin aur nahi.
- [ ] **Android**
  - Package name: `com.ipolagao.app`
  - SHA-1: debug keystore ka (neeche command). Release/Play signing aane par uske SHA-1 ka
    ek aur Android client banayein (Play Console → App integrity → App signing key).
- [ ] **iOS** (jab iPhone build shuru ho; V1 Android hai)
  - Bundle ID: `com.ipolagao.app`
  - Iska Client ID → `GOOGLE_IOS_CLIENT_ID`; "iOS URL scheme" (reversed client id) →
    `app/ios/Flutter/Google.xcconfig` (copy `Google.example.xcconfig`, gitignored).

Debug SHA-1 (Windows, Android Studio ka keytool; password `android`):

```powershell
& "C:\Program Files\Android\Android Studio\jbr\bin\keytool.exe" -list -v -alias androiddebugkey `
  -keystore "$env:USERPROFILE\.android\debug.keystore" -storepass android | Select-String "SHA1|SHA256"
```

Har developer machine ka debug keystore alag hota hai: jo machine se `flutter run` hoga uska SHA-1
Android client me hona chahiye (ek project me kai Android clients ban sakte hain).

## 3. Supabase: Google provider

Supabase Dashboard → Authentication → Sign In / Providers → **Google**:

- [ ] Enable.
- [ ] **Client ID**: Web client ka ID.
- [ ] **Client Secret**: Web client ka secret.
- [ ] **Authorized Client IDs** (comma se): Web client ID, Android client ID(s), iOS client ID.
  Native login ka ID token inme se kisi ke naam par hota hai; na ho to Supabase mana karta hai.
- [ ] "Skip nonce check" **band** rakhein (app nonce nahi bhejta, isliye zaroorat nahi).
- [ ] Authentication → Providers me Email aur Phone **band** (login sirf Google).
- [ ] Project Settings → API se `SUPABASE_URL` aur anon/publishable key lein.

## 4. App ki values

`app/env/dev.json` (gitignored; `app/env/example.json` se copy):

```json
{
  "MOCK": "false",
  "API_BASE_URL": "https://api.ipolagao.com",
  "SUPABASE_URL": "https://<PROJECT-REF>.supabase.co",
  "SUPABASE_ANON_KEY": "<anon ya publishable key>",
  "GOOGLE_WEB_CLIENT_ID": "<web client id>.apps.googleusercontent.com",
  "GOOGLE_IOS_CLIENT_ID": ""
}
```

Anon/publishable key public hoti hai (app me jaati hi hai); **service_role key kabhi app me nahi**.

```powershell
cd app
flutter run --dart-define-from-file=env/dev.json
```

## 5. Jaanch

- [ ] "Continue with Google" → account chunein → Profile me masked email dikhe.
- [ ] App band karke kholein: login bana rahe (session restore).
- [ ] Log out → dobara login maange; Google account chooser fir se aaye.
- [ ] Google ke alawa (ya bina verified email) login ka token API mana kare to app saaf sandesh
  dikhakar logout kare (`403 sign_in_not_allowed`: "Only a verified Google account can sign in...").

Galtiyan:

| Dikhe | Wajah |
|---|---|
| `google: canceled` turant, chooser bina | Android client ka package/SHA-1 galat, ya consent screen par account test user nahi |
| `supabase: 400 ...` | Supabase ke Authorized Client IDs me woh client ID nahi, ya Google provider band |
| Login ho kar turant logout | API ne 401/403 diya: `API_BASE_URL`, backend ka Supabase JWT config, ya email verified nahi |

## iPhone / Sign in with Apple (abhi nahi)

V1 sirf Android hai. iPhone build par App Store ke niyam ke hisaab se Google ke saath
**Sign in with Apple** bhi dena hoga: Apple Developer account, Supabase Apple provider, aur app me
doosra button. Abhi app me iska kuch nahi.
