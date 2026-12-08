import 'package:flutter/foundation.dart';
import 'package:flutter_local_notifications/flutter_local_notifications.dart';
import 'package:timezone/data/latest.dart' as tzdata;
import 'package:timezone/timezone.dart' as tz;

import '../api/models.dart';
import '../format.dart';
import '../l10n/app_localizations.dart';

/// "Remind me" wala IPO, apni tareekhon ke saath (detail badle to dobara schedule).
class RemindedIpo {
  const RemindedIpo({required this.id, required this.name, this.open, this.close, this.allot, this.list});

  factory RemindedIpo.of(IpoSummary x) {
    final d = x is IpoDetail ? x : null;
    return RemindedIpo(
      id: x.id,
      name: x.companyName,
      open: x.openDate,
      close: x.closeDate,
      allot: d?.allotmentDate ?? x.expectedAllotmentDate,
      list: d?.listingDate ?? x.expectedListingDate,
    );
  }

  factory RemindedIpo.fromJson(Map<String, dynamic> j) => RemindedIpo(
    id: j['id'] as String,
    name: j['name'] as String,
    open: j['open'] as String?,
    close: j['close'] as String?,
    allot: j['allot'] as String?,
    list: j['list'] as String?,
  );

  final String id, name;
  final String? open, close, allot, list;

  Map<String, Object?> toJson() => {'id': id, 'name': name, 'open': open, 'close': close, 'allot': allot, 'list': list};

  /// Saari tareekhein beet gayi: ab yaad dilane ko kuch nahi.
  bool over(String today) => [open, close, allot, list].every((d) => d == null || d.compareTo(today) < 0);
}

/// Ek notification jo [at] (UTC) par aayegi.
class Reminder {
  const Reminder(this.id, this.ipoId, this.kind, this.at, this.title, this.body);
  final int id;
  final String ipoId, kind, title, body;
  final DateTime at;
}

/// Kind ka kram id ke liye; prefs ke keys bhi yahi.
const kReminderKinds = ['open', 'closing', 'allot', 'listing'];

/// IPO + kind se pakka id (32-bit FNV, 4 kinds ke liye 2 bit).
int reminderId(String ipoId, String kind) {
  var h = 0x811c9dc5;
  for (final c in ipoId.codeUnits) {
    h = ((h ^ c) * 0x01000193) & 0xffffffff;
  }
  return ((h & 0x0fffffff) << 2) | kReminderKinds.indexOf(kind);
}

/// Kab aur kya: khulne ka din 9 baje, aakhri din 9 baje, allotment ke din shaam 6 baje,
/// listing ke din 9 baje (sab IST). Beete samay wale chhod dete hain.
List<Reminder> planReminders(RemindedIpo x, Map<String, bool> prefs, DateTime now, AppLocalizations l) => [
  for (final (kind, date, hour, title, body) in [
    ('open', x.open, 9, l.rmOpenT(x.name), l.rmOpenB),
    ('closing', x.close, 9, l.rmCloseT(x.name), l.rmCloseB),
    ('allot', x.allot, 18, l.rmAllotT(x.name), l.rmAllotB),
    ('listing', x.list, 9, l.rmListT(x.name), l.rmListB),
  ])
    if (date != null && (prefs[kind] ?? true) && istAt(date, hour).isAfter(now))
      Reminder(reminderId(x.id, kind), x.id, kind, istAt(date, hour), title, body),
];

/// Phone ki notifications. Asli: [LocalNotifier]. Tests: [FakeNotifier].
abstract class Notifier {
  /// [onTap] ko IPO id milti hai (notification par tap, ya usse app khula).
  Future<void> init(void Function(String ipoId) onTap);

  /// Android 13+ par permission. false = user ne mana kiya.
  Future<bool> askPermission();
  Future<void> schedule(Reminder r);
  Future<void> cancel(int id);
}

class LocalNotifier implements Notifier {
  final _p = FlutterLocalNotificationsPlugin();
  late final tz.Location _ist;
  bool _ready = false;

  static const _details = NotificationDetails(
    android: AndroidNotificationDetails('ipo_reminders', 'IPO reminders', channelDescription: 'Reminders you set on an IPO'),
  );

  @override
  Future<void> init(void Function(String ipoId) onTap) async {
    tzdata.initializeTimeZones();
    _ist = tz.getLocation('Asia/Kolkata');
    await _p.initialize(
      settings: const InitializationSettings(android: AndroidInitializationSettings('@mipmap/ic_launcher')),
      onDidReceiveNotificationResponse: (r) {
        if (r.payload != null) onTap(r.payload!);
      },
    );
    _ready = true;
    final launch = await _p.getNotificationAppLaunchDetails();
    final payload = launch?.notificationResponse?.payload;
    if ((launch?.didNotificationLaunchApp ?? false) && payload != null) onTap(payload);
  }

  AndroidFlutterLocalNotificationsPlugin? get _android =>
      _p.resolvePlatformSpecificImplementation<AndroidFlutterLocalNotificationsPlugin>();

  @override
  Future<bool> askPermission() async {
    if (defaultTargetPlatform != TargetPlatform.android) return true;
    return await _android?.requestNotificationsPermission() ?? false;
  }

  /// Inexact: exact alarm ki permission nahi chahiye; kuch minute aage-peeche chalega.
  @override
  Future<void> schedule(Reminder r) async {
    if (!_ready) return;
    await _p.zonedSchedule(
      id: r.id,
      scheduledDate: tz.TZDateTime.from(r.at, _ist),
      notificationDetails: _details,
      androidScheduleMode: AndroidScheduleMode.inexactAllowWhileIdle,
      title: r.title,
      body: r.body,
      payload: r.ipoId,
    );
  }

  @override
  Future<void> cancel(int id) async {
    if (_ready) await _p.cancel(id: id);
  }
}

class FakeNotifier implements Notifier {
  FakeNotifier({this.allow = true});
  bool allow;
  final scheduled = <int, Reminder>{};
  void Function(String)? onTap;

  @override
  Future<void> init(void Function(String ipoId) onTap) async => this.onTap = onTap;

  @override
  Future<bool> askPermission() async => allow;

  @override
  Future<void> schedule(Reminder r) async => scheduled[r.id] = r;

  @override
  Future<void> cancel(int id) async => scheduled.remove(id);
}
