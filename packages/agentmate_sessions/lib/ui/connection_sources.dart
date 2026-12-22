import 'package:flutter/material.dart';

import '../agentmate_sessions.dart';
import 'language.dart';

const localHarness = 'local-harness';

class GatewayConnection {
  const GatewayConnection(
    this.kind,
    this.label, {
    this.id,
    this.status,
    this.account,
    this.pendingAccount,
  });

  factory GatewayConnection.fromJson(Json json) => GatewayConnection(
    field(json, 'kind'),
    field(json, 'label'),
    id: optionalField(json, 'id'),
  );

  final String kind;
  final String label;
  final String? id;
  final String? status;

  /// The login the local Codex service is serving, such as "a@b.com · Plus".
  final String? account;

  /// A newer desktop login that applies once the Codex service restarts.
  final String? pendingAccount;
}

/// Formats a Codex login for display; returns null when nothing is known.
String? codexAccountLabel(Object? value) {
  if (value is! Map) return null;
  final email = value['email'] is String
      ? (value['email'] as String).trim()
      : '';
  final plan = value['plan'] is String ? (value['plan'] as String).trim() : '';
  final parts = [
    if (email.isNotEmpty) email,
    if (plan.isNotEmpty) codexPlanName(plan),
  ];
  return parts.isEmpty ? null : parts.join(' · ');
}

String codexPlanName(String plan) => switch (plan.toLowerCase()) {
  'free' => 'Free',
  'go' => 'Go',
  'plus' => 'Plus',
  'pro' => 'Pro',
  'prolite' => 'Pro Lite',
  'team' => 'Team',
  'business' => 'Business',
  'enterprise' => 'Enterprise',
  'edu' => 'Edu',
  _ => plan,
};

class RemoteConnections extends StatefulWidget {
  const RemoteConnections({
    super.key,
    required this.read,
    required this.refresh,
    this.onRetry,
    this.retryLabel,
    this.onLocalProjects,
    this.localProjectsName = 'Codex',
    this.failureMessage,
    required this.onOpenSource,
  });

  final Future<List<GatewayConnection>> Function() read;
  final int refresh;
  final VoidCallback? onRetry;
  final String? retryLabel;
  final VoidCallback? onLocalProjects;
  final String localProjectsName;
  final String Function(BuildContext, Object?)? failureMessage;
  final ValueChanged<GatewayConnection> onOpenSource;

  @override
  State<RemoteConnections> createState() => _RemoteConnectionsState();
}

class _RemoteConnectionsState extends State<RemoteConnections> {
  late Future<List<GatewayConnection>> _request;

  @override
  void initState() {
    super.initState();
    _request = widget.read();
  }

