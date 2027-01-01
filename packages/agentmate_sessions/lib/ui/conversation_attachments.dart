import 'package:flutter/material.dart';

import 'overlays.dart';

import '../agentmate_sessions.dart';
import 'language.dart';

enum AttachmentLimit {
  readOnly,
  cli,
  remote,
  dshText,
  model,
  dshTurn,
  editing,
  steering,
  missingProject;

  String message(BuildContext context) => switch (this) {
    readOnly => context.agmaText(
      '此会话为只读，无法添加附件。',
      'This conversation is read only. You cannot add attachments.',
    ),
    cli => context.agmaText(
      '当前 CLI 连接不支持上传附件。',
      'This CLI connection does not support attachment uploads.',
    ),
    remote => context.agmaText(
      '当前远程连接不支持上传附件。',
      'This remote connection does not support attachment uploads.',
    ),
    dshText => context.agmaText(
      '当前 DSH 会话仅支持文字消息。',
      'This DSH conversation supports text messages only.',
    ),
    model => context.agmaText(
      '当前模型不支持图片，请切换到支持图片的模型。',
      'Switch to a model that supports images.',
    ),
    dshTurn => context.agmaText(
      '当前 DSH 发送模式不支持图片。',
      'This DSH send mode does not support images.',
    ),
    editing => context.agmaText(
      '编辑排队消息时无法添加附件。',
      'You cannot add attachments while editing a queued message.',
    ),
    steering => context.agmaText(
      '引导当前执行时无法添加附件。',
      'You cannot add attachments while steering a running task.',
    ),
    missingProject => context.agmaText('请先选择项目。', 'Choose a project first.'),
  };
}

class ConversationAttachmentMenu extends StatelessWidget {
  const ConversationAttachmentMenu({
    super.key,
    required this.onSelected,
    this.limit,
    this.imageOnly = false,
    this.extraActions = const [],
  });
  final ValueChanged<bool>? onSelected;
  final AttachmentLimit? limit;
  final bool imageOnly;
  // Host features can extend the shared picker without replacing the composer.
  final List<AgmaAction<VoidCallback>> extraActions;

  @override
  Widget build(BuildContext context) {
    final tooltip = imageOnly
        ? context.agmaText('添加图片', 'Add image')
        : context.agmaText('添加附件', 'Add attachment');
    final select = onSelected;
    if (limit != null || select == null) {
      final reason =
          limit?.message(context) ??
          context.agmaText(
            '当前暂时无法添加附件，请稍后再试。',
            'Attachments are temporarily unavailable. Try again later.',
          );
      return IconButton(
        tooltip: imageOnly ? reason : tooltip,
        color: Theme.of(context).disabledColor,
        onPressed: () {
          final messenger = ScaffoldMessenger.of(context);
          messenger.hideCurrentSnackBar();
          messenger.showSnackBar(
            SnackBar(
              behavior: SnackBarBehavior.floating,
              margin: const EdgeInsets.fromLTRB(16, 0, 16, 112),
              duration: const Duration(seconds: 2),
              content: Text(reason),
            ),
          );
        },
        icon: const Icon(Icons.add_rounded, size: 26),
      );
    }
    if (imageOnly) {
      return IconButton(
        tooltip: tooltip,
        onPressed: () => select(true),
        icon: const Icon(Icons.add_rounded, size: 26),
      );
    }
    return AgmaPopupButton<VoidCallback>(
      tooltip: tooltip,
      onSelected: (action) => action(),
      icon: Icons.add_rounded,
      size: 26,
      actions: [
        AgmaAction(
          () => select(true),
          Icons.photo_outlined,
          context.agmaText('照片', 'Photos'),
        ),
        AgmaAction(
          () => select(false),
          Icons.insert_drive_file_outlined,
          context.agmaText('文件', 'Files'),
        ),
        ...extraActions,
      ],
    );
  }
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
