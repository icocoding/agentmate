import 'package:flutter/material.dart';

import 'agma_theme.dart';
import 'glass.dart';
import 'language.dart';
import 'thread_status.dart';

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
    required this.loading,
    required this.errorCode,
    this.isOfflineDemo = false,
  });

  final String title;

  static double toolbarHeight(BuildContext context) {
    final scaler = MediaQuery.textScalerOf(context);
    return (scaler.scale(17) * 1.2 + scaler.scale(12) * 1.25 + 12).clamp(
      agmaToolbarHeight,
      double.infinity,
    );
  }

  final bool loading;
  final String? errorCode;
  final bool isOfflineDemo;

  @override
  Widget build(BuildContext context) {
    final status = switch (errorCode) {
      null when isOfflineDemo => context.agmaText('本地演示', 'Offline demo'),
      null =>
        loading
            ? context.agmaText('连接中…', 'Connecting…')
            : context.agmaText('在线', 'Online'),
      'HARNESS_CONFIG' => context.agmaText('未就绪', 'Not ready'),
      'UNAUTHORIZED' ||
      'FORBIDDEN' => context.agmaText('授权受限', 'Limited access'),
      'CONNECTOR_OFFLINE' ||
      'NETWORK_ERROR' ||
      'REMOTE_HOST_UNAVAILABLE' => context.agmaText('离线', 'Offline'),
      _ => context.agmaText('连接异常', 'Connection error'),
    };
    final theme = Theme.of(context);
    final online = !isOfflineDemo && !loading && errorCode == null;
    final titleText = Text(
      title,
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      style: theme.textTheme.titleMedium?.copyWith(
        fontSize: 17,
        height: 1.2,
        fontWeight: FontWeight.w600,
      ),
    );
    final badge = Semantics(
      liveRegion: true,
      child: DecoratedBox(
        decoration: ShapeDecoration(
          shape: const StadiumBorder(),
          color: online
              ? (theme.brightness == Brightness.dark
                    ? const Color(0x1f72dfac)
                    : const Color(0x16148754))
              : theme.colorScheme.onSurface.withValues(alpha: .07),
        ),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
          child: ConnectionStateLabel(status, online: online, singleLine: true),
        ),
      ),
    );
    return LayoutBuilder(
      builder: (context, constraints) {
        final scale = MediaQuery.textScalerOf(context).scale(12) / 12;
        final width = constraints.maxWidth;
        final stacked = width < 132 * scale || scale >= 1.4;
        if (stacked) {
          return Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              titleText,
              const SizedBox(height: 2),
              Align(alignment: AlignmentDirectional.centerEnd, child: badge),
            ],
          );
        }
        return Row(
          children: [
            Expanded(child: titleText),
            const SizedBox(width: 9),
            ConstrainedBox(
              constraints: BoxConstraints(maxWidth: width * .48),
              child: badge,
            ),
          ],
        );
      },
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

  static const height = 52.0;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final button = AgmaGlass(
      radius: height / 2,
      subtle: true,
      child: Material(
        type: MaterialType.transparency,
        child: TextButton.icon(
          onPressed: onPressed,
          style: TextButton.styleFrom(
            minimumSize: const Size(48, height),
            backgroundColor: Colors.transparent,
            padding: const EdgeInsets.symmetric(horizontal: 18),
            shape: const StadiumBorder(),
            textStyle: theme.textTheme.titleMedium,
          ),
          icon: const Icon(Icons.edit_square, size: 22),
          label: Text(
            pending
                ? context.agmaText('查看新会话请求', 'View new conversation request')
                : context.agmaText('开启新会话', 'New conversation'),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
          ),
        ),
      ),
    );
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 12),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.end,
        children: [
          Align(alignment: AlignmentDirectional.centerEnd, child: button),
          if (onPressed == null && unavailable != null)
            Text(unavailable!, style: theme.textTheme.bodySmall),
        ],
      ),
    );
  }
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

// One cache per open directory. Load only the first, newest-first page of
// metadata when a tile is built, without opening threads or marking them read.
class ProjectPreviews {
  ProjectPreviews(this._load);
  final Future<Map<String, dynamic>> Function(String) _load;
  final _pages = <String, Future<_ProjectPreview?>>{};
  final _workers = List<Future<void>>.filled(2, Future.value());
  int _next = 0;
  int _generation = 0;

  void clear() {
    _generation++;
    _pages.clear();
  }

  Future<_ProjectPreview?> _get(String id) => _pages.putIfAbsent(id, () {
    final generation = _generation;
    final slot = _next++ % _workers.length;
    final request = _workers[slot].then((_) async {
      if (generation != _generation) return null;
      final page = await _load(id);
      return _ProjectPreview.parse(page);
    });
    // Keep the worker available even when an individual project fails.
    _workers[slot] = request.then<void>((_) {}, onError: (Object _) {});
    return request;
  });
}

class _ProjectPreview {
  const _ProjectPreview(this.count, this.more, this.latest);
  final int count;
  final bool more;
  final Map<String, dynamic>? latest;

  factory _ProjectPreview.parse(Map<String, dynamic> page) {
    final rows = page['threads'] as List;
    final more = (page['next_cursor'] as String?)?.isNotEmpty ?? false;
    if (rows.isEmpty && more) throw const FormatException();
    final latest = rows.isEmpty ? null : rows.first as Map<String, dynamic>;
    if (latest != null && latest['id'] is! String)
      throw const FormatException();
    return _ProjectPreview(rows.length, more, latest);
  }
}

