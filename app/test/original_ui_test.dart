import 'dart:async';
import 'dart:convert';

import 'package:agentmate_device/agentmate_device.dart';
import 'package:agma_community/demo.dart';
import 'package:agma_community/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:agentmate_sessions/agma_ui.dart';
import 'package:agentmate_sessions/agentmate_sessions.dart';

class TestDevice implements DevicePlatform {
  TestDevice({this.savedState});
  final String? savedState;
  Uri? openedLink;

  @override
  Future<void> openMessageLink(Uri url) async => openedLink = url;

  @override
  Future<DraftAttachment?> pickAttachment({required bool photo}) async => null;

  @override
  Future<String?> readState() async => savedState;

  @override
  Future<String?> scanPairingQR() async => null;

  @override
  Future<void> writeState(String data) async {}
}

class ProjectPermissionTransport extends LanTransport {
  ProjectPermissionTransport(LanDevice device)
    : super(const LanClient(), device, 2);

  bool canCreate = false;
  String? writerOwner;
  Completer<void>? refreshGate;

  @override
  Future<Json> invoke(
    String method,
    Json parameters, {
    String? requestID,
  }) async {
    expect(method, 'threads.list');
    expect(
      parameters['project_id'],
      writerOwner == null ? 'dsh-project' : 'codex-project',
    );
    await refreshGate?.future;
    return {
      'threads': [
        {
          'id': 'native-thread',
          'title': 'Original conversation',
          'can_send': true,
          if (writerOwner != null) 'writer_owner': writerOwner,
          if (writerOwner != null) 'run_status': 'not_loaded',
        },
      ],
      'workspaces': [
        if (canCreate) {'id': 'dsh-project'},
      ],
    };
  }
}

class UsageHistoryTransport extends LanTransport {
  UsageHistoryTransport(LanDevice device) : super(const LanClient(), device, 2);

  @override
  Future<Json> invoke(
    String method,
    Json parameters, {
    String? requestID,
  }) async {
    if (method == 'reasoning.list') {
      return {'current': 'high', 'options': []};
    }
    expect(method, 'threads.read_progress');
    expect(parameters['thread_id'], 'native-thread');
    return {
      'thread': {'id': 'native-thread', 'title': 'Original conversation'},
      'items': [
        {'id': 'assistant', 'role': 'assistant', 'text': 'Native reply'},
      ],
      'harness_usage': {
        'tokens': {
          'uncached_input_tokens': 30,
          'output_tokens': 25,
          'cache_read_tokens': 30,
          'cache_write_tokens': 0,
        },
        'context': {'used': 200, 'size': 1000},
      },
    };
  }
}

class CLIFileTransport extends LanTransport {
  CLIFileTransport()
    : super(
        const LanClient(),
        LanDevice(Uri.https('127.0.0.1'), 'cert', 'token', 'proxy', 'Mac'),
        2,
      );

  @override
  Future<Json> invoke(
    String method,
    Json parameters, {
    String? requestID,
  }) async {
    if (method == 'messages.queue') {
      return {'items': [], 'supports_queue': false};
    }
    if (method == 'reasoning.list') {
      return {'current': 'high', 'options': []};
    }
    if (method == 'images.preview') {
      expect(parameters, {
        'project_id': 'cli-example',
        'thread_id': 'native-thread',
        'message_id': 'turn/photo',
        'image_index': 0,
      });
      return {
        'data': 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4z8AAAAMBAQDJ/pLvAAAAAElFTkSuQmCC',
      };
    }
    if (method == 'files.read') {
      expect(parameters['project_id'], 'cli-example');
      expect(parameters['thread_id'], 'native-thread');
      expect(parameters['message_id'], 'turn/item');
      expect(parameters['file_ref'], 'output/report.txt');
      final data = utf8.encode('Preview from the remote Codex host');
      return {
        'name': 'report.txt',
        'mime': 'text/plain',
        'size': data.length,
        'offset': 0,
        'data': base64Encode(data),
      };
    }
    expect(method, 'threads.read_progress');
    return {
      'thread': {
        'id': 'native-thread',
        'title': 'Original conversation',
        'can_send': true,
      },
      'items': [
        {
          'id': 'turn/item',
          'role': 'assistant',
          'text': '[Remote report](output/report.txt)',
        },
        {'id': 'turn/photo', 'role': 'user', 'text': '', 'image_count': 1},
      ],
    };
  }
}

