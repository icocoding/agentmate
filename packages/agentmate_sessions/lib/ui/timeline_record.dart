import 'dart:async';
import 'dart:math' as math;
import 'dart:typed_data';

import 'package:flutter/material.dart';

import '../agentmate_sessions.dart';
import 'chat_image.dart';
import 'language.dart';
import 'conversation_view.dart' show shortConversationTime;

extension TimelineActivityLabel on TimelineActivity {
  String title(BuildContext context) => switch (kind) {
    'reasoning' => context.agmaText('推理', 'Reasoning'),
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
            (context.agmaUsesChinese ? '已运行 $label' : 'Elapsed: $label'),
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

class TimelineEvent extends StatelessWidget {
  const TimelineEvent({
    super.key,
    required this.activity,
    required this.openTrace,
  });
  final VoidCallback openTrace;
  final TimelineActivity activity;
  @override
  Widget build(BuildContext context) {
    final active = activity.status == 'inProgress';
    final reasoning = activity.kind == 'reasoning';
    final text = activity.preview?.trim() ?? '';
    final theme = Theme.of(context);
    final color = theme.colorScheme.onSurfaceVariant;
    if (active && !reasoning) {
      return _HistoryDisclosure(
        icon: Icons.article_outlined,
        label: context.agmaText('正在运行命令', 'Running command'),
        onTap: openTrace,
      );
    }
    final label = active
        ? context.agmaText('推理中', 'Reasoning…')
        : activity.title(context);
    final style = theme.textTheme.bodyMedium?.copyWith(
      color: color,
      height: 1.28,
    );
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 5),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsetsDirectional.only(top: 1, end: 6),
            child: Icon(
              reasoning ? Icons.psychology_outlined : Icons.terminal_rounded,
              size: 16,
              color: active ? theme.colorScheme.primary : color,
            ),
          ),
          Expanded(
            child: Text.rich(
              TextSpan(
                style: style,
                children: [
                  TextSpan(
                    text: label,
                    style: const TextStyle(fontWeight: FontWeight.w600),
                  ),
                  if (text.isNotEmpty) TextSpan(text: '  ·  $text'),
                  if (activity.durationMs case final ms?)
                    TextSpan(
                      text:
                          '  ·  ${shortConversationTime(ms, chinese: context.agmaUsesChinese)}',
                    ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _HistoryDisclosure extends StatelessWidget {
  const _HistoryDisclosure({
    required this.icon,
    required this.label,
    required this.onTap,
    this.expanded = false,
    this.failed = false,
  });
  final IconData icon;
  final String label;
  final VoidCallback? onTap;
  final bool expanded, failed;
  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final color = _activityForeground(theme.colorScheme);
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(8),
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: 34),
        child: Row(
          children: [
            Icon(
              icon,
              size: 16,
              color: failed ? theme.colorScheme.error : color,
            ),
            const SizedBox(width: 9),
            Flexible(
              child: Text(
                label,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.bodyMedium?.copyWith(
                  color: color,
                  height: 1.25,
                ),
              ),
            ),
            if (onTap != null)
              Icon(
                expanded
                    ? Icons.keyboard_arrow_down_rounded
                    : Icons.chevron_right_rounded,
                size: 17,
                color: color,
              ),
          ],
        ),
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
    this.loadViewedImage,
  });

  final List<TimelineStep> items;
  final Future<List<TimelineStep>> Function(List<String> ids)? read;
  final void Function(String id) openCommand;
  final Future<Uint8List> Function(int index)? loadViewedImage;

  @override
  State<TimelineActivities> createState() => _TimelineActivitiesState();
}

class _TimelineActivitiesState extends State<TimelineActivities> {
  final _scroll = ScrollController();
  final _details = <String, TimelineStep>{};
  bool _loading = false;
  bool _failed = false;
  bool _expanded = false;
  bool get _images => widget.items.first.activity?.kind == 'image_view';
  bool get _commands =>
      const {'command', 'read'}.contains(widget.items.first.activity?.kind);
  bool get _single => _commands && widget.items.length == 1;
  @override
  void initState() {
    super.initState();
    _loadSingle();
  }

  void _loadSingle() {
    if (_single &&
        widget.read != null &&
        widget.items.first.activity?.preview == null) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted && _single) unawaited(_loadMore());
      });
    }
  }

