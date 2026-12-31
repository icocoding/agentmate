import 'package:flutter/material.dart';

import 'overlays.dart';

import 'glass.dart';

import '../agentmate_sessions.dart';
import 'conversation_view.dart';
import 'language.dart';
import 'timeline_record.dart';

String _shortTime(BuildContext context, int ms) =>
    shortConversationTime(ms, chinese: context.agmaUsesChinese);

bool _isStep(ConversationTraceRecord message) =>
    message.role == 'activity' || message.isProgress;

class TimelineHistoryStats extends StatelessWidget {
  const TimelineHistoryStats(this.messages, {super.key});
  final List<ConversationTraceRecord> messages;

  @override
  Widget build(BuildContext context) {
    final turns = <String>{};
    final times = <String, int>{};
    var steps = 0;
    for (final message in messages) {
      if (message.turn case final turn?) {
        turns.add(turn);
        if (message.runDurationMs case final duration?) times[turn] = duration;
      }
      if (_isStep(message)) steps++;
    }
    return ConversationHistoryStats(
      turns: turns.length,
      steps: steps,
      durations: times.values.toList(),
    );
  }
}

// The conversation API sends collapsed records. Fetch previews only while
// viewing the trace, in batches belonging to one turn, never on every poll.
class ConversationTraceList extends StatefulWidget {
  const ConversationTraceList({
    super.key,
    required this.messages,
    required this.scroll,
    required this.details,
    required this.read,
    required this.openCommand,
    required this.more,
    required this.loading,
    required this.loadEarlier,
    required this.readFull,
  });
  final List<ConversationTraceRecord> messages;
  final ScrollController scroll;
  final Map<String, TimelineStep> details;
  final Future<List<TimelineStep>> Function(List<String>)? read;
  final ValueChanged<String> openCommand;
  final bool more, loading;
  final VoidCallback loadEarlier;
  final Future<String> Function(String) readFull;

  @override
  State<ConversationTraceList> createState() => _ConversationTraceListState();
}

class _ConversationTraceListState extends State<ConversationTraceList> {
  Map<String, TimelineStep> get _details => widget.details;
  final _pending = <String, String>{};
  final _failed = <String>{};
  bool _busy = false;

  void _queue(ConversationTraceRecord row) {
    if (widget.read == null ||
        row.role != 'activity' ||
        row.activity?.kind == 'reasoning' ||
        row.activity?.status == 'inProgress' ||
        row.turn == null ||
        _details.containsKey(row.id) ||
        _failed.contains(row.id)) {
      return;
    }
    _pending[row.id] = row.turn!;
    if (!_busy) {
      _busy = true;
      WidgetsBinding.instance.addPostFrameCallback((_) => _resolve());
    }
  }

  Future<void> _resolve() async {
    while (mounted && _pending.isNotEmpty && widget.read != null) {
      final turn = _pending.values.first;
      final ids = _pending.keys
          .where((id) => _pending[id] == turn)
          .take(8)
          .toList();
      try {
        final details = await widget.read!(ids);
        if (!mounted) return;
        for (final item in details) {
          _details[item.id] = item;
        }
      } on CodedFailure {
        _failed.addAll(ids);
      }
      for (final id in ids) {
        _pending.remove(id);
      }
      if (mounted) setState(() {});
    }
    _busy = false;
  }

