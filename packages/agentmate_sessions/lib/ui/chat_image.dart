import 'dart:typed_data';

import 'package:flutter/material.dart';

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

class ChatImage extends StatelessWidget {
  const ChatImage({
    super.key,
    required this.label,
    required this.load,
    this.externalHost,
  });

  final String label;
  final Future<Uint8List> Function() load;
  final String? externalHost;

  @override
  Widget build(BuildContext context) => Align(
    alignment: AlignmentDirectional.centerStart,
    widthFactor: 1,
    child: OutlinedButton.icon(
      onPressed: () => showDialog<void>(
        context: context,
        builder: (_) => Dialog.fullscreen(
          child: _ImageViewer(label: label, load: load),
        ),
      ),
      icon: const Icon(Icons.image_outlined, size: 18),
      label: Text(
        (context.agmaUsesChinese
            ? '打开图片 · ${externalHost ?? label}'
            : 'Open image · ${externalHost ?? label}'),
        maxLines: 2,
        overflow: TextOverflow.ellipsis,
      ),
    ),
  );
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
