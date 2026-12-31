import 'package:flutter/material.dart';

import 'language.dart';

/// Only an actual context measurement belongs here. Cumulative usage and
/// last-request estimates can still be viewed in the DSH usage sheet.
class ContextWindowRing extends StatelessWidget {
  const ContextWindowRing._(this.used, this.size);
  final int used, size;

  static ContextWindowRing? from(Object? data) => switch (data) {
    {'used': final int used, 'size': final int size}
        when used >= 0 && size > 0 =>
      ContextWindowRing._(used, size),
    _ => null,
  };

  String _count(int value, bool chinese) {
    if (value < (chinese ? 10000 : 1000)) return '$value';
    final num = value / (chinese ? 10000 : 1000);
    final digits = num.toStringAsFixed(num >= 10 ? 0 : 1);
    return '${digits.replaceFirst(RegExp(r'\.0$'), '')}${chinese ? '万' : 'k'}';
  }

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final fraction = (used / size).clamp(0.0, 1.0);
    final remaining = ((1 - fraction) * 100).round();
    final zh = context.agmaUsesChinese;
    final counts = '${_count(used, zh)} / ${_count(size, zh)}';
    final title = context.agmaText('上下文窗口', 'Context window');
    final detail = context.agmaText(
      '剩余 $remaining%（已用 $counts）',
      '$remaining% left ($counts tokens used)',
    );
    return Tooltip(
      key: const ValueKey('context-window'),
      triggerMode: TooltipTriggerMode.tap,
      preferBelow: false,
      verticalOffset: 30,
      showDuration: const Duration(seconds: 4),
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 11),
      margin: const EdgeInsets.symmetric(horizontal: 8),
      decoration: BoxDecoration(
        color: colors.surfaceContainerHigh.withValues(alpha: .98),
        border: Border.all(color: colors.outlineVariant),
        borderRadius: BorderRadius.circular(18),
      ),
      textStyle: Theme.of(context).textTheme.bodySmall
          ?.copyWith(color: colors.onSurfaceVariant, height: 1.45),
      richMessage: TextSpan(
        children: [
          TextSpan(
            text: '$title\n',
            style: TextStyle(
              color: colors.onSurface,
              fontWeight: FontWeight.w600,
              fontSize: 14,
            ),
          ),
          TextSpan(text: detail),
        ],
      ),
      child: Semantics(
        button: true,
        child: SizedBox.square(
          dimension: 44,
          child: Center(
            child: SizedBox.square(
              dimension: 21,
              child: ExcludeSemantics(
                child: CircularProgressIndicator(
                  value: fraction,
                  strokeWidth: 2.2,
                  strokeCap: StrokeCap.round,
                  color: colors.onSurface,
                  backgroundColor: colors.onSurface.withValues(alpha: .19),
                  trackGap: 0,
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
