import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// Chhoti settings (reminders, prefs) ke liye key-value. Asli: phone ka secure storage. Tests: memory.
abstract class Kv {
  Future<String?> read(String key);
  Future<void> write(String key, String value);
}

class SecureKv implements Kv {
  SecureKv([FlutterSecureStorage? s]) : _s = s ?? const FlutterSecureStorage();
  final FlutterSecureStorage _s;

  @override
  Future<String?> read(String key) => _s.read(key: key);

  @override
  Future<void> write(String key, String value) => _s.write(key: key, value: value);
}

class MemoryKv implements Kv {
  final data = <String, String>{};

  @override
  Future<String?> read(String key) async => data[key];

  @override
  Future<void> write(String key, String value) async => data[key] = value;
}
