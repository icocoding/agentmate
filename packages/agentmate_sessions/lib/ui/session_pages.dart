import 'dart:math' as math;

import 'package:flutter/cupertino.dart' show CupertinoSliverRefreshControl;
import 'package:flutter/material.dart';

import 'chat_style.dart';
import 'overlays.dart';

import 'glass.dart';

import 'language.dart';
import 'lists.dart';
import 'menu.dart';

/// Keep the bottom inset inside the scroll extent. An outer SafeArea would
/// cut a partially visible card off at a fixed line above the home indicator.
class AgmaDirectoryList extends StatelessWidget {
  const AgmaDirectoryList({
    super.key,
    required this.children,
    required this.onRefresh,
    this.padding = const EdgeInsets.fromLTRB(20, 8, 20, 24),
  });

  final List<Widget> children;
  final RefreshCallback onRefresh;
  final EdgeInsets padding;

  @override
  Widget build(BuildContext context) {
    final media = MediaQuery.of(context);
    final inset = media.viewInsets.bottom > 0
        ? 0.0
        : math.max(media.padding.bottom, media.systemGestureInsets.bottom);
    // The refresh control occupies scroll space below the fixed toolbar.
    // Bouncing physics provides that space even on Android and empty pages.
    // Clip even when a short list does not overflow its viewport: the
    // retiring spinner must never paint into the transparent app bar.
    return ClipRect(
      child: CustomScrollView(
        physics: const BouncingScrollPhysics(
          parent: AlwaysScrollableScrollPhysics(),
        ),
        scrollBehavior: ScrollConfiguration.of(context)
            .copyWith(overscroll: false),
        slivers: [
          CupertinoSliverRefreshControl(
            refreshTriggerPullDistance: 76,
            refreshIndicatorExtent: 48,
            onRefresh: onRefresh,
          ),
          SliverPadding(
            padding: padding.copyWith(bottom: padding.bottom + inset),
            sliver: SliverList.list(children: children),
          ),
        ],
      ),
    );
  }
}

class ConnectionsPage extends StatelessWidget {
  const ConnectionsPage({
    super.key,
    this.drawer,
    required this.onAdd,
    required this.onRefresh,
    this.refreshTooltip,
    required this.sections,
  });

  final Widget? drawer;
  final VoidCallback? onAdd;
  final Future<void> Function() onRefresh;
  final String? refreshTooltip;
  final List<Widget> sections;

  @override
  Widget build(BuildContext context) => Scaffold(
    drawer: drawer,

    appBar: AppBar(
      flexibleSpace: const AgmaToolbarSurface(),
      leading: drawer == null ? null : const AgmaMenuButton(),
      titleSpacing: drawer == null ? 20 : 4,
      title: Text(context.agmaText('Agma 社区版', 'Agma Community')),
      actions: [
        TextButton.icon(
          onPressed: onAdd,
          icon: const Icon(Icons.add_rounded, size: 20),
          label: Text(context.agmaText('添加连接', 'Add connection')),
        ),
        IconButton(
          tooltip:
              refreshTooltip ?? context.agmaText('刷新连接', 'Refresh connections'),
          onPressed: onRefresh,
          icon: const Icon(Icons.refresh_rounded),
        ),
      ],
    ),
    body: AgmaMenuSwipe(
      enabled: drawer != null,
      reserveBottom: false,
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 520),
          child: AgmaDirectoryList(onRefresh: onRefresh, children: sections),
        ),
      ),
    ),
  );
}

class DirectConnectionsSection extends StatelessWidget {
  const DirectConnectionsSection({
    super.key,
    required this.hasHosts,
    this.onPair,
    required this.hosts,
  });

  final bool hasHosts;
  final VoidCallback? onPair;
  final Widget hosts;

  @override
  Widget build(BuildContext context) {
    if (!hasHosts) {
      return Padding(
        padding: const EdgeInsets.only(top: 12),
        child: Column(
          children: [
            EmptyStateNotice(
              icon: Icons.phonelink_setup_outlined,
              title: context.agmaText('连接这台电脑', 'Connect this computer'),
              body: context.agmaText(
                '1. 在电脑上安装并启动 Agma Proxy\n2. 手机和电脑连到同一网络\n3. 扫码后，在电脑上确认六位配对码',
                '1. Install and start Agma Proxy on your computer\n2. Put the phone and computer on the same network\n3. Scan the QR code, then confirm the 6-digit code on the computer',
              ),
            ),
            FilledButton.icon(
              onPressed: onPair,
              icon: const Icon(Icons.qr_code_scanner_rounded),
              label: Text(context.agmaText('扫码连接', 'Scan to connect')),
            ),
          ],
        ),
      );
    }
    return Padding(
      padding: const EdgeInsets.only(top: 18),
      child: ConnectionSection(
        context.agmaText('已连接的电脑', 'Connected computers'),
        child: hosts,
      ),
    );
  }
}

