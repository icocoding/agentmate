import 'package:flutter/material.dart';

import 'glass.dart';
import 'bottom_navigation.dart';

import 'package:flutter/services.dart';

import '../agentmate_sessions.dart';
import 'language.dart';
import 'session_pages.dart';

String watchedConversationsLabel(BuildContext context) =>
    context.agmaText('关注的会话', 'Watched conversations');

String watchConversationLabel(BuildContext context, bool watched) => watched
    ? context.agmaText('取消关注', 'Unwatch')
    : context.agmaText('关注会话', 'Watch conversation');

String watchUnavailableText(BuildContext context) => context.agmaText(
  '请更新本机 Proxy 以使用会话关注',
  'Update Agma Proxy to watch conversations',
);

SnackBar watchApprovalReminder(
  BuildContext context,
  List<WatchedChat> alerts,
  VoidCallback open,
) => SnackBar(
  persist: false,
  content: Text(
    alerts.length == 1
        ? context.agmaText(
            '「${alerts.first.title}」需要授权',
            '“${alerts.first.title}” needs approval',
          )
        : context.agmaText(
            '有 ${alerts.length} 个 Codex 会话需要授权',
            '${alerts.length} Codex conversations need approval',
          ),
    maxLines: 2,
    overflow: TextOverflow.ellipsis,
  ),
  action: SnackBarAction(
    label: context.agmaText('查看', 'View'),
    onPressed: open,
  ),
);

class WatchedChat {
  const WatchedChat(
    this.id,
    this.title,
    this.status,
    this.canSend, {
    this.project,
    this.turn,
    this.approval,
  });

  factory WatchedChat.parse(Json json) => WatchedChat(
    field(json, 'thread_id'),
    field(json, 'title'),
    field(json, 'status'),
    json['can_send'] == true,
    project: optionalField(json, 'project_id'),
    turn: optionalField(json, 'turn_id'),
    approval: optionalField(json, 'approval_key'),
  );

  final String id;
  final String title;
  final String status;
  final bool canSend;
  final String? project;
  final String? turn;
  final String? approval;

  String get label => localizedLabel(chinese: true);

  String localizedLabel({required bool chinese}) => switch (status) {
    'running' => (chinese ? '正在运行' : 'Running'),
    'completed' => (chinese ? '已结束' : 'Ended'),
    'failed' => (chinese ? '执行失败' : 'Execution failed'),
    'interrupted' => (chinese ? '已停止' : 'Stopped'),
    'approval' => (chinese ? '待授权' : 'Awaiting approval'),
    'idle' => (chinese ? '空闲' : 'Idle'),
    _ => (chinese ? '状态暂不可用' : 'Status unavailable'),
  };
}

class WatchFeed<T extends Object> extends ChangeNotifier {
  WatchFeed(this._invoke, {required bool Function(Object) isUnsupported})
    : _isUnsupported = isUnsupported;

  final Future<Json> Function(T session, String method, Json params) _invoke;
  final bool Function(Object) _isUnsupported;
  T? _session;
  List<WatchedChat> rows = const [];
  Object? failure;
  bool loaded = false;
  bool _reading = false;
  bool _writing = false;
  bool _disposed = false;
  int _revision = 0;
  DateTime? _retryAt;
  final _reminded = <String, WatchedChat>{};

  WatchedChat? find(String id) => rows.where((row) => row.id == id).firstOrNull;

  void useSession(T? session) {
    if (identical(_session, session)) return;
    _session = session;
    _revision++;
    _reading = false;
    _writing = false;
    rows = const [];
    loaded = false;
    failure = null;
    _retryAt = null;
    _reminded.clear();
    notifyListeners();
  }

  bool get unsupported => failure != null && _isUnsupported(failure!);

  Future<void> refresh({bool force = false}) async {
    final session = _session;
    if (session == null || _writing || _reading || _disposed) return;
    if (!force &&
        (unsupported || (_retryAt?.isAfter(DateTime.now()) ?? false))) {
      return;
    }
    final revision = _revision;
    _reading = true;
    try {
      final reply = await _invoke(session, 'watches.list', const {});
      if (_current(session, revision)) _apply(reply);
    } catch (error) {
      if (_current(session, revision)) {
        failure = error;
        loaded = true;
        _retryAt = DateTime.now().add(
          Duration(
            seconds: error is CodedFailure && error.code == 'RATE_LIMITED'
                ? 45
                : 12,
          ),
        );
        notifyListeners();
      }
    } finally {
      if (identical(session, _session)) _reading = false;
    }
  }

  Future<void> setFollowing(String id, bool enabled, {String? project}) async {
    final session = _session;
    if (session == null) throw const SessionFailure('UNAUTHORIZED');
    if (_writing) return;
    final revision = ++_revision;
    _writing = true;
    try {
      final reply = await _invoke(session, 'watches.set', {
        'thread_id': id,
        'project_id': ?project,
        'enabled': enabled,
      });
      if (_current(session, revision)) _apply(reply);
    } finally {
      if (identical(session, _session)) _writing = false;
    }
  }

