import 'dart:typed_data';

import 'package:flutter/material.dart';

import 'glass.dart';

import 'language.dart';

class NativeMessageImages extends StatelessWidget {
  const NativeMessageImages({
    super.key,
    required this.messageID,
    required this.count,
    required this.load,
    this.names = const [],
  });

  final String messageID;
  final int count;
  final List<String> names;
  final Future<Uint8List> Function(int index) load;

  @override
  Widget build(BuildContext context) => Wrap(
    spacing: 6,
    runSpacing: 6,
    children: [
      for (var index = 0; index < count; index++)
        ChatImage(
          key: ValueKey((messageID, index)),
          label: names.length == count
              ? names[index]
              : context.agmaText(
                  '附件图片 ${index + 1}',
                  'Image attachment ${index + 1}',
                ),
          load: () => load(index),
        ),
    ],
  );
}

class ChatImage extends StatefulWidget {
  const ChatImage({
    super.key,
    required this.label,
    required this.load,
    this.externalHost,
    this.thumbnail = false,
  });

  final String label;
  final Future<Uint8List> Function() load;
  final String? externalHost;
  final bool thumbnail;

  @override
  State<ChatImage> createState() => _ChatImageState();
}

class _ChatImageState extends State<ChatImage> {
  late Future<Uint8List> _image = widget.load();

  @override
  Widget build(BuildContext context) {
    final label = widget.externalHost ?? widget.label;
    return Align(
      alignment: AlignmentDirectional.centerStart,
      widthFactor: 1,
      child: Semantics(
        button: true,
        label: context.agmaText('打开图片 · $label', 'Open image · $label'),
        child: InkWell(
          onTap: () => showDialog<void>(
            context: context,
            builder: (_) => Dialog.fullscreen(
              child: _ImageViewer(label: widget.label, load: widget.load),
            ),
          ),
          borderRadius: BorderRadius.circular(12),
          child: ConstrainedBox(
            constraints: widget.thumbnail
                ? const BoxConstraints(
                    maxWidth: 112,
                    maxHeight: 84,
                    minWidth: 34,
                    minHeight: 44,
                  )
                : const BoxConstraints(
                    minWidth: 48,
                    minHeight: 48,
                    maxWidth: 220,
                    maxHeight: 180,
                  ),
            child: ClipRRect(
              borderRadius: BorderRadius.circular(12),
              child: FutureBuilder<Uint8List>(
                future: _image,
                builder: (context, snapshot) {
                  if (snapshot.connectionState != ConnectionState.done) {
                    return const SizedBox(
                      width: 120,
                      height: 90,
                      child: Center(
                        child: SizedBox.square(
                          dimension: 18,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        ),
                      ),
                    );
                  }
                  final bytes = snapshot.data;
                  if (bytes == null) {
                    if (widget.thumbnail)
                      return Tooltip(
                        message: context.agmaText(
                          '图片已失效或无权读取',
                          'Image expired or unavailable',
                        ),
                        child: const SizedBox(
                          width: 46,
                          height: 64,
                          child: Icon(Icons.broken_image_outlined, size: 21),
                        ),
                      );
                    return Padding(
                      padding: const EdgeInsets.all(12),
                      child: Text(
                        context.agmaText(
                          '无法打开图片 · $label',
                          'Could not open image · $label',
                        ),
                      ),
                    );
                  }
                  return Image.memory(
                    bytes,
                    fit: widget.thumbnail ? BoxFit.contain : BoxFit.cover,
                    cacheWidth: 440,
                    errorBuilder: (_, _, _) => Padding(
                      padding: const EdgeInsets.all(12),
                      child: Text(
                        context.agmaText(
                          '无法显示这张图片',
                          'Could not display this image',
                        ),
                      ),
                    ),
                  );
                },
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _ImageViewer extends StatefulWidget {
  const _ImageViewer({required this.label, required this.load});

  final String label;
  final Future<Uint8List> Function() load;

  @override
  State<_ImageViewer> createState() => _ImageViewerState();
}

class _ImageViewerState extends State<_ImageViewer> {
  late Future<Uint8List> _image = widget.load();

  Widget _failure() => Center(
    child: Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(context.agmaText('无法打开图片', 'Could not open the image')),
        TextButton(
          onPressed: () {
            final next = widget.load();
            setState(() {
              _image = next;
            });
          },
          child: Text(context.agmaText('重试', 'Retry')),
        ),
      ],
    ),
  );

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(
      flexibleSpace: const AgmaToolbarSurface(),
      leading: const CloseButton(),
      title: Text(widget.label, maxLines: 1, overflow: TextOverflow.ellipsis),
    ),
    body: FutureBuilder<Uint8List>(
      future: _image,
      builder: (context, snapshot) {
        if (snapshot.connectionState != ConnectionState.done) {
          return Center(
            child: CircularProgressIndicator(
              semanticsLabel: context.agmaText('正在加载图片', 'Loading image'),
            ),
          );
        }
        final bytes = snapshot.data;
        if (bytes == null) return _failure();
        return Center(
          child: InteractiveViewer(
            maxScale: 5,
            child: Image.memory(
              bytes,
              cacheWidth: 1600,
              semanticLabel: widget.label,
              errorBuilder: (_, _, _) => Text(
                context.agmaText('无法显示这张图片', 'Could not display this image'),
              ),
            ),
          ),
        );
      },
    ),
  );
}
