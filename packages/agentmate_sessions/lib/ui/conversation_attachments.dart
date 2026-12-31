import 'package:flutter/material.dart';

import 'overlays.dart';

import '../agentmate_sessions.dart';
import 'language.dart';

class ConversationAttachmentMenu extends StatelessWidget {
  const ConversationAttachmentMenu({
    super.key,
    required this.onSelected,
    this.extraActions = const [],
  });
  final ValueChanged<bool>? onSelected;
  // Host features can extend the shared picker without replacing the composer.
  final List<AgmaAction<VoidCallback>> extraActions;

  @override
  Widget build(BuildContext context) => AgmaPopupButton<VoidCallback>(
    tooltip: context.agmaText('添加附件', 'Add attachment'),
    enabled: onSelected != null,
    onSelected: (action) => action(),
    icon: Icons.add_rounded,
    size: 26,
    actions: [
      AgmaAction(
        () => onSelected?.call(true),
        Icons.photo_outlined,
        context.agmaText('照片', 'Photos'),
      ),
      AgmaAction(
        () => onSelected?.call(false),
        Icons.insert_drive_file_outlined,
        context.agmaText('文件', 'Files'),
      ),
      ...extraActions,
    ],
  );
}

class ConversationAttachmentChips extends StatelessWidget {
  const ConversationAttachmentChips({
    super.key,
    required this.files,
    this.remove,
  });
  final List<DraftAttachment> files;
  final ValueChanged<DraftAttachment>? remove;

  @override
  Widget build(BuildContext context) => SingleChildScrollView(
    scrollDirection: Axis.horizontal,
    padding: const EdgeInsets.fromLTRB(12, 5, 12, 0),
    child: Row(
      spacing: 6,
      children: [
        for (final file in files)
          InputChip(
            avatar: const Icon(Icons.attach_file, size: 16),
            label: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 154),
              child: Text(file.name, overflow: TextOverflow.ellipsis),
            ),
            onDeleted: remove == null ? null : () => remove!(file),
          ),
      ],
    ),
  );
}
