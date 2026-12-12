import 'client.dart';
import 'models.dart';

/// App ka saara data yahin se. [ApiRepo] = asli backend, MockRepo = sample data (MOCK=true, tests).
abstract class Repo {
  /// `GET /ipos`. [status] comma se jud kar jaata hai; [cursor] pichhle page ka `next_cursor`.
  Future<IpoPage> ipos({List<String> status = const [], String? board, String? q, String? cursor, int limit = 20});
  Future<IpoDetail> ipo(String id);
  Future<Subscription> subscription(String id);

  /// `GET /calendar` (dono din shaamil, 62 din tak).
  Future<CalendarRange> calendar(String from, String to);

  // Login wale.
  Future<Me> me();
  Future<List<Application>> applications();
  Future<Application> application(String id);

  /// [idempotencyKey] form par ek baar banti hai; retry par wahi.
  Future<ApplyResult> apply(ApplyRequest req, String idempotencyKey);
  Future<ApplyResult> cancel(String id);
  Future<Allotment> allotment(String id);

  // Sirf admin (server 403 admin_only deta hai).
  Future<List<AdminIpo>> adminIpos();

  /// Series set karo; [start] aur [end] dono null = series hatao.
  Future<void> setSeries(String ipoId, String? start, String? end);

  /// Saved PANs on the account (encrypted on the server; same list on the website). JSON as the API
  /// sends it: id, client_name, pan, depository, dp_id, client_ben_id, upi.
  Future<List<Map<String, dynamic>>> savedPans();
  Future<Map<String, dynamic>> putSavedPan(String id, Map<String, Object?> investor);
  Future<void> deleteSavedPan(String id);
}

class ApiRepo implements Repo {
  ApiRepo(this.api);
  final ApiClient api;

  static const _v = '/api/v1';

  @override
  Future<IpoPage> ipos({List<String> status = const [], String? board, String? q, String? cursor, int limit = 20}) async {
    final r = await api.get(
      '$_v/ipos',
      query: {
        if (status.isNotEmpty) 'status': status.join(','),
        'board': ?board,
        if (q != null && q.trim().isNotEmpty) 'q': q.trim(),
        'cursor': ?cursor,
        'limit': '$limit',
      },
    );
    return IpoPage.fromJson(r.map);
  }

  @override
  Future<IpoDetail> ipo(String id) async => IpoDetail.fromJson((await api.get('$_v/ipos/${Uri.encodeComponent(id)}')).map);

  @override
  Future<Subscription> subscription(String id) async =>
      Subscription.fromJson((await api.get('$_v/ipos/${Uri.encodeComponent(id)}/subscription')).map);

  @override
  Future<CalendarRange> calendar(String from, String to) async =>
      CalendarRange.fromJson((await api.get('$_v/calendar', query: {'from': from, 'to': to})).map);

  @override
  Future<Me> me() async => Me.fromJson((await api.get('$_v/me', auth: true)).map);

  @override
  Future<List<Application>> applications() async {
    final r = await api.get('$_v/applications', auth: true);
    return [for (final a in r.data as List) Application.fromJson(a as Map<String, dynamic>)];
  }

  @override
  Future<Application> application(String id) async =>
      Application.fromJson((await api.get('$_v/applications/${Uri.encodeComponent(id)}', auth: true)).map);

  @override
  Future<ApplyResult> apply(ApplyRequest req, String idempotencyKey) async {
    final r = await api.post('$_v/applications', body: req.toJson(), headers: {'Idempotency-Key': idempotencyKey});
    return ApplyResult(r.status, Application.fromJson(r.map), replayed: r.replayed);
  }

  @override
  Future<ApplyResult> cancel(String id) async {
    final r = await api.post('$_v/applications/${Uri.encodeComponent(id)}/cancel');
    return ApplyResult(r.status, Application.fromJson(r.map));
  }

  @override
  Future<Allotment> allotment(String id) async =>
      Allotment.fromJson((await api.get('$_v/applications/${Uri.encodeComponent(id)}/allotment', auth: true)).map);

  @override
  Future<List<AdminIpo>> adminIpos() async {
    final r = await api.get('$_v/admin/ipos', auth: true);
    return [for (final a in r.data as List) AdminIpo.fromJson(a as Map<String, dynamic>)];
  }

  @override
  Future<void> setSeries(String ipoId, String? start, String? end) =>
      api.put('$_v/admin/ipos/${Uri.encodeComponent(ipoId)}/series', body: {'start': start, 'end': end});

  @override
  Future<List<Map<String, dynamic>>> savedPans() async =>
      [for (final j in (await api.get('$_v/me/investors', auth: true)).data as List) j as Map<String, dynamic>];

  @override
  Future<Map<String, dynamic>> putSavedPan(String id, Map<String, Object?> investor) async =>
      (await api.put('$_v/me/investors/${Uri.encodeComponent(id)}', body: investor)).map;

  @override
  Future<void> deleteSavedPan(String id) => api.delete('$_v/me/investors/${Uri.encodeComponent(id)}');
}
