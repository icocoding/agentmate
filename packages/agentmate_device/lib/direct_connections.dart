import 'dart:async';
import 'dart:convert';
import 'dart:math' show min;
import 'dart:typed_data' show BytesBuilder, Uint8List;

import 'agentmate_device.dart';

import 'package:agentmate_sessions/agentmate_sessions.dart';
import 'package:flutter/material.dart';
import 'package:agentmate_sessions/agma_ui.dart' as ui;
import 'package:agentmate_sessions/ui/host_model_picker.dart';
import 'package:agentmate_sessions/ui/language.dart';

String errorText(Object? error, {bool chinese = true}) => switch (error) {
  SessionFailure(code: 'MESSAGE_TOO_LONG') => messageTooLongText(
    chinese: chinese,
  ),
  SessionFailure(code: 'HARNESS_DESKTOP_BUSY') =>
    chinese ? 'DSH Desktop 正在使用这个会话。关闭电脑上的会话后重试。' : 'DSH Desktop is using this conversation. Close it on your computer and try again.',
  SessionFailure(code: 'HARNESS_DESKTOP_PAIRING_REQUIRED') =>
    chinese
        ? '请先在电脑上将 Agma Proxy 与 DSH Desktop 配对。'
        : 'Pair Agma Proxy with DSH Desktop on your computer first.',
  SessionFailure(code: 'HARNESS_DESKTOP_SETTINGS') =>
    chinese
        ? '排队和引导沿用当前桌面会话的设置。'
        : 'Queueing and steering use the active desktop conversation settings.',
  SessionFailure(code: 'HARNESS_DESKTOP_SEND_FAILED') =>
    chinese ? 'DSH Desktop 未接收消息。' : 'DSH Desktop rejected the message.',
  SessionFailure(code: 'HARNESS_DESKTOP_REMOTE_OFFLINE') =>
    chinese ? 'DSH Desktop 远程连接已断开。' : 'The DSH Desktop connection is offline.',
  SessionFailure(code: 'HARNESS_REGISTRATION_REQUIRED') =>
    chinese
        ? '请先在电脑端启用 DSH 会话登记。'
        : 'Enable DSH session registration on your computer first.',
  SessionFailure(code: 'HARNESS_UNAVAILABLE') =>
    chinese
        ? '当前无法连接 DeepSeek Harness Desktop。'
        : 'DeepSeek Harness Desktop is unavailable.',
  SessionFailure(code: 'PAIRING_INVALID') =>
    (chinese
        ? '配对失败。请在电脑上生成新二维码。'
        : 'Pairing failed. Generate a new QR code on your computer.'),
  SessionFailure(code: 'UNAUTHORIZED') =>
    (chinese
        ? '电脑已拒绝此设备。请重新配对。'
        : 'Your computer rejected this device. Pair it again.'),
  SessionFailure(code: 'NETWORK_ERROR') =>
    (chinese
        ? '无法连接电脑。请确认手机和电脑在同一网络，且电脑上的 Agma Proxy 正在运行。'
        : 'Could not connect to your computer. Make sure both are on the same network and Agma Proxy is running.'),
  SessionFailure(code: 'FORBIDDEN') =>
    (chinese ? '电脑尚未授权此操作。' : 'Your computer has not authorized this action.'),
  SessionFailure(code: 'HOST_NOT_READY') =>
    (chinese ? '电脑上的 Codex 暂不可用。' : 'Codex on your computer is unavailable.'),
  SessionFailure(code: 'STORAGE_FAILED') =>
    (chinese
        ? '无法保存本机状态。请解锁设备后重试。'
        : 'Could not save local state. Unlock the device and try again.'),
  SessionFailure(code: 'METHOD_NOT_SUPPORTED') =>
    (chinese ? '请更新电脑端 Proxy 后重试。' : 'Update Agma Proxy and try again.'),
  SessionFailure(code: 'MODEL_LIST_FAILED') =>
    (chinese
        ? '电脑上的 Codex 无法读取模型列表。'
        : 'Codex on your computer could not load the model list.'),
  SessionFailure(code: 'MODEL_UNAVAILABLE') =>
    (chinese
        ? '所选模型不可用，请重新选择。'
        : 'The selected model is unavailable. Choose another model.'),
  SessionFailure(code: 'REASONING_UNAVAILABLE') =>
    (chinese
        ? '此模型不支持所选推理强度。'
        : 'This model does not support the selected reasoning effort.'),
  SessionFailure(code: 'SETTINGS_BUSY') =>
    (chinese
        ? '请等 Codex 完成当前执行和排队消息后再切换模型或推理强度。'
        : 'Wait for Codex to finish the current turn and queued messages before changing model or reasoning effort.'),
  SessionFailure(code: 'PERMISSION_UNAVAILABLE') =>
    (chinese
        ? '当前 Codex 无法使用此权限。'
        : 'This Codex host does not offer that permission.'),
  SessionFailure(code: 'PERMISSION_CONFIRM') =>
    (chinese ? '请确认权限范围后再发送。' : 'Confirm the permission scope before sending.'),
  SessionFailure(code: 'QUEUE_ACTION_UNAVAILABLE') =>
    (chinese
        ? '当前 Codex 无法管理待执行队列。'
        : 'This Codex host cannot manage queued messages.'),
  SessionFailure(code: 'QUEUE_STEER_PENDING') => chinese ? '正在核对桌面原轮次收到的消息。' : 'Checking whether Codex Desktop received the message in the original turn.',
  SessionFailure(code: 'QUEUE_STEER_UNAVAILABLE') =>
    chinese
        ? '当前连接无法引导这条排队消息。'
        : 'This connection cannot steer this queued message.',
  SessionFailure(code: 'QUEUE_MESSAGE_MOVED') =>
    (chinese ? '消息已离开待执行队列。' : 'The message is no longer queued.'),
  SessionFailure(code: 'TURN_HOST_NOT_READY') =>
    chinese ? '请在正在执行此会话的电脑上停止。' : 'Stop this turn on the computer running it.',
  SessionFailure(code: 'TURN_CHANGED') =>
    (chinese
        ? '执行轮次已变化，请重新选择发送方式。'
        : 'The active turn changed. Choose a send mode again.'),
  SessionFailure(code: 'INTERACTION_GONE') =>
    chinese
        ? '该请求已结束，请刷新会话。'
        : 'This request has ended. Refresh the conversation.',
  SessionFailure(code: 'ATTACHMENT_SIZE') =>
    (chinese
        ? '一次最多添加 4 个附件，总大小不超过 8 MB。'
        : 'Add up to 4 attachments and 8 MB in total.'),
  SessionFailure(code: 'ATTACHMENT_UNAVAILABLE') =>
    (chinese ? '无法读取所选附件。' : 'Could not read the selected attachment.'),
  SessionFailure(code: 'ATTACHMENT_STORAGE') =>
    (chinese
        ? '电脑无法保存附件，请重试。'
        : 'Your computer could not save the attachment. Try again.'),
  SessionFailure(code: 'BAD_ATTACHMENT') =>
    (chinese
        ? '附件未上传完整或已失效，请重新添加。'
        : 'The attachment is incomplete or expired. Attach it again.'),
  SessionFailure(code: 'ATTACHMENT_PROJECT_COPY') =>
    (chinese
        ? '无法把附件存入当前项目。'
        : 'Could not save the attachment to the current project.'),
  SessionFailure(code: 'FILE_UNAVAILABLE') =>
    (chinese ? '无法打开该项目文件。' : 'Could not open that project file.'),
  SessionFailure(code: 'PROJECT_FILES_UNAVAILABLE') =>
    ui.projectFilesUnavailableText(chinese: chinese),
  SessionFailure(code: 'WATCH_LIMIT') =>
    chinese
        ? '每台 Proxy 最多可关注 16 个会话。'
        : 'Each Proxy can watch up to 16 conversations.',
  SessionFailure(code: 'WATCH_SAVE_FAILED') =>
    chinese ? '无法保存关注的会话。' : 'Could not save watched conversations.',
  SessionFailure(code: 'REQUEST_CONFLICT') =>
    (chinese ? '此编号已用于另一项提交。' : 'This request ID is already in use.'),
  SessionFailure(code: 'QR_SCAN_FAILED') =>
    (chinese
        ? '无法扫描二维码。请允许相机权限，或改用粘贴配对链接。'
        : 'Could not scan the QR code. Allow camera access, or paste the pairing link instead.'),
  _ => (chinese ? '请求暂未完成。请重试。' : 'Could not complete the request. Try again.'),
};

class LocalState extends ChangeNotifier {
  LocalState(this.platform);
  final DevicePlatform platform;
  final devices = <LanDevice>[];
  final drafts = <String, String>{};
  final pending = <String, PendingText>{};
  final draftTurns = <String, String>{};
  final conversions = <String, QueueConversion>{};
  final watches = <String, ui.WatchFeed<LanTransport>>{};
  Future<void> _lastWrite = Future.value();
  Future<void>? _restoring;

  Future<void> restore() => _restoring ??= _restore();

  Future<void> _restore() async {
    final raw = await platform.readState();
    if (raw == null) return;
    final json = object(jsonDecode(raw));
    devices.addAll(rows(json, 'devices', LanDevice.restore));
    drafts.addAll(object(json['drafts']).cast<String, String>());
    draftTurns.addAll(
      object(json['draft_turns'] ?? <String, dynamic>{}).cast<String, String>(),
    );
    conversions.addAll(
      object(json['conversions'] ?? <String, dynamic>{}).map(
        (key, value) => MapEntry(key, QueueConversion.parse(object(value))),
      ),
    );
    pending.addAll(
      object(json['pending'])
          .map((k, v) => MapEntry(k, PendingText.restore(object(v)))),
    );
  }

  Future<void> _write(Future<void> Function() update) =>
      _lastWrite = _lastWrite.catchError((Object? _) {}).then((_) => update());

  Future<void> save() => _write(_saveState);

  Future<void> _saveState({
    List<LanDevice>? updatedDevices,
    Map<String, String> addedDrafts = const {},
  }) {
    final snapshot = jsonEncode({
      'devices': (updatedDevices ?? devices).map((d) => d.toJson()).toList(),
      'drafts': {...addedDrafts, ...drafts},
      'draft_turns': draftTurns,
      'conversions': conversions.map(
        (key, value) => MapEntry(key, value.toJson()),
      ),
      'pending': pending.map((key, value) => MapEntry(key, value.toJson())),
    });
    return platform.writeState(snapshot);
  }

  Future<LanDevice> connect(
    LanClient client,
    LANInvitation invitation,
    void Function(String) verification,
  ) async {
    final revoked = <String>{};
    LanDevice? existing;
    final candidates = devices.reversed
        .where((device) => device.certificate == invitation.certificate)
        .toList();
    for (final previous in candidates) {
      final candidate = LanDevice(
        invitation.origin,
        previous.certificate,
        previous.token,
        previous.proxyID,
        previous.label,
        remark: previous.remark,
      );
      try {
        final info = await client.hostInfo(candidate);
        existing = LanDevice(
          candidate.origin,
          candidate.certificate,
          candidate.token,
          candidate.proxyID,
          info.label,
          remark: info.remark,
        );
        break;
      } on SessionFailure catch (error) {
        if (error.code != 'UNAUTHORIZED') rethrow;
        revoked.add(previous.token);
      }
    }
    final device = existing ?? await client.pair(invitation, verification);
    await _write(() => _saveConnection(device, revoked));
    return device;
  }

