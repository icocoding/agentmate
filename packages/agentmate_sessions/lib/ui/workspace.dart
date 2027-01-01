import 'package:flutter/cupertino.dart' show CupertinoSearchTextField;
import 'package:flutter/material.dart';

import 'overlays.dart';

import 'package:flutter/services.dart';

import 'language.dart';

/// Session-local shortcuts. Keep credentials, drafts and message bodies in
/// their owning stores, and check the connection again before opening a row.
class AgmaWorkspace extends StatefulWidget {
  const AgmaWorkspace({
    super.key,
    required this.child,
    this.compactThreadStatus = false,
  });
  final Widget child;
  final bool compactThreadStatus;

  static AgmaWorkspaceState? of(BuildContext context) =>
      context.getInheritedWidgetOfExactType<_WorkspaceScope>()?.workspace;

  @override
  State<AgmaWorkspace> createState() => AgmaWorkspaceState();
}

class _WorkspaceScope extends InheritedWidget {
  const _WorkspaceScope({required this.workspace, required super.child});
  final AgmaWorkspaceState workspace;

  @override
  bool updateShouldNotify(_WorkspaceScope oldWidget) =>
      oldWidget.workspace != workspace;
}

class _RecentConversation {
  const _RecentConversation({
    required this.title,
    required this.source,
    required this.route,
    required this.available,
    required this.hasDraft,
    required this.reopen,
  });

  final String title, source;
  final ModalRoute<dynamic> route;
  final bool Function() available, hasDraft;
  final WidgetBuilder reopen;
}

class AgmaWorkspaceState extends State<AgmaWorkspace> {
  final _recent = <Object, _RecentConversation>{};

  bool get hasRecent => _recent.values.any((item) => item.available());

  @override
  Widget build(BuildContext context) =>
      _WorkspaceScope(workspace: this, child: widget.child);

  void remember(
    BuildContext context, {
    required Object id,
    required String title,
    required String source,
    required bool Function() available,
    required bool Function() hasDraft,
    required WidgetBuilder reopen,
  }) {
    final route = ModalRoute.of(context);
    if (route == null || !route.isCurrent || !available()) return;
    _recent.remove(id);
    _recent[id] = _RecentConversation(
      title: title,
      source: source,
      route: route,
      available: available,
      hasDraft: hasDraft,
      reopen: reopen,
    );
    if (_recent.length > 20) _recent.remove(_recent.keys.first);
  }

  Future<void> open(BuildContext context) async {
    final navigator = Navigator.of(context);
    final rows = _recent.values
        .where((item) => item.available())
        .toList()
        .reversed
        .toList();
    final selected = await showAgmaSheet<_RecentConversation>(
      context: context,
      useSafeArea: true,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (_) => _WorkspacePanel(rows: rows),
    );
    if (!mounted ||
        !navigator.mounted ||
        selected == null ||
        !selected.available()) {
      return;
    }
    final route = selected.route;
    if (route.isCurrent) return;
    if (route.isActive && route.navigator == navigator) {
      navigator.popUntil((candidate) => candidate == route);
    } else {
      await navigator.push<void>(MaterialPageRoute(builder: selected.reopen));
    }
  }
}

class AgmaWorkspaceTitle extends StatelessWidget {
  const AgmaWorkspaceTitle({super.key, required this.child});
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final workspace = AgmaWorkspace.of(context);
    if (workspace == null || !workspace.hasRecent) return child;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Flexible(child: child),
        IconButton(
          tooltip: context.agmaText('近期会话', 'Recent conversations'),
          onPressed: () {
            HapticFeedback.selectionClick();
            workspace.open(context);
          },
          icon: const Icon(Icons.keyboard_arrow_down_rounded, size: 19),
        ),
      ],
    );
  }
}

class _WorkspacePanel extends StatefulWidget {
  const _WorkspacePanel({required this.rows});
  final List<_RecentConversation> rows;

  @override
  State<_WorkspacePanel> createState() => _WorkspacePanelState();
}

class _WorkspacePanelState extends State<_WorkspacePanel> {
  String query = '';

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final rows = widget.rows
        .where(
          (item) =>
              item.available() &&
              '${item.title} ${item.source}'.toLowerCase().contains(query),
        )
        .toList();
    return FractionallySizedBox(
      heightFactor: .78,
      child: SafeArea(
        top: false,
        child: Padding(
          padding: EdgeInsets.only(
            bottom: MediaQuery.viewInsetsOf(context).bottom,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(20, 0, 20, 12),
                child: Text(
                  context.agmaText('近期会话', 'Recent conversations'),
                  style: theme.textTheme.titleLarge,
                ),
              ),
              if (widget.rows.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.fromLTRB(20, 0, 20, 8),
                  child: CupertinoSearchTextField(
                    prefixIcon: const Icon(Icons.search_rounded),
                    suffixIcon: const Icon(Icons.cancel_rounded),
                    placeholder: context.agmaText(
                      '搜索会话或项目',
                      'Search conversations or projects',
                    ),
                    onChanged: (text) =>
                        setState(() => query = text.trim().toLowerCase()),
                  ),
                ),
              Expanded(
                child: rows.isEmpty
                    ? Center(
                        child: Text(
                          query.isEmpty
                              ? context.agmaText(
                                  '打开会话后，可在这里快速切换。',
                                  'Open a conversation to switch back here.',
                                )
                              : context.agmaText(
                                  '没有匹配的会话',
                                  'No matching conversations',
                                ),
                          style: theme.textTheme.bodyMedium?.copyWith(
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                      )
                    : ListView.builder(
                        keyboardDismissBehavior:
                            ScrollViewKeyboardDismissBehavior.onDrag,
                        itemCount: rows.length,
                        itemBuilder: (context, index) {
                          final item = rows[index];
                          return ListTile(
                            contentPadding: const EdgeInsets.symmetric(
                              horizontal: 20,
                            ),
                            title: Text(
                              item.title,
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                            ),
                            subtitle: Text(
                              item.source,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                            ),
                            trailing: item.hasDraft()
                                ? Text(
                                    context.agmaText('草稿', 'Draft'),
                                    style: TextStyle(
                                      color: theme.colorScheme.primary,
                                    ),
                                  )
                                : const Icon(Icons.chevron_right_rounded),
                            onTap: () => Navigator.pop(context, item),
                          );
                        },
                      ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
