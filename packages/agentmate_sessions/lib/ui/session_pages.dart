import 'package:flutter/material.dart';

import 'language.dart';
import 'lists.dart';
import 'menu.dart';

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
      leading: drawer == null ? null : const AgmaMenuButton(),
      titleSpacing: 4,
      title: TextButton.icon(
        onPressed: onAdd,
        icon: const Icon(Icons.add_rounded, size: 20),
        label: Text(context.agmaText('添加连接', 'Add connection')),
      ),
      actions: [
        IconButton(
          tooltip:
              refreshTooltip ?? context.agmaText('刷新连接', 'Refresh connections'),
          onPressed: onAdd == null ? null : onRefresh,
          icon: const Icon(Icons.refresh_rounded),
        ),
      ],
    ),
    body: AgmaMenuSwipe(
      enabled: drawer != null,
      child: SafeArea(
        top: false,
        child: Center(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 520),
            child: RefreshIndicator(
              onRefresh: onRefresh,
              child: ListView(
                physics: const AlwaysScrollableScrollPhysics(),
                padding: const EdgeInsets.fromLTRB(20, 8, 20, 24),
                children: sections,
              ),
            ),
          ),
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
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(top: 18),
    child: ConnectionSection(
      context.agmaText('直连模式', 'Direct Connect'),
      child: hasHosts ? hosts : DirectPairTile(onTap: onPair),
    ),
  );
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
  Widget build(BuildContext context) => Scaffold(
    drawer: drawer,
    appBar: AppBar(
      leading: drawer != null
          ? const AgmaMenuButton()
          : ModalRoute.of(context)?.impliesAppBarDismissal == true
          ? const BackButton()
          : null,
      titleSpacing: 4,
      centerTitle: false,
      title: title,
      actions: actions,
    ),
    bottomNavigationBar: footer,
    body: AgmaMenuSwipe(
      enabled: drawer != null,
      child: RefreshIndicator(
        triggerMode: RefreshIndicatorTriggerMode.anywhere,
        onRefresh: onRefresh,
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.fromLTRB(16, 4, 16, 24),
          children: rows,
        ),
      ),
    ),
  );
}

class DirectoryNotice extends StatelessWidget {
  const DirectoryNotice({super.key, required this.text, this.onRetry});

  final String text;
  final VoidCallback? onRetry;

  @override
  Widget build(BuildContext context) => Semantics(
    liveRegion: true,
    child: Padding(
      padding: const EdgeInsets.symmetric(vertical: 8, horizontal: 16),
      child: Row(
        children: [
          Expanded(child: Text(text)),
          if (onRetry != null)
            TextButton(
              onPressed: onRetry,
              child: Text(context.agmaText('重试', 'Retry')),
            ),
        ],
      ),
    ),
  );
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
      padding: const EdgeInsets.fromLTRB(24, 56, 24, 24),
      child: Column(
        children: [
          Icon(icon, size: 40, color: muted),
          const SizedBox(height: 12),
          Text(
            title,
            textAlign: TextAlign.center,
            style: theme.textTheme.titleMedium,
          ),
          if (body case final body?) ...[
            const SizedBox(height: 6),
            Text(
              body,
              textAlign: TextAlign.center,
              style: theme.textTheme.bodyMedium?.copyWith(color: muted),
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
    appBar: AppBar(title: Text(context.agmaText('开启新会话', 'New conversation'))),
    body: SafeArea(
      child: ListView(
        padding: const EdgeInsets.all(20),
        keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
        children: [
          ...header,
          ?settings,
          ?attachmentChips,
          const SizedBox(height: 16),
          TextField(
            controller: controller,
            readOnly: readOnly,
            minLines: 3,
            maxLines: 6,
            textCapitalization: TextCapitalization.sentences,
            decoration: InputDecoration(
              labelText: context.agmaText('第一条消息', 'First message'),
            ),
            onChanged: onChanged,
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
  Widget build(BuildContext context) => PopupMenuButton<String>(
    tooltip: context.agmaText('设备设置', 'Device settings'),
    onSelected: (choice) {
      if (choice == 'refresh') onRefresh();
      if (choice == 'leave') onLeave();
    },
    itemBuilder: (_) => [
      PopupMenuItem(
        value: 'refresh',
        child: Text(context.agmaText('刷新会话', 'Refresh conversation')),
      ),
      PopupMenuItem(
        value: 'leave',
        child: Text(context.agmaText('离开当前连接', 'Leave current connection')),
      ),
    ],
  );
}
