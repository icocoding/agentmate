import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../agentmate_sessions.dart';
import 'language.dart';

extension TimelineActivityLabel on TimelineActivity {
  String title(BuildContext context) => switch (kind) {
    'read' => (context.agmaUsesChinese ? '浏览文件' : 'Browse files'),
    'command' => (context.agmaUsesChinese ? '执行命令' : 'Run command'),
    'web_search' => (context.agmaUsesChinese ? '搜索网页' : 'Search the web'),
    'image_view' => (context.agmaUsesChinese ? '查看图片' : 'View image'),
    _ => (context.agmaUsesChinese ? '调用工具' : 'Call tool'),
  };
}

String _statusLabel(BuildContext context, String status) => switch (status) {
  'completed' => (context.agmaUsesChinese ? '完成' : 'Done'),
  'failed' => (context.agmaUsesChinese ? '失败' : 'Failed'),
  'declined' => (context.agmaUsesChinese ? '未获批准' : 'Not approved'),
  'inProgress' => (context.agmaUsesChinese ? '运行中' : 'Running'),
  'interrupted' => (context.agmaUsesChinese ? '已停止' : 'Stopped'),
  _ => (context.agmaUsesChinese ? '状态未知' : 'Unknown status'),
};

Color _activityForeground(ColorScheme colors) =>
    Color.lerp(colors.onSurfaceVariant, colors.surface, .12)!;

class TimelineRunTime extends StatelessWidget {
  const TimelineRunTime({super.key, required this.milliseconds});

  final int milliseconds;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final duration = Duration(milliseconds: milliseconds);
    final label = [
      if (duration.inHours > 0)
        (context.agmaUsesChinese
            ? '${duration.inHours} 小时'
            : '${duration.inHours} h'),
      if (duration.inMinutes > 0)
        (context.agmaUsesChinese
            ? '${duration.inMinutes.remainder(60)} 分钟'
            : '${duration.inMinutes.remainder(60)} min'),
      if (duration.inSeconds > 0)
        (context.agmaUsesChinese
            ? '${duration.inSeconds.remainder(60)} 秒'
            : '${duration.inSeconds.remainder(60)}s')
      else
        context.agmaText('不到 1 秒', 'Less than 1 second'),
    ].join(' ');
    return Padding(
      padding: const EdgeInsets.only(top: 8, bottom: 2),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            (context.agmaUsesChinese ? '已运行 $label' : 'Running for $label'),
            style: theme.textTheme.labelMedium?.copyWith(
              color: _activityForeground(theme.colorScheme),
            ),
          ),
          const SizedBox(height: 3),
          Divider(height: 1, color: theme.colorScheme.outlineVariant),
        ],
      ),
    );
  }
}

class TimelineActivities extends StatefulWidget {
  const TimelineActivities({
    super.key,
    required this.items,
    this.read,
    required this.openCommand,
  });

  final List<TimelineStep> items;
  final Future<List<TimelineStep>> Function(List<String> ids)? read;
  final void Function(String id) openCommand;

  @override
  State<TimelineActivities> createState() => _TimelineActivitiesState();
}

class _TimelineActivitiesState extends State<TimelineActivities> {
  final _scroll = ScrollController();
  final _details = <String, TimelineStep>{};
  bool _loading = false;
  bool _failed = false;

