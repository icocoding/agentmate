import 'package:flutter/material.dart';

import '../agentmate_sessions.dart';
import 'chat_image.dart';
import 'language.dart';
import 'message_files.dart';
import 'message_body.dart';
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

class OutgoingConversationMessage extends StatelessWidget {
  const OutgoingConversationMessage({
    super.key,
    required this.body,
    required this.files,
    required this.status,
    this.previews = const [],
    this.editable = false,
    this.edit,
    this.withdraw,
    this.steer,
  });

  final String body, status;
  final List<String> files;
  final List<DraftAttachment> previews;
  final bool editable;
  final VoidCallback? edit, withdraw, steer;

  @override
  Widget build(BuildContext context) {
    final readText = body.isEmpty ? null : () async => body;
    return MessageFrame(
      own: true,
      grouped: false,
      readText: readText,
      onLongPress:
          readText == null && steer == null && withdraw == null && edit == null
          ? null
          : () => MessageActions.show(
              context,
              readText,
              actions: [
                if (steer != null)
                  MessageMenuAction(
                    icon: Icons.subdirectory_arrow_right,
                    label: context.agmaText('引导', 'Steer'),
                    onSelected: steer!,
                  ),
                if (editable && edit != null)
                  MessageMenuAction(
                    icon: Icons.edit_outlined,
                    label: context.agmaText('编辑', 'Edit'),
                    onSelected: edit!,
                  ),
                if (withdraw != null)
                  MessageMenuAction(
                    icon: Icons.undo_rounded,
                    label: context.agmaText('撤回', 'Withdraw'),
                    onSelected: withdraw!,
                  ),
              ],
            ),
      children: [
        if (body.isNotEmpty) Text(body),
        for (final (index, name) in files.indexed)
          if (isImageFile(name) &&
              index < previews.length &&
              previews[index].name == name)
            ChatImage(
              key: ValueKey(previews[index].id),
              label: name,
              load: () async => previews[index].bytes,
            )
          else
            Text(name),
        if (status.isNotEmpty)
          Semantics(
            liveRegion: true,
            child: Text(status, style: Theme.of(context).textTheme.labelSmall),
          ),
      ],
    );
  }
}
