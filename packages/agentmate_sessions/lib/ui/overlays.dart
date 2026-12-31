import 'dart:ui' show ImageFilter;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'glass.dart';

const _scrim = Color(0x380b1424);

/// Keep Flutter's sheet route, drag dismissal and safe-area handling.
Future<T?> showAgmaSheet<T>({
  required BuildContext context,
  required WidgetBuilder builder,
  bool isScrollControlled = false,
  bool showDragHandle = false,
  bool useSafeArea = true,
}) => showModalBottomSheet<T>(
  context: context,
  useSafeArea: useSafeArea,
  isScrollControlled: isScrollControlled,
  showDragHandle: false,
  backgroundColor: Colors.transparent,
  barrierColor: _scrim,
  elevation: 0,
  shape: const RoundedRectangleBorder(),
  builder: (context) => SafeArea(
    top: false,
    left: false,
    right: false,
    child: Padding(
      padding: const EdgeInsets.fromLTRB(12, 0, 12, 10),
      child: AgmaGlass(
        child: Material(
          type: MaterialType.transparency,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              if (showDragHandle)
                Center(
                  child: Container(
                    width: 36,
                    height: 4,
                    margin: const EdgeInsets.symmetric(vertical: 12),
                    decoration: BoxDecoration(
                      color: Theme.of(context).colorScheme.onSurface
                          .withValues(alpha: .24),
                      borderRadius: BorderRadius.circular(2),
                    ),
                  ),
                ),
              Flexible(child: Builder(builder: builder)),
            ],
          ),
        ),
      ),
    ),
  ),
);

Future<T?> showAgmaDialog<T>({
  required BuildContext context,
  required WidgetBuilder builder,
  bool barrierDismissible = true,
}) => showDialog<T>(
  context: context,
  barrierDismissible: barrierDismissible,
  barrierColor: _scrim,
  builder: (context) {
    final child = builder(context);
    if (MediaQuery.highContrastOf(context)) return child;
    final theme = Theme.of(context);
    return BackdropFilter(
      filter: ImageFilter.blur(sigmaX: 5, sigmaY: 5),
      child: Theme(
        data: theme.copyWith(
          dialogTheme: theme.dialogTheme.copyWith(
            elevation: 0,
            backgroundColor: theme.colorScheme.surfaceContainerLow.withValues(
              alpha: .9,
            ),
            surfaceTintColor: Colors.transparent,
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(26),
              side: BorderSide(color: Colors.white.withValues(alpha: .45)),
            ),
          ),
        ),
        child: child,
      ),
    );
  },
);

class AgmaAction<T> {
  const AgmaAction(
    this.value,
    this.icon,
    this.label, {
    this.enabled = true,
    this.destructive = false,
    this.section,
  });
  final String? section;
  final T value;
  final IconData? icon;
  final String label;
  final bool enabled, destructive;
}

class AgmaPopupButton<T> extends StatelessWidget {
  const AgmaPopupButton({
    super.key,
    required this.tooltip,
    required this.actions,
    required this.onSelected,
    this.icon = Icons.more_vert_rounded,
    this.size = 22,
    this.enabled = true,
  });

  final String tooltip;
  final IconData icon;
  final double size;
  final List<AgmaAction<T>> actions;
  final ValueChanged<T>? onSelected;
  final bool enabled;

  Future<void> _open(BuildContext context) async {
    HapticFeedback.selectionClick();
    final value = await showAgmaMenu(context, actions);
    if (context.mounted && value != null) onSelected?.call(value);
  }

  @override
  Widget build(BuildContext context) => IconButton(
    tooltip: tooltip,
    onPressed: enabled && onSelected != null ? () => _open(context) : null,
    icon: Icon(icon, size: size),
  );
}