  @override
  void didUpdateWidget(covariant RemoteConnections oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.refresh != oldWidget.refresh) _request = widget.read();
  }

  @override
  Widget build(BuildContext context) => FutureBuilder<List<GatewayConnection>>(
    future: _request,
    builder: (context, snapshot) {
      final connections = snapshot.data ?? const [];
      final local = connections
          .where((entry) => entry.kind == 'local-codex')
          .firstOrNull;
      final localTile = widget.onLocalProjects == null
          ? null
          : Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Padding(
                  padding: const EdgeInsets.fromLTRB(16, 10, 16, 0),
                  child: Semantics(
                    header: true,
                    child: Text(
                      context.agmaText('本机服务', 'Local service'),
                      style: Theme.of(context).textTheme.labelMedium,
                    ),
                  ),
                ),
                ListTile(
                  leading: const Icon(Icons.desktop_mac_outlined),
                  title: Text(
                    widget.localProjectsName,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                  ),
                  subtitle: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(switch (local?.status) {
                        'ready' => [
                          context.agmaText('可用', 'Available'),
                          ?local?.account,
                        ].join(' · '),
                        'unavailable' => context.agmaText(
                          '未就绪。请在电脑上打开 Codex，然后下拉刷新。',
                          'Not ready. Open Codex on the computer, then pull to refresh.',
                        ),
                        _ => context.agmaText(
                          '项目与会话',
                          'Projects and conversations',
                        ),
                      }),
                      if (local?.pendingAccount case final pending?)
                        Text(
                          context.agmaText(
                            '电脑上的 Codex 已切换到 $pending，重启 Codex App Server 后生效',
                            'Codex on the computer switched to $pending. Restart the Codex App Server to use it.',
                          ),
                          style: TextStyle(
                            color: Theme.of(context).colorScheme.error,
                          ),
                        ),
                    ],
                  ),
                  trailing: const Icon(Icons.chevron_right_rounded),
                  onTap: widget.onLocalProjects,
                ),
              ],
            );
      if (snapshot.connectionState != ConnectionState.done &&
          !snapshot.hasData) {
        return Column(children: [?localTile, const LinearProgressIndicator()]);
      }
      if (snapshot.hasError) {
        final message =
            widget.failureMessage?.call(context, snapshot.error) ??
            context.agmaText('无法获取连接源', 'Could not get connection source');
        // Services are unknown while the host is unreachable, so none are listed.
        return Column(
          children: [
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 16),
              child: Semantics(
                liveRegion: true,
                child: Row(
                  children: [
                    Expanded(child: Text(message)),
                    TextButton(
                      onPressed:
                          widget.onRetry ??
                          () {
                            final request = widget.read();
                            setState(() {
                              _request = request;
                            });
                          },
                      child: Text(
                        widget.retryLabel ?? context.agmaText('重试', 'Retry'),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
        );
      }
      final servers = connections
          .where((entry) => entry.kind == 'codex-server')
          .toList();
      final harnesses = connections
          .where((entry) => entry.kind == 'deepseek-harness')
          .toList();
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          ?localTile,
          for (final entry in connections)
            if (entry.kind == localHarness && entry.id == localHarness)
              ListTile(
                leading: const Icon(Icons.hub_outlined),
                title: Text(entry.label),
                subtitle: Text(
                  context.agmaText('项目与会话', 'Projects and conversations'),
                ),
                trailing: const Icon(Icons.chevron_right_rounded),
                onTap: () => widget.onOpenSource(entry),
              ),
          if (servers.isNotEmpty)
            _SourceGroup(
              title: context.agmaText(
                '内网连接 · Codex CLI',
                'LAN connection · Codex CLI',
              ),
              icon: Icons.dns_outlined,
              connections: servers,
              onOpen: widget.onOpenSource,
            ),
          if (harnesses.isNotEmpty)
            _SourceGroup(
              title: context.agmaText(
                '内网连接 · DSH CLI',
                'LAN connection · DSH CLI',
              ),
              icon: Icons.hub_outlined,
              connections: harnesses,
              onOpen: widget.onOpenSource,
            ),
        ],
      );
    },
  );
}

class _SourceGroup extends StatelessWidget {
  const _SourceGroup({
    required this.title,
    required this.icon,
    required this.connections,
    this.onOpen,
  });

  final String title;
  final IconData icon;
  final List<GatewayConnection> connections;
  final ValueChanged<GatewayConnection>? onOpen;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final muted = theme.colorScheme.onSurfaceVariant;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const Divider(height: 1),
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 10, 16, 0),
          child: Semantics(
            header: true,
            child: Text(
              title,
              style: theme.textTheme.labelMedium?.copyWith(color: muted),
            ),
          ),
        ),
        for (final entry in connections)
          ListTile(
            dense: true,
            minTileHeight: 44,
            leading: Icon(icon, size: 20, color: muted),
            title: Text(entry.label, style: theme.textTheme.bodyMedium),
            trailing: onOpen != null && entry.id != null
                ? const Icon(Icons.chevron_right_rounded)
                : null,
            onTap: onOpen != null && entry.id != null
                ? () => onOpen!(entry)
                : null,
          ),
      ],
    );
  }
}
