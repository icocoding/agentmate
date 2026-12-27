import 'dart:async';
import 'dart:typed_data';

import 'package:flutter/material.dart';

import 'glass.dart';

import '../agentmate_sessions.dart' show CodedFailure;
import 'chat_image.dart';
import 'language.dart';
import 'message_body.dart';
import 'message_files.dart';
import 'session_pages.dart';

typedef LongMessageChunk = ({String text, int? offset, String? cursor});
typedef LongMessageContents = ({
  String text,
  List<({String name, Uri reference})> files,
});

class LongMessagePage extends StatefulWidget {
  const LongMessagePage({
    super.key,
    required this.read,
    required this.present,
    required this.readText,
    required this.openLink,
    required this.openFile,
    required this.loadImage,
    required this.failureMessage,
    this.isProgress = false,
  });

  final Future<LongMessageChunk> Function(int offset, String? cursor) read;
  final LongMessageContents Function(String text, bool partial) present;
  final Future<String> Function() readText;
  final Future<void> Function(Uri) openLink, openFile;
  final Future<Uint8List> Function(Uri) loadImage;
  final String Function(BuildContext, Object?) failureMessage;
  final bool isProgress;

  @override
  State<LongMessagePage> createState() => _LongMessagePageState();
}

class _LongMessagePageState extends State<LongMessagePage> {
  final _text = StringBuffer();
  final _scroll = ScrollController();
  int? _offset = 0;
  String? _cursor;
  bool _loading = false;
  Object? _error;

  @override
  void initState() {
    super.initState();
    _scroll.addListener(_loadMoreIfNeeded);
    unawaited(_load());
  }

  @override
  void dispose() {
    _scroll
      ..removeListener(_loadMoreIfNeeded)
      ..dispose();
    super.dispose();
  }

  void _loadMoreIfNeeded() {
    if (!_scroll.hasClients || _loading || _offset == null || _error != null) {
      return;
    }
    if (_scroll.position.extentAfter < 240) unawaited(_load());
  }

  Future<void> _load({bool restart = false}) async {
    final offset = restart ? 0 : _offset;
    if (_loading || offset == null) return;
    setState(() {
      _loading = true;
      _error = null;
      if (restart) {
        _text.clear();
        _offset = 0;
        _cursor = null;
      }
    });
    try {
      final result = await widget.read(offset, _cursor);
      if (!mounted) return;
      setState(() {
        _text.write(result.text);
        _offset = result.offset;
        _cursor = result.cursor;
      });
    } catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) {
        setState(() => _loading = false);
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (mounted) _loadMoreIfNeeded();
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final display = widget.present(_text.toString(), _offset != null);
    final error = _error;
    final changed = error is CodedFailure && error.code == 'CURSOR_INVALID';
    return Scaffold(
      appBar: AppBar(
        flexibleSpace: const AgmaToolbarSurface(),
        title: Text(context.agmaText('完整消息', 'Full message')),
        actions: [MessageActions(readText: widget.readText)],
      ),
      body: SafeArea(
        child: ListView(
          controller: _scroll,
          padding: const EdgeInsets.all(16),
          children: [
            if (display.text.isNotEmpty)
              Align(
                alignment: Alignment.topCenter,
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 760),
                  child: MessageBody(
                    text: display.text,
                    openLink: widget.openLink,
                    openFile: widget.openFile,
                    loadImage: widget.loadImage,
                    isProgress: widget.isProgress,
                  ),
                ),
              ),
            for (final file in display.files)
              if (isImageFile(file.name))
                ChatImage(
                  key: ValueKey(file.reference),
                  label: file.name,
                  load: () => widget.loadImage(file.reference),
                )
              else
                ListTile(
                  leading: const Icon(Icons.description_outlined),
                  title: Text(file.name),
                  trailing: const Icon(Icons.chevron_right_rounded),
                  onTap: () => widget.openFile(file.reference),
                ),
            if (_loading) const LinearProgressIndicator(),
            if (error != null)
              DirectoryNotice(
                text: changed
                    ? context.agmaText(
                        '消息正文已变化，请从头重读。',
                        'This message changed. Read it from the beginning.',
                      )
                    : widget.failureMessage(context, error),
              ),
            if (_offset != null)
              TextButton(
                onPressed: _loading ? null : () => _load(restart: changed),
                child: Text(
                  changed
                      ? context.agmaText('从头重读', 'Read from the beginning')
                      : context.agmaText('继续读取', 'Keep reading'),
                ),
              ),
          ],
        ),
      ),
    );
  }
}
