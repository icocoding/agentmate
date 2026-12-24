import 'package:flutter/material.dart';

import 'language.dart';

class ThreadStatus extends StatelessWidget {
  const ThreadStatus(
    this.status, {
    super.key,
    this.unread = false,
    this.stale = false,
  });
  final String status;
  final bool unread;
  final bool stale;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final attention = theme.brightness == Brightness.dark
        ? Colors.orange.shade300
        : Colors.orange.shade900;
    final (label, color) = switch (stale ? 'stale' : status) {
      'running' => (context.agmaText('运行中', 'Running'), colors.primary),
      'approval' => (context.agmaText('待审批', 'Approval required'), attention),
      'input' => (context.agmaText('等待输入', 'Waiting for input'), attention),
      'idle' => (context.agmaText('空闲', 'Idle'), colors.onSurfaceVariant),
      'desktop' => (
        context.agmaText('DSH Desktop 使用中', 'Open in DSH Desktop'),
        colors.onSurfaceVariant,
      ),
      'not_loaded' => (
        context.agmaText('未载入', 'Not loaded'),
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
      _ => (
        context.agmaText('状态待查', 'Status unknown'),
        colors.onSurfaceVariant,
      ),
    };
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
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (unread && !stale)
          Tooltip(
            message: context.agmaText('有未读消息', 'Unread messages'),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Icons.circle, color: colors.error, size: 10),
                const SizedBox(width: 4),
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
            maxLines: MediaQuery.textScalerOf(context).scale(14) >= 20 ? 2 : 1,
            overflow: TextOverflow.ellipsis,
            style: theme.textTheme.bodySmall?.copyWith(
              color: color,
              fontWeight: FontWeight.w600,
            ),
          ),
        ),
      ],
    );
  }
}
