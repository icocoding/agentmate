import 'package:flutter/material.dart';

import 'language.dart';

class AgmaMenuButton extends StatelessWidget {
  const AgmaMenuButton({super.key});

  @override
  Widget build(BuildContext context) => IconButton(
    tooltip: context.agmaText('打开菜单', 'Open menu'),
    onPressed: Scaffold.of(context).openDrawer,
    icon: const Icon(Icons.menu_rounded),
  );
}

class AgmaMenuSwipe extends StatefulWidget {
  const AgmaMenuSwipe({super.key, required this.child, this.enabled = true});

  final Widget child;
  final bool enabled;

  @override
  State<AgmaMenuSwipe> createState() => _AgmaMenuSwipeState();
}

class _AgmaMenuSwipeState extends State<AgmaMenuSwipe> {
  double _startX = 0;

  @override
  Widget build(BuildContext context) {
    if (!widget.enabled) return widget.child;

    final handlesAndroidBack =
        Theme.of(context).platform == TargetPlatform.android &&
        ModalRoute.of(context)?.isFirst == true;
    return PopScope<Object?>(
      canPop: !handlesAndroidBack,
      onPopInvokedWithResult: (didPop, _) {
        if (didPop || !handlesAndroidBack) return;
        final scaffold = Scaffold.of(context);
        if (scaffold.isDrawerOpen) {
          scaffold.closeDrawer();
        } else {
          scaffold.openDrawer();
        }
      },
      child: GestureDetector(
        behavior: HitTestBehavior.translucent,
        excludeFromSemantics: true,
        onHorizontalDragStart: (details) => _startX = details.globalPosition.dx,
        onHorizontalDragEnd: (details) {
          if (_startX - details.globalPosition.dx >= 56) {
            Scaffold.of(context).openDrawer();
          }
        },
        child: widget.child,
      ),
    );
  }
}