  Future<void> _saveConnection(LanDevice device, Set<String> revoked) async {
    final next = <LanDevice>[];
    final replaced = <LanDevice>[];
    for (final saved in devices) {
      if (saved.proxyID == device.proxyID &&
          saved.certificate == device.certificate &&
          (saved.token == device.token || revoked.contains(saved.token))) {
        if (replaced.isEmpty) next.add(device);
        replaced.add(saved);
      } else {
        next.add(saved);
      }
    }
    if (replaced.isEmpty) next.add(device);
    final addedDrafts = <String, String>{};
    final newScope = _draftPrefix(device);
    for (final saved in replaced.reversed) {
      if (saved.token == device.token) continue;
      final previousScope = _draftPrefix(saved);
      for (final entry in drafts.entries) {
        // Submitted actions and queue conversions belong to the old authorization.
        if (entry.key.startsWith(previousScope) &&
            !pending.containsKey(entry.key) &&
            !conversions.containsKey(entry.key)) {
          final key = newScope + entry.key.substring(previousScope.length);
          addedDrafts.putIfAbsent(key, () => entry.value);
        }
      }
    }
    await _saveState(updatedDevices: next, addedDrafts: addedDrafts);
    devices.replaceRange(0, devices.length, next);
    for (final entry in addedDrafts.entries) {
      drafts.putIfAbsent(entry.key, () => entry.value);
    }
    for (final saved in replaced) {
      if (saved.token != device.token || saved.origin != device.origin) {
        watches.remove(saved.token)?.dispose();
      }
    }
    devicesChanged();
  }

  static String _draftPrefix(LanDevice device) {
    final scope = jsonEncode([device.proxyID, device.token]);
    return '${scope.substring(0, scope.length - 1)},';
  }

  Future<void> updateHostInfo(LanDevice device, String label, String remark) =>
      _write(() async {
        final index = devices.indexWhere(
          (saved) =>
              saved.token == device.token && saved.origin == device.origin,
        );
        if (index < 0) return;
        final saved = devices[index];
        if (saved.label == label && saved.remark == remark) return;
        final next = devices.toList();
        next[index] = LanDevice(
          saved.origin,
          saved.certificate,
          saved.token,
          saved.proxyID,
          label,
          remark: remark,
        );
        await _saveState(updatedDevices: next);
        devices[index] = next[index];
        devicesChanged();
      });

  Future<void> forget(LanDevice device) => _write(() async {
    final next = devices.where((saved) => saved.token != device.token).toList();
    if (next.length == devices.length) return;
    await _saveState(updatedDevices: next);
    devices.replaceRange(0, devices.length, next);
    watches.remove(device.token)?.dispose();
    devicesChanged();
  });

  String key(LanDevice device, String project, String? thread) =>
      jsonEncode([device.proxyID, device.token, project, thread]);

  static String legacyDraftKey(LanDevice device, String thread) =>
      jsonEncode([device.proxyID, device.token, null, thread]);

  String draftFor(LanDevice device, SessionProject project, String? thread) {
    final scopedKey = key(device, project.id, thread);
    if (thread != null && !project.isDsh && !isCLIProject(project)) {
      final legacy = drafts.remove(legacyDraftKey(device, thread));
      if (legacy != null) drafts.putIfAbsent(scopedKey, () => legacy);
    }
    return drafts[scopedKey] ?? '';
  }

  void devicesChanged() => notifyListeners();

  @override
  void dispose() {
    for (final feed in watches.values) {
      feed.dispose();
    }
    watches.clear();
    super.dispose();
  }
}

typedef DirectConnectionView = ({
  bool hasHosts,
  Future<void> Function()? pair,
  Future<void> Function() refresh,
  VoidCallback? openWatched,
  List<Widget> sections,
});

class DirectConnections extends StatefulWidget {
  const DirectConnections(
    this.store, {
    super.key,
    this.client = const LanClient(),
    required this.builder,
  });

  final LocalState store;
  final LanClient client;
  final Widget Function(BuildContext context, DirectConnectionView direct)
  builder;

  @override
  State<DirectConnections> createState() => _DirectConnectionsState();
}

class _DirectConnectionsState extends State<DirectConnections>
    with WidgetsBindingObserver {
  LocalState get store => widget.store;
  LanClient get client => widget.client;
  final watchListeners = <ui.WatchFeed<LanTransport>, VoidCallback>{};
  bool ready = false;
  Object? failure;
  final checks =
      <String, Future<({int version, String label, String remark})>>{};
  int sourceRefresh = 0;
  late final Timer watchTimer;
  bool foreground = true;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    store.addListener(devicesChanged);
    watchTimer = Timer.periodic(const Duration(seconds: 5), (_) {
      if (foreground) {
        for (final feed in store.watches.values) {
          unawaited(feed.refresh());
        }
      }
    });
    unawaited(restore());
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    foreground = state == AppLifecycleState.resumed;
    if (foreground) {
      for (final feed in store.watches.values) {
        unawaited(feed.refresh(force: true));
      }
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    watchTimer.cancel();
    store.removeListener(devicesChanged);
    for (final entry in watchListeners.entries) {
      entry.key.removeListener(entry.value);
    }
    super.dispose();
  }

  void devicesChanged() => setState(() {});

  Future<void> restore() async {
    try {
      await store.restore();
      ready = true;
    } catch (error) {
      failure = error;
    }
    if (mounted) setState(() {});
  }

  Future<void> pair() async {
    if (!ready) return;
    final paired = await Navigator.of(context).push<LanDevice>(
      MaterialPageRoute(
        builder: (_) => PairingGuide(store.platform, client, store),
      ),
    );
    if (paired != null && mounted) await refresh();
  }

  Future<void> refresh() async {
    setState(() {
      checks.clear();
      sourceRefresh++;
    });
  }

  Future<({int version, String label, String remark})> hostInfo(
    LanDevice device,
  ) async {
    final info = await client.hostInfo(device);
    if (!mounted ||
        !store.devices.any(
          (saved) =>
              saved.token == device.token && saved.origin == device.origin,
        )) {
      return info;
    }
    if (info.version == 2) {
      unawaited(
        watchFeed(LanTransport(client, device, info.version)).refresh(),
      );
    }
    if (device.label != info.label || device.remark != info.remark) {
      await store.updateHostInfo(device, info.label, info.remark);
    }
    return info;
  }

  ui.WatchFeed<LanTransport> watchFeed(LanTransport transport) {
    final feed = store.watches.putIfAbsent(
      transport.device.token,
      () => ui.WatchFeed<LanTransport>(
        (session, method, fields) => session.invoke(method, fields),
        isUnsupported: (error) =>
            error is SessionFailure && error.code == 'METHOD_NOT_SUPPORTED',
      )..useSession(transport),
    );
    watchListeners.putIfAbsent(feed, () {
      void listener() => remindApprovals(transport, feed);
      feed.addListener(listener);
      return listener;
    });
    return feed;
  }

  void remindApprovals(
    LanTransport transport,
    ui.WatchFeed<LanTransport> feed,
  ) {
    if (!mounted || !foreground) return;
    final alerts = feed.takeNewApprovals();
    if (alerts.isEmpty) return;
    final title = context.agmaText('Codex 待授权', 'Codex needs approval');
    final body = context.agmaText(
      '打开 Agma，在关注的会话中查看。',
      'Open Agma to view your watched conversations.',
    );
    for (final row in alerts) {
      unawaited(
        ui.ApprovalNotifications.show(
          '${transport.device.proxyID}/${row.id}',
          title: title,
          body: body,
        ),
      );
    }
    ScaffoldMessenger.of(context).showSnackBar(
      ui.watchApprovalReminder(
        context,
        alerts,
        () => openWatchedFor(transport),
      ),
    );
  }

  Future<void> openWatched() async {
    final device = store.devices.length == 1
        ? store.devices.single
        : await ui.showAgmaSheet<LanDevice>(
            context: context,
            builder: (context) => SafeArea(
              child: ListView(
                shrinkWrap: true,
                children: [
                  for (final device in store.devices)
                    ListTile(
                      title: Text(device.label),
                      onTap: () => Navigator.pop(context, device),
                    ),
                ],
              ),
            ),
          );
    if (device == null || !mounted) return;
    try {
      final version = await client.version(device);
      if (mounted) openWatchedFor(LanTransport(client, device, version));
    } catch (error) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(errorText(error, chinese: context.agmaUsesChinese)),
          ),
        );
      }
    }
  }

  void openWatchedFor(LanTransport transport) {
    final feed = watchFeed(transport);
    unawaited(feed.refresh(force: true));
    Navigator.of(context).push<void>(
      MaterialPageRoute(
        builder: (_) => ui.WatchedChatsScreen<LanTransport>(
          feed: feed,
          failureText: (context, error) =>
              errorText(error, chinese: context.agmaUsesChinese),
          open: (row) => openWatchedConversation(transport, row),
        ),
      ),
    );
  }

  Future<void> openWatchedConversation(
    LanTransport transport,
    ui.WatchedChat row,
  ) async {
    try {
      final (_, projects) = await loadProjectCatalog(client, transport.device);
      final project = projects
          .where((project) => project.id == row.project)
          .firstOrNull;
      if (project == null) throw const SessionFailure('FORBIDDEN');
      if (!mounted) return;
      await Navigator.of(context).push<void>(
        MaterialPageRoute(
          builder: (_) => Conversation(
            store,
            transport,
            project,
            SessionThread(row.id, row.title, row.canSend, status: row.status),
          ),
        ),
      );
    } catch (error) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(errorText(error, chinese: context.agmaUsesChinese)),
          ),
        );
      }
    }
  }

  Future<List<ui.GatewayConnection>> connectionSources(LanDevice device) async {
    final version = await client.version(device);
    if (version == 2) {
      try {
        final connections = await LanTransport(
          client,
          device,
          version,
        ).invoke('connections.list', const {});
        return [
          if (optionalField(connections, 'local_codex_status')
              case final status?)
            ui.GatewayConnection(
              'local-codex',
              'Codex Desktop',
              status: status,
              account: ui.codexAccountLabel(connections['local_codex_account']),
              pendingAccount: ui.codexAccountLabel(
                connections['local_codex_login'],
              ),
            ),
          ...rows(connections, 'connections', ui.GatewayConnection.fromJson),
        ];
      } on SessionFailure catch (error) {
        if (error.code != 'METHOD_NOT_SUPPORTED') rethrow;
      }
    }
    final (_, projects) = await loadProjectCatalog(client, device);
    final sources = <ui.GatewayConnection>[
      if (projects.any((p) => p.isDsh && !isCLIProject(p)))
        const ui.GatewayConnection(
          ui.localHarness,
          'DeepSeek Harness Desktop',
          id: ui.localHarness,
        ),
    ];
    final seen = <(String, String)>{};
    for (final project in projects.where(isCLIProject)) {
      final kind = project.isDsh ? 'deepseek-harness' : 'codex-server';
      final label = project.section;
      if (label.isNotEmpty && seen.add((kind, label))) {
        sources.add(ui.GatewayConnection(kind, label, id: label));
      }
    }
    return sources;
  }

  void open(LanDevice device, ui.GatewayConnection source) =>
      Navigator.of(context).push<void>(
        MaterialPageRoute(
          builder: (_) => Projects(store, client, device, source),
        ),
      );

  Future<void> forget(LanDevice device) async {
    final answer = await ui.showAgmaDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(context.agmaText('移除此设备？', 'Remove this device?')),
        content: Text(
          context.agmaText(
            '电脑端访问授权可在电脑配对管理页撤销。',
            'You can revoke access from the pairing screen on your computer.',
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: Text(context.agmaText('取消', 'Cancel')),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: Text(context.agmaText('移除', 'Remove')),
          ),
        ],
      ),
    );
    if (answer != true || !mounted) return;
    try {
      await store.forget(device);
    } catch (error) {
      failure = error;
    }
    if (mounted) setState(() {});
  }

  Widget hostCard(LanDevice device) =>
      FutureBuilder<({int version, String label, String remark})>(
        future: checks.putIfAbsent(device.token, () => hostInfo(device)),
        builder: (context, snapshot) {
          final name = snapshot.data?.label ?? device.label;
          final codex = ui.GatewayConnection('local-codex', '$name · Codex');
          final revoked =
              snapshot.error is SessionFailure &&
              (snapshot.error! as SessionFailure).code == 'UNAUTHORIZED';
          return ui.ConnectionGroup(
            label: name,
            remark: snapshot.data?.remark ?? device.remark,
            online: snapshot.hasData,
            status: snapshot.connectionState != ConnectionState.done
                ? context.agmaText('检查中', 'Checking')
                : snapshot.hasData
                ? context.agmaText('在线', 'Online')
                : revoked
                ? context.agmaText('已撤销', 'Revoked')
                : context.agmaText('离线', 'Offline'),
            menu: ui.AgmaPopupButton<String>(
              tooltip: context.agmaText('设备设置', 'Device settings'),
              onSelected: (_) => forget(device),
              actions: [
                ui.AgmaAction(
                  'forget',
                  Icons.link_off_rounded,
                  context.agmaText('移除此设备', 'Remove this device'),
                  destructive: true,
                ),
              ],
            ),
            onTap: () => open(device, codex),
            children: ui.RemoteConnections(
              key: ValueKey(device.token),
              read: () => connectionSources(device),
              refresh: sourceRefresh,
              onRetry: revoked ? pair : refresh,
              retryLabel: revoked
                  ? context.agmaText('重新配对', 'Pair again')
                  : null,
              localProjectsName: 'Codex Desktop',
              onLocalProjects: () => open(device, codex),
              onOpenSource: (source) => open(device, source),
              failureMessage: (context, error) =>
                  errorText(error, chinese: context.agmaUsesChinese),
            ),
          );
        },
      );

  @override
  Widget build(BuildContext context) => widget.builder(context, (
    hasHosts: store.devices.isNotEmpty,
    pair: ready ? pair : null,
    refresh: refresh,
    openWatched: store.devices.isEmpty ? null : openWatched,
    sections: <Widget>[
      if (!ready && failure == null) const LinearProgressIndicator(),
      if (failure != null)
        ui.DirectoryNotice(
          text: errorText(failure, chinese: context.agmaUsesChinese),
          onRetry: restore,
        ),
      if (store.devices.isEmpty)
        ui.DirectConnectionsSection(
          hasHosts: false,
          onPair: ready ? pair : null,
          hosts: const SizedBox.shrink(),
        )
      else ...[
        const SizedBox(height: 18),
        ui.ConnectionHostSection(
          title: context.agmaText('已连接的电脑', 'Connected computers'),
          hosts: [
            for (final device in store.devices)
              Padding(
                key: ValueKey(device.token),
                padding: const EdgeInsets.only(bottom: 10),
                child: hostCard(device),
              ),
          ],
        ),
      ],
    ],
  ));
}