class ProjectTile extends StatelessWidget {
  const ProjectTile(
    this.label, {
    super.key,
    required this.onTap,
    this.subtitle,
    this.remote = false,
    this.previews,
    this.projectID,
    this.stale = false,
  }) : assert(previews == null || projectID != null);

  final String label;
  final String? subtitle;
  final bool remote, stale;
  final VoidCallback onTap;
  final ProjectPreviews? previews;
  final String? projectID;

  @override
  Widget build(BuildContext context) {
    final cache = previews;
    if (cache == null) return _tile(context, null);
    return FutureBuilder<_ProjectPreview?>(
      future: cache._get(projectID!),
      builder: (context, snapshot) => _tile(context, snapshot),
    );
  }

  Widget _tile(
    BuildContext context,
    AsyncSnapshot<_ProjectPreview?>? snapshot,
  ) {
    return Card(
      child: ListTile(
        leading: const ConnectionGlyph(Icons.folder_outlined),
        title: Text(label, maxLines: 2, overflow: TextOverflow.ellipsis),
        subtitle: subtitle == null && snapshot == null
            ? null
            : Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisSize: MainAxisSize.min,
                children: [
                  if (subtitle != null)
                    Text(
                      subtitle!,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  if (snapshot != null) _preview(context, snapshot),
                ],
              ),
        trailing: const Icon(Icons.chevron_right_rounded),
        onTap: onTap,
      ),
    );
  }

  Widget _preview(
    BuildContext context,
    AsyncSnapshot<_ProjectPreview?> snapshot,
  ) {
    final theme = Theme.of(context);
    final small = theme.textTheme.bodySmall!.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final page = snapshot.data;
    final thread = page?.latest;
    final title = thread?['title']?.toString().trim() ?? '';
    final updated = DateTime.tryParse(thread?['updated_at']?.toString() ?? '');
    final summary = switch (thread) {
      != null =>
        title.isEmpty
            ? context.agmaText('未命名会话', 'Untitled conversation')
            : title,
      _ when snapshot.hasError || stale => context.agmaText(
        '会话信息暂不可用',
        'Conversation details unavailable',
      ),
      _ when page == null => context.agmaText(
        '正在加载会话…',
        'Loading conversations…',
      ),
      _ => context.agmaText('暂无会话', 'No conversations yet'),
    };

    // Decide the number of lines before the request resolves. Wrap would
    // change the scroll extent as each status, timestamp and count arrived.
    final em = MediaQuery.textScalerOf(context).scale(small.fontSize!);
    final line = (em * (small.height ?? 1.4)).ceilToDouble().clamp(
      20.0,
      double.infinity,
    );
    Widget text(String value) =>
        Text(value, style: small, maxLines: 1, overflow: TextOverflow.ellipsis);
    return LayoutBuilder(
      builder: (context, constraints) {
        final width = constraints.maxWidth / em;
        final stackStatus = width < (context.agmaUsesChinese ? 31 : 43);
        final stackCount = width < (context.agmaUsesChinese ? 14 : 16);
        Widget row(Widget child) => SizedBox(
          height: line,
          child: Align(
            alignment: AlignmentDirectional.centerStart,
            child: child,
          ),
        );
        Widget metadata() {
          if (thread == null) {
            final rows = stackCount
                ? 3
                : stackStatus
                ? 2
                : 1;
            return SizedBox(height: line * rows);
          }
          final count = '${page!.count}${page.more ? '+' : ''}';
          final status = ThreadStatus(
            thread['run_status']?.toString() ?? 'unavailable',
            writerOwner: thread['writer_owner'] as String?,
            unread: thread['unread'] == true,
            stale: stale,
            singleLine: true,
          );
          final total = text(
            context.agmaText(
              '$count 个会话',
              count == '1' ? '1 chat' : '$count chats',
            ),
          );
          final time = updated == null
              ? null
              : text(agmaDisplayTime(context, updated));
          if (stackCount) {
            return Column(
              children: [
                row(status),
                row(time ?? const SizedBox.shrink()),
                row(total),
              ],
            );
          }
          final details = row(
            Row(
              spacing: 10,
              children: [
                if (!stackStatus) Flexible(child: status),
                if (time != null) Flexible(child: time),
                total,
              ],
            ),
          );
          if (!stackStatus) return details;
          return Column(children: [row(status), details]);
        }

        return Column(
          mainAxisSize: MainAxisSize.min,
          children: [row(text(summary)), const SizedBox(height: 3), metadata()],
        );
      },
    );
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
    final theme = Theme.of(context);
    return InkWell(
      onTap: onTap,
      child: Container(
        constraints: const BoxConstraints(minHeight: 68),
        padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 12),
        decoration: BoxDecoration(
          border: Border(
            bottom: BorderSide(
              color: theme.colorScheme.outlineVariant.withValues(alpha: .64),
              width: 0,
            ),
          ),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Text(
              title,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: theme.textTheme.titleMedium,
            ),
            const SizedBox(height: 4),
            Wrap(
              alignment: subtitle.isEmpty
                  ? WrapAlignment.end
                  : WrapAlignment.spaceBetween,
              crossAxisAlignment: WrapCrossAlignment.center,
              spacing: 12,
              runSpacing: 4,
              children: [
                if (subtitle.isNotEmpty)
                  Text(
                    subtitle,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: theme.colorScheme.onSurfaceVariant,
                    ),
                  ),
                trailing,
              ],
            ),
          ],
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
