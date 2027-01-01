import 'dart:convert';

import 'package:agentmate_device/agentmate_device.dart';
import 'package:agentmate_device/direct_connections.dart';
import 'package:agentmate_sessions/agentmate_sessions.dart';
import 'package:agentmate_sessions/ui/language.dart';
import 'package:flutter/material.dart';

/// An offline sample workspace. It never reads or writes the paired device store.
class DemoEntry extends StatelessWidget {
  const DemoEntry({super.key, this.onPrivacy});
  final VoidCallback? onPrivacy;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(top: 16),
    child: Column(
      children: [
        OutlinedButton.icon(
          icon: const Icon(Icons.play_circle_outline),
          label: Text(context.agmaText('体验演示项目', 'Try a demo project')),
          onPressed: () => Navigator.of(
            context,
          ).push<void>(MaterialPageRoute(builder: (_) => const _DemoProject())),
        ),
        const SizedBox(height: 8),
        Text(
          context.agmaText(
            '无需联网或配对。回复为本地示例，退出演示后清空。',
            'Try it offline without pairing. Sample replies stay on this device and clear when you exit.',
          ),
          textAlign: TextAlign.center,
          style: Theme.of(context).textTheme.bodySmall,
        ),
        if (onPrivacy != null)
          TextButton(
            onPressed: onPrivacy,
            child: Text(context.agmaText('隐私政策', 'Privacy policy')),
          ),
      ],
    ),
  );
}

class _DemoProject extends StatefulWidget {
  const _DemoProject();

  @override
  State<_DemoProject> createState() => _DemoProjectState();
}

class _DemoProjectState extends State<_DemoProject> {
  final store = LocalState(_DemoPlatform());
  late final transport = _DemoTransport(context.agmaUsesChinese);

  @override
  void dispose() {
    store.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Threads(
    store,
    transport,
    SessionProject(
      'demo',
      context.agmaText('演示 · 天气小站', 'Demo · Weather'),
      true,
    ),
    sourceLabel: context.agmaText('本地演示', 'Offline demo'),
    isOfflineDemo: true,
  );
}

class _DemoPlatform implements DevicePlatform {
  @override
  Future<String?> readState() async => null;
  @override
  Future<void> writeState(String data) async {}
  @override
  Future<void> openMessageLink(Uri url) async {}
  @override
  Future<String?> scanPairingQR() async => null;
  @override
  Future<DraftAttachment?> pickAttachment({required bool photo}) async =>
      throw const SessionFailure('METHOD_NOT_SUPPORTED');
}

class _DemoTransport extends LanTransport {
  _DemoTransport(this.chinese)
    : super(
        const LanClient(),
        LanDevice(Uri.https('127.0.0.1'), '', '', 'demo', 'Demo'),
        2,
      ) {
    _add(
      'weather',
      'user',
      text('检查天气卡片的温度显示。', 'Check the temperature on the weather card.'),
    );
    _add(
      'weather',
      'assistant',
      text(
        '示例回复：温度为 23°C。建议在数字后显示单位，并在没有数据时显示「暂无数据」。',
        'Demo reply: The temperature is 23°C. Show the unit and use a placeholder when data is missing.',
      ),
    );
    _add(
      'notes',
      'assistant',
      text('示例记录：已整理天气卡片的设计说明。', 'Sample notes: Weather card design summary.'),
    );
  }

  final bool chinese;
  String text(String zh, String en) => chinese ? zh : en;
  final messages = <String, List<Json>>{};
  final receipts = <String, Json>{};
  final titles = <String, String>{};

  void _add(String id, String role, String body) {
    final history = messages.putIfAbsent(id, () => []);
    history.add({'id': '$id-${history.length}', 'role': role, 'text': body});
  }

  Json _thread(String id) => {
    'id': id,
    'title': switch (id) {
      'weather' => text('演示 · 检查温度显示', 'Demo · Check temperature'),
      'notes' => text('演示 · 设计记录', 'Demo · Design notes'),
      _ => titles[id]!,
    },
    'can_send': id != 'notes',
    'run_status': 'idle',
    'model': 'Demo',
    'reasoning_effort': 'medium',
  };

  Json _send(String method, Json args, String request) {
    final id = method == 'threads.create'
        ? 'demo-$request'
        : args['thread_id'] as String;
    final body = args['text'] as String;
    if (id == 'notes' || args['attachments'] != null) {
      throw const SessionFailure('FORBIDDEN');
    }
    if (method == 'threads.create') {
      titles[id] = text('演示 · 新会话', 'Demo · New conversation');
    }
    _add(id, 'user', body);
    _add(
      id,
      'assistant',
      text(
        '示例回复：已收到这条消息。你可以在右上角菜单中选择「项目文件」，查看天气卡片的示例数据。',
        'Demo reply: Message received. Open Project files in the top right menu to inspect the sample data.',
      ),
    );
    return {'request_id': request, 'thread_id': id, 'state': 'submitted'};
  }

  @override
  Future<Json> invoke(
    String method,
    Json parameters, {
    String? requestID,
  }) async {
    final id = parameters['thread_id'];
    switch (method) {
      case 'threads.list':
        return {
          'threads': [
            for (final key in messages.keys.toList().reversed) _thread(key),
          ],
        };
      case 'threads.read':
      case 'threads.read_progress':
        return {'thread': _thread(id as String), 'items': messages[id]!};
      case 'messages.send':
      case 'threads.create':
        return receipts.putIfAbsent(
          requestID!,
          () => _send(method, parameters, requestID),
        );
      case 'requests.status':
        return receipts[parameters['request_id']] ??
            (throw const SessionFailure('REQUEST_NOT_FOUND'));
      case 'messages.queue':
        return {'items': [], 'supports_queue': false, 'can_stop': false};
      case 'models.list':
        return {
          'current': 'Demo',
          'models': [
            {'id': 'Demo', 'name': 'Demo'},
          ],
        };
      case 'reasoning.list':
        return {
          'current': 'medium',
          'options': [
            {'id': 'medium', 'name': 'Medium'},
          ],
        };
      case 'permissions.list':
        return {
          'current': 'read-only',
          'options': [
            {'id': 'read-only', 'name': 'read-only'},
          ],
        };
      case 'project.files.list':
        return {
          'entries': [
            {'name': 'weather.json', 'directory': false},
          ],
        };
      case 'project.files.read':
        final bytes = utf8.encode(
          '{"city":"Sample","temperature":23,"unit":"°C"}',
        );
        return {
          'name': 'weather.json',
          'size': bytes.length,
          'mime': 'application/json',
          'offset': 0,
          'data': base64Encode(bytes),
        };
      default:
        throw const SessionFailure('METHOD_NOT_SUPPORTED');
    }
  }
}