/// Setup steps for Agma Proxy in the public repository README.
Uri proxySetupGuide({required bool chinese}) => Uri.https(
  'github.com',
  '/icocoding/agentmate',
).replace(fragment: chinese ? '连接电脑' : '安装本机-proxy');

class PairingGuide extends StatefulWidget {
  const PairingGuide(this.platform, this.client, this.store, {super.key});
  final DevicePlatform platform;
  final LanClient client;
  final LocalState store;

  @override
  State<PairingGuide> createState() => _PairingGuideState();
}

class _PairingGuideState extends State<PairingGuide> {
  bool busy = false;
  String? code;
  Object? failure;

  Future<void> pair(Future<String?> Function() acquire) async {
    if (busy) return;
    setState(() {
      busy = true;
      code = null;
      failure = null;
    });
    try {
      final raw = await acquire();
      if (raw == null || !mounted) return;
      final device = await widget.store.connect(
        widget.client,
        LANInvitation.parse(raw.trim()),
        (value) {
          if (mounted) setState(() => code = value);
        },
      );
      if (mounted) Navigator.pop(context, device);
    } catch (error) {
      if (mounted) setState(() => failure = error);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) => ui.LanPairGuide(
    busy: busy,
    scan: () => pair(widget.platform.scanPairingQR),
    paste: () => pair(
      () => ui.showAgmaDialog<String>(
        context: context,
        builder: (_) => const InvitationDialog(),
      ),
    ),
    verification: code,
    installHelp: () => unawaited(
      widget.platform
          .openMessageLink(proxySetupGuide(chinese: context.agmaUsesChinese))
          .catchError((Object _) {}),
    ),
    error: failure == null
        ? null
        : ui.PairingErrorNotice(
            text: errorText(failure, chinese: context.agmaUsesChinese),
            onRetry: () => pair(widget.platform.scanPairingQR),
          ),
  );
}

class InvitationDialog extends StatefulWidget {
  const InvitationDialog({super.key});
  @override
  State<InvitationDialog> createState() => _InvitationDialogState();
}

class _InvitationDialogState extends State<InvitationDialog> {
  final text = TextEditingController();
  @override
  void dispose() {
    text.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: Text(context.agmaText('粘贴配对链接', 'Paste pairing link')),
    content: TextField(
      controller: text,
      autocorrect: false,
      enableSuggestions: false,
      maxLines: 2,
      decoration: InputDecoration(
        hintText: context.agmaText(
          '粘贴电脑上显示的配对链接',
          'Paste the pairing link shown on the computer',
        ),
      ),
    ),
    actions: [
      TextButton(
        onPressed: () => Navigator.pop(context),
        child: Text(context.agmaText('取消', 'Cancel')),
      ),
      FilledButton(
        onPressed: () => Navigator.pop(context, text.text),
        child: Text(context.agmaText('配对', 'Pair')),
      ),
    ],
  );
}

Future<List<T>> pages<T>(
  SessionTransport transport,
  String method,
  Json args,
  String key,
  T Function(Json) parse, {
  void Function(Json)? onFirstPage,
}) async {
  final collected = <T>[];
  final seen = <String>{};
  String? cursor;
  do {
    final result = await transport.invoke(method, {...args, 'cursor': ?cursor});
    if (cursor == null) onFirstPage?.call(result);
    collected.addAll(rows(result, key, parse));
    cursor = result['next_cursor'] as String?;
  } while (cursor != null &&
      cursor.isNotEmpty &&
      seen.add(cursor) &&
      seen.length < 30);
  return collected;
}

bool isCLIProject(SessionProject project) => project.id.startsWith('cli-');

Future<(LanTransport, List<SessionProject>)> loadProjectCatalog(
  LanClient client,
  LanDevice device,
) async {
  final version = await client.version(device);
  final transport = LanTransport(client, device, version);
  return (
    transport,
    await pages(
      transport,
      'projects.list',
      const {},
      'projects',
      SessionProject.parse,
    ),
  );
}

class Projects extends StatefulWidget {
  const Projects(
    this.store,
    this.client,
    this.device,
    this.source, {
    super.key,
  });
  final LocalState store;
  final LanClient client;
  final LanDevice device;
  final ui.GatewayConnection source;
  @override
  State<Projects> createState() => _ProjectsState();
}

class _ProjectsState extends State<Projects> {
  late Future<(LanTransport, List<SessionProject>)> data = load();

  Future<(LanTransport, List<SessionProject>)> load() async {
    final (transport, catalog) = await loadProjectCatalog(
      widget.client,
      widget.device,
    );
    final source = widget.source;
    bool matches(SessionProject project) => switch (source.kind) {
      'local-codex' => !project.isDsh && !isCLIProject(project),
      ui.localHarness => project.isDsh && !isCLIProject(project),
      'codex-server' =>
        !project.isDsh &&
            isCLIProject(project) &&
            (project.sourceID == null
                ? project.section == source.label
                : project.sourceID == source.id),
      'deepseek-harness' =>
        project.isDsh &&
            isCLIProject(project) &&
            (project.sourceID == null
                ? project.section == source.label
                : project.sourceID == source.id),
      _ => false,
    };
    return (transport, catalog.where(matches).toList());
  }

  void refresh() {
    final next = load();
    setState(() {
      data = next;
    });
  }

  Future<void> openProject(
    LanTransport transport,
    SessionProject project,
  ) async {
    await Navigator.of(context).push<void>(
      MaterialPageRoute(
        builder: (_) => Threads(
          widget.store,
          transport,
          project,
          sourceLabel: widget.source.label,
        ),
      ),
    );
    if (mounted) refresh();
  }

