import 'package:flutter/material.dart';

import 'message_body.dart';

class MessageFrame extends StatelessWidget {
  const MessageFrame({
    super.key,
    required this.own,
    required this.readText,
    required this.children,
    this.grouped = false,
    this.timestamp,
    this.onLongPress,
  });

  final bool own;
  final Future<String> Function()? readText;
  final List<Widget> children;
  final bool grouped;
  final DateTime? timestamp;
  final VoidCallback? onLongPress;

  @override
  Widget build(BuildContext context) {
    final readText = this.readText;
    final timestamp = this.timestamp;
    final colors = Theme.of(context).colorScheme;
    return LayoutBuilder(
      builder: (context, constraints) {
        final body = Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          spacing: 4,
          children: children,
        );
        if (!own) {
          return Align(
            alignment: AlignmentDirectional.centerStart,
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 760),
              child: Padding(
                padding: EdgeInsets.only(top: grouped ? 2 : 6, bottom: 1),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    body,
                    if (readText != null || timestamp != null)
                      Row(
                        spacing: 2,
                        children: [
                          if (readText != null)
                            MessageActions(readText: readText, compact: true),
                          if (timestamp != null)
                            Text(
                              MaterialLocalizations.of(context).formatTimeOfDay(
                                TimeOfDay.fromDateTime(timestamp),
                                alwaysUse24HourFormat:
                                    MediaQuery.alwaysUse24HourFormatOf(context),
                              ),
                              style: Theme.of(context).textTheme.labelSmall
                                  ?.copyWith(color: colors.onSurfaceVariant),
                            ),
                        ],
                      ),
                  ],
                ),
              ),
            ),
          );
        }
        return Padding(
          padding: EdgeInsets.only(top: grouped ? 3 : 7, bottom: 2),
          child: Align(
            alignment: AlignmentDirectional.centerEnd,
            child: GestureDetector(
              behavior: HitTestBehavior.opaque,
              onLongPress:
                  onLongPress ??
                  (readText == null
                      ? null
                      : () => MessageActions.show(context, readText)),
              child: Container(
                constraints: BoxConstraints(
                  maxWidth: (constraints.maxWidth * .83)
                      .clamp(0, 530)
                      .toDouble(),
                ),
                padding: const EdgeInsets.symmetric(
                  horizontal: 14,
                  vertical: 7,
                ),
                decoration: BoxDecoration(
                  color: colors.primaryContainer,
                  borderRadius: const BorderRadiusDirectional.only(
                    topStart: Radius.circular(16),
                    topEnd: Radius.circular(16),
                    bottomStart: Radius.circular(16),
                    bottomEnd: Radius.circular(5),
                  ),
                ),
                child: body,
              ),
            ),
          ),
        );
      },
    );
  }
}
