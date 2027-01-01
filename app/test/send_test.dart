import 'dart:async';

import 'package:agentmate_device/agentmate_device.dart';
import 'package:agma_community/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:agentmate_sessions/agentmate_sessions.dart';
import 'package:agentmate_sessions/ui/workspace.dart';
import 'package:agentmate_sessions/ui/chat_style.dart' show ComposerFrame;
import 'package:agentmate_sessions/ui/permission_picker.dart'
    show PermissionShield;

class TestDevice implements DevicePlatform {
  final picked = <bool>[];
  @override
  Future<void> openMessageLink(Uri url) async {}

  @override
  Future<DraftAttachment?> pickAttachment({required bool photo}) async {
    picked.add(photo);
    return null;
  }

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
  bool supportsQueue = true;
  bool delayHistory = false;
  bool failHistory = false;
  String? sessionAccess;
  List<String>? imageModels;
  final steered = <Json>[];
  final queueActions = <Json>[];
  final sent = <Json>[];
  final queued = <Json>[];
  final history = <Json>[
    {'id': 'user-1', 'role': 'user', 'text': 'First message'},
    {'id': 'assistant-1', 'role': 'assistant', 'text': 'pong'},
  ];
  final calls = <String>[];
  Json? leaveScope;
  bool leaveBusy = false;

