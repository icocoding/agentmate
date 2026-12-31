import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'overlays.dart';

import 'workspace.dart';

import 'language.dart';
import 'thread_watch.dart' show watchConversationLabel;

class ConversationLoading extends StatelessWidget {
  const ConversationLoading({super.key, required this.label});

  final String label;

  @override
  Widget build(BuildContext context) => Semantics(
    liveRegion: true,
    label: label,
    child: LayoutBuilder(
      builder: (context, constraints) {
        if (constraints.maxHeight <
            60 + MediaQuery.textScalerOf(context).scale(24)) {
          return const Center(child: LinearProgressIndicator());
        }
        return Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const CircularProgressIndicator(),
            const SizedBox(height: 12),
            Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: Theme.of(context).textTheme.bodyMedium,
            ),
          ],
        );
      },
    ),
  );
}

// The scroll view paints into the space under the composer, but its controls
// and empty state stay in the unobstructed part of the page.
class _HistoryArea extends InheritedWidget {
  const _HistoryArea({required this.height, required super.child});
  final double height;

  @override
  bool updateShouldNotify(_HistoryArea oldWidget) => height != oldWidget.height;
}

class ConversationPage extends StatelessWidget {
  const ConversationPage({
    super.key,
    required this.title,
    required this.actions,
    required this.history,
    this.beforeHistory = const [],
    this.afterHistory = const [],
  });

  final Widget title, history;
  final List<Widget> actions, beforeHistory, afterHistory;

  @override
  Widget build(BuildContext context) => Scaffold(
    backgroundColor: Theme.of(context).colorScheme.surface,

    appBar: AppBar(
      toolbarHeight: MediaQuery.textScalerOf(context).scale(14) >= 20 ? 72 : 56,
      automaticallyImplyLeading: false,
      leadingWidth: 62,
      leading: ModalRoute.of(context)?.impliesAppBarDismissal == true
          ? const Padding(
              padding: EdgeInsetsDirectional.only(start: 12),
              child: BackButton(),
            )
          : null,
      scrolledUnderElevation: 0,
      titleSpacing: ModalRoute.of(context)?.impliesAppBarDismissal == true
          ? 10
          : 20,
      title: AgmaWorkspaceTitle(child: title),
      actions: actions,
    ),
    body: SafeArea(
      top: false,
      // Let scrolled messages paint through the home indicator area.
      bottom: false,
      child: Column(
        children: [
          ...beforeHistory,
          Expanded(
            child: LayoutBuilder(
              builder: (context, constraints) => Column(
                children: [
                  Expanded(
                    key: const ValueKey('conversation-history'),
                    child: _HistoryArea(
                      height: constraints.maxHeight,
                      child: history,
                    ),
                  ),
                  // On very short screens keep the input reachable even if
                  // its notices and attachments fill the remaining space.
                  ConstrainedBox(
                    constraints: BoxConstraints(
                      maxHeight: constraints.maxHeight,
                    ),
                    child: SafeArea(
                      top: false,
                      child: SingleChildScrollView(
                        primary: false,
                        reverse: true,
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          children: afterHistory,
                        ),
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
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
  Widget build(BuildContext context) {
    final area = context.dependOnInheritedWidgetOfExactType<_HistoryArea>();
    return LayoutBuilder(
      builder: (context, constraints) {
        final height = area?.height ?? constraints.maxHeight;
        // Derive the inset in this layout pass, including multi-line drafts,
        // error notices and attachments. At offset zero nothing is obscured.
        final inset = height - constraints.maxHeight;
        return OverflowBox(
          alignment: Alignment.topCenter,
          minHeight: height,
          maxHeight: height,
          child: NotificationListener<ScrollNotification>(
            onNotification: onScroll,
            child: Align(
              alignment: Alignment.topCenter,
              child: ListView.builder(
                key: const ValueKey('chat-history'),
                keyboardDismissBehavior:
                    ScrollViewKeyboardDismissBehavior.onDrag,
                controller: scroll,
                reverse: true,
                shrinkWrap: true,
                physics: const AlwaysScrollableScrollPhysics(),
                padding: EdgeInsets.fromLTRB(20, 8, 20, 8 + inset),
                itemCount: itemCount,
                findChildIndexCallback: findChildIndexCallback,
                itemBuilder: itemBuilder,
              ),
            ),
          ),
        );
      },
    );
  }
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
  final List<AgmaAction<String>> extra;

  @override
  Widget build(BuildContext context) {
    final id = nativeID;
    return AgmaPopupButton<String>(
      tooltip: context.agmaText('会话操作', 'Conversation actions'),
      icon: Icons.more_horiz_rounded,
      onSelected: (action) async {
        if (action != 'native-id' || id == null) {
          onSelected(action);
          return;
        }
        String message;
        try {
          await Clipboard.setData(ClipboardData(text: id));
          if (!context.mounted) return;
          message = context.agmaText('已复制会话 ID', 'Conversation ID copied');
        } on PlatformException {
          if (!context.mounted) return;
          message = context.agmaText('复制失败，请重试', 'Copy failed. Try again.');
        }
        ScaffoldMessenger.of(context)
            .showSnackBar(SnackBar(content: Text(message)));
      },
      actions: [
        AgmaAction(
          'trace',
          Icons.timeline_rounded,
          context.agmaText('轨迹', 'Trace'),
        ),
        AgmaAction(
          'project-files',
          Icons.folder_outlined,
          context.agmaText('项目文件', 'Project files'),
        ),
        if (id != null)
          AgmaAction(
            'native-id',
            Icons.content_copy_outlined,
            context.agmaText('复制会话 ID', 'Copy conversation ID'),
          ),
        ...extra,
        AgmaAction(
          'refresh',
          Icons.refresh_rounded,
          context.agmaText('刷新回复', 'Refresh reply'),
          enabled: refreshEnabled,
        ),
        if (watching case final watched?)
          AgmaAction(
            'watch',
            watched
                ? Icons.bookmark_remove_outlined
                : Icons.bookmark_add_outlined,
            watchConversationLabel(context, watched),
          ),
        if (stopEnabled case final enabled?)
          AgmaAction(
            'stop',
            Icons.stop_circle_outlined,
            context.agmaText('停止执行', 'Stop'),
            enabled: enabled,
            destructive: true,
          ),
      ],
    );
  }
}

class RunningConversation extends StatelessWidget {
  const RunningConversation(this.label, {super.key, this.onTap});
  final String label;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final badge = Padding(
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
    if (onTap == null) return badge;
    return Tooltip(
      message: context.agmaText('查看授权与问答', 'Check approvals and questions'),
      child: InkWell(
        borderRadius: BorderRadius.circular(10),
        onTap: onTap,
        child: badge,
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
      if (turns > 0)
        (context.agmaUsesChinese
            ? '$turns 轮'
            : turns == 1
            ? '1 turn'
            : '$turns turns'),
      (context.agmaUsesChinese
          ? '$steps 步'
          : steps == 1
          ? '1 step'
          : '$steps steps'),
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
