import 'dart:convert';
import 'dart:math';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';

import '../api/client.dart';
import '../api/repo.dart';

/// Saved PAN (naam ke saath) aur chaaho to demat/UPI. Account par encrypted ([AccountPanStore]).
class SavedPan {
  const SavedPan(this.id, this.name, this.pan, {this.depository, this.dpId, this.boId, this.upi});

  factory SavedPan.fromJson(Map<String, dynamic> j) => SavedPan(
    j['id'] as String,
    j['name'] as String,
    j['pan'] as String,
    depository: j['depository'] as String?,
    dpId: j['dp_id'] as String?,
    boId: j['bo_id'] as String?,
    upi: j['upi'] as String?,
  );

  final String id, name, pan;

  /// 'NSDL' ya 'CDSL'; null = demat save nahi.
  final String? depository;

  /// NSDL: DP ID (IN + 6 ank). CDSL me nahi.
  final String? dpId;

  /// NSDL: client ID (8 ank). CDSL: BO ID (16 ank).
  final String? boId;

  /// Is PAN ke saath use hone wala UPI ID; null = save nahi.
  final String? upi;

  bool get hasDemat => depository != null && boId != null;

  /// Dikhane ke liye: 'XXXXXX234F' (backend ke pan_masked jaisa).
  String get masked => pan.length == 10 ? 'XXXXXX${pan.substring(6)}' : 'XXXXXXXXXX';

  Map<String, Object?> toJson() => {'id': id, 'name': name, 'pan': pan, 'depository': depository, 'dp_id': dpId, 'bo_id': boId, 'upi': upi};

  /// Kabhi log me PAN na jaaye.
  @override
  String toString() => 'SavedPan($id)';
}

/// PAN/demat ke niyam (backend ke investor.go jaise). Galti ho to field ka naam aur code.
class PanRules {
  static final pan = RegExp(r'^[A-Z]{5}[0-9]{4}[A-Z]$');
  static final nsdlDp = RegExp(r'^IN[0-9]{6}$');
  static final nsdlClient = RegExp(r'^[0-9]{8}$');
  static final cdslBo = RegExp(r'^[0-9]{16}$');
  static final upi = RegExp(r'^[A-Za-z0-9._-]{2,40}@[A-Za-z][A-Za-z0-9]{1,19}$');

  /// Khaali map = sab theek. Keys: name, pan, dp_id, bo_id, upi. Values: code.
  static Map<String, String> check(SavedPan p, Iterable<SavedPan> others) => {
    if (p.name.trim().isEmpty) 'name': 'required',
    if (!pan.hasMatch(p.pan)) 'pan': 'invalid_pan' else if (others.any((o) => o.id != p.id && o.pan == p.pan)) 'pan': 'duplicate',
    if (p.depository == 'NSDL' && !nsdlDp.hasMatch(p.dpId ?? '')) 'dp_id': 'invalid_dp_id',
    if (p.depository == 'NSDL' && !nsdlClient.hasMatch(p.boId ?? '')) 'bo_id': 'invalid_client_ben_id',
    if (p.depository == 'CDSL' && !cdslBo.hasMatch(p.boId ?? '')) 'bo_id': 'invalid_client_ben_id',
    if (p.upi != null && (p.upi!.length > 45 || !upi.hasMatch(p.upi!))) 'upi': 'invalid_upi',
  };
}

/// Saved PANs kahan rahte hain. Asli: [AccountPanStore] (account, encrypted). MOCK/tests: [MemoryPanStore].
abstract class PanStore {
  Future<List<SavedPan>> load();
  Future<void> save(List<SavedPan> pans);
}

/// Purani jagah: Android Keystore (sirf is phone par). Ab sirf [AccountPanStore] ki ek-baar ki migration ke liye.
class SecurePanStore implements PanStore {
  SecurePanStore([FlutterSecureStorage? storage]) : _s = storage ?? const FlutterSecureStorage();
  final FlutterSecureStorage _s;
  static const _key = 'saved_pans_v1';

  @override
  Future<List<SavedPan>> load() async {
    final raw = await _s.read(key: _key);
    if (raw == null || raw.isEmpty) return [];
    try {
      return [for (final j in jsonDecode(raw) as List) SavedPan.fromJson(j as Map<String, dynamic>)];
    } on Object {
      return []; // kharab data: khaali list (PAN kabhi error me nahi)
    }
  }