class MessagePresentationTransport extends CLIFileTransport {
  static const wrapped = '# Referenced chats with Codex:\n/private/opaque.json';
  static const body = 'Review the attached report.';
  static const message = 'turn/wrapped';

  @override
  Future<Json> invoke(
    String method,
    Json parameters, {
    String? requestID,
  }) async {
    if (method == 'messages.read') {
      expect(parameters['message_id'], message);
      if (parameters['offset'] == 0) {
        return {
          'text': wrapped,
          'next_offset': wrapped.length,
          'next_cursor': 'continuation',
        };
      }
      expect(parameters['offset'], wrapped.length);
      expect(parameters['cursor'], 'continuation');
      return {'text': '\n\n## My request:\n\n$body'};
    }
    if (method != 'threads.read_progress') {
      return super.invoke(method, parameters, requestID: requestID);
    }
    return {
      'thread': {'id': 'native-thread', 'title': 'Original conversation'},
      'items': [
        {
          'id': 'turn/answer',
          'role': 'user',
          'text':
              '<send_user_message_question_reply>\n'
              '[{"questionItemId":"internal","answer":"The device is unlocked."}]\n'
              '</send_user_message_question_reply>',
        },
        {
          'id': message,
          'role': 'user',
          'text': wrapped,
          'truncated': true,
          'attachments': [
            {'name': 'report.txt', 'reference': '/project/report.txt'},
          ],
        },
      ],
    };
  }
}

class DesktopQueueTransport extends LanTransport {
  DesktopQueueTransport()
    : super(
        const LanClient(),
        LanDevice(
          Uri.https('127.0.0.1'),
          'certificate',
          'token',
          'proxy',
          'Mac',
        ),
        2,
      );

  final decisions = <Json>[];
  bool confirmed = false;

  @override
  Future<Json> invoke(
    String method,
    Json parameters, {
    String? requestID,
  }) async {
    if (method == 'threads.read_progress') {
      return {
        'thread': {
          'id': 'desktop-thread',
          'title': 'Desktop conversation',
          'can_send': true,
        },
        'items': [],
      };
    }
    if (method == 'reasoning.list') {
      return {'current': 'medium', 'options': []};
    }
    expect(method, 'messages.queue');
    if (parameters['decision'] == null) {
      return {
        'supports_queue': true,
        'items': [
          if (!confirmed)
            {
              'request_id': 'original-request',
              'text': 'Original queued message',
              'can_edit': false,
              'files': ['original.png'],
              'desktop_steer_turn': 'desktop-turn',
            },
        ],
      };
    }
    decisions.add(parameters);
    expect(parameters, {
      'project_id': 'desktop-project',
      'thread_id': 'desktop-thread',
      'request_id': 'original-request',
      'decision': 'steer',
      'turn_id': 'desktop-turn',
    });
    if (decisions.length == 1) {
      throw const SessionFailure('QUEUE_STEER_PENDING', fromHost: true);
    }
    confirmed = true;
    return {
      'request_id': 'original-request',
      'thread_id': 'desktop-thread',
      'state': 'steered',
    };
  }
}

