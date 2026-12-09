import 'dart:convert';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// Phone me rakha PAN (naam ke saath) aur chaaho to demat. Server par sirf apply ke andar jaata hai.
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

/// Saved PANs kahan rahte hain. Asli: [SecurePanStore]. MOCK/tests: [MemoryPanStore].
abstract class PanStore {
  Future<List<SavedPan>> load();
  Future<void> save(List<SavedPan> pans);
}

/// Android Keystore se encrypted storage (flutter_secure_storage). Sirf is phone par.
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
