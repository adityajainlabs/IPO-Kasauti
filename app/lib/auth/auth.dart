import 'package:flutter/foundation.dart';

/// Login ka interface. Asli: Google Sign-In → Supabase (auth/supabase_auth.dart). MOCK/tests: [FakeAuth].
/// Token kabhi khud store nahi hota; har request se pehle [accessToken] se taaza liya jaata hai.
abstract class AuthService implements Listenable {
  bool get signedIn;

  /// Supabase session ka access token (Google ka nahi); login nahi to null.
  Future<String?> accessToken();

  /// 401 par: session refresh. true = naya token mila.
  Future<bool> refresh();

  /// "Continue with Google". User ne cancel kiya to [AuthCancelled].
  Future<void> signInWithGoogle();

  /// Supabase aur Google dono se logout.
  Future<void> signOut();
}

class AuthCancelled implements Exception {
  const AuthCancelled();
}

/// Login nahi ho paya (Google/Supabase ki galti). [message] me koi token nahi hota.
class AuthFailed implements Exception {
  const AuthFailed(this.message);
  final String message;
  @override
  String toString() => 'AuthFailed($message)';
}

/// MOCK=true aur tests: ek tap me demo user, koi network nahi.
class FakeAuth extends ChangeNotifier implements AuthService {
  FakeAuth({bool signedIn = false}) : _in = signedIn;
  bool _in;

  @override
  bool get signedIn => _in;

  @override
  Future<String?> accessToken() async => _in ? 'demo-token' : null;

  @override
  Future<bool> refresh() async => _in;

  @override
  Future<void> signInWithGoogle() async {
    _in = true;
    notifyListeners();
  }

  @override
  Future<void> signOut() async {
    _in = false;
    notifyListeners();
  }
}

/// Jab tak asli login (Supabase + Google) is build me nahi juda: login band, public data chalta hai.
class NoAuth extends ChangeNotifier implements AuthService {
  @override
  bool get signedIn => false;

  @override
  Future<String?> accessToken() async => null;

  @override
  Future<bool> refresh() async => false;

  @override
  Future<void> signInWithGoogle() async => throw const AuthFailed('Sign-in is not set up in this build.');

  @override
  Future<void> signOut() async {}
}
