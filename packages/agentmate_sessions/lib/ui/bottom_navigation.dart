import 'package:flutter/material.dart';

import 'language.dart';

enum AgmaDestination { connections, watched, workspace }

/// Keep the route stack intact when opening a watch list from a conversation.
class AgmaBottomNavigation extends StatelessWidget {
  const AgmaBottomNavigation({
    super.key,
    required this.selected,
    this.onHome,
    this.onWatch,
    this.onGrid,
    this.hasActivity = false,
  });

  final AgmaDestination selected;
  final VoidCallback? onHome, onWatch, onGrid;
  final bool hasActivity;

  @override
  Widget build(BuildContext context) {
    if (MediaQuery.viewInsetsOf(context).bottom > 0) {
      return const SizedBox.shrink();
    }
    final navigator = Navigator.of(context);
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final home = selected == AgmaDestination.connections;
    final grid = selected == AgmaDestination.workspace;
    Widget button(
      AgmaDestination destination,
      String label,
      Widget icon,
      VoidCallback? action,
    ) {
      final active = destination == selected;
      return Semantics(
        selected: active,
        child: IconButton(
          tooltip: label,
          onPressed: action,
          style: IconButton.styleFrom(
            minimumSize: const Size(68, 44),
            shape: const StadiumBorder(),
            foregroundColor: active
                ? colors.onSurface
                : colors.onSurface.withValues(alpha: .54),
            disabledForegroundColor: active
                ? colors.onSurface
                : colors.onSurfaceVariant.withValues(alpha: .45),
            backgroundColor: active
                ? colors.onSurface.withValues(alpha: .08)
                : null,
            disabledBackgroundColor: active
                ? colors.onSurface.withValues(alpha: .08)
                : null,
          ),
          icon: icon,
        ),
      );
    }

    return SafeArea(
      top: false,
      minimum: const EdgeInsets.only(top: 8, bottom: 12),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.center,
        mainAxisSize: MainAxisSize.max,
        spacing: 20,
        children: [
          button(
            AgmaDestination.connections,
            context.agmaText('连接主页', 'Connections home'),
            Icon(home ? Icons.home_rounded : Icons.home_outlined, size: 25),
            home
                ? null
                : onHome ?? () => navigator.popUntil((route) => route.isFirst),
          ),
          button(
            AgmaDestination.watched,
            context.agmaText('查看关注的会话', 'View watched conversations'),
            Badge(
              isLabelVisible: hasActivity,
              backgroundColor: const Color(0xfff27925),
              smallSize: 9,
              offset: const Offset(1, -1),
              child: Icon(
                selected == AgmaDestination.watched
                    ? Icons.cloud_rounded
                    : Icons.cloud_outlined,
                size: 26,
              ),
            ),
            onWatch,
          ),
          button(
            AgmaDestination.workspace,
            home
                ? context.agmaText('更多菜单', 'More menu')
                : context.agmaText('返回上一级', 'Back to previous screen'),
            const _WorkspaceGlyph(),
            onGrid ?? (navigator.canPop() ? navigator.maybePop : null),
          ),
        ],
      ),
    );
  }
}

class _WorkspaceGlyph extends StatelessWidget {
  const _WorkspaceGlyph();

  @override
  Widget build(BuildContext context) {
    final color = IconTheme.of(context).color;
    return SizedBox.square(
      dimension: 20,
      child: Wrap(
        spacing: 3,
        runSpacing: 3,
        children: [
          for (var i = 0; i < 4; i++)
            DecoratedBox(
              decoration: BoxDecoration(shape: BoxShape.circle, color: color),
              child: const SizedBox.square(dimension: 8.5),
            ),
        ],
      ),
    );
  }
}
