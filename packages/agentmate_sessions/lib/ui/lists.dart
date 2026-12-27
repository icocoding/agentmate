import 'package:flutter/material.dart';

import 'language.dart';

class ConnectionGlyph extends StatelessWidget {
  const ConnectionGlyph(this.icon);

  final IconData icon;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final dark = theme.brightness == Brightness.dark;
    return SizedBox.square(
      dimension: 40,
      child: DecoratedBox(
        decoration: BoxDecoration(
          gradient: LinearGradient(
            begin: Alignment.topLeft,
            end: Alignment.bottomRight,
            colors: [
              dark ? const Color(0xff385678) : const Color(0xfff5fbff),
              colors.primaryContainer,
            ],
          ),
          border: Border.all(
            color: Colors.white.withValues(alpha: dark ? .18 : .9),
          ),
          borderRadius: BorderRadius.circular(14),
        ),
        child: Icon(icon, size: 21, color: colors.primary),
      ),
    );
  }
}

class ConnectionStateLabel extends StatelessWidget {
  const ConnectionStateLabel(
    this.label, {
    required this.online,
    this.singleLine = false,
  });

  final String label;
  final bool online;
  final bool singleLine;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final color = online
        ? theme.brightness == Brightness.dark
              ? const Color(0xff8ed9b2)
              : const Color(0xff226746)
        : theme.colorScheme.onSurfaceVariant;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(
          online ? Icons.circle : Icons.circle_outlined,
          size: 7,
          color: color,
        ),
        const SizedBox(width: 6),
        Flexible(
          child: Text(
            label,
            maxLines: singleLine ? 1 : null,
            overflow: singleLine ? TextOverflow.ellipsis : null,
            style: theme.textTheme.labelMedium?.copyWith(color: color),
          ),
        ),
      ],
    );
  }
}

class ProjectTitle extends StatelessWidget {
  const ProjectTitle(
    this.title, {
    super.key,
    this.accountLabel,
    required this.loading,
    required this.errorCode,
  });

  final String title;
  final String? accountLabel;
  final bool loading;
  final String? errorCode;

