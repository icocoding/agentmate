import 'dart:async';

import 'package:flutter/material.dart';

import '../agentmate_sessions.dart';
import 'file_preview.dart';
import 'language.dart';

String projectFilesUnavailableText({required bool chinese}) => chinese
    ? '此会话没有可浏览的项目目录。'
    : 'This conversation has no project folder you can browse.';

class ProjectFilesScreen extends StatefulWidget {
  const ProjectFilesScreen({
    super.key,
    required this.list,
    required this.read,
    required this.openLink,
    this.projectName,
    this.directory = '',
  });

  final Future<Json> Function(String directory, String? cursor) list;
  final Future<FilePreviewData> Function(String path) read;
  final Future<void> Function(Uri) openLink;
  final String? projectName;
  final String directory;

  @override
  State<ProjectFilesScreen> createState() => _ProjectFilesState();
}

class _ProjectFile {
  const _ProjectFile(this.name, this.directory);

  factory _ProjectFile.parse(Json json) {
    final name = field(json, 'name');
    final directory = json['directory'];
    if (directory is! bool ||
        name.contains('/') ||
        name.contains('\\') ||
        name == '.' ||
        name == '..') {
      throw const SessionFailure('BAD_RESPONSE');
    }
    return _ProjectFile(name, directory);
  }

  final String name;
  final bool directory;
}

class _ProjectFilesState extends State<ProjectFilesScreen> {
  final _entries = <String, _ProjectFile>{};
  String? _cursor;
  Object? _error;
  bool _loading = false;

  @override
  void initState() {
    super.initState();
    unawaited(_load());
  }

  Future<void> _load({bool more = false}) async {
    if (_loading || (more && _cursor == null)) return;
    final requested = more ? _cursor : null;
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final response = await widget.list(widget.directory, requested);
      final entries = rows(response, 'entries', _ProjectFile.parse);
      final next = optionalField(response, 'next_cursor');
      if (!mounted) return;
      setState(() {
        if (!more) _entries.clear();
        for (final entry in entries) {
          if (_isSystemFile(entry.name)) continue;
          _entries[entry.name] = entry;
        }
        _cursor = next == requested ? null : next;
      });
    } catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  void _open(_ProjectFile entry) {
    final directory = widget.directory;
    final path = directory.isEmpty ? entry.name : '$directory/${entry.name}';
    Navigator.of(context).push<void>(
      MaterialPageRoute(
        builder: (_) => entry.directory
            ? ProjectFilesScreen(
                list: widget.list,
                read: widget.read,
                openLink: widget.openLink,
                projectName: widget.projectName,
                directory: path,
              )
            : FilePreviewScreen(
                name: entry.name,
                openLink: widget.openLink,
                load: () => widget.read(path),
              ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final entries = _entries.values.toList(growable: false);
    final path = widget.directory;
    final location = [
      ?widget.projectName,
      if (path.isEmpty) context.agmaText('项目根目录', 'Project root') else path,
    ].join(' / ');
    return Scaffold(
      appBar: AppBar(title: Text(context.agmaText('项目文件', 'Project files'))),
      body: SafeArea(
        top: false,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 10),
              child: Text(
                location,
                style: Theme.of(context).textTheme.bodySmall,
              ),
            ),
            if (_error case final error?)
              ListTile(
                title: Text(
                  error is DisplayableFailure
                      ? agmaFailureText(context, error)
                      : context.agmaText(
                          '无法读取项目文件',
                          'Could not read project files',
                        ),
                ),
                trailing: TextButton(
                  onPressed: _load,
                  child: Text(context.agmaText('重试', 'Retry')),
                ),
              ),
            Expanded(
              child: _loading && entries.isEmpty
                  ? const Center(child: CircularProgressIndicator())
                  : RefreshIndicator(
                      onRefresh: _load,
                      child: ListView.builder(
                        physics: const AlwaysScrollableScrollPhysics(),
                        itemCount: entries.length + 1,
                        itemBuilder: (context, index) {
                          if (index == entries.length) {
                            if (_cursor != null) {
                              return Center(
                                child: TextButton(
                                  onPressed: _loading
                                      ? null
                                      : () => _load(more: true),
                                  child: Text(
                                    _loading
                                        ? context.agmaText('正在读取…', 'Loading…')
                                        : context.agmaText('加载更多', 'Load more'),
                                  ),
                                ),
                              );
                            }
                            if (entries.isEmpty && _error == null) {
                              return Padding(
                                padding: EdgeInsets.all(24),
                                child: Center(
                                  child: Text(
                                    context.agmaText(
                                      '这个目录没有可显示的文件',
                                      'This folder has no files to display',
                                    ),
                                  ),
                                ),
                              );
                            }
                            return const SizedBox.shrink();
                          }
                          final entry = entries[index];
                          return ListTile(
                            leading: Icon(
                              entry.directory
                                  ? Icons.folder_outlined
                                  : _isImage(entry.name)
                                  ? Icons.image_outlined
                                  : Icons.description_outlined,
                            ),
                            title: Text(entry.name),
                            trailing: entry.directory
                                ? const Icon(Icons.chevron_right_rounded)
                                : null,
                            onTap: () => _open(entry),
                          );
                        },
                      ),
                    ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Operating system metadata that is never useful to open from the phone.
bool _isSystemFile(String name) =>
    name == '.DS_Store' ||
    name == 'Thumbs.db' ||
    name == 'desktop.ini' ||
    name.startsWith('._');

bool _isImage(String name) => RegExp(
  r'\.(png|jpe?g|gif|webp|heic|bmp|svg)$',
  caseSensitive: false,
).hasMatch(name);
