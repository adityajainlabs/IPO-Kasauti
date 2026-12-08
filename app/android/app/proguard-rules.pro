# R8 rules for the release build. Plugins ke apne consumer rules bhi lagte hain; ye unke upar safety.

# Flutter
-keep class io.flutter.** { *; }
-dontwarn io.flutter.embedding.**
# Flutter deferred components (hum use nahi karte) Play Core maangte hain
-dontwarn com.google.android.play.core.**

# flutter_local_notifications: scheduled notifications Gson se save hote hain
-keep class com.dexterous.** { *; }
-keepattributes Signature
-keepattributes *Annotation*
-keep class com.google.gson.reflect.TypeToken { *; }
-keep class * extends com.google.gson.reflect.TypeToken

# google_sign_in (Credential Manager + Google ID)
-keep class androidx.credentials.** { *; }
-keep class com.google.android.libraries.identity.googleid.** { *; }
-dontwarn androidx.credentials.**

# flutter_secure_storage (Tink / Keystore)
-keep class com.it_nomads.fluttersecurestorage.** { *; }
-dontwarn com.google.errorprone.annotations.**
-dontwarn javax.annotation.**

# local_auth (BiometricPrompt)
-keep class androidx.biometric.** { *; }

# Kotlin metadata, enums
-keepclassmembers enum * { public static **[] values(); public static ** valueOf(java.lang.String); }