  @override
  void didUpdateWidget(TimelineActivities oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.items.length != widget.items.length) {
      final current = widget.items.map((item) => item.id).toSet();
      _details.removeWhere((id, _) => !current.contains(id));
    }
  }

  @override
  void dispose() {
    _scroll.dispose();
    super.dispose();
  }

  Future<void> _loadMore() async {
    final read = widget.read;
    if (_loading || read == null) return;
    final ids = widget.items
        .where((item) => !_details.containsKey(item.id))
        .take(8)
        .map((item) => item.id)
        .toList(growable: false);
    if (ids.isEmpty) return;
    setState(() {
      _loading = true;
      _failed = false;
    });
    try {
      final items = await read(ids);
      if (!mounted) return;
      final current = widget.items.map((item) => item.id).toSet();
      for (final item in items) {
        if (current.contains(item.id)) _details[item.id] = item;
      }
    } on CodedFailure {
      if (mounted) _failed = true;
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final foreground = _activityForeground(colors);
    final counts = <String, int>{};
    void count(String label, int value) {
      if (value > 0) {
        counts.update(label, (total) => total + value, ifAbsent: () => value);
      }
    }

    for (final item in widget.items) {
      if (item.activity case final activity?) count(activity.title(context), 1);
      if (item.changes case final change?) {
        count(context.agmaText('创建文件', 'Create file'), change.created);
        count(
          context.agmaText('编辑文件', 'Edit file'),
          change.total - change.created - change.removed,
        );
        count(context.agmaText('删除文件', 'Delete file'), change.removed);
      }
    }
    final summary = counts.entries
        .map((entry) {
          final files =
              entry.key.endsWith(context.agmaText('文件', 'file')) ||
              entry.key.endsWith('files') ||
              entry.key.contains('文件');
          if (context.agmaUsesChinese) {
            final unit = files && entry.key != '浏览文件' ? ' 个' : ' 次';
            return '${entry.key} ${entry.value}$unit';
          }
          final noun = entry.key.toLowerCase();
          if (entry.value == 1 || noun.endsWith('s')) {
            return '${entry.value} $noun';
          }
          return '${entry.value} ${noun}s';
        })
        .join(' · ');
    final unsuccessful = widget.items.any(
      (item) => item.status == 'failed' || item.status == 'declined',
    );
    return ExpansionTile(
      tilePadding: EdgeInsets.zero,
      childrenPadding: const EdgeInsetsDirectional.only(start: 6),
      minTileHeight: 48,
      iconColor: foreground,
      collapsedIconColor: foreground,
      shape: const Border(),
      collapsedShape: const Border(),
      onExpansionChanged: (open) {
        if (open && _details.isEmpty) unawaited(_loadMore());
      },
      title: Row(
        spacing: 6,
        children: [
          Icon(
            unsuccessful ? Icons.error_outline_rounded : Icons.terminal_rounded,
            size: 16,
            color: unsuccessful ? colors.error : foreground,
          ),
          Expanded(
            child: Text(
              summary,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: theme.textTheme.bodyMedium?.copyWith(color: foreground),
            ),
          ),
        ],
      ),
      children: [_detailsPane(context)],
    );
  }

  Widget _detailsPane(BuildContext context) {
    final visible = widget.read == null
        ? widget.items
        : [for (final item in widget.items) ?_details[item.id]];
    final hasMore = widget.read != null && visible.length < widget.items.length;
    return ConstrainedBox(
      constraints: BoxConstraints(
        maxHeight: math.min(264, MediaQuery.sizeOf(context).height * .38),
      ),
      child: ScrollConfiguration(
        behavior: ScrollConfiguration.of(context).copyWith(scrollbars: false),
        child: Scrollbar(
          controller: _scroll,
          child: ListView.builder(
            controller: _scroll,
            primary: false,
            shrinkWrap: true,
            padding: const EdgeInsetsDirectional.only(end: 6),
            itemCount:
                visible.length + (hasMore || _loading || _failed ? 1 : 0),
            itemBuilder: (context, index) {
              if (index == visible.length) {
                if (_loading) {
                  return Padding(
                    padding: const EdgeInsets.symmetric(vertical: 6),
                    child: Row(
                      spacing: 6,
                      children: [
                        const SizedBox.square(
                          dimension: 12,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        ),
                        Flexible(
                          child: Text(
                            context.agmaText('正在加载进度…', 'Loading progress…'),
                            style: Theme.of(context).textTheme.bodySmall,
                          ),
                        ),
                      ],
                    ),
                  );
                }
                return Align(
                  alignment: AlignmentDirectional.centerStart,
                  child: TextButton(
                    onPressed: _loadMore,
                    style: TextButton.styleFrom(
                      minimumSize: const Size(0, 30),
                      padding: const EdgeInsets.symmetric(horizontal: 8),
                      tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                    ),
                    child: Text(
                      _failed
                          ? context.agmaText(
                              '进度加载失败，重试',
                              'Progress could not be loaded. Retry',
                            )
                          : context.agmaText('加载更多进度', 'Load more progress'),
                    ),
                  ),
                );
              }
              final item = visible[index];
              if (item.activity case final activity?) {
                return _TimelineActivityRow(
                  activity: activity,
                  onTap: activity.hasDetails
                      ? () => widget.openCommand(item.id)
                      : null,
                );
              }
              final change = item.changes!;
              return Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  for (final file in change.files)
                    _FileRow(
                      file: file,
                      showCounts: change.status == 'completed',
                    ),
                  if (change.total > change.files.length)
                    Padding(
                      padding: const EdgeInsets.symmetric(vertical: 3),
                      child: Text(
                        (context.agmaUsesChinese
                            ? '文件明细 ${change.files.length} / ${change.total}'
                            : 'File details ${change.files.length} of ${change.total}'),
                        style: Theme.of(context).textTheme.bodySmall?.copyWith(
                          color: _activityForeground(
                            Theme.of(context).colorScheme,
                          ),
                        ),
                      ),
                    ),
                  if (change.status != 'completed')
                    Text(
                      (context.agmaUsesChinese
                          ? '文件改动 · ${_statusLabel(context, change.status)}'
                          : 'File changes · ${_statusLabel(context, change.status)}'),
                    ),
                ],
              );
            },
          ),
        ),
      ),
    );
  }
}