Future<T?> showAgmaMenu<T>(BuildContext context, List<AgmaAction<T>> actions) {
  final overlay =
      Navigator.of(context).overlay!.context.findRenderObject()! as RenderBox;
  final frame = context.findRenderObject()! as RenderBox;
  final bounds =
      frame.localToGlobal(Offset.zero, ancestor: overlay) & frame.size;
  final theme = Theme.of(context);
  final colors = theme.colorScheme;
  return showGeneralDialog<T>(
    context: context,
    useRootNavigator: false,
    barrierDismissible: true,
    barrierLabel: MaterialLocalizations.of(context).modalBarrierDismissLabel,
    barrierColor: const Color(0x29000000),
    transitionDuration: MediaQuery.disableAnimationsOf(context)
        ? Duration.zero
        : const Duration(milliseconds: 160),
    pageBuilder: (dialog, _, _) {
      final media = MediaQuery.of(dialog);
      return CustomSingleChildLayout(
        delegate: _MenuLayout(bounds, media.padding, media.viewInsets.bottom),
        child: Theme(
          data: theme,
          child: AgmaGlass(
            radius: 22,
            child: Material(
              type: MaterialType.transparency,
              child: SingleChildScrollView(
                padding: const EdgeInsets.symmetric(vertical: 6),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    for (final action in actions) ...[
                      if (action.section case final section?) ...[
                        const Divider(indent: 18, endIndent: 18),
                        if (section.isNotEmpty)
                          Padding(
                            padding: const EdgeInsetsDirectional.fromSTEB(
                              38,
                              8,
                              12,
                              4,
                            ),
                            child: Align(
                              alignment: AlignmentDirectional.centerStart,
                              child: Text(
                                section,
                                style: theme.textTheme.labelMedium?.copyWith(
                                  color: colors.onSurfaceVariant,
                                ),
                              ),
                            ),
                          ),
                      ],
                      ListTile(
                        enabled: action.enabled,
                        minLeadingWidth: 22,
                        horizontalTitleGap: 13,
                        contentPadding: const EdgeInsets.symmetric(
                          horizontal: 18,
                        ),
                        leading: Icon(action.icon, size: 21),
                        title: Text(action.label),
                        textColor: action.destructive
                            ? colors.error
                            : colors.onSurface,
                        iconColor: action.destructive
                            ? colors.error
                            : colors.onSurfaceVariant,
                        onTap: action.enabled
                            ? () => Navigator.pop(dialog, action.value)
                            : null,
                      ),
                    ],
                  ],
                ),
              ),
            ),
          ),
        ),
      );
    },
  );
}

/// Prefer the space below the bubble, moving above it when the keyboard is open.
class _MenuLayout extends SingleChildLayoutDelegate {
  const _MenuLayout(this.anchor, this.padding, this.keyboard);

  final Rect anchor;
  final EdgeInsets padding;
  final double keyboard;

  @override
  BoxConstraints getConstraintsForChild(BoxConstraints constraints) {
    final available = constraints.deflate(
      padding + EdgeInsets.fromLTRB(12, 12, 12, keyboard + 12),
    );
    return BoxConstraints.tightFor(
      width: available.maxWidth.clamp(0, 240).toDouble(),
    ).copyWith(maxHeight: available.maxHeight);
  }

  @override
  Offset getPositionForChild(Size size, Size childSize) {
    final left = padding.left + 12;
    final right = size.width - padding.right - 12 - childSize.width;
    final top = padding.top + 12;
    final bottom =
        size.height - padding.bottom - keyboard - 12 - childSize.height;
    final below = anchor.bottom + 8;
    final above = anchor.top - childSize.height - 8;
    final y = below > bottom && above >= top ? above : below;
    return Offset(
      (anchor.right - childSize.width).clamp(left, right < left ? left : right),
      y.clamp(top, bottom < top ? top : bottom),
    );
  }

  @override
  bool shouldRelayout(_MenuLayout oldDelegate) =>
      oldDelegate.anchor != anchor ||
      oldDelegate.padding != padding ||
      oldDelegate.keyboard != keyboard;
}
