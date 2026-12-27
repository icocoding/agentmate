import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math' as math;

import 'package:flutter/material.dart';

import 'glass.dart';

import 'package:flutter/services.dart';
import 'package:video_player/video_player.dart';

import '../agentmate_sessions.dart';
import 'message_body.dart';
import 'message_files.dart';
import 'language.dart';

typedef FilePreviewData = ({String name, String mime, Uint8List bytes});

class FilePreviewScreen extends StatefulWidget {
  const FilePreviewScreen({
    super.key,
    required this.name,
    required this.openLink,
    required this.load,
  });

  final String name;
  final Future<void> Function(Uri) openLink;
  final Future<FilePreviewData> Function() load;

  @override
  State<FilePreviewScreen> createState() => _FilePreviewState();
}

class _FilePreviewState extends State<FilePreviewScreen> {
  late Future<FilePreviewData> _file = widget.load();

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(
      flexibleSpace: const AgmaToolbarSurface(),
      title: Tooltip(
        message: widget.name,
        child: Text(widget.name, maxLines: 1, overflow: TextOverflow.ellipsis),
      ),
    ),
    body: SafeArea(
      top: false,
      child: FutureBuilder<FilePreviewData>(
        future: _file,
        builder: (context, snapshot) {
          if (snapshot.connectionState != ConnectionState.done) {
            return Center(
              child: CircularProgressIndicator(
                semanticsLabel: context.agmaText('正在加载文件', 'Loading file'),
              ),
            );
          }
          if (snapshot.data case final file?) return _content(file);
          final error = snapshot.error;
          return Center(
            child: Padding(
              padding: const EdgeInsets.all(24),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                spacing: 12,
                children: [
                  Text(
                    error is DisplayableFailure
                        ? agmaFailureText(context, error)
                        : context.agmaText(
                            '无法打开附件',
                            'Could not open the attachment',
                          ),
                  ),
                  FilledButton.tonal(
                    onPressed: () {
                      setState(() {
                        _file = widget.load();
                      });
                    },
                    child: Text(context.agmaText('重试', 'Retry')),
                  ),
                ],
              ),
            ),
          );
        },
      ),
    ),
  );

  Widget _content(FilePreviewData file) {
    final extension = fileExtension(file.name);
    if (isVideoFile(file.name)) return _VideoPreview(file: file);
    if (file.mime.startsWith('image/') || isImageFile(file.name)) {
      return Center(
        child: InteractiveViewer(
          maxScale: 5,
          child: Image.memory(
            file.bytes,
            semanticLabel: file.name,
            errorBuilder: (_, _, _) => Text(
              context.agmaText('无法显示这张图片', 'Could not display this image'),
            ),
          ),
        ),
      );
    }
    if (file.mime == 'application/pdf' || extension == 'pdf') {
      return _PdfPreview(bytes: file.bytes);
    }
    if (file.mime.startsWith('text/') || isTextFile(file.name)) {
      const maxText = 256 * 1024;
      final truncated = file.bytes.length > maxText;
      final text = utf8.decode(
        Uint8List.sublistView(
          file.bytes,
          0,
          math.min(maxText, file.bytes.length),
        ),
        allowMalformed: true,
      );
      return SingleChildScrollView(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (const {'md', 'markdown'}.contains(extension))
              MessageBody(text: text, openLink: widget.openLink)
            else
              SelectableText(
                text,
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  fontFamily: extension == 'txt' ? null : 'monospace',
                  height: 1.5,
                ),
              ),
            if (truncated)
              Padding(
                padding: EdgeInsets.only(top: 12),
                child: Text(
                  context.agmaText('已显示文件前 256 KB', 'Showing the first 256 KB'),
                ),
              ),
          ],
        ),
      );
    }
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          spacing: 8,
          children: [
            const Icon(Icons.description_outlined, size: 40),
            SelectableText(file.name, textAlign: TextAlign.center),
            Text('${(file.bytes.length / 1024).toStringAsFixed(1)} KB'),
            Text(
              context.agmaText(
                '此文件类型暂不支持应用内预览',
                'This file type cannot be previewed in the app',
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _VideoPreview extends StatefulWidget {
  const _VideoPreview({required this.file});

  final FilePreviewData file;

  @override
  State<_VideoPreview> createState() => _VideoPreviewState();
}

class _VideoPreviewState extends State<_VideoPreview> {
  Directory? _folder;
  VideoPlayerController? _player;
  late final Future<void> _ready = _prepare();

  Future<void> _prepare() async {
    final folder = _folder = await Directory.systemTemp.createTemp(
      'agma-video-',
    );
    if (!mounted) return;
    final suffix = fileExtension(widget.file.name);
    final local = File('${folder.path}/preview.$suffix');
    await local.writeAsBytes(widget.file.bytes);
    if (!mounted) return;
    final player = _player = VideoPlayerController.file(local);
    await player.initialize().timeout(const Duration(seconds: 15));
    if (mounted) await player.play();
  }

  Future<void> _release() async {
    try {
      await _ready;
    } catch (_) {
      // Initialization errors are shown by the preview.
    }
    try {
      await _player?.dispose();
    } finally {
      final folder = _folder;
      if (folder != null) {
        try {
          await folder.delete(recursive: true);
        } on FileSystemException {
          // The OS may already have cleared the temporary directory.
        }
      }
    }
  }

  @override
  void dispose() {
    unawaited(_release());
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => FutureBuilder<void>(
    future: _ready,
    builder: (context, snapshot) {
      if (snapshot.connectionState != ConnectionState.done) {
        return Center(
          child: CircularProgressIndicator(
            semanticsLabel: context.agmaText('正在打开视频', 'Opening video'),
          ),
        );
      }
      final player = _player;
      if (snapshot.hasError || player == null) {
        return Center(
          child: Text(
            context.agmaText('无法播放这段视频', 'Could not play this video'),
          ),
        );
      }
      return ValueListenableBuilder<VideoPlayerValue>(
        valueListenable: player,
        builder: (context, value, _) {
          if (value.hasError)
            return Center(
              child: Text(context.agmaText('视频播放失败', 'Video playback failed')),
            );
          return Column(
            children: [
              Expanded(
                child: Center(
                  child: AspectRatio(
                    aspectRatio: value.aspectRatio,
                    child: VideoPlayer(player),
                  ),
                ),
              ),
              VideoProgressIndicator(player, allowScrubbing: true),
              IconButton(
                tooltip: value.isPlaying
                    ? context.agmaText('暂停', 'Pause')
                    : context.agmaText('播放', 'Play'),
                onPressed: value.isPlaying ? player.pause : player.play,
                icon: Icon(value.isPlaying ? Icons.pause : Icons.play_arrow),
              ),
            ],
          );
        },
      );
    },
  );
}

class _PdfPreview extends StatefulWidget {
  const _PdfPreview({required this.bytes});
  final Uint8List bytes;
  @override
  State<_PdfPreview> createState() => _PdfPreviewState();
}

class _PdfPreviewState extends State<_PdfPreview> {
  static const _channel = MethodChannel('link.agentmate.companion/private');
  int _index = 0;
  late Future<Map<Object?, Object?>?> _page = _render();

  Future<Map<Object?, Object?>?> _render() =>
      _channel.invokeMapMethod<Object?, Object?>('renderAttachmentPdfPage', {
        'bytes': widget.bytes,
        'page': _index,
      });

  void _go(int index) => setState(() {
    _index = index;
    _page = _render();
  });

  @override
  Widget build(BuildContext context) => FutureBuilder<Map<Object?, Object?>?>(
    future: _page,
    builder: (context, snapshot) {
      if (snapshot.connectionState != ConnectionState.done) {
        return Center(
          child: CircularProgressIndicator(
            semanticsLabel: context.agmaText('正在打开 PDF', 'Opening PDF'),
          ),
        );
      }
      final page = snapshot.data?['image'];
      final count = snapshot.data?['count'];
      if (page is! Uint8List || count is! int || count <= _index) {
        return Center(
          child: Text(
            context.agmaText('无法打开这个 PDF 文件', 'Could not open this PDF'),
          ),
        );
      }
      return Column(
        children: [
          Expanded(
            child: Center(
              child: InteractiveViewer(
                key: ValueKey(_index),
                maxScale: 5,
                child: Image.memory(
                  page,
                  fit: BoxFit.contain,
                  semanticLabel: (context.agmaUsesChinese
                      ? 'PDF 第 ${_index + 1} 页'
                      : 'PDF page ${_index + 1}'),
                ),
              ),
            ),
          ),
          Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              IconButton(
                tooltip: context.agmaText('上一页', 'Previous page'),
                onPressed: _index > 0 ? () => _go(_index - 1) : null,
                icon: const Icon(Icons.chevron_left),
              ),
              Text('${_index + 1} / $count'),
              IconButton(
                tooltip: context.agmaText('下一页', 'Next page'),
                onPressed: _index + 1 < count ? () => _go(_index + 1) : null,
                icon: const Icon(Icons.chevron_right),
              ),
            ],
          ),
        ],
      );
    },
  );
}