  @override
  Future<void> save(List<SavedPan> pans) => _s.write(key: _key, value: jsonEncode([for (final p in pans) p.toJson()]));

  /// Purani list phone se hatao (account par pahunchne ke baad).
  Future<void> clear() => _s.delete(key: _key);
}

/// Naya PAN id: UUID v4 (server isi se upsert karta hai, website bhi yahi banati hai).
String newPanId([Random? r]) {
  final rnd = r ?? Random.secure();
  final b = List<int>.generate(16, (_) => rnd.nextInt(256));
  b[6] = b[6] & 0x0f | 0x40;
  b[8] = b[8] & 0x3f | 0x80;
  final h = b.map((x) => x.toRadixString(16).padLeft(2, '0')).join();
  return '${h.substring(0, 8)}-${h.substring(8, 12)}-${h.substring(12, 16)}-${h.substring(16, 20)}-${h.substring(20)}';
}

final _uuid = RegExp(r'^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$');

/// Saved PANs account par (server me encrypted; website par bhi wahi list). Login ke bina [load] 401 deta hai.
/// Pehli baar: phone me bachi purani list ([legacy]) account par bhejkar phone se hata deta hai.
class AccountPanStore implements PanStore {
  AccountPanStore(this.repo, [this.legacy]);
  final Repo repo;
  final SecurePanStore? legacy;
  List<SavedPan> _last = [];

  static Map<String, Object?> body(SavedPan p) => {
    'client_name': p.name,
    'pan': p.pan,
    if (p.depository != null) 'depository': p.depository,
    if (p.depository == 'NSDL' && p.dpId != null) 'dp_id': p.dpId,
    if (p.boId != null) 'client_ben_id': p.boId,
    if (p.upi != null) 'upi': p.upi,
  };

  static SavedPan fromApi(Map<String, dynamic> j) {
    String? s(String k) => (j[k] as String?)?.isEmpty ?? true ? null : j[k] as String;
    return SavedPan(j['id'] as String, j['client_name'] as String? ?? '', j['pan'] as String,
        depository: s('depository'), dpId: s('dp_id'), boId: s('client_ben_id'), upi: s('upi'));
  }

  @override
  Future<List<SavedPan>> load() async {
    var list = [for (final j in await repo.savedPans()) fromApi(j)]; // 401 = login nahi: kuch nahi chhuta
    if (await _moveLegacy()) list = [for (final j in await repo.savedPans()) fromApi(j)];
    return _last = list;
  }

  /// true = kuch account par bheja.
  Future<bool> _moveLegacy() async {
    final l = legacy;
    if (l == null) return false;
    final old = await l.load();
    if (old.isEmpty) return false;
    var left = false;
    for (final p in old) {
      try {
        await repo.putSavedPan(_uuid.hasMatch(p.id) ? p.id : newPanId(), body(p));
      } on ApiException catch (e) {
        // 409: pehle se account par. 422: adhoora purana PAN, rakha nahi ja sakta. Baaki: agli baar.
        if (e.status != 409 && e.status != 422) left = true;
      }
    }
    if (!left) await l.clear();
    return true;
  }

  /// Puri nayi list: jo badla ya naya hai woh PUT, jo hata woh DELETE. Galti par ApiException.
  @override
  Future<void> save(List<SavedPan> pans) async {
    final before = {for (final p in _last) p.id: jsonEncode(p.toJson())};
    for (final p in pans) {
      if (before[p.id] != jsonEncode(p.toJson())) await repo.putSavedPan(p.id, body(p));
    }
    final keep = {for (final p in pans) p.id};
    for (final id in before.keys.where((id) => !keep.contains(id))) {
      await repo.deleteSavedPan(id);
    }
    _last = [...pans];
  }
}

class MemoryPanStore implements PanStore {
  MemoryPanStore([List<SavedPan> start = const []]) : _pans = [...start];
  List<SavedPan> _pans;
  int saves = 0;

  @override
  Future<List<SavedPan>> load() async => [..._pans];

  @override
  Future<void> save(List<SavedPan> pans) async {
    saves++;
    _pans = [...pans];
  }
}
