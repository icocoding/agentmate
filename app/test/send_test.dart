import 'dart:async';

import 'package:agentmate_device/agentmate_device.dart';
import 'package:agma_community/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:agentmate_sessions/agentmate_sessions.dart';

class TestDevice implements DevicePlatform {
  @override
  Future<void> openMessageLink(Uri url) async {}

  @override
  Future<DraftAttachment?> pickAttachment({required bool photo}) async => null;

  @override
  Future<String?> readState() async => null;

  @override
  Future<String?> scanPairingQR() async => null;

  @override
  Future<void> writeState(String data) async {}
}

class SendTransport extends LanTransport {
  SendTransport()
    : super(
        const LanClient(),
        LanDevice(Uri.https('127.0.0.1'), 'cert', 'token', 'proxy', 'Mac'),
        2,
      );

  Completer<void>? holdCreate;
  String sendState = 'queued';
  String? activeTurn;
  final history = <Json>[
    {'id': 'user-1', 'role': 'user', 'text': 'First message'},
    {'id': 'assistant-1', 'role': 'assistant', 'text': 'pong'},
  ];
  final calls = <String>[];

  @override
  Future<Json> invoke(
    String method,
    Json parameters, {
    String? requestID,
  }) async {
    calls.add(method);
    if (method == 'threads.create') {
      if (holdCreate != null) await holdCreate!.future;
      history
        ..clear()
        ..add({'id': 'user-new', 'role': 'user', 'text': parameters['text']})
        ..add({'id': 'assistant-new', 'role': 'assistant', 'text': 'pong'});
      return {
        'request_id': requestID,
        'state': 'submitted',
        'thread_id': 'native-new',
      };
    }
    if (method == 'messages.send') {
      history
        ..add({'id': 'user-2', 'role': 'user', 'text': parameters['text']})
        ..add({'id': 'assistant-2', 'role': 'assistant', 'text': 'ping'});
      return {
        'request_id': requestID,
        'state': sendState,
        'thread_id': parameters['thread_id'],
      };
    }
    if (method == 'threads.read_progress' || method == 'threads.read') {
      return {
        'thread': {
          'id': parameters['thread_id'],
          'title': 'Send conversation',
          'can_send': true,
          'status': activeTurn == null ? 'idle' : 'running',
          'reasoning_effort': 'high',
        },
        'items': history,
      };
    }
    if (method == 'messages.queue') {
      return {
        'items': <Json>[],
        'supports_queue': true,
        'active_turn': activeTurn,
        'can_stop': activeTurn != null,
      };
    }
    if (method == 'reasoning.list') {
      return {
        'current': 'high',
        'options': [
          {'id': 'high', 'name': 'High'},
        ],
      };
    }
    throw SessionFailure('METHOD_NOT_SUPPORTED');
  }
}

Future<void> pumpConversation(
  WidgetTester tester,
  SendTransport transport, {
  SessionThread? thread,
}) async {
  await tester.pumpWidget(
    MaterialApp(
      home: Conversation(
        LocalState(TestDevice()),
        transport,
        const SessionProject('workspace', 'workspace', true),
        thread,
      ),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  setUp(() {
    SharedPreferences.setMockInitialValues({});
  });

  testWidgets(
    'new conversation stays on submitting until the first send finishes',
    (tester) async {
      final transport = SendTransport()..holdCreate = Completer<void>();
      await pumpConversation(tester, transport);

      expect(
        tester
            .widget<FilledButton>(find.widgetWithText(FilledButton, '创建并发送'))
            .onPressed,
        isNull,
      );

      await tester.enterText(find.byType(TextField), 'Reply with pong');
      await tester.pump();
      await tester.tap(find.text('创建并发送'));
      await tester.pump();

      expect(find.text('正在提交…'), findsOneWidget);
      expect(find.text('查询原请求状态'), findsNothing);
      expect(find.text('详情'), findsNothing);

      transport.holdCreate!.complete();
      await tester.pumpAndSettle();

      expect(find.text('pong'), findsOneWidget);
      expect(find.text('已提交给 Codex'), findsNothing);
      expect(transport.calls, contains('threads.create'));

      await tester.pumpWidget(const SizedBox.shrink());
    },
  );

  testWidgets('idle follow-up hides send modes and clears the queue notice', (
    tester,
  ) async {
    final transport = SendTransport();
    await pumpConversation(
      tester,
      transport,
      thread: const SessionThread('native-thread', 'Send conversation', true),
    );

    await tester.enterText(find.byType(TextField), 'Reply with ping');
    await tester.pump();
    expect(find.text('引导当前执行'), findsNothing);
    expect(find.text('排队到下一轮'), findsNothing);

    await tester.tap(find.byTooltip('发送追加消息'));
    await tester.pumpAndSettle();

    expect(find.text('ping'), findsOneWidget);
    expect(find.text('已进入 Codex 队列'), findsNothing);
    expect(transport.calls, contains('messages.send'));

    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('an active turn shows steer and queue choices', (tester) async {
    final transport = SendTransport()..activeTurn = 'turn-1';
    await pumpConversation(
      tester,
      transport,
      thread: const SessionThread('native-thread', 'Send conversation', true),
    );

    expect(find.byTooltip('停止执行'), findsOneWidget);
    expect(find.text('档位'), findsNothing);
    expect(find.text('高'), findsOneWidget);

    await tester.enterText(find.byType(TextField), 'Also check this');
    await tester.pump();
    expect(find.byTooltip('停止执行'), findsNothing);
    expect(find.byTooltip('发送追加消息'), findsOneWidget);
    expect(find.text('引导当前执行'), findsOneWidget);
    expect(find.text('排队到下一轮'), findsOneWidget);
    expect(
      tester.getTopLeft(find.text('排队到下一轮')).dy,
      greaterThan(tester.getBottomLeft(find.byType(TextField)).dy),
    );

    await tester.pumpWidget(const SizedBox.shrink());
  });
}
