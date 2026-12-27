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
  const AgmaMenuSwipe({
    super.key,
    required this.child,
    this.enabled = true,
    this.reserveBottom = true,
  });

  final Widget child;
  final bool enabled, reserveBottom;

  @override
  State<AgmaMenuSwipe> createState() => _AgmaMenuSwipeState();
}

class _AgmaMenuSwipeState extends State<AgmaMenuSwipe> {
  double _startX = 0;

  @override
  Widget build(BuildContext context) {
    final media = MediaQuery.of(context);
    final body = SafeArea(
      top: false,
      bottom: widget.reserveBottom,
      minimum: EdgeInsets.only(
        bottom: widget.reserveBottom && media.viewInsets.bottom == 0
            ? media.systemGestureInsets.bottom
            : 0,
      ),
      child: widget.child,
    );
    if (!widget.enabled) return body;

    final handlesAndroidBack =
        Theme.of(context).platform == TargetPlatform.android &&
        ModalRoute.of(context)?.isFirst == true;
    return PopScope<Object?>(
      // Android owns both edge gestures. Keep the root route in the app so
      // the first back gesture can open the menu. An open drawer already
      // supplies a LocalHistoryEntry that handles the next back gesture.
      canPop: !handlesAndroidBack || Scaffold.of(context).isDrawerOpen,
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
          final distance = details.globalPosition.dx - _startX;
          if ((_startX <= 32 && distance >= 56) || distance <= -56) {
            Scaffold.of(context).openDrawer();
          }
        },
        child: body,
      ),
    );
  }
}
