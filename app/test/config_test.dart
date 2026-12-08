import 'package:flutter_test/flutter_test.dart';
import 'package:ipolagao/config.dart';

void main() {
  const full = AppConfig(
    mock: false,
    apiBaseUrl: 'https://api.example.com/',
    supabaseUrl: 'https://abc.supabase.co',
    supabaseAnonKey: 'anon',
    googleWebClientId: 'web.apps.googleusercontent.com',
  );

  test('mock needs nothing', () {
    expect(AppConfig.sample.missing, isEmpty);
  });

  test('real mode lists missing and placeholder values', () {
    const c = AppConfig(mock: false, apiBaseUrl: 'https://api.example.com', supabaseUrl: 'https://YOUR-PROJECT-REF.supabase.co');
    expect(c.missing, ['SUPABASE_URL', 'SUPABASE_ANON_KEY', 'GOOGLE_WEB_CLIENT_ID']);
    expect(full.missing, isEmpty);
  });

  test('api base drops the trailing slash and must be https', () {
    expect(full.apiBase, 'https://api.example.com');
    expect(full.apiBaseError, isNull);
    expect(const AppConfig(mock: false, apiBaseUrl: 'http://api.example.com').apiBaseError, isNotNull);
    expect(const AppConfig(mock: false, apiBaseUrl: 'http://10.0.2.2:8000').apiBaseError, isNull);
    expect(const AppConfig(mock: false, apiBaseUrl: 'not a url').apiBaseError, isNotNull);
  });
}
