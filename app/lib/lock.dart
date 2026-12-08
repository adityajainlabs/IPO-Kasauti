import 'package:local_auth/local_auth.dart';

/// Apply se pehle phone ka lock (fingerprint/face, warna phone ka PIN/pattern).
enum LockResult { ok, cancelled, noLock }

abstract class AppLock {
  Future<LockResult> unlock(String reason);
}

class DeviceLock implements AppLock {
  final _a = LocalAuthentication();

  @override
  Future<LockResult> unlock(String reason) async {
    try {
      if (!await _a.isDeviceSupported()) return LockResult.noLock;
      return await _a.authenticate(localizedReason: reason, persistAcrossBackgrounding: true) ? LockResult.ok : LockResult.cancelled;
    } on LocalAuthException catch (e) {
      return e.code == LocalAuthExceptionCode.noCredentialsSet ? LockResult.noLock : LockResult.cancelled;
    }
  }
}

class FakeLock implements AppLock {
  FakeLock([this.result = LockResult.ok]);
  LockResult result;
  int asked = 0;

  @override
  Future<LockResult> unlock(String reason) async {
    asked++;
    return result;
  }
}
