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
  });

  final AgmaDestination selected;
  final VoidCallback? onHome, onWatch, onGrid;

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
      IconData icon,
      VoidCallback? action,
    ) {
      final active = destination == selected;
      return Semantics(
        selected: active,
        child: IconButton(
          tooltip: label,
          onPressed: action,
          style: IconButton.styleFrom(
            minimumSize: const Size(72, 48),
            shape: const StadiumBorder(),
            foregroundColor: active
                ? colors.onSurface
                : colors.onSurfaceVariant,
            disabledForegroundColor: active
                ? colors.onSurface
                : colors.onSurfaceVariant.withValues(alpha: .45),
            backgroundColor: active
                ? colors.onSurface.withValues(alpha: .1)
                : null,
            disabledBackgroundColor: active
                ? colors.onSurface.withValues(alpha: .1)
                : null,
          ),
          icon: Icon(icon, size: 24),
        ),
      );
    }

    return SafeArea(
      top: false,
      minimum: const EdgeInsets.only(bottom: 4),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.center,
        mainAxisSize: MainAxisSize.max,
        spacing: 12,
        children: [
          button(
            AgmaDestination.connections,
            context.agmaText('连接主页', 'Connections home'),
            home ? Icons.home_rounded : Icons.home_outlined,
            home
                ? null
                : onHome ?? () => navigator.popUntil((route) => route.isFirst),
          ),
          button(
            AgmaDestination.watched,
            context.agmaText('查看关注的会话', 'View watched conversations'),
            selected == AgmaDestination.watched
                ? Icons.smart_toy_rounded
                : Icons.smart_toy_outlined,
            onWatch,
          ),
          button(
            AgmaDestination.workspace,
            home
                ? context.agmaText('更多菜单', 'More menu')
                : context.agmaText('返回上一级', 'Back to previous screen'),
            grid ? Icons.grid_view_rounded : Icons.grid_view_outlined,
            onGrid ?? (navigator.canPop() ? navigator.maybePop : null),
          ),
        ],
      ),
    );
  }
}