  @override
  Future<Json> invoke(
    String method,
    Json parameters, {
    String? requestID,
  }) async {
    calls.add(method);
    if (method == 'threads.leave') {
      leaveScope = parameters;
      if (leaveBusy) throw const SessionFailure('THREAD_BUSY');
      return {'status': 'left'};
    }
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
      steered.add(parameters);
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
      if (failHistory) throw const SessionFailure('NETWORK_ERROR');
      return {
        if (activeTurn != null)
          'context_window': {'used': 93000, 'size': 260000},
        'thread': {
          'id': parameters['thread_id'],
          'title': parameters['thread_id'] == 'other-thread'
              ? 'Other conversation'
              : 'Send conversation',
          'can_send': true,
          'run_status': activeTurn == null ? 'idle' : 'running',
          'permission_mode': ?sessionAccess,
          'model': 'gpt-6-luna',
          'reasoning_effort': 'high',
        },
        if (activeTurn != null)
          'execution': {
            'turn_id': activeTurn,
            'status': 'inProgress',
            'can_queue': supportsQueue,
            'can_steer': true,
          },
        'items': delayHistory ? <Json>[] : history,
      };
    }
    if (method == 'messages.queue') {
      if (parameters['decision'] != null) queueActions.add(parameters);
      if (parameters['decision'] == 'steer') {
        final row = queued.singleWhere(
          (item) => item['request_id'] == parameters['request_id'],
        );
        queued.remove(row);
        history.add({
          'id': 'native-steer',
          'role': 'user',
          'text': row['text'],
        });
        return {
          'request_id': row['request_id'],
          'thread_id': parameters['thread_id'],
          'state': 'steered',
        };
      }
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
        'supports_queue': supportsQueue,
        'active_turn': activeTurn,
        'can_stop': activeTurn != null,
      };
    }
    if (method == 'turns.stop') {
      activeTurn = null;
      return {'turn_id': parameters['turn_id'], 'status': 'stopRequested'};
    }
    if (method == 'models.list' && imageModels != null) {
      return {'current': 'gpt-6-luna', 'image_models': imageModels};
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
    'direct shield follows confirmed history on open, send and reconnect',
    (tester) async {
      final transport = SendTransport()..sessionAccess = 'full';
      const thread = SessionThread('native-thread', 'Test', true);
      bool warning() => tester
          .widget<PermissionShield>(find.byType(PermissionShield))
          .fullAccess;
      Future<void> refresh() async {
        await tester.pump(const Duration(seconds: 4));
        await tester.pumpAndSettle();
      }

      await pumpConversation(tester, transport, thread: thread);
      expect(warning(), isTrue);
      await tester.enterText(find.byType(TextField), 'Hello');
      await tester.pump();
      await tester.tap(find.byTooltip('发送追加消息'));
      await tester.pumpAndSettle();
      expect(transport.sent.single.containsKey('permission_mode'), isFalse);
      expect(warning(), isTrue);
      transport.sessionAccess = 'workspace-write';
      await refresh();
      expect(warning(), isFalse);
      transport.sessionAccess = 'read-only';
      await refresh();
      expect(
        find.descendant(
          of: find.byTooltip('设置会话权限'),
          matching: find.byIcon(Icons.lock_outline),
        ),
        findsOneWidget,
      );
      transport.sessionAccess = 'full';
      await refresh();
      expect(warning(), isTrue);
      transport.failHistory = true;
      await refresh();
      expect(warning(), isFalse);
      transport.failHistory = false;
      await refresh();
      expect(warning(), isTrue);
      await tester.pumpWidget(const SizedBox.shrink());
      transport.sessionAccess = null;
      await pumpConversation(
        tester,
        transport,
        thread: const SessionThread('other-thread', 'Other', true),
      );
      expect(warning(), isFalse);
      await tester.pumpWidget(const SizedBox.shrink());
    },
  );

  for (final creating in [false, true]) {
    testWidgets(
      'tap outside dismisses keyboard without sending (creating=$creating)',
      (tester) async {
        final transport = SendTransport();
        await pumpConversation(
          tester,
          transport,
          thread: creating
              ? null
              : const SessionThread('native-thread', 'Test chat', true),
        );
        final field = find.byType(TextField);
        await tester.enterText(field, 'Keep this draft');
        await tester.pumpAndSettle();
        expect(tester.testTextInput.isVisible, isTrue);
        await tester.tapAt(const Offset(6, 180));
        await tester.pumpAndSettle();
        expect(tester.testTextInput.isVisible, isFalse);
        expect(
          tester.widget<TextField>(field).controller!.text,
          'Keep this draft',
        );
        expect(transport.sent, isEmpty);
        expect(transport.calls, isNot(contains('threads.create')));
        await tester.pumpWidget(const SizedBox.shrink());
      },
    );
  }

  testWidgets(
    'history drag and keyboard button preserve the draft',
    (tester) async {
      final transport = SendTransport();
      await pumpConversation(
        tester,
        transport,
        thread: const SessionThread('native-thread', 'Test chat', true),
      );
      final field = find.byType(TextField);
      await tester.enterText(field, 'One\nTwo');
      await tester.pumpAndSettle();
      await tester.drag(
        find.byKey(const ValueKey('chat-history')),
        const Offset(0, 80),
      );
      await tester.pumpAndSettle();
      expect(tester.testTextInput.isVisible, isFalse);
      await tester.tap(field);
      await tester.pumpAndSettle();
      expect(tester.testTextInput.isVisible, isTrue);
      await tester.drag(
        find.text('pong', findRichText: true).first,
        const Offset(0, 80),
      );
      await tester.pumpAndSettle();
      expect(tester.testTextInput.isVisible, isFalse);
      await tester.tap(field);
      tester.view.viewInsets = const FakeViewPadding(bottom: 210);
      addTearDown(tester.view.resetViewInsets);
      await tester.pumpAndSettle();
      expect(tester.testTextInput.isVisible, isTrue);
      await tester.tap(find.byTooltip('收起键盘'));
      await tester.pumpAndSettle();
      expect(tester.testTextInput.isVisible, isFalse);
      tester.view.resetViewInsets();
      await tester.pumpAndSettle();
      expect(find.byTooltip('收起键盘'), findsNothing);
      expect(tester.widget<TextField>(field).controller!.text, 'One\nTwo');
      expect(transport.sent, isEmpty);
      await tester.pumpWidget(const SizedBox.shrink());
    },
    variant: const TargetPlatformVariant({
      TargetPlatform.iOS,
      TargetPlatform.android,
    }),
  );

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

      final frame = find.byType(ComposerFrame);
      expect(
        find.descendant(of: frame, matching: find.byTooltip('选择模型和推理强度')),
        findsOneWidget,
      );
      expect(
        tester.getRect(find.byTooltip('选择模型和推理强度')).top,
        greaterThanOrEqualTo(tester.getRect(find.byType(TextField)).bottom),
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

  testWidgets(
    'accepted first message stays visible until the native history catches up',
    (tester) async {
      final transport = SendTransport()..delayHistory = true;
      await pumpConversation(tester, transport);
      await tester.enterText(find.byType(TextField), 'Delayed echo');
      await tester.pump();
      await tester.tap(find.text('创建并发送'));
      await tester.pumpAndSettle();
      expect(find.text('Delayed echo'), findsOneWidget);
      expect(find.text('已提交，正在同步'), findsNothing);
      expect(find.text('此会话暂无可显示的文字。'), findsNothing);
      transport.delayHistory = false;
      await tester.pump(const Duration(milliseconds: 900));
      await tester.pumpAndSettle();
      expect(find.text('Delayed echo'), findsOneWidget);
      expect(find.text('pong'), findsOneWidget);
      expect(find.text('已提交，正在同步'), findsNothing);
      expect(transport.calls.where((m) => m == 'threads.create'), hasLength(1));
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

  testWidgets('workspace restores a live conversation and its draft', (
    tester,
  ) async {
    final transport = SendTransport();
    final store = LocalState(TestDevice())..devices.add(transport.device);
    const project = SessionProject('workspace', 'Workspace', true);
    Widget chat(String id) =>
        Conversation(store, transport, project, SessionThread(id, id, true));
    await tester.pumpWidget(
      MaterialApp(
        builder: (_, child) => AgmaWorkspace(child: child!),
        home: chat('native-thread'),
      ),
    );
    await tester.pumpAndSettle();
    final first = tester.widget<TextField>(find.byType(TextField)).controller;
    await tester.enterText(find.byType(TextField), 'First draft');
    await tester.pumpAndSettle();
    final navigator = tester.state<NavigatorState>(find.byType(Navigator));
    unawaited(
      navigator.push<void>(
        MaterialPageRoute(builder: (_) => chat('other-thread')),
      ),
    );
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'Second draft');
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('近期会话'));
    await tester.pumpAndSettle();
    expect(find.text('草稿'), findsNWidgets(2));
    await tester.enterText(
      find.descendant(
        of: find.byType(BottomSheet),
        matching: find.byType(EditableText),
      ),
      'Send',
    );
    await tester.pumpAndSettle();
    expect(
      find.descendant(
        of: find.byType(BottomSheet),
        matching: find.text('Other conversation'),
      ),
      findsNothing,
    );
    await tester.tap(find.text('Send conversation'));
    await tester.pumpAndSettle();
    expect(
      tester.widget<TextField>(find.byType(TextField)).controller,
      same(first),
    );
    expect(first!.text, 'First draft');
    await tester.tap(find.byTooltip('近期会话'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Other conversation'));
    await tester.pumpAndSettle();
    expect(
      tester.widget<TextField>(find.byType(TextField)).controller!.text,
      'Second draft',
    );
    expect(transport.sent, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
    store.dispose();
  });

  testWidgets('editing a past message fills an empty draft without sending', (
    tester,
  ) async {
    final transport = SendTransport();
    await pumpConversation(
      tester,
      transport,
      thread: const SessionThread('native-thread', 'Send conversation', true),
    );
    await tester.longPress(find.text('First message'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('编辑为新消息'));
    await tester.pumpAndSettle();
    final input = tester.widget<TextField>(find.byType(TextField)).controller!;
    expect(input.text, 'First message');
    expect(transport.sent, isEmpty);
    await tester.enterText(find.byType(TextField), 'Keep this draft');
    await tester.pumpAndSettle();
    await tester.longPress(find.text('First message'));
    await tester.pumpAndSettle();
    expect(find.text('编辑为新消息'), findsNothing);
    expect(input.text, 'Keep this draft');
    await tester.tapAt(const Offset(10, 10));
    await tester.pumpAndSettle();
    expect(find.text('复制整条消息'), findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('closing a direct history error keeps the focused draft', (
    tester,
  ) async {
    final transport = SendTransport()..failHistory = true;
    await pumpConversation(
      tester,
      transport,
      thread: const SessionThread('native-thread', 'Send conversation', true),
    );
    await tester.enterText(find.byType(TextField), '保留草稿');
    await tester.pump();
    expect(find.text('重试'), findsOneWidget);
    await tester.tap(find.byTooltip('关闭'));
    await tester.pumpAndSettle();
    expect(find.text('重试'), findsNothing);
    expect(find.text('保留草稿'), findsOneWidget);
    expect(tester.testTextInput.isVisible, isTrue);
    expect(transport.sent, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
    'leaving a Codex chat preserves the draft and requires confirmation',
    (tester) async {
      final transport = SendTransport()..leaveBusy = true;
      final store = LocalState(TestDevice());
      const project = SessionProject('workspace', 'workspace', true);
      const thread = SessionThread('native-thread', 'Send conversation', true);
      await tester.pumpWidget(
        MaterialApp(
          home: Builder(
            builder: (context) => TextButton(
              onPressed: () => Navigator.push<void>(
                context,
                MaterialPageRoute(
                  builder: (_) =>
                      Conversation(store, transport, project, thread),
                ),
              ),
              child: const Text('Open'),
            ),
          ),
        ),
      );
      await tester.tap(find.text('Open'));
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextField), 'Draft');
      await tester.tap(find.byTooltip('会话操作'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('离开会话'));
      await tester.pumpAndSettle();
      expect(transport.leaveScope, isNull);
      await tester.tap(find.text('离开'));
      await tester.pumpAndSettle();
      expect(transport.leaveScope, {
        'project_id': 'workspace',
        'thread_id': thread.id,
      });
      expect(find.textContaining('排队消息结束'), findsOneWidget);
      expect(find.byType(Conversation), findsOneWidget);
      transport.leaveBusy = false;
      await tester.tap(find.text('离开'));
      await tester.pumpAndSettle();
      expect(find.byType(Conversation), findsNothing);
      expect(store.draftFor(transport.device, project, thread.id), 'Draft');
      expect(transport.sent, isEmpty);
      await tester.pumpWidget(const SizedBox.shrink());
    },
  );

  testWidgets('direct menu can steer a turn without queue support', (
    tester,
  ) async {
    final transport = SendTransport()
      ..activeTurn = 'turn-menu'
      ..supportsQueue = false;
    await pumpConversation(
      tester,
      transport,
      thread: const SessionThread('native-thread', 'Send conversation', true),
    );
    expect(find.text('运行中'), findsOneWidget);
    expect(find.text('执行中'), findsNothing);
    await tester.enterText(find.byType(TextField), 'Guide now');
    await tester.pump();
    await tester.tap(find.byTooltip('会话操作'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('引导当前执行'));
    await tester.pumpAndSettle();
    expect(transport.steered, isEmpty);
    await tester.tap(find.byTooltip('发送追加消息'));
    await tester.pumpAndSettle();
    expect(transport.steered.single['turn_id'], 'turn-menu');
    expect(transport.sent, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  for (final sameTurn in [true, false]) {
    testWidgets(
      'restored steering draft stays bound to its original turn (same turn: $sameTurn)',
      (tester) async {
        final transport = SendTransport()
          ..activeTurn = sameTurn ? 'original' : 'other';
        final store = LocalState(TestDevice());
        const project = SessionProject('workspace', 'workspace', true);
        const thread = SessionThread(
          'native-thread',
          'Send conversation',
          true,
        );
        final key = store.key(transport.device, project.id, thread.id);
        store.draftTurns[key] = 'original';
        store.drafts[key] = 'Follow the original';
        await tester.pumpWidget(
          MaterialApp(home: Conversation(store, transport, project, thread)),
        );
        await tester.pumpAndSettle();
        if (sameTurn) {
          expect(find.text('引导当前执行'), findsOneWidget);
          await tester.tap(find.byTooltip('发送追加消息'));
          await tester.pumpAndSettle();
          expect(transport.steered.single['turn_id'], 'original');
          expect(transport.steered.single['text'], 'Follow the original');
          expect(store.draftTurns[key], isNull);
        } else {
          expect(find.text('原轮次已无法引导'), findsOneWidget);
          expect(store.draftTurns[key], 'original');
          await tester.tap(find.text('更改发送方式'));
          await tester.pumpAndSettle();
          expect(store.draftTurns[key], isNull);
          expect(store.drafts[key], 'Follow the original');
          expect(transport.steered, isEmpty);
        }
        expect(transport.sent, isEmpty);
        await tester.pumpWidget(const SizedBox.shrink());
      },
    );
  }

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
    expect(find.text('6 Luna'), findsWidgets);
    expect(find.byTooltip('语音输入'), findsNothing);
    expect(
      find.descendant(
        of: find.byTooltip('设置会话权限'),
        matching: find.byWidgetPredicate(
          (w) => w is PermissionShield && !w.fullAccess,
        ),
      ),
      findsOneWidget,
    );
    expect(find.text('跟进'), findsOneWidget);
    final ring = find.byKey(const ValueKey('context-window'));
    final modelButton = tester.getRect(find.byTooltip('选择模型和推理强度'));
    expect(tester.getCenter(ring).dx, lessThan(modelButton.left));
    await tester.tap(ring);
    await tester.pumpAndSettle();
    expect(
      find.textContaining('剩余 64%（已用 9.3万 / 26万）', findRichText: true),
      findsOneWidget,
    );
    await tester.pump(const Duration(seconds: 5));
    await tester.pumpAndSettle();
    final reasoning = tester.getRect(find.text('高'));
    final stop = tester.getRect(find.byTooltip('停止执行'));
    final modelName = tester.renderObject<RenderParagraph>(
      find.descendant(
        of: find.byTooltip('选择模型和推理强度'),
        matching: find.text('6 Luna'),
      ),
    );
    expect(modelButton.height, greaterThanOrEqualTo(44));
    expect(modelButton.contains(reasoning.center), isTrue);
    expect(
      reasoning.left - tester.getRect(find.text('6 Luna')).right,
      closeTo(4, 0.1),
    );
    final permission = tester.getRect(find.byTooltip('设置会话权限'));
    expect(reasoning.right, lessThanOrEqualTo(permission.left));
    expect(permission.right, lessThanOrEqualTo(stop.left));
    expect(stop.center.dy, closeTo(modelButton.center.dy, 1));
    expect(
      modelButton.top,
      greaterThanOrEqualTo(tester.getRect(find.byType(TextField)).bottom),
    );
    expect(modelName.didExceedMaxLines, isFalse);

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
    expect(tester.testTextInput.isVisible, isTrue);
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
    expect(transport.calls, isNot(contains('messages.steer')));
    expect(transport.queueActions.map((e) => e['decision']), [
      'edit',
      'withdraw',
      'steer',
    ]);
    expect(transport.queueActions.last['turn_id'], 'turn-1');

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

  testWidgets(
    'narrow composer keeps settings and send inside the input frame',
    (tester) async {
      tester.view.physicalSize = const Size(320, 720);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      await pumpConversation(
        tester,
        SendTransport(),
        thread: const SessionThread('native-thread', 'Send conversation', true),
      );
      await tester.enterText(
        find.byType(TextField),
        'Draft line one\nDraft line two',
      );
      await tester.pumpAndSettle();
      final frame = tester.getRect(find.byType(ComposerFrame));
      final field = tester.getRect(find.byType(TextField));
      for (final label in ['添加附件', '选择模型和推理强度', '设置会话权限', '发送追加消息']) {
        final rect = tester.getRect(find.byTooltip(label));
        expect(rect.top, greaterThanOrEqualTo(field.bottom));
        expect(frame.contains(rect.topLeft), isTrue);
        expect(frame.contains(rect.bottomRight), isTrue);
      }
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    },
  );

  testWidgets('DSH attachment tap follows the current model capability', (
    tester,
  ) async {
    final device = TestDevice();
    final transport = SendTransport()..imageModels = ['vision'];
    const project = SessionProject(
      'harness-workspace',
      'DSH',
      true,
      host: 'dsh',
    );
    const thread = SessionThread('native-thread', 'Send conversation', true);
    final store = LocalState(device);
    await tester.pumpWidget(
      MaterialApp(home: Conversation(store, transport, project, thread)),
    );
    await tester.pumpAndSettle();
    const hint = '当前模型不支持图片，请切换到支持图片的模型。';
    await tester.tap(find.byTooltip(hint));
    await tester.pumpAndSettle();
    expect(find.text(hint), findsOneWidget);
    expect(device.picked, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
    transport.imageModels = ['gpt-6-luna'];
    await tester.pumpWidget(
      MaterialApp(home: Conversation(store, transport, project, thread)),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('添加图片'));
    await tester.pumpAndSettle();
    expect(device.picked, [true]);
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

    final attachment = find.ancestor(
      of: find.byTooltip('当前 DSH 会话仅支持文字消息。'),
      matching: find.byType(IconButton),
    );
    final button = tester.widget<IconButton>(attachment);
    expect(button.color, Theme.of(tester.element(attachment)).disabledColor);
    await tester.tap(attachment);
    await tester.pumpAndSettle();
    expect(find.text('当前 DSH 会话仅支持文字消息。'), findsOneWidget);
    final model = tester.getRect(find.byTooltip('选择模型和推理强度'));
    expect(tester.getRect(attachment).right, lessThanOrEqualTo(model.left));
    final reasoning = tester.getRect(find.text('高'));
    expect(model.contains(reasoning.center), isTrue);
    expect(
      reasoning.left - tester.getRect(find.text('gpt-6-luna')).right,
      closeTo(4, 0.1),
    );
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