  @override
  Widget build(BuildContext context) => FutureBuilder(
    future: data,
    builder: (context, snapshot) {
      final loading = snapshot.connectionState != ConnectionState.done;
      final current = snapshot.data;
      final remote = widget.source.kind != 'local-codex';
      final sections = <String, List<SessionProject>>{};
      for (final project in current?.$2 ?? const <SessionProject>[]) {
        sections.putIfAbsent(project.section, () => []).add(project);
      }
      return ui.ProjectDirectoryPage(
        title: ui.ProjectTitle(
          widget.source.label,
          loading: loading,
          errorCode: snapshot.error is SessionFailure
              ? (snapshot.error as SessionFailure).code
              : snapshot.hasError
              ? 'BAD_RESPONSE'
              : null,
        ),
        actions: [
          if (widget.source.kind == ui.localHarness ||
              widget.source.kind == 'deepseek-harness')
            const ui.HarnessBalanceAction(),
          if (!remote)
            ui.DirectoryConnectionActions(
              onRefresh: refresh,
              onLeave: () => Navigator.maybePop(context),
            ),
        ],
        onRefresh: () async {
          refresh();
          try {
            await data;
          } catch (_) {}
        },
        rows: [
          if (loading) const LinearProgressIndicator(),
          if (snapshot.hasError)
            ui.DirectoryNotice(
              text: errorText(snapshot.error, chinese: context.agmaUsesChinese),
              onRetry: refresh,
            ),
          if (!loading && current != null) ...[
            if (current.$1.version == 1)
              ListTile(
                leading: Icon(Icons.system_update_alt),
                title: Text(
                  context.agmaText(
                    '请更新电脑端 Proxy 以启用发送和新建',
                    'Update Agma Proxy to send messages and start conversations',
                  ),
                ),
              ),
            if (sections.isEmpty)
              ui.EmptyStateNotice(
                icon: Icons.folder_off_outlined,
                title: context.agmaText(
                  '还没有已授权项目',
                  'No authorized projects yet',
                ),
                body: context.agmaText(
                  '请在电脑上的 Agma 本机控制台里授权项目。',
                  'Authorize projects in the Agma console on your computer.',
                ),
              ),
            if (remote)
              for (final project in current.$2)
                ui.ProjectTile(
                  project.title,
                  remote: true,
                  subtitle:
                      widget.source.kind == ui.localHarness &&
                          !project.canCreate
                      ? context.agmaText(
                          '已禁止新建会话',
                          'New conversations disabled',
                        )
                      : null,
                  onTap: () => openProject(current.$1, project),
                )
            else
              for (final section in ui.orderedProjectSections(sections.keys))
                ui.ProjectSection(
                  section,
                  children: [
                    for (final project in sections[section]!)
                      ui.ProjectTile(
                        project.title,
                        onTap: () => openProject(current.$1, project),
                      ),
                  ],
                ),
          ],
        ],
      );
    },
  );
}

class Threads extends StatefulWidget {
  const Threads(
    this.store,
    this.transport,
    this.project, {
    super.key,
    this.sourceLabel,
  });
  final LocalState store;
  final LanTransport transport;
  final SessionProject project;
  final String? sourceLabel;
  @override
  State<Threads> createState() => _ThreadsState();
}

class _ThreadsState extends State<Threads> {
  late var threads = load();

  Future<({List<SessionThread> rows, bool canCreate})> load() async {
    final project = widget.project;
    var canCreate = widget.transport.version == 2 && project.canCreate;
    final items = await pages(
      widget.transport,
      'threads.list',
      {'project_id': project.id},
      'threads',
      SessionThread.parse,
      onFirstPage: (reply) {
        if (widget.transport.version != 2 ||
            isCLIProject(project) ||
            !reply.containsKey('workspaces')) {
          return;
        }
        canCreate = rows(
          reply,
          'workspaces',
          (row) => field(row, 'id'),
        ).contains(project.id);
      },
    );
    return (rows: items, canCreate: canCreate);
  }

  Future<void> open(SessionThread? thread, {bool? canCreate}) async {
    await Navigator.push<void>(
      context,
      MaterialPageRoute(
        builder: (_) => Conversation(
          widget.store,
          widget.transport,
          widget.project,
          thread,
          sourceLabel: widget.sourceLabel,

          canCreate: canCreate,
        ),
      ),
    );
    if (mounted) refresh();
  }

  void refresh() {
    final next = load();
    setState(() {
      threads = next;
    });
  }

  @override
  Widget build(BuildContext context) => FutureBuilder(
    future: threads,
    builder: (context, snapshot) {
      final pending = widget.store.pending.containsKey(
        widget.store.key(widget.transport.device, widget.project.id, null),
      );
      final loading = snapshot.connectionState != ConnectionState.done;
      final canCreate = !loading && (snapshot.data?.canCreate ?? false);
      return ui.ProjectDirectoryPage(
        title: ui.ProjectTitle(
          widget.project.title,
          loading: loading,
          errorCode: snapshot.error is SessionFailure
              ? (snapshot.error as SessionFailure).code
              : snapshot.hasError
              ? 'BAD_RESPONSE'
              : null,
        ),
        footer: widget.transport.version == 2
            ? ui.StartConversationButton(
                onPressed: pending || canCreate && !snapshot.hasError
                    ? () => open(null, canCreate: canCreate)
                    : null,
                pending: pending,
                unavailable: !loading && !snapshot.hasError
                    ? context.agmaText(
                        '本机 Proxy 尚未允许在这个项目开启新会话。',
                        'This Proxy does not allow new conversations in the project.',
                      )
                    : null,
              )
            : null,
        onRefresh: () async {
          refresh();
          try {
            await threads;
          } catch (_) {}
        },
        rows: [
          if (loading) const LinearProgressIndicator(),
          if (snapshot.hasError)
            ui.DirectoryNotice(
              text: errorText(snapshot.error, chinese: context.agmaUsesChinese),
              onRetry: refresh,
            ),
          if (!loading && snapshot.data != null) ...[
            if (snapshot.data!.rows.isEmpty)
              ui.EmptyStateNotice(
                icon: Icons.forum_outlined,
                title: context.agmaText(
                  '还没有可显示的会话',
                  'No conversations to show yet',
                ),
                body: widget.project.isDsh || isCLIProject(widget.project)
                    ? context.agmaText(
                        '可以在下方开启新会话。',
                        'Start a new conversation below.',
                      )
                    : context.agmaText(
                        '这里只显示电脑已授权的会话。可以在电脑的本机控制台里授权，或在下方开启新会话。',
                        'Only conversations your computer has shared appear here. Share them in the console on your computer, or start a new conversation below.',
                      ),
              ),
            for (final thread in snapshot.data!.rows)
              ui.ThreadTile(
                thread.title,
                remote: widget.project.isDsh || isCLIProject(widget.project),
                subtitle: [
                  if (thread.updatedAt case final time?)
                    ui.agmaDisplayTime(context, time),
                  if (!thread.canSend) context.agmaText('只读', 'Read only'),
                ].join(' · '),
                trailing: ui.ThreadStatus(thread.status, unread: thread.unread),
                onTap: () => open(thread),
              ),
          ],
        ],
      );
    },
  );
}

class Conversation extends StatefulWidget {
  const Conversation(
    this.store,
    this.transport,
    this.project,
    this.initialThread, {
    this.sourceLabel,
    this.canCreate,
    super.key,
  });
  final LocalState store;
  final LanTransport transport;
  final SessionProject project;
  final SessionThread? initialThread;
  final String? sourceLabel;
  final bool? canCreate;
  @override
  State<Conversation> createState() => _ConversationState();
}

class _ConversationState extends State<Conversation> {
  ui.WatchFeed<LanTransport>? get watch =>
      widget.transport.version == 2 &&
          !widget.project.isDsh &&
          !isCLIProject(widget.project)
      ? widget.store.watches[widget.transport.device.token]
      : null;

