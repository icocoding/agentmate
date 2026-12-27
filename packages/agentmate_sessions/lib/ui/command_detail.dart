import 'dart:async';

import 'package:flutter/material.dart';

import 'glass.dart';

import 'package:flutter/services.dart';

import '../agentmate_sessions.dart';
import 'language.dart';
import 'session_pages.dart';

class CommandDetailScreen extends StatelessWidget {
  const CommandDetailScreen({
    super.key,
    required this.read,
    required this.failureMessage,
  });

  final Future<Json> Function(String section, int offset) read;
  final String Function(BuildContext, CodedFailure) failureMessage;

  @override
  Widget build(BuildContext context) => DefaultTabController(
    length: 2,
    child: Scaffold(
      appBar: AppBar(
        flexibleSpace: const AgmaToolbarSurface(),
        title: Text(context.agmaText('命令详情', 'Command details')),
        bottom: TabBar(
          tabs: [
            Tab(text: context.agmaText('命令', 'Command')),
            Tab(text: context.agmaText('输出', 'Output')),
          ],
        ),
      ),
      body: SafeArea(
        top: false,
        child: TabBarView(
          children: [
            _CommandSection(
              emptyLabel: context.agmaText(
                '没有记录命令内容',
                'No command was recorded',
              ),
              failureMessage: failureMessage,
              load: (offset) => read('command', offset),
            ),
            _CommandSection(
              emptyLabel: context.agmaText('没有记录输出', 'No output was recorded'),
              showExitCode: true,
              failureMessage: failureMessage,
              load: (offset) => read('output', offset),
            ),
          ],
        ),
      ),
    ),
  );
}

class _CommandSection extends StatefulWidget {
  const _CommandSection({
    required this.emptyLabel,
    required this.load,
    required this.failureMessage,
    this.showExitCode = false,
  });

  final String emptyLabel;
  final bool showExitCode;
  final Future<Json> Function(int offset) load;
  final String Function(BuildContext, CodedFailure) failureMessage;

  @override
  State<_CommandSection> createState() => _CommandSectionState();
}

class _CommandSectionState extends State<_CommandSection>
    with AutomaticKeepAliveClientMixin {
  final _content = StringBuffer();
  int? _offset = 0;
  int? _exitCode;
  bool _loading = false;
  CodedFailure? _error;

  @override
  bool get wantKeepAlive => true;

  @override
  void initState() {
    super.initState();
    unawaited(_read());
  }

  Future<void> _read() async {
    final offset = _offset;
    if (_loading || offset == null) return;
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final result = await widget.load(offset);
      if (!mounted) return;
      final text = result['text'];
      final next = result['next_offset'];
      final exitCode = result['exit_code'];
      if (text is! String ||
          (next != null && (next is! int || next <= offset || text.isEmpty)) ||
          (exitCode != null && exitCode is! int)) {
        throw const SessionFailure('BAD_RESPONSE');
      }
      setState(() {
        _content.write(text);
        _offset = next as int?;
        _exitCode = exitCode as int?;
      });
    } on CodedFailure catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final text = _content.toString();
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
      children: [
        if (widget.showExitCode && _exitCode != null)
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: Text(
              (context.agmaUsesChinese
                  ? '退出码 $_exitCode'
                  : 'Exit code $_exitCode'),
              style: theme.textTheme.labelLarge,
            ),
          ),
        if (text.isNotEmpty)
          DecoratedBox(
            decoration: BoxDecoration(
              color: colors.surfaceContainer,
              borderRadius: BorderRadius.circular(12),
              border: Border.all(color: colors.outlineVariant),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Align(
                  alignment: AlignmentDirectional.centerEnd,
                  child: IconButton(
                    tooltip: _offset == null
                        ? context.agmaText('复制内容', 'Copy content')
                        : context.agmaText('复制已加载内容', 'Copy loaded content'),
                    onPressed: () async {
                      await Clipboard.setData(ClipboardData(text: text));
                      if (context.mounted) {
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(
                            content: Text(context.agmaText('已复制', 'Copied')),
                          ),
                        );
                      }
                    },
                    icon: const Icon(Icons.content_copy_outlined, size: 18),
                  ),
                ),
                Padding(
                  padding: const EdgeInsets.fromLTRB(12, 0, 12, 14),
                  child: SelectableText(
                    text,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      fontFamily: 'monospace',
                      height: 1.20,
                    ),
                  ),
                ),
              ],
            ),
          ),
        if (_loading)
          const Padding(
            padding: EdgeInsets.symmetric(vertical: 12),
            child: LinearProgressIndicator(),
          ),
        if (_error case final error?)
          DirectoryNotice(
            text: widget.failureMessage(context, error),
            onRetry: _read,
          ),
        if (!_loading && _error == null && _offset == null && text.isEmpty)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 16),
            child: Text(widget.emptyLabel, style: theme.textTheme.bodyMedium),
          ),
        if (!_loading && _error == null && _offset != null)
          TextButton(
            onPressed: _read,
            child: Text(context.agmaText('继续读取', 'Keep reading')),
          ),
      ],
    );
  }
}
