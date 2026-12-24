import 'dart:async';

import 'package:agentmate_device/agentmate_device.dart';
import 'package:agma_community/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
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
  final sent = <Json>[];
  final queued = <Json>[];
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
      sent.add(parameters);
      if (activeTurn != null) {
        queued.add({
          'request_id': requestID,
          'text': parameters['text'],
          'can_edit': true,
        });
        return {
          'request_id': requestID,
          'state': 'queued',
          'thread_id': parameters['thread_id'],
        };
      }
      history
        ..add({'id': 'user-2', 'role': 'user', 'text': parameters['text']})
        ..add({'id': 'assistant-2', 'role': 'assistant', 'text': 'ping'});
      return {
        'request_id': requestID,
        'state': sendState,
        'thread_id': parameters['thread_id'],
      };
    }
    if (method == 'messages.steer') {
      queued.removeWhere((item) => item['text'] == parameters['text']);
      history.add({
        'id': 'steer-1',
        'role': 'user',
        'text': parameters['text'],
      });
      return {
        'request_id': requestID,
        'state': 'steered',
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
          'model': 'gpt-6-luna',
          'reasoning_effort': 'high',
        },
        'items': history,
      };
    }
    if (method == 'messages.queue') {
      if (parameters['decision'] == 'withdraw') {
        queued.removeWhere(
          (item) => item['request_id'] == parameters['request_id'],
        );
        return {
          'request_id': parameters['request_id'],
          'state': 'withdrawn',
          'thread_id': parameters['thread_id'],
        };
      }
      if (parameters['decision'] == 'edit') {
        for (final item in queued) {
          if (item['request_id'] == parameters['request_id']) {
            item['text'] = parameters['text'];
          }
        }
        return {
          'request_id': parameters['request_id'],
          'state': 'edited',
          'thread_id': parameters['thread_id'],
        };
      }
      return {
        'items': queued,
        'supports_queue': true,
        'active_turn': activeTurn,
        'can_stop': activeTurn != null,
      };
    }
    if (method == 'turns.stop') {
      activeTurn = null;
      return {'turn_id': parameters['turn_id'], 'status': 'stopRequested'};
    }
    if (method == 'reasoning.list') {
      return {
        'current': 'high',
        'options': [
          {'id': 'high', 'name': 'High'},
        ],
      };
    }
    if (method == 'permissions.list') {
      return {
        'current': 'workspace-write',
        'options': [
          {'id': 'read-only', 'name': 'read-only'},
          {'id': 'workspace-write', 'name': 'workspace-write'},
          {'id': 'danger-full-access', 'name': 'danger-full-access'},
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
  SessionProject project = const SessionProject('workspace', 'workspace', true),
}) async {
  await tester.pumpWidget(
    MaterialApp(
      home: Conversation(LocalState(TestDevice()), transport, project, thread),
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

  testWidgets('a waiting message shows steer, edit, and withdraw', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(402, 874);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final transport = SendTransport()..activeTurn = 'turn-1';
    await pumpConversation(
      tester,
      transport,
      thread: const SessionThread('native-thread', 'Send conversation', true),
    );

    expect(find.byTooltip('停止执行'), findsOneWidget);
    expect(find.text('档位'), findsNothing);
    expect(find.text('高'), findsOneWidget);
    expect(find.text('gpt-6-luna'), findsWidgets);
    final modelButton = tester.getRect(find.byTooltip('选择会话模型'));
    final reasoning = tester.getRect(find.byTooltip('选择推理强度'));
    final stop = tester.getRect(find.byTooltip('停止执行'));
    final modelName = tester.renderObject<RenderParagraph>(
      find.descendant(
        of: find.byTooltip('选择会话模型'),
        matching: find.text('gpt-6-luna'),
      ),
    );
    expect(modelButton.height, greaterThanOrEqualTo(44));
    expect(reasoning.width, greaterThanOrEqualTo(44));
    expect(reasoning.height, greaterThanOrEqualTo(44));
    expect(modelButton.right, closeTo(reasoning.left, 1));
    expect(stop.left - reasoning.right, lessThan(8));
    expect(modelName.size.width, greaterThan(72));

    await tester.enterText(find.byType(TextField), 'Also check this');
    await tester.pump();
    expect(find.byTooltip('停止执行'), findsNothing);
    expect(find.byTooltip('发送追加消息'), findsOneWidget);
    expect(find.text('引导当前执行'), findsNothing);
    expect(find.text('排队到下一轮'), findsNothing);

    await tester.tap(find.byTooltip('发送追加消息'));
    await tester.pumpAndSettle();
    expect(find.text('Also check this'), findsOneWidget);
    expect(find.text('已进入 Codex 队列'), findsOneWidget);
    expect(find.text('引导'), findsNothing);
    expect(find.text('编辑'), findsNothing);
    expect(find.text('撤回'), findsNothing);

    await tester.longPress(find.text('Also check this'));
    await tester.pumpAndSettle();
    expect(find.text('引导'), findsOneWidget);
    expect(find.text('编辑'), findsOneWidget);
    expect(find.text('撤回'), findsOneWidget);

    await tester.tap(find.text('编辑'));
    await tester.pumpAndSettle();
    expect(find.text('保存编辑'), findsOneWidget);
    await tester.enterText(find.byType(TextField), 'Also check the logs');
    await tester.pump();
    await tester.tap(find.text('保存编辑'));
    await tester.pumpAndSettle();
    expect(find.text('Also check the logs'), findsOneWidget);
    expect(find.text('Also check this'), findsNothing);
    expect(find.text('已进入 Codex 队列'), findsOneWidget);

    await tester.longPress(find.text('Also check the logs'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('撤回'));
    await tester.pumpAndSettle();
    expect(find.text('Also check the logs'), findsNothing);
    expect(find.text('已进入 Codex 队列'), findsNothing);

    await tester.enterText(find.byType(TextField), 'Also check this');
    await tester.pump();
    await tester.tap(find.byTooltip('发送追加消息'));
    await tester.pumpAndSettle();
    await tester.longPress(find.text('Also check this'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('引导'));
    await tester.pumpAndSettle();
    expect(find.text('已引导当前执行'), findsNothing);
    expect(find.text('已进入 Codex 队列'), findsNothing);
    expect(find.text('Also check this'), findsOneWidget);
    expect(transport.calls, contains('messages.steer'));

    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('stopping a running turn clears the stop request', (
    tester,
  ) async {
    final transport = SendTransport()..activeTurn = 'turn-1';
    await pumpConversation(
      tester,
      transport,
      thread: const SessionThread('native-thread', 'Send conversation', true),
    );

    expect(find.byTooltip('停止执行'), findsOneWidget);
    await tester.tap(find.byTooltip('停止执行'));
    await tester.pumpAndSettle();
    expect(transport.calls, contains('turns.stop'));
    expect(find.text('已请求停止执行'), findsNothing);
    expect(find.text('已停止执行。'), findsOneWidget);
    expect(find.byTooltip('停止执行'), findsNothing);

    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('DSH composer keeps reasoning effort beside the model name', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(402, 874);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await pumpConversation(
      tester,
      SendTransport(),
      project: const SessionProject(
        'harness-workspace',
        'DSH workspace',
        true,
        host: 'dsh',
      ),
      thread: const SessionThread('native-thread', 'Send conversation', true),
    );

    final model = tester.getRect(find.byTooltip('选择会话模型'));
    final reasoning = tester.getRect(find.byTooltip('选择推理强度'));
    expect(model.right, closeTo(reasoning.left, 1));
    expect(find.text('gpt-6-luna'), findsWidgets);
    expect(find.text('高'), findsOneWidget);

    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('DSH Desktop permission is selectable for the next message', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(402, 874);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final transport = SendTransport()..activeTurn = 'turn-1';
    await pumpConversation(
      tester,
      transport,
      project: const SessionProject(
        'harness-workspace',
        'DSH workspace',
        true,
        host: 'dsh',
      ),
      thread: const SessionThread('native-thread', 'Send conversation', true),
    );

    await tester.tap(find.byTooltip('设置 DSH 会话权限'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('只读'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'Use the new permission');
    await tester.pump();
    await tester.tap(find.byTooltip('发送追加消息'));
    await tester.pumpAndSettle();

    expect(transport.sent.last['permission_mode'], 'read-only');
    expect(transport.sent.last['model'], isNull);
    expect(transport.sent.last['reasoning_effort'], isNull);

    await tester.pumpWidget(const SizedBox.shrink());
  });
}