class ProjectDirectoryPage extends StatelessWidget {
  const ProjectDirectoryPage({
    super.key,
    required this.title,
    this.drawer,
    this.actions = const [],
    this.footer,
    required this.onRefresh,
    required this.rows,
  });

  final Widget title;
  final Widget? drawer, footer;
  final List<Widget> actions, rows;
  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    final action = footer;
    final hasFooter = action != null;
    final leading = drawer != null
        ? const AgmaMenuButton()
        : ModalRoute.of(context)?.impliesAppBarDismissal == true
        ? const BackButton()
        : null;
    return Scaffold(
      drawer: drawer,

      appBar: AppBar(
        flexibleSpace: const AgmaToolbarSurface(),
        toolbarHeight: ProjectTitle.toolbarHeight(context),
        leading: leading,
        titleSpacing: 0,
        centerTitle: false,
        title: Padding(
          padding: EdgeInsetsDirectional.only(
            start: leading == null ? 20 : 4,
            end: actions.isEmpty ? 20 : 8,
          ),
          child: title,
        ),
        actions: actions,
      ),
      // Scaffold supplies the measured overlay height (including the safe
      // area) as bottom padding. Only the end of the scroll extent needs it.
      extendBody: hasFooter,
      bottomNavigationBar: action == null
          ? null
          : SafeArea(
              top: false,
              minimum: EdgeInsets.only(
                bottom: MediaQuery.systemGestureInsetsOf(context).bottom,
              ),
              child: action,
            ),
      body: AgmaMenuSwipe(
        enabled: drawer != null,
        reserveBottom: false,
        child: AgmaDirectoryList(
          onRefresh: onRefresh,
          padding: EdgeInsets.fromLTRB(16, 4, 16, hasFooter ? 8 : 24),
          children: rows,
        ),
      ),
    );
  }
}

class DirectoryNotice extends StatelessWidget {
  const DirectoryNotice({
    super.key,
    required this.text,
    this.onRetry,
    this.onClose,
  });