  @override
  Widget build(BuildContext context) {
    final status = switch (errorCode) {
      null =>
        loading
            ? context.agmaText('连接中…', 'Connecting…')
            : context.agmaText('在线', 'Online'),
      'UNAUTHORIZED' ||
      'FORBIDDEN' => context.agmaText('授权受限', 'Limited access'),
      'CONNECTOR_OFFLINE' ||
      'NETWORK_ERROR' ||
      'REMOTE_HOST_UNAVAILABLE' => context.agmaText('离线', 'Offline'),
      _ => context.agmaText('连接异常', 'Connection error'),
    };
    final theme = Theme.of(context);
    final secondary = theme.colorScheme.onSurfaceVariant;
    final enlarged = MediaQuery.textScalerOf(context).scale(1) > 1.2;
    return LayoutBuilder(
      builder: (context, constraints) => SizedBox(
        width: constraints.maxWidth.isFinite ? constraints.maxWidth : null,
        child: Row(
          children: [
            Expanded(
              child: Text(
                title,
                maxLines: enlarged ? 3 : 1,
                softWrap: true,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.titleMedium,
              ),
            ),
            if (accountLabel != null && !enlarged) ...[
              const SizedBox(width: 6),
              ConstrainedBox(
                constraints: BoxConstraints(
                  maxWidth: constraints.maxWidth * .36,
                ),
                child: Text(
                  accountLabel!,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.labelMedium?.copyWith(
                    color: secondary,
                  ),
                ),
              ),
            ],
            const SizedBox(width: 8),
            ConstrainedBox(
              constraints: BoxConstraints(maxWidth: constraints.maxWidth * .43),
              child: ConnectionStateLabel(
                status,
                online: !loading && errorCode == null,
                singleLine: true,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class StartConversationButton extends StatelessWidget {
  const StartConversationButton({
    required this.onPressed,
    required this.pending,
    this.unavailable,
  });

  final VoidCallback? onPressed;
  final bool pending;
  final String? unavailable;

  @override
  Widget build(BuildContext context) => SafeArea(
    top: false,
    minimum: const EdgeInsets.fromLTRB(20, 8, 20, 16),
    child: Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        FilledButton.icon(
          onPressed: onPressed,
          style: FilledButton.styleFrom(
            elevation: 3,
            shadowColor: Theme.of(context).colorScheme.primary
                .withValues(alpha: .4),
            minimumSize: const Size.fromHeight(52),
            shape: const StadiumBorder(),
          ),
          icon: const Icon(Icons.add_comment_outlined),
          label: Text(
            pending
                ? context.agmaText('查看新会话请求', 'View new conversation request')
                : context.agmaText('开启新会话', 'New conversation'),
          ),
        ),
        if (onPressed == null && unavailable != null)
          Padding(
            padding: const EdgeInsets.fromLTRB(4, 4, 4, 0),
            child: Text(
              unavailable!,
              style: Theme.of(context).textTheme.bodySmall,
            ),
          ),
      ],
    ),
  );
}

class ConnectionSection extends StatelessWidget {
  const ConnectionSection(this.title, {super.key, required this.child});
  final String title;
  final Widget child;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(2, 0, 2, 8),
        child: Semantics(
          header: true,
          child: Text(title, style: Theme.of(context).textTheme.titleMedium),
        ),
      ),
      child,
    ],
  );
}

class DirectPairTile extends StatelessWidget {
  const DirectPairTile({super.key, required this.onTap});
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) => Card.outlined(
    margin: const EdgeInsets.only(bottom: 8),
    child: ListTile(
      leading: const ConnectionGlyph(Icons.lan_outlined),
      title: Text(context.agmaText('扫码连接', 'Scan to connect')),
      subtitle: Text(
        context.agmaText(
          '支持局域网和可访问的公网 IP',
          'Works over LAN or a reachable public IP',
        ),
      ),
      trailing: const Icon(Icons.chevron_right_rounded),
      onTap: onTap,
    ),
  );
}

class ProjectSection extends StatelessWidget {
  const ProjectSection(this.section, {super.key, required this.children});
  final String section;
  final List<Widget> children;
  @override
  Widget build(BuildContext context) => ExpansionTile(
    key: PageStorageKey<String>('codex-project-section:$section'),
    initiallyExpanded: true,
    minTileHeight: 48,
    tilePadding: const EdgeInsets.symmetric(horizontal: 16),
    shape: const Border(),
    collapsedShape: const Border(),
    title: Text(
      section.isEmpty ? context.agmaText('未分区', 'Unsectioned') : section,
      style: Theme.of(context).textTheme.titleSmall,
    ),
    children: children,
  );
}

class ProjectTile extends StatelessWidget {
  const ProjectTile(
    this.label, {
    super.key,
    required this.onTap,
    this.subtitle,
    this.remote = false,
  });

  final String label;
  final String? subtitle;
  final bool remote;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final tile = ListTile(
      leading: const ConnectionGlyph(Icons.folder_outlined),
      title: Text(label, maxLines: 2, overflow: TextOverflow.ellipsis),
      subtitle: subtitle == null
          ? null
          : Text(subtitle!, maxLines: 1, overflow: TextOverflow.ellipsis),
      trailing: const Icon(Icons.chevron_right_rounded),
      onTap: onTap,
    );
    return Card(child: tile);
  }
}

class ThreadTile extends StatelessWidget {
  const ThreadTile(
    this.title, {
    super.key,
    required this.subtitle,
    required this.trailing,
    required this.onTap,
    this.remote = false,
  });
  final String title, subtitle;
  final Widget trailing;
  final VoidCallback? onTap;
  final bool remote;

