import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:google_sign_in/google_sign_in.dart';
import 'package:google_sign_in_platform_interface/google_sign_in_platform_interface.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:ipolagao/auth/auth.dart';
import 'package:ipolagao/auth/supabase_auth.dart';
import 'package:plugin_platform_interface/plugin_platform_interface.dart';
import 'package:supabase_flutter/supabase_flutter.dart' show GoTrueClient;

/// Google ka nakli platform: koi asli account nahi.
class FakeGoogle extends GoogleSignInPlatform with MockPlatformInterfaceMixin {
  InitParameters? init_;
  GoogleSignInException? fail;
  int signOuts = 0;

  @override
  Future<void> init(InitParameters params) async => init_ = params;

  @override
  Future<AuthenticationResults?>? attemptLightweightAuthentication(AttemptLightweightAuthenticationParameters params) => null;

  @override
  bool supportsAuthenticate() => true;

  @override
  Future<AuthenticationResults> authenticate(AuthenticateParameters params) async {
    if (fail != null) throw fail!;
    return const AuthenticationResults(
      user: GoogleSignInUserData(email: 'test@example.com', id: '1'),
      authenticationTokens: AuthenticationTokenData(idToken: 'google-id-token'),
    );
  }

  @override
  bool authorizationRequiresUserInteraction() => false;

  @override
  Future<ClientAuthorizationTokenData?> clientAuthorizationTokensForScopes(ClientAuthorizationTokensForScopesParameters params) async =>
      null;

  @override
  Future<ServerAuthorizationTokenData?> serverAuthorizationTokensForScopes(ServerAuthorizationTokensForScopesParameters params) async =>
      null;

  @override
  Future<void> signOut(SignOutParams params) async => signOuts++;

  @override
  Future<void> disconnect(DisconnectParams params) async {}
}

Map<String, Object?> session(String token) => {
  'access_token': token,
  'token_type': 'bearer',
  'expires_in': 3600,
  'expires_at': DateTime.now().add(const Duration(hours: 1)).millisecondsSinceEpoch ~/ 1000,
  'refresh_token': 'refresh-1',
  'user': {
    'id': '00000000-0000-0000-0000-000000000001',
    'aud': 'authenticated',
    'email': 'test@example.com',
    'created_at': '2026-12-01T00:00:00Z',
    'app_metadata': {'provider': 'google'},
    'user_metadata': <String, Object?>{},
  },
};

void main() {
  late FakeGoogle google;
  late List<http.Request> seen;
  late int tokenStatus;

  GoTrueClient client() => GoTrueClient(
    url: 'https://auth.example.com/auth/v1',
    autoRefreshToken: false,
    httpClient: MockClient((r) async {
      seen.add(r);
      if (r.url.path.endsWith('/token')) {
        final grant = r.url.queryParameters['grant_type'];
        final body = tokenStatus == 200
            ? session(grant == 'refresh_token' ? 'supabase-access-2' : 'supabase-access-1')
            : {'code': 'unexpected_failure', 'msg': 'no'};
        return http.Response(jsonEncode(body), tokenStatus, headers: {'content-type': 'application/json'});
      }
      if (r.url.path.endsWith('/logout')) return http.Response('', 204);
      return http.Response('{}', 404);
    }),
  );

  setUp(() {
    google = FakeGoogle();
    GoogleSignInPlatform.instance = google;
    seen = [];
    tokenStatus = 200;
  });

  test('Google idToken goes to Supabase; the API gets the Supabase token; sign out from both', () async {
    final a = SupabaseAuth(webClientId: 'web-id', client: client(), google: GoogleSignIn.instance);
    var changes = 0;
    a.addListener(() => changes++);
    expect(a.signedIn, isFalse);

    await a.signInWithGoogle();
    expect((google.init_!.serverClientId, google.init_!.clientId), ('web-id', null));
    final req = seen.single;
    expect(req.url.queryParameters['grant_type'], 'id_token');
    expect((jsonDecode(req.body) as Map)['id_token'], 'google-id-token');
    expect((jsonDecode(req.body) as Map)['provider'], 'google');
    expect(a.signedIn, isTrue);
    expect(await a.accessToken(), 'supabase-access-1');

    expect(await a.refresh(), isTrue);
    expect(await a.accessToken(), 'supabase-access-2');

    await a.signOut();
    await Future<void>.delayed(Duration.zero);
    expect((a.signedIn, google.signOuts), (false, 1));
    expect(await a.accessToken(), isNull);
    expect(changes, greaterThanOrEqualTo(2));
  });

  test('cancel is AuthCancelled; Supabase refusal is AuthFailed without tokens', () async {
    final a = SupabaseAuth(webClientId: 'web-id', client: client(), google: GoogleSignIn.instance);
    google.fail = const GoogleSignInException(code: GoogleSignInExceptionCode.canceled);
    await expectLater(a.signInWithGoogle(), throwsA(isA<AuthCancelled>()));

    google.fail = null;
    tokenStatus = 400;
    final e = await a.signInWithGoogle().then<Object?>((_) => null, onError: (Object e) => e);
    expect(e, isA<AuthFailed>());
    expect('$e', isNot(contains('google-id-token')));
    expect(a.signedIn, isFalse);
  });
}
