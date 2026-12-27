import 'dart:ui' show FontFeature;

import 'package:flutter/material.dart';

import 'glass.dart';
import 'bottom_navigation.dart';

import 'language.dart';
import 'thread_watch.dart' show watchConversationLabel;

class ConversationLoading extends StatelessWidget {
  const ConversationLoading({super.key, required this.label});

  final String label;

  @override
  Widget build(BuildContext context) => Semantics(
    liveRegion: true,
    label: label,
    child: Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        const CircularProgressIndicator(),
        const SizedBox(height: 12),
        Text(label, style: Theme.of(context).textTheme.bodyMedium),
      ],
    ),
  );
}

class ConversationPage extends StatelessWidget {
  const ConversationPage({
    super.key,
    required this.title,
    required this.actions,
    required this.history,
    this.beforeHistory = const [],
    this.afterHistory = const [],
    this.onWatch,
    this.hasActivity = false,
  });

  final Widget title, history;
  final List<Widget> actions, beforeHistory, afterHistory;
  final VoidCallback? onWatch;
  final bool hasActivity;

  @override
  Widget build(BuildContext context) => Scaffold(
    backgroundColor: Theme.of(context).colorScheme.surface,
    bottomNavigationBar: AgmaBottomNavigation(
      selected: AgmaDestination.workspace,
      onWatch: onWatch,
      hasActivity: hasActivity,
    ),
    appBar: AppBar(
      toolbarHeight: MediaQuery.textScalerOf(context).scale(14) >= 20
          ? 208
          : 68,
      automaticallyImplyLeading: false,
      leadingWidth: 62,
      leading: ModalRoute.of(context)?.impliesAppBarDismissal == true
          ? const Padding(
              padding: EdgeInsetsDirectional.only(start: 12),
              child: Center(child: AgmaGlass(child: BackButton())),
            )
          : null,
      scrolledUnderElevation: 0,
      titleSpacing: ModalRoute.of(context)?.impliesAppBarDismissal == true
          ? 10
          : 20,
      title: title,
      actions: [
        for (final action in actions)
          if (action is ConversationActions)
            Center(child: AgmaGlass(child: action))
          else
            action,
      ],
    ),
    body: SafeArea(
      top: false,
      child: Column(
        children: [
          ...beforeHistory,
          Expanded(child: history),
          ...afterHistory,
        ],
      ),
    ),
  );
}

class ConversationViewport extends StatelessWidget {
  const ConversationViewport({
    super.key,
    required this.scroll,
    required this.hasUnread,
    required this.latest,
    required this.showUnread,
    required this.child,
  });
  final ScrollController scroll;
  final bool Function() hasUnread;
  final VoidCallback latest, showUnread;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return Stack(
      fit: StackFit.expand,
      children: [
        child,
        PositionedDirectional(
          end: 12,
          bottom: 6,
          child: ListenableBuilder(
            listenable: scroll,
            builder: (context, _) {
              final unread = hasUnread();
              if (!unread && (!scroll.hasClients || scroll.offset <= 84))
                return const SizedBox.shrink();
              if (!unread) {
                return IconButton(
                  tooltip: context.agmaText('回到最新消息', 'Jump to latest message'),
                  onPressed: latest,
                  style: IconButton.styleFrom(
                    minimumSize: const Size(48, 48),
                    backgroundColor: colors.surfaceContainerHigh,
                    foregroundColor: colors.onSurface,
                    side: BorderSide(color: colors.outlineVariant),
                  ),
                  icon: const Icon(Icons.keyboard_arrow_down_rounded, size: 22),
                );
              }
              return TextButton.icon(
                onPressed: showUnread,
                style: TextButton.styleFrom(
                  backgroundColor: colors.surfaceContainerHigh,
                  minimumSize: const Size(48, 48),
                  padding: const EdgeInsets.symmetric(horizontal: 10),
                ),
                icon: const Icon(Icons.arrow_downward_rounded, size: 16),
                label: Text(context.agmaText('有新消息', 'New message')),
              );
            },
          ),
        ),
      ],
    );
  }
}

class ConversationTimeline extends StatelessWidget {
  const ConversationTimeline({
    super.key,
    required this.scroll,
    required this.itemCount,
    required this.itemBuilder,
    this.findChildIndexCallback,
    this.onScroll,
  });
  final ScrollController scroll;
  final int itemCount;
  final IndexedWidgetBuilder itemBuilder;
  final ChildIndexGetter? findChildIndexCallback;
  final NotificationListenerCallback<ScrollNotification>? onScroll;

  @override
  Widget build(BuildContext context) =>
      NotificationListener<ScrollNotification>(
        onNotification: onScroll,
        child: Align(
          alignment: Alignment.topCenter,
          child: ListView.builder(
            key: const ValueKey('chat-history'),
            controller: scroll,
            reverse: true,
            shrinkWrap: true,
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.fromLTRB(20, 8, 20, 8),
            itemCount: itemCount,
            findChildIndexCallback: findChildIndexCallback,
            itemBuilder: itemBuilder,
          ),
        ),
      );
}