  @override
  void didUpdateWidget(TimelineActivities oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.items.length != widget.items.length) {
      final current = widget.items.map((item) => item.id).toSet();
      _details.removeWhere((id, _) => !current.contains(id));
      if (_single) _loadSingle();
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
    final counts = <String, int>{};
    void addCount(String label, int value) {
      if (value > 0) {
        counts.update(label, (total) => total + value, ifAbsent: () => value);
      }
    }

    for (final item in widget.items) {
      if (item.activity case final activity?)
        addCount(activity.title(context), 1);
      if (item.changes case final change?) {
        addCount(context.agmaText('创建文件', 'Create file'), change.created);
        addCount(
          context.agmaText('编辑文件', 'Edit file'),
          change.total - change.created - change.removed,
        );
        addCount(context.agmaText('删除文件', 'Delete file'), change.removed);
      }
    }
    var summary = counts.entries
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
    final count = widget.items.length;
    final first = widget.items.first;
    final command = (_details[first.id] ?? first).activity;
    final preview = command?.preview;
    if (_commands) {
      summary = context.agmaText(
        '已运行 $count 条命令',
        count == 1 ? 'Ran one command' : 'Ran $count commands',
      );
      if (_single && preview != null && preview.isNotEmpty) {
        summary = unsuccessful
            ? context.agmaText('运行失败 $preview', 'Failed $preview')
            : context.agmaText('已运行 $preview', 'Ran $preview');
      }
    } else if (_images) {
      summary = count == 1
          ? context.agmaText('已查看一张图像', 'Viewed an image')
          : context.agmaText('已查看 $count 张图像', 'Viewed $count images');
    }
    final direct = _single && command?.hasDetails == true;
    final header = _HistoryDisclosure(
      icon: unsuccessful
          ? Icons.error_outline_rounded
          : _images
          ? Icons.image_outlined
          : _commands
          ? Icons.terminal_rounded
          : first.changes != null
          ? Icons.difference_outlined
          : Icons.build_outlined,
      label: summary,
      expanded: _expanded,
      failed: unsuccessful,
      onTap: direct
          ? () => widget.openCommand(first.id)
          : _single && preview != null && !_failed
          ? null
          : () {
              setState(() => _expanded = !_expanded);
              if (_expanded && !_images && _details.isEmpty)
                unawaited(_loadMore());
            },
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        header,
        if (_expanded && !direct)
          Container(
            margin: const EdgeInsetsDirectional.only(
              start: 7,
              top: 2,
              bottom: 5,
            ),
            padding: const EdgeInsetsDirectional.only(start: 15),
            decoration: BoxDecoration(
              border: BorderDirectional(
                start: BorderSide(
                  color: colors.outlineVariant.withValues(alpha: .48),
                ),
              ),
            ),
            child: _images && widget.loadViewedImage != null
                ? Wrap(
                    spacing: 7,
                    runSpacing: 7,
                    children: [
                      for (final (index, item) in widget.items.indexed)
                        ChatImage(
                          key: ValueKey(item.id),
                          label: context.agmaText(
                            '图像 ${index + 1}',
                            'Image ${index + 1}',
                          ),
                          thumbnail: true,
                          load: () => widget.loadViewedImage!(index),
                        ),
                    ],
                  )
                : _detailsPane(context),
          ),
      ],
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
    if (const {'command', 'read'}.contains(activity.kind) &&
        activity.status == 'completed' &&
        activity.preview != null) {
      final preview = activity.preview!;
      return _HistoryDisclosure(
        icon: Icons.terminal_rounded,
        label: context.agmaText('已运行 $preview', 'Ran $preview'),
        onTap: onTap,
      );
    }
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
        constraints: const BoxConstraints(minHeight: 34),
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
        constraints: const BoxConstraints(minHeight: 34),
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
