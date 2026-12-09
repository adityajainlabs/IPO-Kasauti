import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:google_sign_in/google_sign_in.dart';
import 'package:supabase_flutter/supabase_flutter.dart';

import 'auth.dart';

/// Asli login: Google Sign-In (v7) se idToken → Supabase signInWithIdToken.
/// Session supabase_flutter phone par rakhta hai, khud refresh karta hai, app khulte hi wapas laata hai.
/// Token kabhi log nahi hota.
class SupabaseAuth extends ChangeNotifier implements AuthService {
  SupabaseAuth({required this.webClientId, this.iosClientId, GoTrueClient? client, GoogleSignIn? google})
    : _client = client ?? Supabase.instance.client.auth,
      _google = google ?? GoogleSignIn.instance {
    _sub = _client.onAuthStateChange.listen((e) {
      final now = e.session != null;
      if (now != _was) {
        _was = now;
        notifyListeners();
      }
    });
    _was = _client.currentSession != null;
  }

  /// Google Cloud ka "Web application" OAuth client (wahi jo Supabase ke Google provider me hai).
  final String webClientId;

  /// iOS client id (abhi V1 Android hai; khaali chalega).
  final String? iosClientId;

  final GoTrueClient _client;
  final GoogleSignIn _google;
  late final StreamSubscription<AuthState> _sub;
  bool _was = false;
  Future<void>? _init;

  Future<void> _ready() =>
      _init ??= _google.initialize(serverClientId: webClientId, clientId: (iosClientId?.isEmpty ?? true) ? null : iosClientId);

  @override
  bool get signedIn => _client.currentSession != null;

  @override
  AuthProfile? get profile {
    final u = _client.currentSession?.user;
    if (u == null) return null;
    final m = u.userMetadata ?? const <String, dynamic>{};
    String? text(Object? v) => v is String && v.trim().isNotEmpty ? v.trim() : null;
    final photo = text(m['avatar_url']) ?? text(m['picture']);
    return AuthProfile(
      name: text(m['full_name']) ?? text(m['name']),
      email: text(u.email),
      photoUrl: photo != null && photo.startsWith('https://') ? photo : null,
    );
  }

  @override
  Future<String?> accessToken() async {
    final s = _client.currentSession;
    if (s == null) return null;
    // Expire ho chuka ho (app der se khula) to pehle refresh.
    if (s.isExpired) return await refresh() ? _client.currentSession?.accessToken : null;
    return s.accessToken;
  }

  @override
  Future<bool> refresh() async {
    if (_client.currentSession == null) return false;
    try {
      await _client.refreshSession();
      return _client.currentSession != null;
    } on AuthException {
      return false;
    }
  }

  @override
  Future<void> signInWithGoogle() async {
    try {
      await _ready();
      final account = await _google.authenticate();
      final idToken = account.authentication.idToken;
      if (idToken == null) throw const AuthFailed('Google returned no ID token');
      await _client.signInWithIdToken(provider: OAuthProvider.google, idToken: idToken);
    } on GoogleSignInException catch (e) {
      if (e.code == GoogleSignInExceptionCode.canceled || e.code == GoogleSignInExceptionCode.interrupted) {
        throw const AuthCancelled();
      }
      throw AuthFailed('google: ${e.code.name}');
    } on AuthException catch (e) {
      throw AuthFailed('supabase: ${e.statusCode ?? ''} ${e.code ?? ''}'.trim());
    }
  }

  /// Supabase aur Google dono se.
  @override
  Future<void> signOut() async {
    try {
      await _client.signOut();
    } on AuthException {
      // server tak na pahunche to bhi local session hat jaata hai
    }
    try {
      await _ready();
      await _google.signOut();
    } on Object {
      // Google ka logout na ho to bhi app se logout ho chuka
    }
    notifyListeners();
  }

  @override
  void dispose() {
    _sub.cancel();
    super.dispose();
  }
}