class _TimelineActivityRow extends StatelessWidget {
  const _TimelineActivityRow({required this.activity, this.onTap});

  final TimelineActivity activity;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final foreground = _activityForeground(colors);
    final style = theme.textTheme.bodySmall?.copyWith(
      color: foreground,
      height: 1.16,
    );
    final statusColor = switch (activity.status) {
      'failed' || 'declined' => colors.error,
      'inProgress' => colors.primary,
      _ => foreground,
    };
    final status = [
      _statusLabel(context, activity.status),
      if (activity.durationMs case final elapsed?)
        elapsed < 1000
            ? (context.agmaUsesChinese ? '$elapsed 毫秒' : '$elapsed ms')
            : (context.agmaUsesChinese
                  ? '${(elapsed / 1000).toStringAsFixed(1)} 秒'
                  : '${(elapsed / 1000).toStringAsFixed(1)}s'),
    ].join(' · ');
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(8),
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: 48),
        child: Row(
          spacing: 6,
          children: [
            Icon(
              switch (activity.kind) {
                'command' => Icons.terminal_rounded,
                'read' => Icons.description_outlined,
                'web_search' => Icons.search_rounded,
                'image_view' => Icons.image_outlined,
                _ => Icons.tune_rounded,
              },
              size: 14,
              color: foreground,
            ),
            Expanded(
              child: Text(
                activity.preview ?? activity.title(context),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: style?.copyWith(
                  fontFamily: activity.preview == null ? null : 'monospace',
                ),
              ),
            ),
            ConstrainedBox(
              constraints: BoxConstraints(
                maxWidth: MediaQuery.sizeOf(context).width * .32,
              ),
              child: Text(
                status,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: style?.copyWith(color: statusColor),
              ),
            ),
            if (onTap != null)
              Icon(Icons.chevron_right_rounded, size: 16, color: foreground),
          ],
        ),
      ),
    );
  }
}

class _FileRow extends StatelessWidget {
  const _FileRow({required this.file, required this.showCounts});

  final ChangedFile file;
  final bool showCounts;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final foreground = _activityForeground(theme.colorScheme);
    final style = theme.textTheme.bodySmall?.copyWith(color: foreground);
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 6),
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: 48),
        child: Row(
          spacing: 6,
          children: [
            Icon(
              switch (file.kind) {
                'add' => Icons.note_add_outlined,
                'delete' => Icons.remove_circle_outline,
                _ => Icons.description_outlined,
              },
              size: 15,
              color: foreground,
            ),
            Expanded(
              child: Tooltip(
                message: file.path,
                child: Text(
                  file.path.split('/').last,
                  semanticsLabel: file.path,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: style,
                ),
              ),
            ),
            if (showCounts && file.added != null && file.deleted != null)
              _DiffCounts(added: file.added!, deleted: file.deleted!)
            else
              Text(switch (file.kind) {
                'add' => context.agmaText('新增', 'Added'),
                'delete' => context.agmaText('删除', 'Deleted'),
                _ => context.agmaText('修改', 'Modified'),
              }, style: style),
          ],
        ),
      ),
    );
  }
}

class _DiffCounts extends StatelessWidget {
  const _DiffCounts({required this.added, required this.deleted});

  final int added;
  final int deleted;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final green = theme.brightness == Brightness.dark
        ? const Color(0xff91d5a1)
        : const Color(0xff22683d);
    final style = theme.textTheme.labelMedium;
    return Semantics(
      label: (context.agmaUsesChinese
          ? '新增 $added 行，删除 $deleted 行'
          : '$added lines added, $deleted removed'),
      excludeSemantics: true,
      child: Row(
        mainAxisSize: MainAxisSize.min,
        spacing: 5,
        children: [
          Text('+$added', style: style?.copyWith(color: green)),
          Text(
            '−$deleted',
            style: style?.copyWith(color: theme.colorScheme.error),
          ),
        ],
      ),
    );
  }
}
