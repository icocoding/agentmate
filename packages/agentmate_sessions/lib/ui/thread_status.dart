import 'package:flutter/material.dart';

import 'language.dart';
import 'workspace.dart';

class ThreadStatus extends StatelessWidget {
  const ThreadStatus(
    this.status, {
    super.key,
    this.unread = false,
    this.stale = false,
    this.singleLine = false,
    this.writerOwner,
  });
  final String status;
  final bool unread;
  final bool stale;
  final bool singleLine;
  final String? writerOwner;

  static String runningLabel(BuildContext context) =>
      context.agmaText('运行中', 'Running');

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final attention = theme.brightness == Brightness.dark
        ? Colors.orange.shade300
        : Colors.orange.shade900;
    final compact =
        AgmaWorkspace.of(context)?.widget.compactThreadStatus == true;
    final owner = switch (stale ? 'unknown' : writerOwner) {
      'desktop' when singleLine || compact => 'Desktop',
      'proxy' when singleLine || compact => 'Proxy',
      'other' when singleLine || compact => context.agmaText(
        '其他进程',
        'Other process',
      ),
      _ when compact => null,
      'desktop' => context.agmaText('持有方 · Desktop', 'Holder · Desktop'),
      'proxy' => context.agmaText('持有方 · Proxy', 'Holder · Proxy'),
      'other' => context.agmaText('持有方 · 其他进程', 'Holder · Other process'),
      'none' => context.agmaText('无人持有', 'No holder'),
      _ => context.agmaText('持有方待查', 'Holder unknown'),
    };
    final (label, color) = switch (stale ? 'stale' : status) {
      'running' => (runningLabel(context), colors.primary),
      'approval' => (context.agmaText('待审批', 'Approval required'), attention),
      'input' => (context.agmaText('等待输入', 'Waiting for input'), attention),
      'idle' => (context.agmaText('空闲', 'Idle'), colors.onSurfaceVariant),
      'desktop' => (
        context.agmaText('DSH Desktop 使用中', 'Open in DSH Desktop'),
        colors.onSurfaceVariant,
      ),
      'not_loaded' when compact => (
        context.agmaText('未载入', 'Not loaded'),
        colors.onSurfaceVariant,
      ),
      'not_loaded' => (
        context.agmaText('运行状态待查', 'Status unknown'),
        colors.onSurfaceVariant,
      ),
      'error' => (context.agmaText('运行异常', 'Execution error'), colors.error),
      'failed' => (context.agmaText('执行失败', 'Failed'), colors.error),
      'interrupted' => (
        context.agmaText('已停止', 'Stopped'),
        colors.onSurfaceVariant,
      ),
      'completed' => (
        context.agmaText('已结束', 'Ended'),
        colors.onSurfaceVariant,
      ),
      'offline' => (
        context.agmaText('宿主未连接', 'Host disconnected'),
        colors.error,
      ),
      'stale' => (
        context.agmaText('状态待刷新', 'Status needs refresh'),
        colors.onSurfaceVariant,
      ),
      _ when compact => (
        context.agmaText('状态未知', 'Unknown'),
        colors.onSurfaceVariant,
      ),
      _ => (
        context.agmaText('状态待查', 'Status unknown'),
        colors.onSurfaceVariant,
      ),
    };
    if (status == 'completed' && !stale && !unread) {
      return Text(
        label,
        style: theme.textTheme.bodySmall?.copyWith(color: color),
      );
    }
    final statusIcon = Icon(
      switch (status) {
        _ when stale => Icons.sync_problem_outlined,
        'running' => Icons.play_circle_fill_rounded,
        'desktop' => Icons.desktop_mac_outlined,
        'approval' => Icons.front_hand_rounded,
        'input' => Icons.chat_bubble_outline_rounded,
        'error' || 'failed' => Icons.error_outline,
        _ => Icons.circle_outlined,
      },
      size: 13,
      color: color,
    );
    if (status == 'desktop' && !stale) {
      final message = unread
          ? '$label · ${context.agmaText('有未读消息', 'Unread messages')}'
          : label;
      return Tooltip(
        message: message,
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            SizedBox.square(
              dimension: 20,
              child: Stack(
                alignment: Alignment.center,
                children: [
                  statusIcon,
                  if (unread)
                    PositionedDirectional(
                      top: 2,
                      end: 1,
                      child: Icon(Icons.circle, color: colors.error, size: 6),
                    ),
                ],
              ),
            ),
            const SizedBox(width: 3),
            Text(
              context.agmaText('使用中', 'In use'),
              maxLines: 1,
              style: theme.textTheme.bodySmall?.copyWith(
                color: color,
                fontWeight: FontWeight.w600,
              ),
            ),
          ],
        ),
      );
    }
    final state = Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (unread && !stale)
          Tooltip(
            message: context.agmaText('有未读消息', 'Unread messages'),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Icons.circle, color: colors.error, size: 10),
                if (!singleLine || writerOwner == null)
                  const SizedBox(width: 4),
                if (!singleLine || writerOwner == null)
                  Text(
                    context.agmaText('未读', 'Unread'),
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: colors.error,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
              ],
            ),
          )
        else
          statusIcon,
        const SizedBox(width: 5),
        Flexible(
          child: Text(
            label,
            maxLines:
                !singleLine && MediaQuery.textScalerOf(context).scale(14) >= 20
                ? 2
                : 1,
            overflow: TextOverflow.ellipsis,
            style: theme.textTheme.bodySmall?.copyWith(
              color: color,
              fontWeight: FontWeight.w600,
            ),
          ),
        ),
      ],
    );
    Widget explainStatus(Widget child) {
      if (stale || status != 'not_loaded') return child;
      return Tooltip(
        message: compact
            ? context.agmaText(
                '当前服务尚未载入此会话，仍可查看历史消息。',
                'This service has not loaded the conversation. You can still read its history.',
              )
            : context.agmaText(
                '当前宿主未载入此会话，无法确认运行状态。',
                'The current host has not loaded this conversation. Its running status is unknown.',
              ),
        child: child,
      );
    }

    if (writerOwner == null || owner == null) return explainStatus(state);
    final holder = Text(
      owner,
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      style: theme.textTheme.bodySmall?.copyWith(
        color: colors.onSurfaceVariant,
      ),
    );
    final info = singleLine
        ? Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Flexible(child: holder),
              const SizedBox(width: 8),
              Flexible(child: state),
            ],
          )
        : Wrap(
            alignment: WrapAlignment.end,
            crossAxisAlignment: WrapCrossAlignment.center,
            spacing: 12,
            runSpacing: 4,
            children: [holder, state],
          );
    return explainStatus(info);
  }
}
