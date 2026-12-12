/// Backend (docs/api.md) ka HTTP client: `{"data": ...}` kholta hai, errors ko [ApiException] banata hai.
///
/// Log me sirf method, path, status aur request id jaata hai: kabhi body, query, header ya token nahi
/// (body me PAN/UPI hote hain).
library;

import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:http/http.dart' as http;

/// Access token deta hai (Supabase session se); login nahi to null.
typedef TokenSource = Future<String?> Function();

/// 401 par ek baar: session refresh karke true lautaye to request dobara jaati hai.
typedef RefreshSession = Future<bool> Function();

class ApiResponse {
  const ApiResponse(this.status, this.data, {this.headers = const {}});
  final int status;

  /// Envelope ka `data` (204 / khaali body par null).
  final Object? data;
  final Map<String, String> headers;

  Map<String, dynamic> get map => data as Map<String, dynamic>;

  /// `Idempotent-Replayed: true`: wahi application dobara mili (naya order nahi bana).
  bool get replayed => headers['idempotent-replayed'] == 'true';
}

/// 422 ke `details` ki ek line: apply wale `{"field","code"}` ya query wale `{"loc","message","type"}`.
class FieldError {
  const FieldError({required this.field, required this.code, this.message});
  final String field, code;
  final String? message;

  factory FieldError.fromJson(Map<String, dynamic> j) {
    final loc = j['loc'];
    final field = j['field'] as String? ?? (loc is List ? loc.skip(1).join('.') : '');
    return FieldError(field: field, code: j['code'] as String? ?? j['type'] as String? ?? '', message: j['message'] as String?);
  }

  @override
  String toString() => '$field:$code';
}

class ApiException implements Exception {
  const ApiException(this.status, this.code, {this.message = '', this.fields = const [], this.requestId, this.details});

  /// HTTP status; 0 = server tak pahunche hi nahi ([code] `network` ya `timeout`).
  final int status;
  final String code;

  /// Server ka message (sirf dikhane ke liye; logic [code] par).
  final String message;
  final List<FieldError> fields;
  final String? requestId;
  final Object? details;

  /// 401: dobara login chahiye.
  bool get needsLogin => status == 401;

  /// Thodi der baad dobara try karne layak (429, 503, network, timeout).
  bool get tryLater => status == 429 || status == 503 || status == 0;

  /// Request server tak gayi ya nahi, pakka nahi (apply par wahi Idempotency-Key dobara bhejein).
  bool get uncertain => status == 0 || status >= 500;

  @override
  String toString() => 'ApiException($status $code${requestId == null ? '' : ' rid=$requestId'})';
}

class ApiClient {
  ApiClient({
    required String baseUrl,
    http.Client? client,
    this.token,
    this.refresh,
    this.timeout = const Duration(seconds: 15),
    void Function(String line)? log,
  }) : _base = Uri.parse(baseUrl),
       _http = client ?? http.Client(),
       _log = log ?? (kDebugMode ? debugPrint : _noLog);

  final Uri _base;
  final http.Client _http;
  final TokenSource? token;
  final RefreshSession? refresh;
  final Duration timeout;
  final void Function(String) _log;

  static void _noLog(String _) {}

  Future<ApiResponse> get(String path, {Map<String, String>? query, bool auth = false}) => _send('GET', path, query: query, auth: auth);

  Future<ApiResponse> post(String path, {Object? body, Map<String, String>? headers, bool auth = true}) =>
      _send('POST', path, body: body, headers: headers, auth: auth);

  Future<ApiResponse> put(String path, {Object? body}) => _send('PUT', path, body: body, auth: true);

  Future<ApiResponse> delete(String path) => _send('DELETE', path, auth: true);

  Uri uri(String path, [Map<String, String>? query]) =>
      _base.replace(path: '${_base.path}$path', queryParameters: query == null || query.isEmpty ? null : query);

  Future<ApiResponse> _send(
    String method,
    String path, {
    Map<String, String>? query,
    Object? body,
    Map<String, String>? headers,
    required bool auth,
  }) async {
    var res = await _once(method, path, query, body, headers, auth);
    // 401: session refresh karke sirf ek baar dobara.
    if (res.statusCode == 401 && auth && refresh != null && await refresh!()) {
      res = await _once(method, path, query, body, headers, auth);
    }
    return _decode(res);
  }

  Future<http.Response> _once(
    String method,
    String path,
    Map<String, String>? query,
    Object? body,
    Map<String, String>? extra,
    bool auth,
  ) async {
    final h = <String, String>{'Accept': 'application/json', ...?extra};
    if (auth) {
      final t = await token?.call();
      if (t == null || t.isEmpty) throw const ApiException(401, 'unauthorized', message: 'Not signed in.');
      h['Authorization'] = 'Bearer $t';
    }
    final req = http.Request(method, uri(path, query))..headers.addAll(h);
    if (body != null) {
      req.headers['Content-Type'] = 'application/json';
      req.body = jsonEncode(body);
    }
    try {
      final res = await http.Response.fromStream(await _http.send(req).timeout(timeout)).timeout(timeout);
      _log('$method $path -> ${res.statusCode}${_rid(res) == null ? '' : ' rid=${_rid(res)}'}');
      return res;
    } on TimeoutException {
      _log('$method $path -> timeout');
      throw const ApiException(0, 'timeout');
    } on ApiException {
      rethrow;
    } catch (e) {
      _log('$method $path -> network error');
      throw const ApiException(0, 'network');
    }
  }

  static String? _rid(http.Response r) => r.headers['x-request-id'];

  static ApiResponse _decode(http.Response res) {
    Object? json;
    if (res.bodyBytes.isNotEmpty) {
      try {
        json = jsonDecode(utf8.decode(res.bodyBytes));
      } on FormatException {
        json = null;
      }
    }
    final ok = res.statusCode >= 200 && res.statusCode < 300;
    if (ok) {
      final data = json is Map<String, dynamic> ? json['data'] : null;
      return ApiResponse(res.statusCode, data, headers: res.headers);
    }
    final err = json is Map<String, dynamic> && json['error'] is Map<String, dynamic> ? json['error'] as Map<String, dynamic> : null;
    final details = err?['details'];
    throw ApiException(
      res.statusCode,
      err?['code'] as String? ?? _fallbackCode(res.statusCode),
      message: err?['message'] as String? ?? '',
      requestId: err?['request_id'] as String? ?? _rid(res),
      details: details,
      fields: details is List ? [for (final d in details.whereType<Map<String, dynamic>>()) FieldError.fromJson(d)] : const [],
    );
  }

  static String _fallbackCode(int status) => switch (status) {
    401 => 'unauthorized',
    404 => 'not_found',
    429 => 'rate_limited',
    503 => 'service_unavailable',
    _ => 'http_$status',
  };

  void close() => _http.close();
}