  @override
  Widget build(BuildContext context) {
    final steps = widget.messages.where(_isStep).toList(growable: false);
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    if (steps.isEmpty && !widget.more) {
      return Center(
        child: Text(
          context.agmaText('暂无执行轨迹', 'No execution trace'),
          style: theme.textTheme.bodyMedium?.copyWith(
            color: colors.onSurfaceVariant,
          ),
        ),
      );
    }
    return Align(
      alignment: Alignment.topCenter,
      child: ListView.builder(
        key: const PageStorageKey('trace-history'),
        controller: widget.scroll,
        reverse: true,
        shrinkWrap: true,
        padding: const EdgeInsets.symmetric(vertical: 6),
        itemCount: steps.length + (widget.more ? 1 : 0),
        itemBuilder: (context, index) {
          if (index == steps.length) {
            return Center(
              child: TextButton(
                onPressed: widget.loading ? null : widget.loadEarlier,
                child: Text(context.agmaText('加载更早轨迹', 'Load earlier traces')),
              ),
            );
          }
          final row = steps[steps.length - 1 - index];
          _queue(row);
          final detail = _details[row.id];
          final activity = detail?.activity ?? row.activity;
          final files = detail?.changes ?? row.changes;
          final status = activity?.status ?? files?.status;
          final failed = status == 'failed' || status == 'declined';
          final retry = _failed.contains(row.id);
          final icon = switch (activity?.kind) {
            'reasoning' => Icons.psychology_outlined,
            'command' => Icons.terminal_rounded,
            'read' => Icons.description_outlined,
            'web_search' => Icons.travel_explore_outlined,
            'image_view' => Icons.image_outlined,
            _ =>
              files != null
                  ? Icons.difference_outlined
                  : row.isProgress
                  ? Icons.bubble_chart_outlined
                  : Icons.auto_awesome_outlined,
          };
          final title = row.isProgress
              ? context.agmaText('进度', 'Progress')
              : files != null
              ? context.agmaText('文件改动', 'File changes')
              : activity?.title(context) ??
                    context.agmaText('调用工具', 'Call tool');
          final statusLabel = switch (status) {
            'completed' => context.agmaText('完成', 'Done'),
            'failed' => context.agmaText('失败', 'Failed'),
            'declined' => context.agmaText('未获批准', 'Not approved'),
            'inProgress' => context.agmaText('运行中', 'Running'),
            'interrupted' => context.agmaText('已停止', 'Stopped'),
            _ => '',
          };
          final preview = retry
              ? context.agmaText(
                  '明细未载入，点按重试',
                  'Details not loaded. Tap to retry',
                )
              : row.isProgress
              ? row.traceText
              : files != null
              ? ((context.agmaUsesChinese
                    ? '${files.total} 个文件${files.files.isEmpty ? "" : " · ${files.files.first.path}"}'
                    : '${files.total} files${files.files.isEmpty ? "" : " · ${files.files.first.path}"}'))
              : activity?.preview ?? statusLabel;
          final elapsed = activity?.durationMs;
          return InkWell(
            key: ValueKey(row.id),
            onTap: () {
              if (retry) {
                setState(() => _failed.remove(row.id));
              } else if (activity?.hasDetails == true) {
                widget.openCommand(row.id);
              } else {
                _showStep(row, title, statusLabel, preview, files, elapsed);
              }
            },
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 5),
              child: Row(
                children: [
                  Icon(
                    failed ? Icons.error_outline_rounded : icon,
                    size: 17,
                    color: failed ? colors.error : colors.onSurfaceVariant,
                  ),
                  const SizedBox(width: 8),
                  Text(
                    title,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: failed ? colors.error : colors.onSurface,
                      fontWeight: FontWeight.w500,
                    ),
                  ),
                  Text('  ·  ', style: TextStyle(color: colors.outline)),
                  Expanded(
                    child: Text(
                      preview.replaceAll(RegExp(r'\s+'), ' '),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.bodyMedium?.copyWith(
                        color: colors.onSurfaceVariant,
                      ),
                    ),
                  ),
                  if (elapsed != null)
                    Padding(
                      padding: const EdgeInsetsDirectional.only(start: 8),
                      child: Text(
                        _shortTime(context, elapsed),
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: colors.onSurfaceVariant,
                        ),
                      ),
                    ),
                ],
              ),
            ),
          );
        },
      ),
    );
  }

  void _showStep(
    ConversationTraceRecord row,
    String title,
    String status,
    String preview,
    TimelineFileChange? files,
    int? ms,
  ) {
    final full = row.truncated ? widget.readFull(row.id) : null;
    showAgmaSheet<void>(
      context: context,
      showDragHandle: true,
      isScrollControlled: true,
      useSafeArea: true,
      builder: (context) => SafeArea(
        child: ConstrainedBox(
          constraints: BoxConstraints(
            maxHeight: MediaQuery.sizeOf(context).height * .66,
          ),
          child: SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(22, 0, 22, 24),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  [
                    title,
                    if (status.isNotEmpty) status,
                    if (ms != null) _shortTime(context, ms),
                  ].join(' · '),
                  style: Theme.of(context).textTheme.titleMedium,
                ),
                const SizedBox(height: 12),
                if (files != null && files.files.isNotEmpty) ...[
                  for (final f in files.files)
                    Padding(
                      padding: const EdgeInsets.symmetric(vertical: 4),
                      child: SelectableText(
                        [
                          f.path,
                          if (f.added != null) '+${f.added}',
                          if (f.deleted != null) '−${f.deleted}',
                        ].join('  '),
                      ),
                    ),
                  if (files.files.length < files.total)
                    Text(
                      (context.agmaUsesChinese
                          ? '已显示 ${files.files.length} / ${files.total} 个文件'
                          : 'Showing ${files.files.length} of ${files.total} files'),
                    ),
                ] else if (full != null)
                  FutureBuilder<String>(
                    future: full,
                    builder: (_, result) => SelectableText(
                      result.data ??
                          (result.hasError
                              ? (context.agmaUsesChinese
                                    ? '$preview…（全文暂不可用）'
                                    : '$preview… (full message unavailable)')
                              : preview),
                    ),
                  )
                else if (preview != status)
                  SelectableText(preview),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class ConversationTracePage extends StatelessWidget {
  const ConversationTracePage({super.key, required this.body});

  final Widget body;

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(
      flexibleSpace: const AgmaToolbarSurface(),
      title: Text(context.agmaText('轨迹', 'Trace')),
    ),
    body: SafeArea(top: false, child: body),
  );
}