void main() {
  test('browser completion shows the title only in assistant presentation', () {
    const raw = '::browser-complete{title="Read the verification code"}';
    const result = SessionMessage('1', 'assistant', raw);
    expect(result.traceText, 'Read the verification code');
    expect(result.text, raw);
    expect(const SessionMessage('2', 'user', raw).traceText, raw);
    expect(
      result.presentText('Before\n$raw\nAfter'),
      'Before\nRead the verification code\nAfter',
    );
    const sample = '```text\n$raw\n```';
    expect(result.presentText(sample), sample);
  });
  testWidgets('shared composer and new-chat field retain an oversized paste', (
    tester,
  ) async {
    final controller = TextEditingController();
    addTearDown(controller.dispose);
    final oversized = '${'中' * 8000}x';
    expect(isMessageTextValid('中' * 8000), isTrue);
    expect(isMessageTextValid('🙂' * 6000), isTrue);
    expect(isMessageTextValid(oversized), isFalse);
    for (final page in <Widget>[
      Scaffold(
        body: ConversationComposer(
          controller: controller,
          readOnly: false,
          onChanged: (_) {},
          onSubmitted: (_) {},
          settings: const SizedBox.shrink(),
        ),
      ),
      NewConversationPage(
        controller: controller,
        onChanged: (_) {},
        actions: const [],
      ),
    ]) {
      controller.clear();
      await tester.pumpWidget(MaterialApp(home: page));
      await tester.enterText(find.byType(TextField), oversized);
      expect(controller.text, oversized);
    }
    await tester.pumpWidget(const SizedBox.shrink());
  });

  setUp(() {
    SharedPreferences.setMockInitialValues({});
  });
  testWidgets(
    'Desktop steering retries the original queue item and keeps the draft',
    (tester) async {
      final transport = DesktopQueueTransport();
      final store = LocalState(TestDevice());
      final key = store.key(
        transport.device,
        'desktop-project',
        'desktop-thread',
      );
      store.drafts[key] = 'Unsent draft stays in the composer';
      await tester.pumpWidget(
        AgmaLanguageHost(
          builder: (locale) => MaterialApp(
            locale: locale,
            home: Conversation(
              store,
              transport,
              const SessionProject('desktop-project', 'Desktop project', true),
              const SessionThread(
                'desktop-thread',
                'Desktop conversation',
                true,
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('Steer'), findsNothing);
      await tester.longPress(find.text('Original queued message'));
      await tester.pumpAndSettle();
      final move = find.text('Steer');
      expect(move, findsOneWidget);
      await tester.ensureVisible(move);
      await tester.tap(move);
      await tester.pumpAndSettle();

      expect(transport.decisions, hasLength(1));
      expect(store.conversions[key]?.id, 'original-request');
      expect(store.conversions[key]?.turn, 'desktop-turn');
      expect(store.drafts[key], 'Unsent draft stays in the composer');

      await tester.tap(
        find.text('Review before steering with this queued message'),
      );
      await tester.pumpAndSettle();
      expect(transport.decisions, hasLength(2));
      expect(transport.decisions.last, transport.decisions.first);
      expect(store.conversions[key], isNull);
      expect(find.text('Sent to the current turn'), findsNothing);
      expect(find.text('Unsent draft stays in the composer'), findsOneWidget);
    },
  );

  testWidgets(
    'the DSH conversation renders native usage and opens its details',
    (tester) async {
      final transport = UsageHistoryTransport(
        LanDevice(
          Uri.https('127.0.0.1'),
          'certificate',
          'token',
          'proxy',
          'Mac',
        ),
      );
      await tester.pumpWidget(
        AgmaLanguageHost(
          builder: (locale) => MaterialApp(
            locale: locale,
            home: Conversation(
              LocalState(TestDevice()),
              transport,
              const SessionProject(
                'dsh-project',
                'DSH project',
                false,
                host: 'dsh',
              ),
              const SessionThread(
                'native-thread',
                'Original conversation',
                false,
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('Native reply'), findsOneWidget);
      await tester.tap(
        find.text('85 tokens used · 50% cache hit · Context 20%'),
      );
      await tester.pumpAndSettle();
      expect(find.text('Conversation usage'), findsOneWidget);
      expect(find.text('200 / 1,000 Token'), findsOneWidget);
    },
  );
  testWidgets(
    'Codex CLI explains upload limits and opens message files and native photos',
    (tester) async {
      String? copied;
      final messenger = tester.binding.defaultBinaryMessenger;
      messenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
        if (call.method == 'Clipboard.setData') {
          copied = (call.arguments as Map)['text'] as String;
        }
        return null;
      });
      addTearDown(
        () => messenger.setMockMethodCallHandler(SystemChannels.platform, null),
      );
      final transport = CLIFileTransport();
      final store = LocalState(TestDevice());
      const project = SessionProject('cli-example', 'CLI project', true);
      const thread = SessionThread(
        'native-thread',
        'Original conversation',
        true,
      );

      await tester.pumpWidget(
        MaterialApp(home: Conversation(store, transport, project, thread)),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.byTooltip('添加附件'));
      await tester.pumpAndSettle();
      expect(find.text('当前 CLI 连接不支持上传附件。'), findsOneWidget);
      expect(find.text('文件'), findsNothing);
      await tester.pump(const Duration(seconds: 5));
      await tester.pumpAndSettle();
      await tester.tap(find.byTooltip('会话操作'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('复制会话 ID'));
      await tester.pumpAndSettle();
      expect(copied, 'native-thread');
      expect(find.text('已复制会话 ID'), findsOneWidget);
      expect(find.byType(AlertDialog), findsNothing);
      expect(find.text('native-thread'), findsNothing);
      final report = find.text("Remote report", findRichText: true);
      expect(report, findsOneWidget);
      await tester.tap(report);
      await tester.pumpAndSettle();
      expect(
        find.textContaining(
          'Preview from the remote Codex host',
          findRichText: true,
        ),
        findsOneWidget,
      );

      await tester.pageBack();
      await tester.pumpAndSettle();
      final image = find.descendant(
        of: find.byType(NativeMessageImages),
        matching: find.byType(ChatImage),
      );
      expect(image, findsOneWidget);
      await tester.ensureVisible(image);
      await tester.tap(image);
      await tester.pumpAndSettle();
      expect(find.byType(InteractiveViewer), findsOneWidget);
      expect(find.byType(CloseButton), findsOneWidget);
      await tester.tap(find.byType(CloseButton));
      await tester.pumpAndSettle();

      await tester.pumpWidget(const SizedBox.shrink());
      await tester.pumpWidget(
        MaterialApp(
          key: const ValueKey('create-cli-conversation'),
          home: Conversation(store, transport, project, null),
        ),
      );
      await tester.pumpAndSettle();
      final create = tester.widget<NewConversationPage>(
        find.byType(NewConversationPage),
      );
      final settings = create.settings! as ConversationSettingsRow;
      expect(settings.attachment, isNotNull);
      expect(find.byTooltip('添加附件'), findsOneWidget);
      expect(
        tester
            .widget<FilledButton>(find.widgetWithText(FilledButton, '创建并发送'))
            .onPressed,
        isNull,
      );
      await tester.enterText(find.byType(TextField), 'Start this conversation');
      await tester.pump();
      expect(
        tester
            .widget<FilledButton>(find.widgetWithText(FilledButton, '创建并发送'))
            .onPressed,
        isNotNull,
      );
    },
  );

  testWidgets('direct history presents and copies the same text as Pro', (
    tester,
  ) async {
    String? copied;
    final messenger = tester.binding.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
      if (call.method == 'Clipboard.setData') {
        copied = (call.arguments as Map)['text'] as String;
      }
      return null;
    });
    addTearDown(
      () => messenger.setMockMethodCallHandler(SystemChannels.platform, null),
    );
    final store = LocalState(TestDevice());
    await tester.pumpWidget(
      MaterialApp(
        home: Conversation(
          store,
          MessagePresentationTransport(),
          const SessionProject('cli-example', 'CLI project', true),
          const SessionThread('native-thread', 'Original conversation', true),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('The device is unlocked.'), findsOneWidget);
    expect(find.textContaining('questionItemId'), findsNothing);
    expect(find.textContaining('opaque.json'), findsNothing);

    await tester.tap(find.text('展开长消息'));
    await tester.pumpAndSettle();
    expect(find.text('完整消息'), findsOneWidget);
    expect(find.textContaining('opaque.json'), findsNothing);
    expect(find.text(MessagePresentationTransport.body), findsOneWidget);
    expect(find.textContaining('My request:'), findsNothing);

    await tester.tap(find.byTooltip('消息操作'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('复制整条消息'));
    await tester.pumpAndSettle();
    expect(copied, '${MessagePresentationTransport.body}\nreport.txt');
  });

  testWidgets('page content and loading state take turns during navigation', (
    tester,
  ) async {
    for (final platform in [TargetPlatform.iOS, TargetPlatform.android]) {
      final navigator = GlobalKey<NavigatorState>();
      await tester.pumpWidget(
        MaterialApp(
          navigatorKey: navigator,
          theme: agmaTheme(Brightness.light).copyWith(platform: platform),
          home: const Scaffold(body: Text('Projects')),
        ),
      );
      await tester.pumpAndSettle();
      navigator.currentState!.push<void>(
        MaterialPageRoute(
          builder: (_) => const Scaffold(body: LinearProgressIndicator()),
        ),
      );
      await tester.pump();
      final old = find.text('Projects');
      final loading = find.byType(LinearProgressIndicator);
      bool visible(Finder content) {
        final fades = tester.widgetList<FadeTransition>(
          find.ancestor(of: content, matching: find.byType(FadeTransition)),
        );
        expect(fades.length, greaterThanOrEqualTo(2));
        return fades.every((fade) => fade.opacity.value > 0);
      }

      await tester.pump(const Duration(milliseconds: 50));
      expect(visible(old), isTrue);
      expect(visible(loading), isFalse);
      await tester.pump(const Duration(milliseconds: 100));
      expect(visible(old), isFalse);
      expect(visible(loading), isTrue);
      await tester.pump(const Duration(milliseconds: 250));
      navigator.currentState!.pop();
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));
      expect(visible(old), isFalse);
      expect(visible(loading), isTrue);
      await tester.pump(const Duration(milliseconds: 210));
      expect(visible(old), isTrue);
      expect(visible(loading), isFalse);
      await tester.pumpAndSettle();
      expect(old, findsOneWidget);
      if (platform == TargetPlatform.iOS) {
        navigator.currentState!.push<void>(
          MaterialPageRoute(
            builder: (_) => const Scaffold(body: Text('Detail')),
          ),
        );
        await tester.pumpAndSettle();
        final swipe = await tester.startGesture(const Offset(2, 220));
        await swipe.moveBy(const Offset(160, 0));
        await tester.pump();
        await swipe.moveBy(const Offset(100, 0));
        await tester.pump();
        expect(navigator.currentState!.userGestureInProgress, isTrue);
        final surfaces = tester.widgetList<DecoratedBox>(
          find.ancestor(
            of: find.text('Detail'),
            matching: find.byType(DecoratedBox),
          ),
        );
        expect(
          surfaces.any((surface) {
            final decoration = surface.decoration;
            return decoration is BoxDecoration && decoration.color?.a == 1;
          }),
          isTrue,
        );
        await swipe.cancel();
        await tester.pumpAndSettle();
        await tester.flingFrom(
          const Offset(4, 220),
          const Offset(600, 0),
          1500,
        );
        await tester.pumpAndSettle();
        expect(old, findsOneWidget);
        expect(find.text('Detail'), findsNothing);
      }
    }
  });

  testWidgets('directory scrolls behind the action and clears it at the end', (
    tester,
  ) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(390, 844);
    tester.view.padding = const FakeViewPadding(bottom: 34);
    tester.view.systemGestureInsets = const FakeViewPadding(bottom: 42);
    addTearDown(tester.view.reset);
    const footer = SizedBox(height: 160, key: ValueKey('footer'));
    await tester.pumpWidget(
      MaterialApp(
        home: ProjectDirectoryPage(
          title: const Text('Projects'),
          onRefresh: () async {},
          rows: List.generate(40, (i) => ListTile(title: Text('Project $i'))),
        ),
      ),
    );
    await tester.pumpAndSettle();
    final list = find.byType(AgmaDirectoryList);
    expect(tester.getBottomLeft(list).dy, 844);
    expect(
      tester.getTopLeft(list).dy,
      tester.getBottomLeft(find.byType(AppBar)).dy,
    );
    expect(
      (tester.widget<SliverPadding>(find.byType(SliverPadding)).padding
              as EdgeInsets)
          .vertical,
      greaterThan(42),
    );
    await tester.drag(list, const Offset(0, -3000));
    await tester.pumpAndSettle();
    expect(
      tester.getBottomLeft(find.widgetWithText(ListTile, 'Project 39')).dy,
      778,
    );
    await tester.pumpWidget(
      MaterialApp(
        home: ProjectDirectoryPage(
          title: const Text('Projects'),
          onRefresh: () async {},
          rows: List.generate(40, (i) => ListTile(title: Text('Project $i'))),
          footer: footer,
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(tester.getBottomLeft(find.byWidget(footer)).dy, 802);
    expect(tester.getBottomLeft(list).dy, 844);
    await tester.drag(list, const Offset(0, -3000));
    await tester.pumpAndSettle();
    expect(
      tester.getBottomLeft(find.widgetWithText(ListTile, 'Project 39')).dy,
      tester.getTopLeft(find.byWidget(footer)).dy - 8,
    );

    await tester.pumpWidget(
      MaterialApp(
        home: ProjectDirectoryPage(
          title: const Text('Conversations'),
          onRefresh: () async {},
          rows: List.generate(40, (i) => ListTile(title: Text('Thread $i'))),
          footer: StartConversationButton(onPressed: () {}, pending: false),
        ),
      ),
    );
    await tester.pumpAndSettle();
    final button = find.byType(TextButton);
    final bounds = tester.getRect(button);
    expect(bounds.bottom, 790);
    expect(bounds.right, 374);
    expect(bounds.height, greaterThanOrEqualTo(48));
    expect(
      tester.widget<TextButton>(button).style!.backgroundColor!.resolve({}),
      Colors.transparent,
    );
    expect(find.byType(ShaderMask), findsNothing);
    expect(tester.getBottomLeft(list).dy, 844);
    final position = tester
        .state<ScrollableState>(find.byType(Scrollable))
        .position;
    await tester.dragFrom(Offset(48, bounds.center.dy), const Offset(0, -280));
    await tester.pumpAndSettle();
    expect(position.pixels, greaterThan(0));
    expect(tester.getRect(button), bounds);
    expect(tester.getBottomLeft(list).dy, 844);
    await tester.drag(list, const Offset(0, -3000));
    await tester.pumpAndSettle();
    expect(tester.getRect(button), bounds);
    expect(
      tester.getBottomLeft(find.widgetWithText(ListTile, 'Thread 39')).dy,
      bounds.top - 16,
    );
  });

  testWidgets(
    'the direct conversation list displays holder and host status independently',
    (tester) async {
      final transport = ProjectPermissionTransport(
        LanDevice(
          Uri.https('127.0.0.1'),
          'certificate',
          'token',
          'proxy',
          'Mac',
        ),
      )..writerOwner = 'desktop';
      await tester.pumpWidget(
        MaterialApp(
          home: Threads(
            LocalState(TestDevice()),
            transport,
            const SessionProject('codex-project', 'Codex', false),
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('持有方 · Desktop'), findsOneWidget);
      expect(find.text('运行状态待查'), findsOneWidget);
      expect(find.text('运行中'), findsNothing);
    },
  );

  testWidgets('new conversation uses the latest Proxy permission', (
    tester,
  ) async {
    final transport = ProjectPermissionTransport(
      LanDevice(Uri.https('127.0.0.1'), 'certificate', 'token', 'proxy', 'Mac'),
    );
    await tester.pumpWidget(
      MaterialApp(
        home: Threads(
          LocalState(TestDevice()),
          transport,
          const SessionProject('dsh-project', 'DSH project', true, host: 'dsh'),
        ),
      ),
    );
    await tester.pumpAndSettle();
    StartConversationButton button() =>
        tester.widget(find.byType(StartConversationButton));
    expect(button().onPressed, isNull);
    expect(find.text('Original conversation'), findsOneWidget);

    transport.canCreate = true;
    final gate = transport.refreshGate = Completer<void>();
    await tester.drag(find.byType(AgmaDirectoryList), const Offset(0, 340));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 16));
    expect(gate.isCompleted, isFalse);
    expect(find.text('Original conversation'), findsOneWidget);
    expect(find.byType(LinearProgressIndicator), findsNothing);
    expect(find.text('在线'), findsOneWidget);
    expect(button().onPressed, isNull);
    gate.complete();
    await tester.pumpAndSettle();
    expect(button().onPressed, isNotNull);
    expect(find.text('Original conversation'), findsOneWidget);
  });

  testWidgets('the community app uses the original direct connection flow', (
    tester,
  ) async {
    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);
    final platform = TestDevice();
    await tester.pumpWidget(AgmaApp(platform: platform));
    await tester.pumpAndSettle();
    expect(find.text('Add connection'), findsOneWidget);
    expect(find.text('Connect this computer'), findsOneWidget);
    final privacy = find.descendant(
      of: find.byType(DemoEntry),
      matching: find.text('Privacy policy'),
    );
    await tester.ensureVisible(privacy);
    await tester.pumpAndSettle();
    await tester.tap(privacy.hitTestable());
    await tester.pumpAndSettle();
    expect(platform.openedLink, Uri.https('agentmate.link', '/privacy'));
    await tester.tap(find.text('Try a demo project'));
    await tester.pumpAndSettle();
    expect(find.text('Demo · Check temperature'), findsOneWidget);
    await tester.pageBack();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Scan to connect'));
    await tester.pumpAndSettle();
    expect(find.text('Connect to Agma Proxy on your computer'), findsOneWidget);
    expect(find.text('Generate a QR code on your computer'), findsOneWidget);
    expect(find.text('Scan QR code'), findsOneWidget);
    expect(find.text('Paste pairing link'), findsOneWidget);
  });

  testWidgets('saved connection hides only the inline QR entry', (
    tester,
  ) async {
    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);
    final device = LanDevice(
      Uri.parse('https://127.0.0.1:64500'),
      'invalid-fixture-certificate',
      'fixture-token',
      'fixture-proxy',
      '测试电脑',
    );
    final platform = TestDevice(
      savedState: jsonEncode({
        'devices': [device.toJson()],
        'drafts': <String, dynamic>{},
        'pending': <String, dynamic>{},
      }),
    );
    await tester.pumpWidget(AgmaApp(platform: platform));
    await tester.pumpAndSettle();
    expect(find.text('测试电脑'), findsOneWidget);
    expect(find.text('Codex Desktop'), findsNothing);
    final status = tester.getCenter(find.text('Offline'));
    final menu = tester.getCenter(find.byTooltip('Device settings'));
    expect(menu.dx, greaterThan(status.dx));
    expect(menu.dy, closeTo(status.dy, 1));
    expect(find.text('Scan to connect'), findsNothing);
    expect(find.text('Try a demo project'), findsNothing);
    await tester.tap(find.text('Add connection'));
    await tester.pumpAndSettle();
    expect(find.text('Connect to Agma Proxy on your computer'), findsOneWidget);
  });

  testWidgets('the Pro source list opens Desktop hosts independently', (
    tester,
  ) async {
    var codexOpened = false;
    GatewayConnection? opened;
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: ConnectionGroup(
            label: 'Mac test host',
            children: RemoteConnections(
              refresh: 0,
              read: () async => const [
                GatewayConnection(
                  localHarness,
                  'DSH Desktop',
                  id: localHarness,
                ),
                GatewayConnection('codex-server', 'Test CLI', id: 'cli'),
              ],
              localProjectsName: 'Codex Desktop',
              onLocalProjects: () => codexOpened = true,
              onOpenSource: (source) => opened = source,
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Mac test host'), findsOneWidget);
    await tester.tap(find.text('Codex Desktop'));
    expect(codexOpened, isTrue);
    await tester.tap(find.text('DSH Desktop'));
    expect(opened?.kind, localHarness);
    await tester.tap(find.text('Test CLI'));
    expect(opened?.kind, 'codex-server');
  });

  testWidgets('the restored application menu opens the shared entries', (
    tester,
  ) async {
    const channel = MethodChannel('link.agentmate.companion/private');
    final messenger =
        TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(channel, (call) async {
      expect(call.method, 'appInfo');
      return {
        'version': '0.1.0',
        'build': '8',
        'identifier': 'app.cocoding.agentmate',
        'system': 'Android 16',
        'device': 'Pixel 8',
      };
    });
    addTearDown(() => messenger.setMockMethodCallHandler(channel, null));

    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);
    final platform = TestDevice();
    await tester.pumpWidget(AgmaApp(platform: platform));
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Open menu'));
    await tester.pumpAndSettle();
    expect(find.text('Version 0.1.0'), findsOneWidget);
    await tester.tap(find.text('System information'));
    await tester.pumpAndSettle();
    expect(find.text('Pixel 8'), findsOneWidget);
    expect(find.text('8'), findsOneWidget);
    expect(find.text('app.cocoding.agentmate'), findsOneWidget);
    await tester.pageBack();
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Open menu'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('About Agma'));
    await tester.pumpAndSettle();
    expect(find.text('Agma team'), findsOneWidget);
    await tester.pageBack();
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Open menu'));
    await tester.pumpAndSettle();
    final privacy = find.descendant(
      of: find.byType(AgmaAppMenu),
      matching: find.text('Privacy policy'),
    );
    await tester.tap(privacy.hitTestable());
    await tester.pumpAndSettle();
    expect(platform.openedLink, Uri.https('agentmate.link', '/privacy'));
    await tester.tap(find.byTooltip('Open menu'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('GitHub'));
    await tester.pumpAndSettle();
    expect(
      platform.openedLink,
      Uri.https('github.com', '/icocoding/agentmate'),
    );
  });

  testWidgets('language follows the system until a choice survives restart', (
    tester,
  ) async {
    tester.platformDispatcher.localeTestValue = const Locale('zh');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);
    final platform = TestDevice();
    await tester.pumpWidget(AgmaApp(platform: platform));
    await tester.pumpAndSettle();
    expect(find.text('添加连接'), findsOneWidget);
    expect(find.text('连接这台电脑'), findsOneWidget);

    await tester.pumpWidget(const SizedBox.shrink());
    tester.platformDispatcher.localeTestValue = const Locale('en');
    await tester.pumpWidget(AgmaApp(platform: platform));
    await tester.pumpAndSettle();
    expect(find.text('Add connection'), findsOneWidget);
    await tester.tap(find.byTooltip('Open menu'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Language'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('简体中文'));
    await tester.pumpAndSettle();
    expect(find.text('添加连接'), findsOneWidget);
    expect(find.text('扫码连接'), findsOneWidget);

    await tester.pumpWidget(const SizedBox.shrink());
    await tester.pumpWidget(AgmaApp(platform: platform));
    await tester.pumpAndSettle();
    expect(find.text('添加连接'), findsOneWidget);
    await tester.tap(find.byTooltip('打开菜单'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('语言'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('English'));
    await tester.pumpAndSettle();
    expect(find.text('Add connection'), findsOneWidget);
  });

  testWidgets('a screen can register its own entry alongside the shared menu', (
    tester,
  ) async {
    var used = false;
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          appBar: AppBar(leading: const AgmaMenuButton()),
          drawer: AgmaAppMenu(
            title: '测试应用',
            logo: const Icon(Icons.apps),
            openLink: (_) async {},
            connection: '直连模式',
            items: [
              AgmaMenuItem(
                icon: Icons.devices_outlined,
                title: '测试入口',
                onSelected: () => used = true,
              ),
            ],
          ),
        ),
      ),
    );
    await tester.tap(find.byTooltip('打开菜单'));
    await tester.pumpAndSettle();
    expect(find.text('系统信息'), findsOneWidget);
    await tester.tap(find.text('测试入口'));
    await tester.pumpAndSettle();
    expect(used, isTrue);
    expect(find.byType(Drawer), findsNothing);
  });
}
