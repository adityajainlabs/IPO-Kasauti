/// App config, sirf `--dart-define` (ya `--dart-define-from-file`) se. Code me koi URL ya key nahi.
///
/// MOCK=true par app sample data se chalta hai: backend, Supabase aur Google ki zaroorat nahi.
library;

class AppConfig {
  const AppConfig({
    required this.mock,
    this.apiBaseUrl = '',
    this.supabaseUrl = '',
    this.supabaseAnonKey = '',
    this.googleWebClientId = '',
    this.googleIosClientId = '',
  });

  /// Build ke waqt di gayi values.
  factory AppConfig.fromEnvironment() => const AppConfig(
    mock: bool.fromEnvironment('MOCK'),
    apiBaseUrl: String.fromEnvironment('API_BASE_URL'),
    supabaseUrl: String.fromEnvironment('SUPABASE_URL'),
    supabaseAnonKey: String.fromEnvironment('SUPABASE_ANON_KEY'),
    googleWebClientId: String.fromEnvironment('GOOGLE_WEB_CLIENT_ID'),
    googleIosClientId: String.fromEnvironment('GOOGLE_IOS_CLIENT_ID'),
  );

  /// Sample data, koi network nahi.
  static const sample = AppConfig(mock: true);

  final bool mock;
  final String apiBaseUrl, supabaseUrl, supabaseAnonKey, googleWebClientId, googleIosClientId;

  /// Asli mode me jo values khaali hain. iOS client id sirf iOS build par chahiye, isliye yahan nahi.
  List<String> get missing => mock
      ? const []
      : [
          if (_unset(apiBaseUrl)) 'API_BASE_URL',
          if (_unset(supabaseUrl)) 'SUPABASE_URL',
          if (_unset(supabaseAnonKey)) 'SUPABASE_ANON_KEY',
          if (_unset(googleWebClientId)) 'GOOGLE_WEB_CLIENT_ID',
        ];

  /// Khaali, ya env/example.json ka placeholder (YOUR-...) abhi bhara nahi.
  static bool _unset(String v) => v.trim().isEmpty || v.contains('YOUR-');

  /// API_BASE_URL bina aakhri '/' ke; https hona chahiye (local http://127.0.0.1 / 10.0.2.2 chhod kar).
  String? get apiBaseError {
    final u = Uri.tryParse(apiBaseUrl.trim());
    if (u == null || !u.hasScheme || u.host.isEmpty) return 'API_BASE_URL is not a valid URL';
    final local = u.host == '127.0.0.1' || u.host == 'localhost' || u.host == '10.0.2.2';
    if (u.scheme != 'https' && !(u.scheme == 'http' && local)) return 'API_BASE_URL must use https';
    return null;
  }

  String get apiBase {
    final b = apiBaseUrl.trim();
    return b.endsWith('/') ? b.substring(0, b.length - 1) : b;
  }
}