class ConversationActions extends StatelessWidget {
  const ConversationActions({
    super.key,
    required this.onSelected,
    this.nativeID,
    this.refreshEnabled = true,
    this.watching,
    this.stopEnabled,
    this.extra = const [],
  });

  final ValueChanged<String> onSelected;
  final String? nativeID;
  final bool refreshEnabled;
  final bool? watching, stopEnabled;
  final List<PopupMenuEntry<String>> extra;

  @override
  Widget build(BuildContext context) {
    final id = nativeID;
    return PopupMenuButton<String>(
      tooltip: context.agmaText('会话操作', 'Conversation actions'),
      icon: const Icon(Icons.more_horiz_rounded, size: 22),
      onSelected: (action) {
        if (action != 'native-id' || id == null) {
          onSelected(action);
          return;
        }
        showDialog<void>(
          context: context,
          builder: (context) => AlertDialog(
            title: Text(context.agmaText('原生会话 ID', 'Native conversation ID')),
            content: SelectableText(id),
            actions: [
              TextButton(
                onPressed: () => Navigator.pop(context),
                child: Text(context.agmaText('关闭', 'Close')),
              ),
            ],
          ),
        );
      },
      itemBuilder: (context) => [
        PopupMenuItem(
          value: 'trace',
          child: Text(context.agmaText('轨迹', 'Trace')),
        ),
        PopupMenuItem(
          value: 'project-files',
          child: Text(context.agmaText('项目文件', 'Project files')),
        ),
        if (id != null)
          PopupMenuItem(
            value: 'native-id',
            child: Text(context.agmaText('原生会话 ID', 'Native conversation ID')),
          ),
        ...extra,
        PopupMenuItem(
          enabled: refreshEnabled,
          value: 'refresh',
          child: Text(context.agmaText('刷新回复', 'Refresh reply')),
        ),
        if (watching case final watched?)
          PopupMenuItem(
            value: 'watch',
            child: Text(watchConversationLabel(context, watched)),
          ),
        if (stopEnabled case final enabled?)
          PopupMenuItem(
            enabled: enabled,
            value: 'stop',
            child: Text(context.agmaText('停止执行', 'Stop')),
          ),
      ],
    );
  }
}

class RunningConversation extends StatelessWidget {
  const RunningConversation(this.label, {super.key});
  final String label;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return Padding(
      padding: const EdgeInsetsDirectional.only(start: 6),
      child: Center(
        child: DecoratedBox(
          decoration: BoxDecoration(
            color: colors.primaryContainer,
            borderRadius: BorderRadius.circular(10),
          ),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
            child: Text(
              label,
              style: theme.textTheme.labelSmall?.copyWith(
                color: colors.onPrimaryContainer,
              ),
            ),
          ),
        ),
      ),
    );
  }
}

String shortConversationTime(int ms, {bool chinese = true}) {
  final d = Duration(milliseconds: ms);
  if (ms < 1000) return (chinese ? '$ms 毫秒' : '$ms ms');
  if (d.inHours > 0)
    return (chinese
        ? '${d.inHours} 小时 ${d.inMinutes % 60} 分'
        : '${d.inHours}h ${d.inMinutes % 60}m');
  if (d.inMinutes > 0)
    return (chinese
        ? '${d.inMinutes} 分 ${d.inSeconds % 60} 秒'
        : '${d.inMinutes}m ${d.inSeconds % 60}s');
  return (chinese ? '${d.inSeconds} 秒' : '${d.inSeconds}s');
}

class ConversationHistoryStats extends StatelessWidget {
  const ConversationHistoryStats({
    super.key,
    required this.turns,
    required this.steps,
    this.durations = const [],
  });
  final int turns, steps;
  final List<int> durations;

  @override
  Widget build(BuildContext context) {
    if (turns == 0 && steps == 0) return const SizedBox.shrink();
    final parts = [
      if (turns > 0) (context.agmaUsesChinese ? '$turns 轮' : '$turns turns'),
      (context.agmaUsesChinese ? '$steps 步' : '$steps steps'),
      if (durations.isNotEmpty)
        '${durations.length == turns ? context.agmaText("用时", 'Duration') : context.agmaText("已知用时", 'Known duration')} ${shortConversationTime(durations.reduce((a, b) => a + b), chinese: context.agmaUsesChinese)}',
    ];
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(12, 0, 12, 6),
      child: Text(
        (context.agmaUsesChinese
            ? '已载入  ${parts.join("  ·  ")}'
            : 'Loaded  ${parts.join("  ·  ")}'),
        maxLines: 2,
        overflow: TextOverflow.ellipsis,
        style: theme.textTheme.bodySmall?.copyWith(
          color: theme.colorScheme.onSurfaceVariant,
          fontFeatures: const [FontFeature.tabularFigures()],
        ),
      ),
    );
  }
}
