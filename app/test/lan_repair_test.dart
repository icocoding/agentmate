import 'dart:convert';

import 'package:agentmate_device/agentmate_device.dart';
import 'package:agentmate_device/direct_connections.dart';
import 'package:agentmate_sessions/agentmate_sessions.dart';
import 'package:agentmate_sessions/agma_ui.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

final oldOrigin = Uri.parse('https://192.168.10.31:63661');
final newOrigin = Uri.parse('https://192.168.10.32:63661');
final certificate = List.filled(180, 'a').join();
final saved = LanDevice(oldOrigin, certificate, 'original', 'proxy', 'Mac');
final renewed = LanDevice(newOrigin, certificate, 'approved', 'proxy', 'Mac');
String invitationFor(String cert) => Uri(
  scheme: 'agma-lan',
  host: 'v1',
  queryParameters: {
    'origin': newOrigin.toString(),
    'cert': cert,
    'ticket': List.filled(43, 't').join(),
  },
).toString();

class TestPlatform implements DevicePlatform {
  String? data;
  bool fail = false;

  @override
  Future<void> openMessageLink(Uri url) async {}
  @override
  Future<DraftAttachment?> pickAttachment({required bool photo}) async => null;
  @override
  Future<String?> readState() async => data;
  @override
  Future<String?> scanPairingQR() async => invitationFor(certificate);
  @override
  Future<void> writeState(String snapshot) async {
    if (fail) throw const SessionFailure('STORAGE_FAILED');
    data = snapshot;
  }
}

class TestClient extends LanClient {
  TestClient({this.status, LanDevice? fresh}) : fresh = fresh ?? renewed;
  final String? status;
  final LanDevice fresh;
  final probes = <LanDevice>[];
  int approvals = 0;

  @override
  Future<({int version, String label, String remark})> hostInfo(
    LanDevice device,
  ) async {
    probes.add(device);
    if (status case final code?) throw SessionFailure(code);
    return (version: 2, label: 'Mac', remark: 'Connected');
  }

  @override
  Future<LanDevice> pair(
    LANInvitation invitation,
    void Function(String) verification,
  ) async {
    approvals++;
    return fresh;
  }

  @override
  Future<Json> request(
    LanDevice device,
    int version,
    String method,
    Json parameters, {
    String? requestID,
  }) async => switch (method) {
    'connections.list' => {
      'local_codex_status': 'ready',
      'local_codex_account': {'email': 'old@example.com', 'plan': 'prolite'},
      'local_codex_login': {'email': 'new@example.com', 'plan': 'free'},
      'connections': [],
    },
    'watches.list' => {'watches': []},
    _ => throw const SessionFailure('METHOD_NOT_SUPPORTED'),
  };
}

void main() {
  setUp(() => SharedPreferences.setMockInitialValues({}));
  testWidgets('the pairing dialog accepts a full link without a first tap', (
    tester,
  ) async {
    final platform = TestPlatform();
    final client = TestClient();
    final store = LocalState(platform);
    await tester.pumpWidget(
      MaterialApp(home: PairingGuide(platform, client, store)),
    );
    await tester.tap(find.text('粘贴配对链接'));
    await tester.pumpAndSettle();
    final input = tester.widget<EditableText>(find.byType(EditableText));
    expect(input.focusNode.hasFocus, isTrue);
    final submit = find.widgetWithText(FilledButton, '配对');
    expect(tester.widget<FilledButton>(submit).onPressed, isNull);
    tester.testTextInput.enterText('   ');
    await tester.pump();
    expect(tester.widget<FilledButton>(submit).onPressed, isNull);
    final link = invitationFor(List.filled(560, 'a').join());
    tester.testTextInput.enterText(link);
    await tester.pump();
    expect(input.controller.text, link);
    await tester.tap(submit);
    await tester.pumpAndSettle();
    expect(client.approvals, 1);
    expect(store.devices.single, same(renewed));
  });

  testWidgets('scanning a saved Proxy refreshes the one host card', (
    tester,
  ) async {
    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);
    final store = LocalState(TestPlatform())..devices.add(saved);
    final pendingKey = store.key(saved, 'project', 'pending');
    final action = PendingText.begin('project', 'pending', 'original request');
    store.pending[pendingKey] = action;
    final client = TestClient();
    await tester.pumpWidget(
      AgmaLanguageHost(
        builder: (locale) => MaterialApp(
          locale: locale,
          home: DirectConnections(
            store,
            client: client,
            builder: (_, direct) => ConnectionsPage(
              onAdd: direct.pair,
              onRefresh: direct.refresh,
              sections: direct.sections,
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Available · old@example.com · Pro Lite'), findsOneWidget);
    expect(
      find.textContaining('switched to new@example.com · Free'),
      findsOneWidget,
    );
    await tester.tap(find.text('Add connection'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Scan QR code'));
    await tester.pumpAndSettle();
    expect(store.devices.single.origin, newOrigin);
    expect(store.devices.single.token, saved.token);
    expect(store.pending[pendingKey], same(action));
    expect(client.probes.any((device) => device.origin == newOrigin), isTrue);
    expect(client.approvals, 0);
    expect(find.byTooltip('Device settings'), findsOneWidget);
  });

  test(
    'new authorization preserves unsent text without copying actions',
    () async {
      final platform = TestPlatform();
      final store = LocalState(platform)..devices.add(saved);
      final draft = store.key(saved, 'project', 'draft');
      final pending = store.key(saved, 'project', 'pending');
      store.drafts
        ..[draft] = 'Unsent text'
        ..[pending] = 'Awaiting receipt';
      store.pending[pending] = PendingText.begin(
        'project',
        'pending',
        'Awaiting receipt',
      );
      final client = TestClient(status: 'UNAUTHORIZED');
      await store.connect(
        client,
        LANInvitation.parse(invitationFor(certificate)),
        (_) {},
      );
      final restored = LocalState(platform);
      await restored.restore();
      expect(client.approvals, 1);
      expect(restored.devices.single.token, renewed.token);
      expect(
        restored.drafts[store.key(renewed, 'project', 'draft')],
        'Unsent text',
      );
      expect(restored.drafts[store.key(renewed, 'project', 'pending')], isNull);
      expect(restored.pending.keys, [pending]);
    },
  );

  test('a different pairing root remains a separate host', () async {
    final otherCertificate = List.filled(180, 'b').join();
    final other = LanDevice(
      newOrigin,
      otherCertificate,
      'other',
      'other-proxy',
      'Mac',
    );
    final store = LocalState(TestPlatform())..devices.add(saved);
    final client = TestClient(fresh: other);
    await store.connect(
      client,
      LANInvitation.parse(invitationFor(otherCertificate)),
      (_) {},
    );
    expect(client.probes, isEmpty);
    expect(store.devices, [saved, other]);
  });

  test(
    'failed storage or network leaves the prior connection intact',
    () async {
      final platform = TestPlatform()
        ..data = jsonEncode({
          'devices': [saved.toJson()],
          'drafts': {},
          'pending': {},
        });
      final store = LocalState(platform);
      await store.restore();
      final invite = LANInvitation.parse(invitationFor(certificate));
      final offline = TestClient(status: 'NETWORK_ERROR');
      await expectLater(
        store.connect(offline, invite, (_) {}),
        throwsA(isA<SessionFailure>()),
      );
      expect(offline.approvals, 0);
      final original = platform.data;
      platform.fail = true;
      await expectLater(
        store.connect(TestClient(), invite, (_) {}),
        throwsA(isA<SessionFailure>()),
      );
      expect(store.devices.single.origin, oldOrigin);
      expect(platform.data, original);
    },
  );
}
