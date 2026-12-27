import 'package:flutter/material.dart';

import 'overlays.dart';

import '../agentmate_sessions.dart';
import 'language.dart';

class ConversationAttachmentMenu extends StatelessWidget {
  const ConversationAttachmentMenu({super.key, required this.onSelected});
  final ValueChanged<bool>? onSelected;

  @override
  Widget build(BuildContext context) => AgmaPopupButton<bool>(
    tooltip: context.agmaText('添加附件', 'Add attachment'),
    enabled: onSelected != null,
    onSelected: onSelected,
    icon: Icons.add_rounded,
    size: 26,
    actions: [
      AgmaAction(true, Icons.photo_outlined, context.agmaText('照片', 'Photos')),
      AgmaAction(
        false,
        Icons.insert_drive_file_outlined,
        context.agmaText('文件', 'Files'),
      ),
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