  bool _current(T session, int revision) =>
      !_disposed && identical(session, _session) && revision == _revision;

  void _apply(Json reply) {
    rows = List.unmodifiable(_parseRows(reply));
    loaded = true;
    failure = null;
    _retryAt = rows.isEmpty
        ? DateTime.now().add(const Duration(seconds: 30))
        : null;
    notifyListeners();
  }

  static List<WatchedChat> _parseRows(Json reply) {
    final list = reply['watches'];
    if (list is! List) throw const SessionFailure('BAD_RESPONSE');
    return list.map((item) => WatchedChat.parse(object(item))).toList();
  }

  List<WatchedChat> takeNewApprovals() {
    if (failure != null) return const [];
    final waiting = rows.where((row) => row.status == 'approval').toList();
    final ids = waiting.map((row) => row.id).toSet();
    final unavailable = rows
        .where((row) => row.status == 'unavailable')
        .map((row) => row.id)
        .toSet();
    _reminded.removeWhere(
      (id, _) => !ids.contains(id) && !unavailable.contains(id),
    );
    final alerts = <WatchedChat>[];
    for (final row in waiting) {
      final previous = _reminded[row.id];
      final sameTurn = previous?.turn == row.turn;
      final sameRequest =
          previous?.approval == row.approval ||
          previous?.approval == previous?.turn ||
          row.approval == row.turn;
      if (previous == null || !sameTurn || !sameRequest) alerts.add(row);
      if (previous == null || !sameTurn || row.approval != row.turn) {
        _reminded[row.id] = row;
      }
    }
    return alerts;
  }

  @override
  void dispose() {
    _disposed = true;
    super.dispose();
  }
}

class ApprovalNotifications {
  static const _channel = MethodChannel('link.agentmate.companion/private');

  static Future<void> requestPermission() async {
    try {
      await _channel.invokeMethod<void>('requestApprovalNotifications');
    } on PlatformException {
      // The in-app reminder remains available.
    } on MissingPluginException {
      // The in-app reminder remains available.
    }
  }

  static Future<void> show(
    String threadID, {
    required String title,
    required String body,
  }) async {
    try {
      await _channel.invokeMethod<void>('showApprovalNotification', {
        'id': threadID,
        'title': title,
        'body': body,
      });
    } on PlatformException {
      // The in-app reminder remains available.
    } on MissingPluginException {
      // The in-app reminder remains available.
    }
  }
}

class WatchedChatsScreen<T extends Object> extends StatelessWidget {
  const WatchedChatsScreen({
    super.key,
    required this.feed,
    required this.open,
    required this.failureText,
  });

  final WatchFeed<T> feed;
  final ValueChanged<WatchedChat> open;
  final String Function(BuildContext, Object) failureText;

  Future<void> _unwatch(BuildContext context, WatchedChat row) async {
    try {
      await feed.setFollowing(row.id, false, project: row.project);
    } catch (error) {
      if (context.mounted) {
        ScaffoldMessenger.of(context)
            .showSnackBar(SnackBar(content: Text(failureText(context, error))));
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return Scaffold(
      bottomNavigationBar: const AgmaBottomNavigation(
        selected: AgmaDestination.watched,
      ),
      appBar: AppBar(
        flexibleSpace: const AgmaToolbarSurface(),
        title: Text(watchedConversationsLabel(context)),
      ),
      body: ListenableBuilder(
        listenable: feed,
        builder: (context, _) => RefreshIndicator(
          onRefresh: () => feed.refresh(force: true),
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            children: [
              if (!feed.loaded) const LinearProgressIndicator(),
              if (feed.unsupported)
                ListTile(title: Text(watchUnavailableText(context)))
              else if (feed.failure case final error?)
                DirectoryNotice(
                  text: failureText(context, error),
                  onRetry: () => feed.refresh(force: true),
                )
              else if (feed.loaded && feed.rows.isEmpty)
                EmptyStateNotice(
                  icon: Icons.bookmark_outline,
                  title: context.agmaText(
                    '还没有关注的会话',
                    'No watched conversations yet',
                  ),
                  body: context.agmaText(
                    '打开 Codex Desktop 会话，在右上角菜单选择「关注会话」。需要授权时会在这里提醒你。',
                    'Open a Codex Desktop conversation and choose Watch conversation from the menu. Approval requests will show up here.',
                  ),
                ),
              for (final row in feed.rows)
                ListTile(
                  title: Text(
                    row.title,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                  ),
                  subtitle: Text(
                    feed.failure == null
                        ? row.localizedLabel(chinese: context.agmaUsesChinese)
                        : context.agmaText('状态待刷新', 'Status needs refresh'),
                    style: TextStyle(
                      color: row.status == 'approval' && feed.failure == null
                          ? colors.error
                          : colors.onSurfaceVariant,
                    ),
                  ),
                  onTap: () => open(row),
                  trailing: IconButton(
                    tooltip: watchConversationLabel(context, true),
                    icon: const Icon(Icons.bookmark_remove_outlined),
                    onPressed: () => _unwatch(context, row),
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}
