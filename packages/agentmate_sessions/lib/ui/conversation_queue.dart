import 'package:flutter/material.dart';

import 'language.dart';
import 'message_frame.dart';

class ConversationSendModes extends StatelessWidget {
  const ConversationSendModes({
    super.key,
    required this.steering,
    required this.queued,
    required this.canSteer,
    required this.canQueue,
    required this.onSteer,
    required this.onQueue,
  });

  final bool steering, queued, canSteer, canQueue;
  final ValueChanged<bool>? onSteer, onQueue;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(horizontal: 14),
    child: Semantics(
      container: true,
      label: context.agmaText('发送方式', 'Send mode'),
      child: Wrap(
        spacing: 8,
        children: [
          Tooltip(
            message: canSteer
                ? context.agmaText(
                    '把这条消息发给当前轮次',
                    'Send this message to the current turn',
                  )
                : context.agmaText(
                    '当前没有可引导的轮次',
                    'There is no active turn to steer',
                  ),
            child: ChoiceChip(
              avatar: const Icon(Icons.subdirectory_arrow_right, size: 16),
              label: Text(context.agmaText('引导当前执行', 'Steer current turn')),
              selected: steering,
              onSelected: canSteer ? onSteer : null,
            ),
          ),
          ChoiceChip(
            avatar: const Icon(Icons.schedule_rounded, size: 16),
            label: Text(context.agmaText('排队到下一轮', 'Queue for next turn')),
            selected: queued,
            onSelected: canQueue ? onQueue : null,
          ),
        ],
      ),
    ),
  );
}

class ConversationQueueActions extends StatelessWidget {
  const ConversationQueueActions({
    super.key,
    required this.editable,
    this.edit,
    this.withdraw,
    this.steer,
  });

  final bool editable;
  final VoidCallback? edit, withdraw, steer;

  @override
  Widget build(BuildContext context) => Wrap(
    spacing: 3,
    children: [
      if (editable)
        TextButton(
          onPressed: edit,
          child: Text(context.agmaText('编辑', 'Edit')),
        ),
      TextButton(
        onPressed: withdraw,
        child: Text(context.agmaText('撤回', 'Withdraw')),
      ),
      if (editable)
        TextButton(
          onPressed: steer,
          child: Text(context.agmaText('改为引导', 'Move to steering')),
        ),
    ],
  );
}

class OutgoingConversationMessage extends StatelessWidget {
  const OutgoingConversationMessage({
    super.key,
    required this.body,
    required this.files,
    required this.status,
    this.actions,
  });

  final String body, status;
  final List<String> files;
  final Widget? actions;

  @override
  Widget build(BuildContext context) => MessageFrame(
    own: true,
    grouped: false,
    readText: body.isEmpty ? null : () async => body,
    children: [
      if (body.isNotEmpty) Text(body),
      if (files.isNotEmpty) Text(files.join('、')),
      Semantics(
        liveRegion: true,
        child: Text(status, style: Theme.of(context).textTheme.labelSmall),
      ),
      ?actions,
    ],
  );
}
