import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';

import 'chat_image.dart';
import 'message_files.dart';
import '../agentmate_sessions.dart';
import 'language.dart';

/// Renders message content inside the conversation's existing vertical scroll.
class MessageBody extends StatelessWidget {
  const MessageBody({
    super.key,
    required this.text,
    required this.openLink,
    this.loadImage,
    this.openFile,
    this.isOwnMessage = false,
    this.isProgress = false,
    this.selectable = true,
  });

  final String text;
  final Future<void> Function(Uri) openLink;
  final Future<Uint8List> Function(Uri)? loadImage;
  final Future<void> Function(Uri)? openFile;
  final bool isOwnMessage;
  final bool isProgress;
  final bool selectable;

  Future<void> _open(BuildContext context, String? href) async {
    if (href == null || href.isEmpty) return;
    final file = messageFileUri(href);
    final preview = openFile;
    if (file != null && preview != null) {
      await preview(file);
      return;
    }
    final uri = Uri.tryParse(href);
    if (uri == null ||
        !const {'http', 'https'}.contains(uri.scheme) ||
        uri.host.isEmpty ||
        uri.userInfo.isNotEmpty) {
      await Clipboard.setData(ClipboardData(text: href));
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(context.agmaText('已复制链接', 'Link copied'))),
        );
      }
      return;
    }
    try {
      await openLink(uri);
    } on DisplayableFailure {
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(
              context.agmaText('暂时无法打开链接', 'Could not open the link'),
            ),
          ),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final foreground = isOwnMessage
        ? colors.onPrimaryContainer
        : isProgress
        ? colors.onSurfaceVariant
        : colors.onSurface;
    final body = theme.textTheme.bodyLarge!.copyWith(
      color: foreground,
      height: isOwnMessage
          ? 1.52
          : isProgress
          ? 1.36
          : 1.58,
    );
    final detail = theme.textTheme.bodyMedium!.copyWith(color: foreground);
    return LayoutBuilder(
      builder: (context, constraints) => MarkdownBody(
        data: text,
        selectable: selectable,
        softLineBreak: true,
        imageBuilder: (uri, title, alt) {
          final label = alt?.isNotEmpty == true
              ? alt!
              : context.agmaText('消息图片', 'Message image');
          final load = loadImage;
          final image = messageFileUri(uri.toString(), image: true);
          if (image != null && isVideoFile(image.path)) {
            final openVideo = openFile;
            return Align(
              alignment: AlignmentDirectional.centerStart,
              widthFactor: 1,
              child: OutlinedButton.icon(
                onPressed: openVideo == null ? null : () => openVideo(image),
                icon: const Icon(Icons.play_circle_outline, size: 18),
                label: Text(
                  (context.agmaUsesChinese
                      ? '打开视频 · ${image.pathSegments.last}'
                      : 'Open video · ${image.pathSegments.last}'),
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                ),
              ),
            );
          }
          if (load == null || image == null) {
            return Text(
              alt?.isNotEmpty == true
                  ? (context.agmaUsesChinese ? '图片 · $alt' : 'Image · $alt')
                  : context.agmaText('图片', 'Image'),
              style: detail,
            );
          }
          return ChatImage(
            key: ValueKey(image),
            label: label,
            externalHost: image.scheme == 'https' ? image.host : null,
            load: () => load(image),
          );
        },
        onTapLink: (_, href, _) => _open(context, href),
        styleSheet: MarkdownStyleSheet.fromTheme(theme).copyWith(
          p: body,
          a: TextStyle(
            color: colors.primary,
            decoration: TextDecoration.underline,
          ),
          h1: theme.textTheme.titleLarge!.copyWith(color: foreground),
          h2: theme.textTheme.titleMedium!.copyWith(color: foreground),
          h3: theme.textTheme.titleSmall!.copyWith(color: foreground),
          h4: detail.copyWith(fontWeight: FontWeight.w700),
          h5: detail.copyWith(fontWeight: FontWeight.w700),
          h6: detail.copyWith(fontWeight: FontWeight.w700),
          listBullet: body,
          listIndent: 20,
          blockSpacing: isProgress ? 5 : 8,
          blockquoteDecoration: BoxDecoration(
            border: Border(left: BorderSide(color: colors.outline, width: 3)),
            color: colors.surfaceContainer,
          ),
          code: detail.copyWith(
            fontFamily: 'monospace',
            height: 1.24,
            backgroundColor: colors.surfaceContainerHighest,
          ),
          codeblockDecoration: BoxDecoration(
            color: colors.surfaceContainerHighest,
            borderRadius: BorderRadius.circular(8),
          ),
          codeblockPadding: const EdgeInsets.fromLTRB(10, 10, 10, 14),
          // Fixed columns let the renderer add a nested horizontal scroller.
          tableColumnWidth: FixedColumnWidth(
            (constraints.maxWidth / 2).clamp(96.0, 154.0).toDouble(),
          ),
          tableHead: detail.copyWith(fontWeight: FontWeight.w700),
          tableBody: detail,
          tableHeadCellsDecoration: BoxDecoration(
            color: colors.surfaceContainerHighest,
          ),
          tableBorder: TableBorder.all(color: colors.outlineVariant),
          tableScrollbarThumbVisibility: true,
          tablePadding: const EdgeInsets.only(bottom: 8),
        ),
      ),
    );
  }
}