  @override
  Widget build(BuildContext context) {
    final largeText = MediaQuery.textScalerOf(context).scale(14) >= 20;
    return Card(
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(14, 12, 14, 12),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const ConnectionGlyph(Icons.chat_bubble_outline_rounded),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      title,
                      maxLines: largeText ? 8 : 3,
                      overflow: TextOverflow.ellipsis,
                      style: Theme.of(context).textTheme.titleMedium,
                    ),
                    const SizedBox(height: 4),
                    Text(
                      subtitle,
                      maxLines: largeText ? 3 : 2,
                      overflow: TextOverflow.ellipsis,
                      style: Theme.of(context).textTheme.bodySmall?.copyWith(
                        color: Theme.of(context).colorScheme.onSurfaceVariant,
                      ),
                    ),
                    const SizedBox(height: 6),
                    trailing,
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Recent times read as "Today 23:14" or "Yesterday 09:02"; older ones keep
/// the date, without the year when it is the current one.
String agmaDisplayTime(
  BuildContext context,
  DateTime timestamp, {
  DateTime? now,
}) {
  final local = timestamp.toLocal();
  final localization = MaterialLocalizations.of(context);
  final time = localization.formatTimeOfDay(
    TimeOfDay.fromDateTime(local),
    alwaysUse24HourFormat: true,
  );
  final today = DateUtils.dateOnly(now ?? DateTime.now());
  final day = DateUtils.dateOnly(local);
  final age = today.difference(day).inDays;
  if (age == 0) return '${context.agmaText('今天', 'Today')} $time';
  if (age == 1) return '${context.agmaText('昨天', 'Yesterday')} $time';
  final date = day.year == today.year
      ? localization.formatShortMonthDay(local)
      : localization.formatShortDate(local);
  return '$date $time';
}

class ConnectionGroup extends StatelessWidget {
  const ConnectionGroup({
    super.key,
    required this.label,
    this.online = false,
    this.status,
    this.remark,
    this.showConnectHint = false,
    this.onTap,
    this.children,
    this.menu,
  });
  final String label;
  final bool online, showConnectHint;
  final String? status, remark;
  final VoidCallback? onTap;
  final Widget? children, menu;

  @override
  Widget build(BuildContext context) {
    final children = this.children;
    final theme = Theme.of(context);
    final largeText = MediaQuery.textScalerOf(context).scale(14) >= 20;
    final stateLabel = status != null || online
        ? ConnectionStateLabel(
            status ?? context.agmaText('在线', 'Online'),
            online: online,
            singleLine: true,
          )
        : null;
    final remarkText = remark != null && remark!.isNotEmpty
        ? Text(remark!, maxLines: 2, overflow: TextOverflow.ellipsis)
        : null;
    final hintText = children == null || showConnectHint
        ? Text(context.agmaText('查看连接源', 'View connection source'))
        : null;
    return Card.outlined(
      margin: EdgeInsets.zero,
      clipBehavior: Clip.antiAlias,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          ListTile(
            contentPadding: menu == null
                ? null
                : const EdgeInsetsDirectional.only(start: 16, end: 16),
            leading: const ConnectionGlyph(Icons.computer_rounded),
            title: Semantics(
              header: true,
              child: Text(
                label,
                maxLines: largeText ? 4 : 3,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.titleMedium,
              ),
            ),
            subtitle: largeText && stateLabel != null
                ? Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      stateLabel,
                      if (remarkText != null) remarkText else ?hintText,
                    ],
                  )
                : remarkText ?? hintText,
            trailing: largeText
                ? menu
                : status == null && !online && menu == null
                ? null
                : Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      if (stateLabel != null)
                        ConstrainedBox(
                          constraints: const BoxConstraints(maxWidth: 148),
                          child: stateLabel,
                        ),
                      if (menu != null && stateLabel != null)
                        const SizedBox(width: 8),
                      ?menu,
                    ],
                  ),
            onTap: onTap,
          ),
          if (children != null) ...[
            const Divider(height: 1),
            Padding(
              padding: const EdgeInsetsDirectional.only(
                start: 12,
                end: 4,
                bottom: 4,
              ),
              child: children,
            ),
          ],
        ],
      ),
    );
  }
}

List<String> orderedProjectSections(Iterable<String> sections) =>
    sections.toList()..sort((a, b) {
      if (a.isEmpty) return b.isEmpty ? 0 : 1;
      if (b.isEmpty) return -1;
      return a.compareTo(b);
    });