  final String text;
  final VoidCallback? onRetry;
  final VoidCallback? onClose;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    if (onClose != null) {
      return Semantics(
        liveRegion: true,
        child: TextFieldTapRegion(
          groupId: ComposerFrame,
          child: Padding(
            padding: const EdgeInsetsDirectional.only(start: 16, end: 6),
            child: Row(
              children: [
                Expanded(
                  child: Text(
                    text,
                    style: Theme.of(context).textTheme.bodySmall
                        ?.copyWith(color: colors.onSurface),
                  ),
                ),
                if (onRetry != null)
                  TextButton(
                    onPressed: onRetry,
                    child: Text(context.agmaText('重试', 'Retry')),
                  ),
                IconButton(
                  tooltip: context.agmaText('关闭', 'Close'),
                  onPressed: onClose,
                  icon: const Icon(Icons.close_rounded, size: 20),
                ),
              ],
            ),
          ),
        ),
      );
    }
    return Semantics(
      liveRegion: true,
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 8, horizontal: 4),
        child: DecoratedBox(
          decoration: BoxDecoration(
            color: colors.errorContainer,
            borderRadius: BorderRadius.circular(12),
          ),
          child: Padding(
            padding: const EdgeInsets.fromLTRB(12, 8, 8, 8),
            child: Row(
              children: [
                Icon(Icons.error_outline, color: colors.onErrorContainer),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    text,
                    style: TextStyle(color: colors.onErrorContainer),
                  ),
                ),
                if (onRetry != null)
                  TextButton(
                    onPressed: onRetry,
                    child: Text(context.agmaText('重试', 'Retry')),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// Centered empty state with a short reason and the next step.
class EmptyStateNotice extends StatelessWidget {
  const EmptyStateNotice({
    super.key,
    required this.icon,
    required this.title,
    this.body,
  });

  final IconData icon;
  final String title;
  final String? body;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final muted = theme.colorScheme.onSurfaceVariant;
    return Padding(
      padding: const EdgeInsets.fromLTRB(8, 48, 8, 24),
      child: Column(
        children: [
          AgmaGlass(
            radius: 28,
            child: SizedBox.square(
              dimension: 84,
              child: Icon(icon, size: 40, color: theme.colorScheme.primary),
            ),
          ),
          const SizedBox(height: 20),
          Text(
            title,
            textAlign: TextAlign.center,
            style: theme.textTheme.titleLarge,
          ),
          if (body case final body?) ...[
            const SizedBox(height: 6),
            Text(
              body,
              textAlign: TextAlign.center,
              style: theme.textTheme.bodyMedium?.copyWith(
                color: muted,
                height: 1.65,
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class NewConversationPage extends StatelessWidget {
  const NewConversationPage({
    super.key,
    required this.controller,
    required this.onChanged,
    this.header = const [],
    this.settings,
    this.attachmentChips,
    this.readOnly = false,
    this.feedback = const [],
    required this.actions,
  });

  final TextEditingController controller;
  final ValueChanged<String> onChanged;
  final List<Widget> header, feedback, actions;
  final Widget? settings, attachmentChips;
  final bool readOnly;

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(
      flexibleSpace: const AgmaToolbarSurface(),
      title: Text(context.agmaText('开启新会话', 'New conversation')),
    ),
    body: SafeArea(
      child: ListView(
        padding: const EdgeInsets.all(20),
        keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
        children: [
          ...header,
          ?attachmentChips,
          const SizedBox(height: 16),
          ComposerFrame(
            margin: EdgeInsets.zero,
            children: [
              TextField(
                groupId: ComposerFrame,
                controller: controller,
                readOnly: readOnly,
                onTapOutside: (_) => FocusScope.of(context).unfocus(),
                minLines: 3,
                maxLines: 6,
                textCapitalization: TextCapitalization.sentences,
                decoration: InputDecoration(
                  labelText: context.agmaText('第一条消息', 'First message'),
                  suffixIcon: MediaQuery.viewInsetsOf(context).bottom > 0
                      ? composerKeyboardButton(context)
                      : null,
                  filled: false,
                  contentPadding: const EdgeInsets.symmetric(
                    horizontal: 16,
                    vertical: 12,
                  ),
                  border: InputBorder.none,
                  enabledBorder: InputBorder.none,
                  focusedBorder: InputBorder.none,
                ),
                onChanged: onChanged,
              ),
              if (settings != null)
                Padding(
                  padding: const EdgeInsets.fromLTRB(5, 0, 5, 4),
                  child: settings,
                ),
            ],
          ),
          ...feedback,
          const SizedBox(height: 12),
          ...actions,
        ],
      ),
    ),
  );
}

class HarnessNewConversationNotice extends StatelessWidget {
  const HarnessNewConversationNotice({super.key});

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(top: 12),
    child: Text(
      context.agmaText(
        'DeepSeek Harness · 独立会话\n发送后，Harness 会将消息和执行所需的项目内容提交给 DeepSeek。',
        'DeepSeek Harness · Separate conversation\nHarness sends your message and project content needed for the task to DeepSeek.',
      ),
    ),
  );
}

class ConnectionHostSection extends StatelessWidget {
  const ConnectionHostSection({
    super.key,
    required this.title,
    this.actions,
    required this.hosts,
  });

  final String title;
  final Widget? actions;
  final List<Widget> hosts;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      Padding(
        padding: const EdgeInsetsDirectional.only(start: 2),
        child: Row(
          children: [
            Expanded(
              child: Semantics(
                header: true,
                child: Text(
                  title,
                  style: Theme.of(context).textTheme.titleLarge,
                ),
              ),
            ),
            ?actions,
          ],
        ),
      ),
      const SizedBox(height: 12),
      ...hosts,
    ],
  );
}

class DirectoryConnectionActions extends StatelessWidget {
  const DirectoryConnectionActions({
    super.key,
    required this.onRefresh,
    required this.onLeave,
  });

  final VoidCallback onRefresh, onLeave;

  @override
  Widget build(BuildContext context) => AgmaPopupButton<String>(
    tooltip: context.agmaText('更多操作', 'More actions'),
    onSelected: (choice) {
      if (choice == 'refresh') onRefresh();
      if (choice == 'leave') onLeave();
    },
    actions: [
      AgmaAction(
        'refresh',
        Icons.refresh_rounded,
        context.agmaText('刷新项目', 'Refresh projects'),
      ),
      AgmaAction(
        'leave',
        Icons.arrow_back_rounded,
        context.agmaText('返回上一页', 'Go back'),
      ),
    ],
  );
}