  Future<void> toggleWatch(SessionThread thread) async {
    final feed = watch;
    if (feed == null) return;
    final enabled = feed.find(thread.id) == null;
    try {
      await feed.setFollowing(thread.id, enabled, project: widget.project.id);
      if (enabled) unawaited(ui.ApprovalNotifications.requestPermission());
      if (!mounted) return;
      setState(() {});
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            enabled
                ? context.agmaText('已关注会话', 'Watching conversation')
                : context.agmaText('已取消关注', 'Conversation unwatched'),
          ),
        ),
      );
    } catch (error) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            error is SessionFailure && error.code == 'METHOD_NOT_SUPPORTED'
                ? ui.watchUnavailableText(context)
                : errorText(error, chinese: context.agmaUsesChinese),
          ),
        ),
      );
    }
  }

  late SessionThread? thread = widget.initialThread;
  late final input = TextEditingController(
    text: widget.store.draftFor(
      widget.transport.device,
      widget.project,
      thread?.id,
    ),
  );
  final scroll = ScrollController();
  final traceScroll = ScrollController();
  final traceRevision = ValueNotifier(0);
  final traceDetails = <String, TimelineStep>{};
  var historyMethod = 'threads.read_progress';
  final composerFocus = FocusNode();
  bool unread = false;
  late final Timer polling;
  final messages = <String, SessionMessage>{};
  Json? harnessUsage;
  String? older;
  Object? failure;
  String? notice;
  bool sending = false;
  bool reading = false;
  int interactionCount = 0;
  final attachments = <DraftAttachment>[];
  bool picking = false;
  String? selectedModel, selectedReasoning;
  ui.CodexPermission? selectedPermission;
  String? selectedDshPermission;
  final queue = <QueuedText>[];
  String? activeTurn;
  String? get draftSteerTurn => widget.store.draftTurns[draftKey];
  set draftSteerTurn(String? value) {
    if (value == null) {
      widget.store.draftTurns.remove(draftKey);
    } else {
      widget.store.draftTurns[draftKey] = value;
    }
  }

  QueueConversion? get conversion => widget.store.conversions[draftKey];
  bool supportsQueue = false;
  bool supportsSteer = false;
  bool supportsStop = false;
  bool stopping = false;
  String? stoppingTurn;

  bool get canStop => canWrite && supportsStop && activeTurn != null;
  bool get stopEnabled => canStop && !stopping && activeTurn != stoppingTurn;
  bool queueSelected = false;
  QueuedText? editing;
  String? normalDraft;
  bool workingQueue = false;

  bool get isSteering => draftSteerTurn != null;
  bool get canSteer =>
      activeTurn != null && (!widget.project.isDsh || supportsSteer);
  bool get usesDesktopSettings => widget.project.isDsh && supportsQueue;
  bool get requiresMode =>
      activeTurn != null ||
      usesDesktopSettings ||
      const {
        'running',
        'desktop',
        'approval',
        'input',
      }.contains(thread?.status);
  bool get readyToSend =>
      conversion == null &&
      (editing != null ||
          (isSteering
              ? canSteer && activeTurn == draftSteerTurn
              : !requiresMode || supportsQueue));
  Json get scope => {
    'project_id': widget.project.id,
    if (thread case final current?) 'thread_id': current.id,
  };

  String get draftKey =>
      widget.store.key(widget.transport.device, widget.project.id, thread?.id);
  PendingText? get pending => widget.store.pending[draftKey];
  bool get canWrite =>
      widget.transport.version == 2 &&
      (thread?.canSend ?? widget.canCreate ?? widget.project.canCreate);

  @override
  void initState() {
    super.initState();
    unawaited(load());
    if (pending != null) unawaited(send(recover: true));
    unawaited(refreshQueue());
    if (conversion != null) unawaited(steerQueued());
    polling = Timer.periodic(const Duration(seconds: 3), (_) {
      unawaited(load(quiet: true));
      unawaited(refreshQueue());
    });
  }

  @override
  void dispose() {
    polling.cancel();
    scroll.dispose();
    traceScroll.dispose();
    traceRevision.dispose();
    composerFocus.dispose();
    input.dispose();
    super.dispose();
  }

  Future<void> load({bool earlier = false, bool quiet = false}) async {
    final selected = thread;
    if (selected == null || reading || (earlier && older == null)) return;
    reading = true;
    traceRevision.value++;
    try {
      final request = {
        'thread_id': selected.id,
        'project_id': widget.project.id,
        if (earlier) 'older_cursor': older,
      };
      Json result;
      try {
        result = await widget.transport.invoke(historyMethod, request);
      } on SessionFailure catch (error) {
        if (historyMethod == 'threads.read' ||
            error.code != 'METHOD_NOT_SUPPORTED' ||
            earlier) {
          rethrow;
        }
        historyMethod = 'threads.read';
        result = await widget.transport.invoke(historyMethod, request);
      }
      final remote = SessionThread.parse(object(result['thread']));
      if (remote.id != selected.id) throw const SessionFailure('BAD_RESPONSE');
      final page = rows(result, 'items', SessionMessage.parse);
      final execution = result['execution'];
      final dshRun = widget.project.isDsh && execution != null
          ? object(execution)
          : null;
      if (!mounted || thread?.id != selected.id) return;
      final first = messages.isEmpty;
      setState(() {
        thread = remote;
        interactionCount = optionalCount(result, 'interaction_count') ?? 0;
        if (widget.project.isDsh) {
          final usage = result['harness_usage'];
          harnessUsage = usage is Json ? usage : null;
          final turn = dshRun == null ? null : optionalField(dshRun, 'turn_id');
          final canQueue = dshRun?['can_queue'] == true;
          if (activeTurn != turn || supportsQueue != canQueue) {
            queueSelected = canQueue;
          }
          activeTurn = turn;
          supportsQueue = canQueue;
          supportsSteer = dshRun?['can_steer'] == true;
          supportsStop = dshRun?['can_stop'] == true;
        }
        if (earlier) {
          final loaded = {for (final m in page) m.id: m, ...messages};
          messages
            ..clear()
            ..addAll(loaded);
        } else {
          if (!first &&
              scroll.hasClients &&
              scroll.offset > 84 &&
              page.any((message) => !messages.containsKey(message.id))) {
            unread = true;
          }
          for (final m in page) {
            messages[m.id] = m;
          }
        }
        if (first || earlier) older = result['older_cursor'] as String?;
        if (!quiet) failure = null;
      });
      if (first) _rememberConversation(remote);
    } catch (error) {
      if (mounted && !quiet) setState(() => failure = error);
    } finally {
      reading = false;
      if (mounted) traceRevision.value++;
    }
  }

  void _rememberConversation(SessionThread selected) {
    final page = widget;
    final device = page.transport.device;
    final key = page.store.key(device, page.project.id, selected.id);
    ui.AgmaWorkspace.of(context)?.remember(
      context,
      id: (page.store, device.proxyID, page.project.id, selected.id),
      title: selected.title,
      source: [device.label, page.project.title].join(' · '),
      available: () => page.store.devices.any(
        (saved) => saved.token == device.token && saved.origin == device.origin,
      ),
      hasDraft: () => page.store.drafts[key]?.isNotEmpty == true,
      reopen: (_) => Conversation(
        page.store,
        page.transport,
        page.project,
        selected,
        sourceLabel: page.sourceLabel,
      ),
    );
  }

  Future<void> saveDraft(String value) async {
    if (editing != null) return;
    widget.store.drafts[draftKey] = value;
    try {
      await widget.store.save();
    } catch (error) {
      if (mounted) setState(() => failure = error);
    }
  }

  bool get supportsAttachments =>
      !widget.project.isDsh && !isCLIProject(widget.project);

  bool get attachmentEnabled =>
      supportsAttachments &&
      canWrite &&
      pending == null &&
      !sending &&
      !picking &&
      editing == null &&
      conversion == null &&
      !workingQueue;

  Future<void> pickAttachment(bool photo) async {
    if (!attachmentEnabled) return;
    setState(() {
      picking = true;
      failure = null;
    });
    try {
      final file = await widget.store.platform.pickAttachment(photo: photo);
      if (!mounted || file == null) return;
      if (attachments.length >= DraftAttachment.countLimit ||
          attachments.fold(
                file.bytes.length,
                (size, item) => size + item.bytes.length,
              ) >
              DraftAttachment.sizeLimit) {
        throw const SessionFailure('ATTACHMENT_SIZE');
      }
      setState(() => attachments.add(file));
    } catch (error) {
      if (mounted) setState(() => failure = error);
    } finally {
      if (mounted) setState(() => picking = false);
    }
  }

  Future<void> uploadAttachment(
    PendingText action,
    DraftAttachment file,
  ) async {
    const chunkSize = 48 * 1024;
    var offset = 0;
    while (offset < file.bytes.length) {
      final end = min(offset + chunkSize, file.bytes.length);
      final reply = await widget.transport.invoke('attachments.put', {
        'project_id': action.project,
        'thread_id': ?action.thread,
        'upload_id': file.id,
        'file_name': file.name,
        'file_size': file.bytes.length,
        'offset': offset,
        'chunk': base64Encode(Uint8List.sublistView(file.bytes, offset, end)),
      });
      final next = reply['next_offset'];
      if (next is! int || next < end || next > file.bytes.length) {
        throw const SessionFailure('BAD_RESPONSE');
      }
      offset = next;
    }
  }

  Widget attachmentMenu() => ui.ConversationAttachmentMenu(
    onSelected: attachmentEnabled ? pickAttachment : null,
  );

  Widget attachmentChips() => ui.ConversationAttachmentChips(
    files: attachments,
    remove: attachmentEnabled
        ? (file) => setState(() => attachments.remove(file))
        : null,
  );

  Future<void> send({bool recover = false}) async {
    if (editing != null && !recover) {
      await changeQueue(editing!, 'edit');
      return;
    }
    if (sending ||
        picking ||
        (!recover && (!canWrite || pending != null || !readyToSend))) {
      return;
    }
    final store = widget.store;
    final key = draftKey;
    final files = recover
        ? const <DraftAttachment>[]
        : List<DraftAttachment>.of(attachments);
    final inheritSettings = isSteering || usesDesktopSettings;
    final action = recover
        ? pending
        : PendingText.begin(
            widget.project.id,
            thread?.id,
            input.text,
            model: inheritSettings ? null : selectedModel,
            reasoning: inheritSettings ? null : selectedReasoning,
            permission: isSteering
                ? null
                : selectedDshPermission ?? selectedPermission?.name,
            steerTurn: null,
            attachments: files.map((file) => file.id).toList(),
          );
    if (action == null ||
        (action.text.trim().isEmpty && action.attachments.isEmpty)) {
      return;
    }
    if (!recover && !isMessageTextValid(action.text)) {
      setState(() {
        failure = const SessionFailure('MESSAGE_TOO_LONG');
        notice = null;
      });
      return;
    }
    setState(() {
      sending = true;
      failure = null;
      notice = null;
    });
    try {
      for (final file in files) {
        await uploadAttachment(action, file);
      }
      store.pending[key] = action;
      try {
        await store.save();
      } catch (_) {
        if (!recover) store.pending.remove(key);
        rethrow;
      }
      final receipt = await action.deliver(widget.transport, recover: recover);
      if (receipt.threadID != null &&
          action.thread != null &&
          receipt.threadID != action.thread) {
        throw const SessionFailure('BAD_RESPONSE');
      }
      if (receipt.state == 'uncertain') {
        if (mounted) {
          setState(
            () => notice = context.agmaText(
              'Codex 的处理结果待核实。草稿和请求编号已保留。',
              'The Codex result is pending verification. Your draft and request ID were saved.',
            ),
          );
        }
        return;
      }
      final nextID = receipt.threadID;
      final moves = action.createsThread && nextID != null;
      final nextKey = moves
          ? store.key(widget.transport.device, widget.project.id, nextID)
          : key;
      final before = Map<String, String>.of(store.drafts);
      final previousTurn = store.draftTurns[key];
      store.pending.remove(key);
      if (receipt.accepted) {
        store.drafts.remove(key);
        store.draftTurns.remove(key);
      } else if (moves) {
        store.drafts.remove(key);
        store.drafts[nextKey] = action.text;
      }
      try {
        await store.save();
      } catch (_) {
        store.pending[key] = action;
        if (previousTurn != null) store.draftTurns[key] = previousTurn;
        for (final changed in {key, nextKey}) {
          if (before[changed] case final old?) {
            store.drafts[changed] = old;
          } else {
            store.drafts.remove(changed);
          }
        }
        rethrow;
      }
      if (!mounted) return;
      setState(() {
        if (moves) {
          thread = SessionThread(
            nextID,
            context.agmaText('新会话', 'New conversation'),
            false,
          );
        }
        if (receipt.accepted) {
          selectedModel = null;
          selectedReasoning = null;
          selectedPermission = null;
          selectedDshPermission = null;
          draftSteerTurn = null;
          queueSelected = false;
          attachments.clear();
          input.clear();
        }
        notice = switch (receipt.state) {
          'queued' =>
            widget.project.isDsh
                ? context.agmaText(
                    '已进入 DSH Desktop 队列',
                    'Added to the DSH Desktop queue',
                  )
                : context.agmaText('已进入 Codex 队列', 'Added to the Codex queue'),
          'steered' => context.agmaText('已引导当前执行', 'Sent to the current turn'),
          'submitted' =>
            context.agmaUsesChinese
                ? '已提交给 ${widget.project.hostName}'
                : 'Submitted to ${widget.project.hostName}',
          'has_reply' => null,
          'interrupted' => context.agmaText('已停止执行', 'Execution stopped'),
          'created' => context.agmaText(
            '已创建会话。首条消息未发送，草稿已转到此会话。',
            'Conversation created. The first message was not sent. Your draft was moved to this conversation.',
          ),
          'failed' when receipt.errorCode != null => errorText(
            SessionFailure(receipt.errorCode!),
            chinese: context.agmaUsesChinese,
          ),
          _ => context.agmaText(
            '本次提交失败，草稿已保留。',
            'Submission failed. Your draft was saved.',
          ),
        };
      });
      await load();
      await refreshQueue();
      if (receipt.accepted && mounted) {
        latest();
        if (failure == null &&
            const {
              'submitted',
              'queued',
              'steered',
              'has_reply',
            }.contains(receipt.state)) {
          setState(() => notice = null);
        }
      }
    } catch (error) {
      if (mounted) setState(() => failure = error);
    } finally {
      if (mounted) setState(() => sending = false);
    }
  }

  Widget pendingAction() => TextButton(
    onPressed: sending ? null : () => send(recover: true),
    child: Text(context.agmaText('查询原请求状态', 'Check original request')),
  );

  Widget banners({bool showRecovery = true}) => Column(
    mainAxisSize: MainAxisSize.min,
    children: [
      if (notice != null)
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 2, 16, 4),
          child: Semantics(liveRegion: true, child: Text(notice!)),
        ),
      if (failure != null)
        Padding(
          padding: const EdgeInsets.fromLTRB(12, 2, 12, 4),
          child: ui.DirectoryNotice(
            text: errorText(failure, chinese: context.agmaUsesChinese),
            onRetry: sending || pending == null
                ? null
                : () => send(recover: true),
          ),
        ),
      if (conversion != null)
        TextButton(
          onPressed: workingQueue ? null : steerQueued,
          child: Text(
            context.agmaText(
              '核对排队消息转为引导',
              'Review before steering with this queued message',
            ),
          ),
        ),
      if (pending case final action? when !sending) ...[
        ExpansionTile(
          title: Text(context.agmaText('详情', 'Details')),
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
              child: Semantics(
                liveRegion: true,
                child: SelectableText(action.id),
              ),
            ),
          ],
        ),
        if (showRecovery) pendingAction(),
      ],
    ],
  );

  Future<Json> settings(String method) async {
    try {
      return await widget.transport.invoke(method, {
        ...scope,
        if (method == 'reasoning.list' && selectedModel != null)
          'model': selectedModel,
      });
    } on SessionFailure catch (error) {
      throw _SettingsFailure(error);
    }
  }

  final dshPermissions = <ui.ChatPermission, String>{};

  Widget permissionPicker({bool creating = false}) => ui.PermissionPicker(
    harness: widget.project.isDsh,
    compact: true,
    creating: creating,
    steering: isSteering,
    selected: widget.project.isDsh
        ? ui.ChatPermission.fromDSH(selectedDshPermission)
        : selectedPermission == null
        ? null
        : ui.ChatPermission.values.byName(selectedPermission!.name),
    load: () async {
      final catalog = await settings('permissions.list');
      if (!widget.project.isDsh || catalog.containsKey('available')) {
        return catalog;
      }
      dshPermissions.clear();
      for (final option in rows(catalog, 'options', (row) => row)) {
        final id = field(option, 'id');
        if (ui.ChatPermission.fromDSH(id) case final mode?) {
          dshPermissions[mode] = id;
        }
      }
      return {
        ...catalog,
        'available': {
          for (final mode in dshPermissions.keys) mode.wireValue: true,
        },
      };
    },
    onChanged: sending || pending != null || !canWrite
        ? null
        : (mode) => setState(() {
            if (widget.project.isDsh) {
              selectedDshPermission = mode == null
                  ? null
                  : dshPermissions[mode] ?? mode.wireValue;
            } else {
              selectedPermission = mode == null
                  ? null
                  : ui.CodexPermission.values.byName(mode.name);
            }
          }),
  );

  Widget modelPicker({required bool creating}) => ModelPicker(
    alignment: widget.project.isDsh
        ? AlignmentDirectional.centerStart
        : AlignmentDirectional.centerEnd,
    compact: widget.project.isDsh ? !creating : false,
    harness: widget.project.isDsh,
    creating: creating,
    steering: isSteering || usesDesktopSettings,
    current: thread?.model,
    selected: selectedModel,
    load: () => settings('models.list'),
    onChanged: sending || pending != null || !canWrite
        ? null
        : (model) => setState(() {
            if (selectedModel != model) selectedReasoning = null;
            selectedModel = model;
          }),
  );

  Widget reasoningPicker() => ui.ReasoningPicker(
    iconOnly: false,
    current: selectedModel == null || usesDesktopSettings
        ? thread?.reasoning
        : null,
    selected: usesDesktopSettings ? null : selectedReasoning,
    load: () => settings('reasoning.list'),
    onChanged:
        sending ||
            pending != null ||
            !canWrite ||
            isSteering ||
            usesDesktopSettings
        ? null
        : (value) => setState(() => selectedReasoning = value),
  );

  Future<void> refreshQueue() async {
    final id = thread?.id;
    if (widget.project.isDsh || !canWrite || id == null || workingQueue) return;
    try {
      final data = await widget.transport.invoke('messages.queue', scope);
      if (!mounted || thread?.id != id || workingQueue) return;
      final next = optionalField(data, 'active_turn');
      setState(() {
        final stopped = stoppingTurn;
        if (stopped != null && next != stopped) {
          notice = next == null
              ? context.agmaText('已停止执行。', 'Execution stopped.')
              : context.agmaText('原执行已结束。', 'The original run has ended.');
          stoppingTurn = null;
        }
        if (activeTurn != next) {
          queueSelected = next != null;
          if (draftSteerTurn != null && draftSteerTurn != next) {
            draftSteerTurn = null;
          }
        } else if (next != null && !isSteering) {
          queueSelected = true;
        }
        activeTurn = next;
        supportsQueue = data['supports_queue'] == true;
        supportsStop = data['can_stop'] == true;
        queue
          ..clear()
          ..addAll(rows(data, 'items', QueuedText.parse));
      });
    } on SessionFailure {
      // The next poll refreshes the queue on reconnection.
    }
  }

  void startEdit(QueuedText item) {
    setState(() {
      normalDraft = input.text;
      editing = item;
      failure = null;
      input.value = TextEditingValue(
        text: item.text,
        selection: TextSelection.collapsed(offset: item.text.length),
      );
    });
    composerFocus.requestFocus();
  }

  void finishEdit() {
    setState(() {
      editing = null;
      input.text = normalDraft ?? '';
      normalDraft = null;
      failure = null;
    });
    composerFocus.unfocus();
  }

  Future<void> changeQueue(QueuedText item, String action) async {
    if (workingQueue ||
        sending ||
        (action == 'edit' && input.text.trim().isEmpty)) {
      return;
    }
    if (action == 'edit' && !isMessageTextValid(input.text)) {
      setState(() => failure = const SessionFailure('MESSAGE_TOO_LONG'));
      return;
    }
    setState(() {
      workingQueue = true;
      failure = null;
    });
    try {
      await widget.transport.invoke('messages.queue', {
        ...scope,
        'request_id': item.id,
        'decision': action,
        if (action == 'edit') 'text': input.text,
      });
      if (mounted && action == 'edit') finishEdit();
    } catch (error) {
      if (mounted) setState(() => failure = error);
    } finally {
      if (mounted) {
        setState(() => workingQueue = false);
        unawaited(refreshQueue());
      }
    }
  }

  Future<void> steerQueued([QueuedText? item]) async {
    if (workingQueue || sending || editing != null) return;
    final store = widget.store;
    final key = draftKey;
    final desktopTurn = item?.desktopTurn;
    final target = desktopTurn ?? activeTurn;
    final pendingChange =
        conversion ??
        (item != null && item.canEdit && target != null
            ? QueueConversion(
                item.id,
                item.text,
                target,
                desktop: desktopTurn != null,
              )
            : null);
    if (pendingChange == null) return;
    setState(() {
      workingQueue = true;
      failure = null;
      store.conversions[key] = pendingChange;
    });
    try {
      await store.save();
      final pendingSteer = store.pending[key];
      if (!pendingChange.desktop &&
          pendingSteer != null &&
          pendingSteer.steerTurn == pendingChange.turn) {
        final steered = await pendingSteer.deliver(
          widget.transport,
          recover: true,
        );
        if (steered.threadID != thread?.id || steered.state != 'steered') {
          throw const SessionFailure('BAD_RESPONSE');
        }
        store.pending.remove(key);
        store.conversions.remove(key);
        await store.save();
        if (mounted) {
          setState(() => notice = null);
          unawaited(load(quiet: true));
        }
        return;
      }
      final reply = await widget.transport.invoke('messages.queue', {
        ...scope,
        'request_id': pendingChange.id,
        'decision': pendingChange.desktop ? 'steer' : 'withdraw',
        'turn_id': pendingChange.turn,
      });
      final receipt = TextReceipt.parse(reply, pendingChange.id);
      final expected = pendingChange.desktop ? 'steered' : 'withdrawn';
      if (receipt.threadID != thread?.id || receipt.state != expected) {
        throw const SessionFailure('BAD_RESPONSE');
      }
      if (pendingChange.desktop) {
        store.conversions.remove(key);
        try {
          await store.save();
        } catch (_) {
          store.conversions[key] = pendingChange;
          rethrow;
        }
        if (mounted) {
          setState(() => notice = null);
          unawaited(load(quiet: true));
        }
        return;
      }
      final action = PendingText.begin(
        widget.project.id,
        thread?.id,
        pendingChange.text,
        steerTurn: pendingChange.turn,
      );
      store.pending[key] = action;
      try {
        await store.save();
      } catch (_) {
        store.pending.remove(key);
        rethrow;
      }
      final steered = await action.deliver(widget.transport, recover: false);
      if (steered.threadID != thread?.id || steered.state != 'steered') {
        throw const SessionFailure('BAD_RESPONSE');
      }
      store.pending.remove(key);
      store.conversions.remove(key);
      try {
        await store.save();
      } catch (_) {
        store.pending[key] = action;
        store.conversions[key] = pendingChange;
        rethrow;
      }
      if (mounted) {
        setState(() => notice = null);
        unawaited(load(quiet: true));
      }
    } on SessionFailure catch (error) {
      if (error.fromHost &&
          (error.code == 'TURN_CHANGED' ||
              (pendingChange.desktop &&
                  const {
                    'QUEUE_STEER_UNAVAILABLE',
                    'QUEUE_MESSAGE_MOVED',
                    'REQUEST_NOT_FOUND',
                  }.contains(error.code)))) {
        store.conversions.remove(key);
        await store.save();
      }
      if (mounted) setState(() => failure = error);
    } catch (error) {
      if (mounted) setState(() => failure = error);
    } finally {
      if (mounted) {
        setState(() => workingQueue = false);
        unawaited(refreshQueue());
      }
    }
  }

  Future<void> selectSendMode({String? turn, bool queue = false}) async {
    setState(() {
      draftSteerTurn = turn;
      queueSelected = queue;
    });
    try {
      await widget.store.save();
    } catch (error) {
      if (mounted) setState(() => failure = error);
    }
  }

  Widget sendModes() => ValueListenableBuilder<TextEditingValue>(
    valueListenable: input,
    builder: (context, value, child) {
      if (value.text.trim().isEmpty && attachments.isEmpty) {
        return const SizedBox.shrink();
      }
      if (!requiresMode && !isSteering) {
        return const SizedBox.shrink();
      }
      if (isSteering && (!canSteer || activeTurn != draftSteerTurn)) {
        return Row(
          children: [
            Expanded(
              child: Text(
                context.agmaText(
                  '原轮次已无法引导',
                  'The previous turn can no longer be steered',
                ),
              ),
            ),
            TextButton(
              onPressed: sending ? null : () => selectSendMode(),
              child: Text(context.agmaText('更改发送方式', 'Change send mode')),
            ),
          ],
        );
      }
      return ui.ConversationSendModes(
        steering: isSteering,
        queued: !isSteering && (!requiresMode || supportsQueue),
        canSteer: canSteer,
        canQueue: supportsQueue || !requiresMode,
        onSteer: sending
            ? null
            : (selected) => selectSendMode(turn: selected ? activeTurn : null),
        onQueue: sending ? null : (_) => selectSendMode(queue: true),
      );
    },
  );

  Future<void> openLink(Uri uri) => widget.store.platform.openMessageLink(uri);

  Future<ui.FilePreviewData> readFile(String method, Json fields) async {
    final bytes = BytesBuilder(copy: false);
    String? cursor, name, mime;
    int? size;
    do {
      final data = await invokeDisplayed(method, {
        ...scope,
        ...fields,
        'offset': bytes.length,
        'cursor': ?cursor,
      });
      final newSize = data['size'];
      final newName = field(data, 'name');
      final newMime = field(data, 'mime');
      if (newSize is! int ||
          newSize < 0 ||
          newSize > 12 * 1024 * 1024 ||
          data['offset'] != bytes.length ||
          (size != null &&
              (size != newSize || name != newName || mime != newMime))) {
        throw const SessionFailure('BAD_RESPONSE');
      }
      final encoded = data['data'];
      if (encoded is! String || encoded.length > 128 * 1024) {
        throw const SessionFailure('BAD_RESPONSE');
      }
      final chunk = base64Decode(encoded);
      cursor = optionalField(data, 'next_cursor');
      final next = bytes.length + chunk.length;
      if (next > newSize ||
          (cursor == null
              ? next != newSize
              : chunk.isEmpty || next >= newSize)) {
        throw const SessionFailure('BAD_RESPONSE');
      }
      bytes.add(chunk);
      size = newSize;
      name = newName;
      mime = newMime;
    } while (cursor != null);
    return (name: name, mime: mime, bytes: bytes.takeBytes());
  }

  Future<Json> invokeDisplayed(String method, Json fields) async {
    try {
      return await widget.transport.invoke(method, fields);
    } on SessionFailure catch (error) {
      throw _SettingsFailure(error);
    }
  }

  void openProjectFiles() {
    Navigator.of(context).push<void>(
      MaterialPageRoute(
        builder: (_) => ui.ProjectFilesScreen(
          projectName: widget.project.title,
          list: (path, cursor) => invokeDisplayed('project.files.list', {
            ...scope,
            'project_path': path,
            'limit': 64,
            'cursor': ?cursor,
          }),
          read: (path) =>
              readFile('project.files.read', {'project_path': path}),
          openLink: openLink,
        ),
      ),
    );
  }

  Future<Uint8List> messageImage(SessionMessage message, Uri uri) async {
    if (uri.scheme == 'https') return downloadMessageAsset(uri, image: true);
    return (await readFile('files.read', {
      'message_id': message.id,
      'file_ref': uri.toString(),
    })).bytes;
  }

  Future<Uint8List> nativeMessageImage(
    SessionMessage message,
    int index,
  ) async {
    final result = await widget.transport.invoke('images.preview', {
      ...scope,
      'message_id': message.id,
      'image_index': index,
    });
    return decodeImagePreview(result) ??
        (throw const SessionFailure('BAD_RESPONSE'));
  }

  Future<void> openConversationLink(SessionMessage message, Uri uri) async {
    final local = ui.messageFileUri(uri.toString());
    if (local == null) return openLink(uri);
    final name = local.pathSegments.isEmpty
        ? context.agmaText('附件', 'Attachments')
        : local.pathSegments.last;
    await Navigator.of(context).push<void>(
      MaterialPageRoute(
        builder: (_) => ui.FilePreviewScreen(
          name: name,
          openLink: openLink,
          load: () async => local.scheme == 'https'
              ? (
                  name: name,
                  mime: '',
                  bytes: await downloadMessageAsset(local, image: false),
                )
              : readFile('files.read', {
                  'message_id': message.id,
                  'file_ref': local.toString(),
                }),
        ),
      ),
    );
  }

  Future<ui.LongMessageChunk> readMessageChunk(
    SessionMessage message,
    int offset,
    String? cursor,
  ) async {
    final reply = await invokeDisplayed('messages.read', {
      ...scope,
      'message_id': message.id,
      'offset': offset,
      'cursor': ?cursor,
    });
    final text = reply['text'];
    final next = reply['next_offset'];
    if (text is! String ||
        (next != null &&
            (next is! int || next <= offset || next > 512 * 1024))) {
      throw const SessionFailure('BAD_RESPONSE');
    }
    return (
      text: text,
      offset: next as int?,
      cursor: optionalField(reply, 'next_cursor'),
    );
  }

  Future<String> readMessageText(SessionMessage message) async {
    var body = message.traceText;
    if (message.truncated) {
      var result = await readMessageChunk(message, 0, null);
      final text = StringBuffer(result.text);
      while (result.offset != null) {
        result = await readMessageChunk(message, result.offset!, result.cursor);
        text.write(result.text);
      }
      body = text.toString();
      if (message.role == 'user') body = codexUserMessageText(body);
    }
    return copyConversationText(body, message.files.map((file) => file.name));
  }

  void expandMessage(SessionMessage message) {
    Navigator.of(context).push<void>(
      MaterialPageRoute(
        builder: (_) => ui.LongMessagePage(
          read: (offset, cursor) => readMessageChunk(message, offset, cursor),
          present: (text, partial) => (
            text: message.role == 'user'
                ? codexUserMessageText(text, truncated: partial)
                : text,
            files: [
              for (final file in message.files)
                (name: file.name, reference: Uri.file(file.reference)),
            ],
          ),
          readText: () => readMessageText(message),
          openLink: openLink,
          openFile: (uri) => openConversationLink(message, uri),
          loadImage: (uri) => messageImage(message, uri),
          failureMessage: (context, error) =>
              errorText(error, chinese: context.agmaUsesChinese),
          isProgress: message.progress,
        ),
      ),
    );
  }

  Widget newConversation() => ui.NewConversationPage(
    controller: input,
    readOnly: sending || pending != null || conversion != null || !canWrite,
    onChanged: saveDraft,
    header: [
      Text(
        context.agmaText(
          '项目 · ${widget.project.title}',
          'Project · ${widget.project.title}',
        ),
      ),
      if (widget.project.isDsh) const ui.HarnessNewConversationNotice(),
    ],
    settings: pending == null || sending
        ? ui.ConversationSettingsRow(
            creating: true,
            harness: widget.project.isDsh,
            attachment: supportsAttachments ? attachmentMenu() : null,
            permission: permissionPicker(creating: true),
            model: modelPicker(creating: true),
            reasoning: reasoningPicker(),
          )
        : null,
    attachmentChips: attachments.isEmpty ? null : attachmentChips(),
    feedback: [banners(showRecovery: false)],
    actions: [
      ValueListenableBuilder<TextEditingValue>(
        valueListenable: input,
        builder: (context, value, _) {
          final hasDraft =
              value.text.trim().isNotEmpty || attachments.isNotEmpty;
          if (pending != null && !sending) {
            return FilledButton(
              onPressed: () => send(recover: true),
              child: Text(
                context.agmaText('查询原请求状态', 'Check original request'),
              ),
            );
          }
          return FilledButton(
            onPressed: sending || !canWrite || !hasDraft ? null : send,
            child: Text(
              sending
                  ? context.agmaText('正在提交…', 'Submitting…')
                  : context.agmaText('创建并发送', 'Create and send'),
            ),
          );
        },
      ),
    ],
  );

  void latest() {
    if (unread) setState(() => unread = false);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted && scroll.hasClients) scroll.jumpTo(0);
    });
    WidgetsBinding.instance.ensureVisualUpdate();
  }

  Future<void> stopTurn() async {
    final turn = activeTurn;
    if (!stopEnabled || turn == null) return;
    setState(() {
      stopping = true;
      failure = null;
    });
    try {
      final result = await widget.transport.invoke('turns.stop', {
        ...scope,
        'turn_id': turn,
      });
      if (!mounted) return;
      if (field(result, 'turn_id') != turn) {
        throw const SessionFailure('BAD_RESPONSE');
      }
      final requested = field(result, 'status') == 'stopRequested';
      setState(() {
        stoppingTurn = turn;
        notice = requested
            ? context.agmaText('已请求停止执行', 'Stop requested')
            : context.agmaText('当前轮次已结束', 'The turn has ended');
      });
    } catch (error) {
      if (mounted) setState(() => failure = error);
    } finally {
      if (mounted) {
        setState(() => stopping = false);
        if (widget.project.isDsh) {
          unawaited(load(quiet: true));
        } else {
          unawaited(refreshQueue());
        }
      }
    }
  }

  Widget queuedMessage(BuildContext context, QueuedText item) {
    final available =
        canWrite &&
        !workingQueue &&
        !sending &&
        editing == null &&
        pending == null &&
        conversion == null;
    return ui.OutgoingConversationMessage(
      key: ValueKey('queue:${item.id}'),
      body: item.text,
      files: item.files,
      status: context.agmaText('已进入 Codex 队列', 'Added to the Codex queue'),
      editable: item.canEdit,
      edit: available ? () => startEdit(item) : null,
      withdraw: available ? () => changeQueue(item, 'withdraw') : null,
      steer: available && (item.desktopTurn != null || canSteer)
          ? () => steerQueued(item)
          : null,
    );
  }

  Future<List<TimelineStep>> readTraceDetails(List<String> ids) async {
    final reply = await widget.transport.invoke('activity.list', {
      ...scope,
      'message_ids': ids,
    });
    final steps = rows(reply, 'items', TimelineStep.parse);
    if (steps.length != ids.length ||
        Iterable<int>.generate(ids.length).any((i) => steps[i].id != ids[i])) {
      throw const SessionFailure('BAD_RESPONSE');
    }
    return steps;
  }

  void openCommand(String id) {
    final request = {...scope, 'message_id': id};
    final cursors = <(String, int), String>{};
    Navigator.of(context).push<void>(
      MaterialPageRoute(
        builder: (_) => ui.CommandDetailScreen(
          failureMessage: (context, failure) =>
              errorText(failure, chinese: context.agmaUsesChinese),
          read: (section, offset) async {
            final reply = await widget.transport.invoke('activity.read', {
              ...request,
              'section': section,
              'offset': offset,
              'cursor': ?cursors[(section, offset)],
            });
            if (reply['next_offset'] case final int next) {
              cursors[(section, next)] = field(reply, 'next_cursor');
            }
            return reply;
          },
        ),
      ),
    );
  }

  bool get loadsTraceDetails =>
      historyMethod == 'threads.read_progress' && !widget.project.isDsh;

  void openTrace() {
    FocusScope.of(context).unfocus();
    Navigator.of(context).push<void>(
      MaterialPageRoute(
        builder: (_) => ui.ConversationTracePage(
          body: ValueListenableBuilder(
            valueListenable: traceRevision,
            builder: (context, _, _) => Column(
              children: [
                if (failure case final error?)
                  ui.DirectoryNotice(
                    text: errorText(error, chinese: context.agmaUsesChinese),
                    onRetry: () => load(),
                  ),
                Expanded(
                  child: ui.ConversationTraceList(
                    messages: messages.values.toList(growable: false),
                    scroll: traceScroll,
                    details: traceDetails,
                    read: loadsTraceDetails ? readTraceDetails : null,
                    openCommand: openCommand,
                    more: older != null,
                    loading: reading,
                    loadEarlier: () => load(earlier: true),
                    readFull: (id) => readMessageText(messages[id]!),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  bool get _canReuseMessage =>
      canWrite &&
      !sending &&
      !picking &&
      !workingQueue &&
      !isSteering &&
      pending == null &&
      conversion == null &&
      editing == null &&
      attachments.isEmpty &&
      input.text.isEmpty;

  VoidCallback? _draftAction(String text) =>
      _canReuseMessage ? () => _editAsDraft(text) : null;

  void _editAsDraft(String text) {
    if (!mounted || !_canReuseMessage) return;
    input.value = TextEditingValue(
      text: text,
      selection: TextSelection.collapsed(offset: text.length),
    );
    unawaited(saveDraft(text));
    composerFocus.requestFocus();
  }

  Widget chat(BuildContext context, SessionThread selected) {
    final all = messages.values.toList(growable: false);
    final ordered = <SessionMessage>[];
    final groups = <String, List<TimelineStep>>{};
    final durations = <String, int>{};
    final firstWork = <String, String>{};
    for (final message in all) {
      if (message.turn case final turn?) {
        if (message.runDurationMs case final ms?) durations[turn] = ms;
        if (message.role != 'user') {
          firstWork.putIfAbsent(turn, () => message.id);
        }
      }
      if (message.step case final step?) {
        final prior = ordered.lastOrNull;
        final group = prior?.turn == message.turn ? groups[prior?.id] : null;
        if (group != null) {
          group.add(step);
          continue;
        }
        groups[message.id] = [step];
      }
      ordered.add(message);
    }
    final queued = List<QueuedText>.of(queue);
    final usage = unread ? null : harnessUsage;
    final usageCount = usage == null ? 0 : 1;
    final footerCount = queued.length + usageCount;
    const usageKey = ValueKey('harness-usage-footer');
    final history = ordered.isEmpty && footerCount == 0 && older == null
        ? Center(
            child: reading
                ? ui.ConversationLoading(
                    label: context.agmaText('正在载入会话', 'Loading conversation'),
                  )
                : ui.EmptyStateNotice(
                    icon: Icons.chat_bubble_outline_rounded,
                    title: context.agmaText(
                      '此会话暂无可显示的文字',
                      'No messages to display',
                    ),
                    body: context.agmaText(
                      '可以下拉刷新，或从右上角重新读取。',
                      'Pull to refresh, or reload from the menu.',
                    ),
                  ),
          )
        : ui.ConversationTimeline(
            scroll: scroll,
            itemCount: ordered.length + footerCount + (older == null ? 0 : 1),
            findChildIndexCallback: (key) {
              if (key == usageKey) return usage == null ? null : 0;
              if (key is! ValueKey<String>) return null;
              final queueIndex = queued.indexWhere(
                (item) => 'queue:${item.id}' == key.value,
              );
              if (queueIndex >= 0) return footerCount - queueIndex - 1;
              final index = ordered.indexWhere(
                (message) => message.id == key.value,
              );
              return index < 0
                  ? null
                  : footerCount + ordered.length - index - 1;
            },
            onScroll: (notification) {
              if (notification is ScrollEndNotification &&
                  notification.metrics.pixels <= 1 &&
                  unread) {
                setState(() => unread = false);
              }
              return false;
            },
            itemBuilder: (context, index) {
              if (usage != null && index == 0) {
                return ui.HarnessUsageFooter(key: usageKey, usage: usage);
              }
              if (index < footerCount) {
                return queuedMessage(context, queued[footerCount - index - 1]);
              }
              final row = index - footerCount;
              if (row == ordered.length) {
                return Center(
                  child: TextButton(
                    onPressed: () => load(earlier: true),
                    child: Text(
                      context.agmaText('加载更早消息', 'Load earlier messages'),
                    ),
                  ),
                );
              }
              final position = ordered.length - row - 1;
              final message = ordered[position];
              final duration = firstWork[message.turn] == message.id
                  ? durations[message.turn]
                  : null;
              Widget withRunTime(Widget child) {
                if (duration == null) return child;
                return Column(
                  key: ValueKey(message.id),
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    ui.TimelineRunTime(milliseconds: duration),
                    child,
                  ],
                );
              }

              if (groups[message.id] case final steps?) {
                return withRunTime(
                  ui.TimelineActivities(
                    key: ValueKey(message.id),
                    items: steps,
                    read: loadsTraceDetails ? readTraceDetails : null,
                    openCommand: openCommand,
                  ),
                );
              }
              final own = message.role == 'user';
              final body = message.traceText;
              final prior = position == 0 ? null : ordered[position - 1];
              return withRunTime(
                ui.MessageFrame(
                  key: ValueKey(message.id),
                  own: own,
                  grouped:
                      prior?.role == message.role &&
                      prior?.turn == message.turn,
                  timestamp: message.timestamp,
                  editDraft:
                      own &&
                          !message.truncated &&
                          body.isNotEmpty &&
                          message.files.isEmpty &&
                          message.imageCount == 0
                      ? () => _draftAction(body)
                      : null,
                  readText: body.isNotEmpty || message.files.isNotEmpty
                      ? () => readMessageText(message)
                      : null,
                  children: [
                    if (body.isNotEmpty)
                      Semantics(
                        label: own
                            ? context.agmaText('你', 'You')
                            : widget.project.hostName,
                        child: ui.MessageBody(
                          text: body,
                          openLink: openLink,
                          openFile: (uri) => openConversationLink(message, uri),
                          loadImage: (uri) => messageImage(message, uri),
                          isOwnMessage: own,
                          isProgress: message.progress,
                          selectable: !own,
                        ),
                      ),
                    for (final file in message.files)
                      if (ui.isImageFile(file.name))
                        ui.ChatImage(
                          key: ValueKey((message.id, file.reference)),
                          label: file.name,
                          load: () =>
                              messageImage(message, Uri.file(file.reference)),
                        )
                      else
                        ui.MessageFileLink(
                          name: file.name,
                          open: () => openConversationLink(
                            message,
                            Uri.file(file.reference),
                          ),
                        ),
                    if (message.imageCount > 0)
                      ui.NativeMessageImages(
                        messageID: message.id,
                        count: message.imageCount,
                        load: (index) => nativeMessageImage(message, index),
                      ),
                    if (message.truncated)
                      TextButton(
                        onPressed: () => expandMessage(message),
                        child: Text(
                          context.agmaText('展开长消息', 'Expand long message'),
                        ),
                      ),
                  ],
                ),
              );
            },
          );
    return ui.ConversationPage(
      title: ui.ConversationTitle(
        selected.title,
        [
          widget.sourceLabel ?? widget.project.hostName,
          widget.project.title,
        ].join(' · '),
      ),
      actions: [
        if (selected.status == 'running')
          ui.RunningConversation(context.agmaText('执行中', 'Running')),
        ui.ConversationActions(
          nativeID:
              selected.nativeID ??
              (widget.project.isDsh
                  ? (isCLIProject(widget.project)
                        ? null
                        : selected.id.split(':').last)
                  : selected.id),
          refreshEnabled: !reading,
          watching: watch == null ? null : watch!.find(selected.id) != null,
          stopEnabled: canStop ? stopEnabled : null,
          onSelected: (choice) {
            switch (choice) {
              case 'trace':
                openTrace();
              case 'project-files':
                openProjectFiles();
              case 'stop':
                unawaited(stopTurn());
              case 'refresh':
                unawaited(load());
              case 'watch':
                unawaited(toggleWatch(selected));
            }
          },
        ),
      ],
      history: ui.ConversationViewport(
        scroll: scroll,
        hasUnread: () => unread,
        latest: latest,
        showUnread: latest,
        child: history,
      ),
      afterHistory: [
        if (canWrite && interactionCount > 0)
          ui.PendingInteractionsButton(
            count: interactionCount,
            read: () => widget.transport.invoke('interactions.list', scope),
            submit: (choice) => widget.transport.invoke(
              'interactions.respond',
              {...scope, ...choice},
            ),
            onDismiss: () => load(),
            failureText: (context, error) =>
                errorText(error, chinese: context.agmaUsesChinese),
          ),
        banners(),
        if (canWrite || pending != null || input.text.isNotEmpty) ...[
          if (MediaQuery.viewInsetsOf(context).bottom == 0)
            ui.TimelineHistoryStats(all),
          if (editing == null && attachments.isNotEmpty) attachmentChips(),
          ui.ConversationComposer(
            controller: input,
            focusNode: composerFocus,
            editing: editing != null,
            readOnly:
                sending || pending != null || conversion != null || !canWrite,
            onChanged: saveDraft,
            onSubmitted: (_) {
              if (canWrite && pending == null) unawaited(send());
            },
            cancelEdit: workingQueue ? null : finishEdit,
            saveEdit: workingQueue ? null : send,
            settings: ui.ConversationSettingsRow(
              harness: widget.project.isDsh,
              attachment: supportsAttachments ? attachmentMenu() : null,
              permission: pending == null ? permissionPicker() : null,
              model: pending == null ? modelPicker(creating: false) : null,
              reasoning: pending == null ? reasoningPicker() : null,
              action: ValueListenableBuilder<TextEditingValue>(
                valueListenable: input,
                builder: (context, value, _) {
                  final hasDraft =
                      value.text.trim().isNotEmpty || attachments.isNotEmpty;
                  final sendButton = ui.SendArrow(
                    tooltip: sending
                        ? context.agmaText('发送中', 'Sending')
                        : hasDraft && !readyToSend
                        ? context.agmaText(
                            '等待本轮结束',
                            'Wait for this turn to finish',
                          )
                        : context.agmaText('发送追加消息', 'Send follow-up'),
                    working: sending,
                    send:
                        sending ||
                            pending != null ||
                            !canWrite ||
                            picking ||
                            !readyToSend ||
                            !hasDraft
                        ? null
                        : send,
                  );
                  final blocked = hasDraft && !readyToSend && !sending;
                  final controls = canStop && !sending && !hasDraft
                      ? ui.StopConversationButton(
                          onPressed: stopEnabled ? stopTurn : null,
                        )
                      : sendButton;
                  if (!blocked) return controls;
                  return Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      ConstrainedBox(
                        constraints: const BoxConstraints(maxWidth: 120),
                        child: Text(
                          context.agmaText(
                            '等待本轮结束',
                            'Wait for this turn to finish',
                          ),
                          style: Theme.of(context).textTheme.labelSmall,
                        ),
                      ),
                      controls,
                    ],
                  );
                },
              ),
            ),
          ),
        ] else
          Padding(
            padding: EdgeInsets.all(12),
            child: Text(
              context.agmaText('此会话为只读', 'This conversation is read only'),
            ),
          ),
      ],
    );
  }

  @override
  Widget build(BuildContext context) => ui.ConversationTheme(
    child: Builder(
      builder: (context) =>
          thread == null ? newConversation() : chat(context, thread!),
    ),
  );
}

class _SettingsFailure implements CodedFailure, AgmaLocalizedFailure {
  const _SettingsFailure(this.error);

  final SessionFailure error;

  @override
  String get code => error.code;

  @override
  String get description => localizedDescription(chinese: true);

  @override
  String localizedDescription({required bool chinese}) =>
      errorText(error, chinese: chinese);
}

class QueuedText {
  const QueuedText(
    this.id,
    this.text,
    this.canEdit,
    this.files,
    this.desktopTurn,
  );
  factory QueuedText.parse(Json json) => QueuedText(
    field(json, 'request_id'),
    json['text'] as String,
    json['can_edit'] == true,
    List<String>.from(json['files'] as List? ?? const []),
    optionalField(json, 'desktop_steer_turn'),
  );

  final String id, text;
  final bool canEdit;
  final List<String> files;
  final String? desktopTurn;
}

class QueueConversion {
  const QueueConversion(this.id, this.text, this.turn, {this.desktop = false});
  factory QueueConversion.parse(Json json) => QueueConversion(
    field(json, 'id'),
    field(json, 'text'),
    field(json, 'turn'),
    desktop: json['desktop'] == true,
  );
  final String id, text, turn;
  final bool desktop;
  Json toJson() => {
    'id': id,
    'text': text,
    'turn': turn,
    if (desktop) 'desktop': true,
  };
}
