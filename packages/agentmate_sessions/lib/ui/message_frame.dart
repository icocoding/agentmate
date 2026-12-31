import 'package:flutter/material.dart';

import 'language.dart';
import 'message_body.dart';

class MessageFrame extends StatelessWidget {
  const MessageFrame({
    super.key,
    required this.own,
    required this.readText,
    required this.children,
    this.grouped = false,
    this.progress = false,
    this.timestamp,
    this.onLongPress,
    this.editDraft,
  });

  final bool own;
  final Future<String> Function()? readText;
  final List<Widget> children;
  final bool grouped, progress;
  final DateTime? timestamp;
  final VoidCallback? onLongPress;
  final VoidCallback? Function()? editDraft;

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
        if (progress && !own) {
          return GestureDetector(
            behavior: HitTestBehavior.opaque,
            onLongPress: readText == null
                ? null
                : () => MessageActions.show(context, readText),
            child: Padding(
              padding: const EdgeInsets.symmetric(vertical: 8),
              child: body,
            ),
          );
        }
        if (!own) {
          return Align(
            alignment: AlignmentDirectional.centerStart,
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 760),
              child: Padding(
                padding: EdgeInsets.only(top: grouped ? 4 : 12, bottom: 4),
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
          padding: EdgeInsets.only(top: grouped ? 4 : 12, bottom: 4),
          child: Align(
            alignment: AlignmentDirectional.centerEnd,
            child: GestureDetector(
              behavior: HitTestBehavior.opaque,
              onLongPress:
                  onLongPress ??
                  (readText == null
                      ? null
                      : () => MessageActions.show(
                          context,
                          readText,
                          actions: [
                            if (editDraft?.call() case final edit?)
                              MessageMenuAction(
                                icon: Icons.edit_outlined,
                                label: context.agmaText(
                                  '编辑为新消息',
                                  'Edit as new message',
                                ),
                                onSelected: edit,
                              ),
                          ],
                        )),
              child: Container(
                constraints: BoxConstraints(
                  maxWidth: (constraints.maxWidth * .83)
                      .clamp(0, 530)
                      .toDouble(),
                ),
                padding: const EdgeInsets.symmetric(
                  horizontal: 14,
                  vertical: 10,
                ),
                decoration: BoxDecoration(
                  color: colors.primaryContainer,
                  borderRadius: BorderRadius.circular(23),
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