class MessageMenuAction {
  const MessageMenuAction({
    required this.icon,
    required this.label,
    required this.onSelected,
  });

  final IconData icon;
  final String label;
  final VoidCallback onSelected;
}

class MessageActions extends StatelessWidget {
  const MessageActions({
    super.key,
    required this.readText,
    this.compact = false,
  });

  final Future<String> Function() readText;
  final bool compact;

  static Future<void> show(
    BuildContext context,
    Future<String> Function()? readText, {
    List<MessageMenuAction> actions = const [],
  }) async {
    final choice = await showModalBottomSheet<Object>(
      context: context,
      showDragHandle: true,
      builder: (context) => SafeArea(
        top: false,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            for (final action in actions)
              ListTile(
                leading: Icon(action.icon),
                title: Text(action.label),
                onTap: () => Navigator.pop(context, action),
              ),
            if (readText != null) ...[
              ListTile(
                leading: const Icon(Icons.content_copy_outlined),
                title: Text(context.agmaText('复制整条消息', 'Copy entire message')),
                onTap: () => Navigator.pop(context, true),
              ),
              ListTile(
                leading: const Icon(Icons.text_fields_rounded),
                title: Text(context.agmaText('选择文字', 'Select text')),
                onTap: () => Navigator.pop(context, false),
              ),
            ],
          ],
        ),
      ),
    );
    if (!context.mounted || choice == null) return;
    if (choice is MessageMenuAction) {
      choice.onSelected();
      return;
    }
    if (readText != null && choice is bool) {
      await _perform(context, choice, readText);
    }
  }

  static Future<void> _perform(
    BuildContext context,
    bool copy,
    Future<String> Function() readText,
  ) async {
    try {
      final text = await readText();
      if (!context.mounted) return;
      if (copy) {
        await Clipboard.setData(ClipboardData(text: text));
        if (context.mounted) {
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(
              content: Text(context.agmaText('已复制消息', 'Message copied')),
            ),
          );
        }
        return;
      }
      await showModalBottomSheet<void>(
        context: context,
        isScrollControlled: true,
        useSafeArea: true,
        showDragHandle: true,
        builder: (context) => FractionallySizedBox(
          heightFactor: .78,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(20, 2, 20, 10),
                child: Text(
                  context.agmaText('选择文字', 'Select text'),
                  style: Theme.of(context).textTheme.titleMedium,
                ),
              ),
              Expanded(
                child: SingleChildScrollView(
                  padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
                  child: SelectableText(text),
                ),
              ),
            ],
          ),
        ),
      );
    } on DisplayableFailure catch (error) {
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(agmaFailureText(context, error))),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) => PopupMenuButton<bool>(
    tooltip: context.agmaText('消息操作', 'Message actions'),
    iconSize: 17,
    padding: EdgeInsets.zero,
    style: compact
        ? IconButton.styleFrom(
            minimumSize: const Size(48, 48),
            padding: EdgeInsets.zero,
          )
        : null,
    icon: Icon(
      Icons.content_copy_outlined,
      color: Theme.of(context).colorScheme.onSurfaceVariant,
    ),
    onSelected: (copy) => _perform(context, copy, readText),
    itemBuilder: (_) => [
      PopupMenuItem(
        value: true,
        child: Text(context.agmaText('复制整条消息', 'Copy entire message')),
      ),
      PopupMenuItem(
        value: false,
        child: Text(context.agmaText('选择文字', 'Select text')),
      ),
    ],
  );
}
