import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';

import 'overlays.dart';

import '../agentmate_sessions.dart';
import 'language.dart';

String _title(BuildContext context, String kind) => switch (kind) {
  'computer_use' => context.agmaText('Computer Use · 桌面操作', 'Computer Use'),
  'mcp_tool' => context.agmaText('MCP 工具调用', 'MCP tool call'),
  'codex_master' => context.agmaText(
    'Codex Master 授权',
    'Codex Master approval',
  ),
  'command' =>
    (context.agmaUsesChinese ? '命令执行授权' : 'Approve command execution'),
  'network' => (context.agmaUsesChinese ? '网络访问授权' : 'Approve network access'),
  'files' => (context.agmaUsesChinese ? '文件改动授权' : 'Approve file changes'),
  'permissions' => (context.agmaUsesChinese ? '权限请求' : 'Permission request'),
  _ => (context.agmaUsesChinese ? 'Codex 问答' : 'Codex questions'),
};

String _operation(BuildContext context, Json request) {
  final tool = field(request, 'tool');
  return switch (tool) {
    'get_app_state' => context.agmaText('读取应用窗口', 'Read app window'),
    'click' => context.agmaText('点击', 'Click'),
    'type_text' => context.agmaText('输入文字', 'Type text'),
    'press_key' => context.agmaText('按键', 'Press key'),
    'scroll' => context.agmaText('滚动', 'Scroll'),
    'drag' => context.agmaText('拖动', 'Drag'),
    _ => tool,
  };
}

// The host can be waiting even when this connection has no actionable request.
String? pendingInteractionStatus(String? status, int count) => switch (status) {
  'approval' || 'input' => status,
  _ => count > 0 ? 'requests' : null,
};

class CodexInteractionsSheet extends StatefulWidget {
  const CodexInteractionsSheet({
    super.key,
    required this.read,
    required this.submit,
    this.hostWaiting = false,
    this.failureText,
  });

  final bool hostWaiting;
  final Future<Json> Function() read;
  final Future<Json> Function(Json) submit;
  final String Function(BuildContext, CodedFailure)? failureText;

  @override
  State<CodexInteractionsSheet> createState() => _CodexInteractionsState();
}

class _CodexInteractionsState extends State<CodexInteractionsSheet>
    with WidgetsBindingObserver {
  List<Json>? _requests;
  Timer? _poll;
  bool _foreground = true;
  bool _receivedRequest = false;
  bool _reading = false;
  bool _discardRead = false;
  bool _reviewing = false;
  bool _working = false;
  bool _readFailed = false;
  CodedFailure? _error;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    unawaited(_refresh());
  }

  @override
  void dispose() {
    _poll?.cancel();
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _foreground = state == AppLifecycleState.resumed;
    _poll?.cancel();
    if (_foreground) unawaited(_refresh());
  }

  Future<void> _refresh() async {
    if (!_foreground || _reading || _reviewing || _working) return;
    _poll?.cancel();
    _reading = true;
    _discardRead = false;
    try {
      final requests = rows(await widget.read(), 'interactions', object);
      if (mounted && !_discardRead) {
        setState(() {
          _requests = requests;
          if (requests.isNotEmpty) _receivedRequest = true;
          _readFailed = false;
        });
      }
    } catch (_) {
      if (mounted && !_discardRead) {
        setState(() => _readFailed = true);
      }
    } finally {
      _reading = false;
      if (mounted && _foreground && !_reviewing && !_working) {
        _poll = Timer(
          Duration(
            seconds: _discardRead
                ? 0
                : _readFailed
                ? 5
                : 2,
          ),
          _refresh,
        );
      }
    }
  }

  Future<void> _open(Json request) async {
    _poll?.cancel();
    _discardRead = true;
    _reviewing = true;
    final kind = field(request, 'kind');
    final choice = await showAgmaDialog<Json>(
      context: context,
      builder: (_) => kind == 'questions'
          ? _QuestionsDialog(questions: rows(request, 'questions', object))
          : _ApprovalDialog(request: request),
    );
    _reviewing = false;
    if (!mounted) return;
    if (choice == null) {
      unawaited(_refresh());
      return;
    }
    setState(() {
      _working = true;
      _error = null;
    });
    try {
      await widget.submit({'interaction_id': field(request, 'id'), ...choice});
      if (mounted) _removeRequest(request);
    } on CodedFailure catch (error) {
      if (mounted) {
        setState(() {
          _error = error;
          if (error.code == 'INTERACTION_GONE') _removeRequest(request);
        });
      }
    } finally {
      if (mounted) {
        setState(() => _working = false);
        unawaited(_refresh());
      }
    }
  }

  void _removeRequest(Json request) {
    _requests?.removeWhere((row) => row['id'] == request['id']);
  }

  @override
  Widget build(BuildContext context) => ConstrainedBox(
    constraints: BoxConstraints(
      maxHeight: MediaQuery.sizeOf(context).height * .66,
    ),
    child: SafeArea(
      top: false,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 0, 20, 8),
            child: Text(
              context.agmaText('授权与问答', 'Approvals and questions'),
              style: Theme.of(context).textTheme.titleLarge,
            ),
          ),
          if (_working) const LinearProgressIndicator(),
          if (_error case final error?)
            Padding(
              padding: const EdgeInsets.all(16),
              child: Text(
                widget.failureText?.call(context, error) ?? error.description,
              ),
            ),
          Flexible(
            child: Builder(
              builder: (context) {
                if (_readFailed) {
                  return Center(
                    heightFactor: 1,
                    child: TextButton(
                      onPressed: _refresh,
                      child: Text(
                        context.agmaText('重试读取请求', 'Retry checking request'),
                      ),
                    ),
                  );
                }
                final pending = _requests;
                if (pending == null) {
                  return const Center(child: CircularProgressIndicator());
                }
                if (pending.isEmpty) {
                  return Center(
                    heightFactor: 1,
                    child: Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 24),
                      child: Text(
                        widget.hostWaiting && !_receivedRequest
                            ? context.agmaText(
                                '手机暂未收到可处理的请求。请在电脑上查看此会话，面板会自动刷新。',
                                'No request is available on this phone yet. Check the conversation on your computer. This panel refreshes automatically.',
                              )
                            : context.agmaText(
                                '暂无待处理请求',
                                'No pending requests',
                              ),
                        textAlign: TextAlign.center,
                      ),
                    ),
                  );
                }
                return ListView(
                  shrinkWrap: true,
                  padding: const EdgeInsets.fromLTRB(12, 4, 12, 12),
                  children: [
                    for (final row in pending)
                      ListTile(
                        tileColor: Theme.of(context)
                            .colorScheme
                            .surfaceContainerLow,
                        shape: RoundedRectangleBorder(
                          borderRadius: BorderRadius.circular(16),
                        ),
                        title: Text(_title(context, field(row, 'kind'))),
                        subtitle: switch (optionalField(row, 'reason')) {
                          final reason? => Text(
                            field(row, 'kind') == 'computer_use'
                                ? '${_operation(context, row)} · $reason'
                                : reason,
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                          ),
                          null => null,
                        },
                        trailing: const Icon(Icons.chevron_right_rounded),
                        onTap: _working ? null : () => _open(row),
                      ),
                  ],
                );
              },
            ),
          ),
        ],
      ),
    ),
  );
}

class _ApprovalDialog extends StatelessWidget {
  const _ApprovalDialog({required this.request});
  final Json request;

  @override
  Widget build(BuildContext context) {
    final kind = field(request, 'kind');
    final options = request['options'] is List
        ? (request['options'] as List).whereType<String>().toSet()
        : const <String>{};
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final android = theme.platform == TargetPlatform.android;
    final dark = theme.brightness == Brightness.dark;
    final highContrast = MediaQuery.highContrastOf(context);
    final headerColor = highContrast
        ? colors.primary
        : dark
        ? const Color(0xff28486d)
        : const Color(0xff183f6a);
    final bodyColor = highContrast
        ? colors.surface
        : dark
        ? const Color(0xff19283b)
        : const Color(0xfff0f5fc);
    final footerColor = highContrast
        ? colors.surfaceContainerHigh
        : dark
        ? const Color(0xff21364e)
        : const Color(0xffdae7f6);
    return AlertDialog(
      alignment: android ? Alignment.bottomCenter : Alignment.center,
      insetPadding: EdgeInsets.fromLTRB(16, 24, 16, android ? 12 : 24),
      backgroundColor: bodyColor,
      surfaceTintColor: Colors.transparent,
      clipBehavior: Clip.antiAlias,
      titlePadding: EdgeInsets.zero,
      title: ColoredBox(
        color: headerColor,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 16),
          child: Text(
            _title(context, kind),
            style: theme.textTheme.titleMedium?.copyWith(
              color: highContrast ? colors.onPrimary : Colors.white,
              fontWeight: FontWeight.w700,
            ),
          ),
        ),
      ),
      contentPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 16),
      content: SingleChildScrollView(
        primary: false,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          spacing: 10,
          children: [
            if (kind == 'computer_use')
              Text(
                _operation(context, request),
                style: Theme.of(context).textTheme.titleMedium,
              ),
            if (optionalField(request, 'reason') case final reason?)
              Text(reason),
            if (optionalField(request, 'cwd') case final cwd?) Text(cwd),
            if (optionalField(request, 'detail') case final detail?)
              _ApprovalDetail(kind: kind, detail: detail),
            if (options.isEmpty)
              Text(
                context.agmaText(
                  '请在电脑上查看此请求。',
                  'Check this request on your computer.',
                ),
              ),
          ],
        ),
      ),
      actionsPadding: EdgeInsets.zero,
      actions: [
        SizedBox(
          width: double.infinity,
          child: ColoredBox(
            color: footerColor,
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 12),
              child: OverflowBar(
                alignment: MainAxisAlignment.end,
                overflowAlignment: OverflowBarAlignment.end,
                spacing: 8,
                overflowSpacing: 8,
                children: [
                  TextButton(
                    onPressed: () => Navigator.of(context).pop(),
                    child: Text(context.agmaText('返回', 'Back')),
                  ),
                  if (options.contains('decline'))
                    OutlinedButton(
                      style: OutlinedButton.styleFrom(
                        foregroundColor: colors.error,
                        backgroundColor: colors.errorContainer,
                        side: BorderSide(
                          color: colors.error.withValues(alpha: .45),
                        ),
                      ),
                      onPressed: () =>
                          Navigator.of(context).pop({'decision': 'decline'}),
                      child: Text(context.agmaText('拒绝', 'Deny')),
                    ),
                  if (options.contains('cancel'))
                    TextButton(
                      onPressed: () =>
                          Navigator.of(context).pop({'decision': 'cancel'}),
                      child: Text(context.agmaText('取消执行', 'Cancel execution')),
                    ),
                  if (options.contains('accept'))
                    FilledButton(
                      onPressed: () =>
                          Navigator.of(context).pop({'decision': 'accept'}),
                      child: Text(switch (kind) {
                        'codex_master' => context.agmaText(
                          '批准本次调用',
                          'Approve once',
                        ),
                        'permissions' when request['one_shot'] != true =>
                          context.agmaText('本轮允许', 'Allow for this turn'),
                        _ => context.agmaText('仅本次允许', 'Allow once'),
                      }),
                    ),
                ],
              ),
            ),
          ),
        ),
      ],
    );
  }
}

class _ApprovalDetail extends StatelessWidget {
  const _ApprovalDetail({required this.kind, required this.detail});
  final String kind, detail;

  String _label(BuildContext context, String key) => switch (key) {
    'transport' => context.agmaText('连接类型', 'Transport'),
    'serverId' => context.agmaText('目标节点', 'Server'),
    'operation' => context.agmaText('操作', 'Operation'),
    'params' => context.agmaText('参数', 'Parameters'),
    'agentId' => context.agmaText('目标 Agent', 'Agent'),
    'message' => context.agmaText('任务内容', 'Task message'),
    'sandbox' => context.agmaText('权限范围', 'Sandbox'),
    'reasoningEffort' => context.agmaText('推理强度', 'Reasoning effort'),
    'model' => context.agmaText('模型', 'Model'),
    'cwd' => context.agmaText('工作目录', 'Working directory'),
    'taskId' => context.agmaText('任务 ID', 'Task ID'),
    'sessionId' => context.agmaText('会话 ID', 'Session ID'),
    'artifactIds' => context.agmaText('输入附件', 'Input artifacts'),
    'outputFiles' => context.agmaText('输出文件', 'Output files'),
    'memoryMode' => context.agmaText('记忆模式', 'Memory mode'),
    'app' => context.agmaText('应用', 'App'),
    'text' => context.agmaText('输入内容', 'Text'),
    'key' => context.agmaText('按键', 'Key'),
    'element' || 'elementIndex' => context.agmaText('控件', 'Element'),
    'clickCount' => context.agmaText('点击次数', 'Clicks'),
    'direction' => context.agmaText('方向', 'Direction'),
    'path' => context.agmaText('路径', 'Path'),
    'read' => context.agmaText('读取', 'Read'),
    'write' => context.agmaText('写入', 'Write'),
    'network' => context.agmaText('网络', 'Network'),
    'fileSystem' || 'file_system' => context.agmaText('文件系统', 'File system'),
    'enabled' => context.agmaText('启用', 'Enabled'),
    _ => key,
  };

  String _format(BuildContext context, Object? value) {
    if (value is Json) {
      return value.entries
          .map((e) => '${_label(context, e.key)}  ${_format(context, e.value)}')
          .join('\n');
    }
    if (value is List) {
      return value.map((item) => _format(context, item)).join('\n');
    }
    if (value is bool) {
      return value ? context.agmaText('是', 'Yes') : context.agmaText('否', 'No');
    }
    return value?.toString() ?? '—';
  }

  @override
  Widget build(BuildContext context) {
    if (kind == 'codex_master' ||
        kind == 'computer_use' ||
        kind == 'permissions' ||
        kind == 'network') {
      try {
        final data = jsonDecode(detail);
        if (data is Json && kind == 'codex_master') {
          final keys = [
            for (final key in ['transport', 'serverId', 'agentId', 'sandbox'])
              if (data.containsKey(key)) key,
            for (final key in data.keys)
              if (!const {
                'transport',
                'serverId',
                'agentId',
                'sandbox',
                'message',
              }.contains(key))
                key,
            if (data.containsKey('message')) 'message',
          ];
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            spacing: 12,
            children: [
              for (final key in keys)
                Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  spacing: 3,
                  children: [
                    Text(
                      _label(context, key),
                      style: Theme.of(context).textTheme.labelMedium?.copyWith(
                        color: Theme.of(context).colorScheme.onSurfaceVariant,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    SelectableText(_format(context, data[key])),
                  ],
                ),
            ],
          );
        }
        if (data is Json) return SelectableText(_format(context, data));
      } on FormatException {
        // Older hosts provide plain text rather than structured parameters.
      }
    }
    return SelectableText(
      detail,
      style: const TextStyle(fontFamily: 'monospace'),
    );
  }
}

class _QuestionsDialog extends StatefulWidget {
  const _QuestionsDialog({required this.questions});
  final List<Json> questions;

  @override
  State<_QuestionsDialog> createState() => _QuestionsDialogState();
}

class _QuestionsDialogState extends State<_QuestionsDialog> {
  final _selected = <String, String>{};
  final _written = <String, String>{};
  final _fields = <String, TextEditingController>{};

  @override
  void dispose() {
    for (final controller in _fields.values) {
      controller.dispose();
    }
    super.dispose();
  }

  String _answer(String id) => _written[id]?.trim().isNotEmpty == true
      ? _written[id]!.trim()
      : _selected[id] ?? '';

  @override
  Widget build(BuildContext context) {
    final ready = widget.questions.every(
      (q) => _answer(field(q, 'id')).isNotEmpty,
    );
    final android = Theme.of(context).platform == TargetPlatform.android;
    return AlertDialog(
      alignment: android ? Alignment.bottomCenter : Alignment.center,
      insetPadding: EdgeInsets.fromLTRB(16, 24, 16, android ? 12 : 24),
      title: Text(context.agmaText('Codex 问答', 'Codex questions')),
      scrollable: true,
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: 16,
        children: [
          for (final question in widget.questions) _question(question),
        ],
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(context.agmaText('返回', 'Back')),
        ),
        FilledButton(
          onPressed: ready
              ? () => Navigator.of(context).pop({
                  'answers': {
                    for (final q in widget.questions)
                      field(q, 'id'): _answer(field(q, 'id')),
                  },
                })
              : null,
          child: Text(context.agmaText('提交回答', 'Submit answer')),
        ),
      ],
    );
  }

  Widget _question(Json question) {
    final id = field(question, 'id');
    final options = question['options'] == null
        ? const <Json>[]
        : rows(question, 'options', object);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 6,
      children: [
        if (optionalField(question, 'header') case final header?)
          Text(header, style: Theme.of(context).textTheme.titleSmall),
        Text(field(question, 'question')),
        for (final option in options)
          ChoiceChip(
            label: Text(
              [
                field(option, 'label'),
                ?optionalField(option, 'description'),
              ].join(' · '),
            ),
            selected: _answer(id) == field(option, 'label'),
            onSelected: (_) => setState(() {
              _fields[id]?.clear();
              _written.remove(id);
              _selected[id] = field(option, 'label');
            }),
          ),
        if (options.isEmpty || question['isOther'] == true)
          TextField(
            controller: _fields.putIfAbsent(id, TextEditingController.new),
            obscureText: question['isSecret'] == true,
            maxLength: 500,
            decoration: InputDecoration(
              labelText: options.isEmpty
                  ? context.agmaText('回答', 'Answer')
                  : context.agmaText('或填写其他答案', 'Or enter another answer'),
            ),
            onChanged: (value) => setState(() => _written[id] = value),
          ),
      ],
    );
  }
}

class PendingInteractions {
  const PendingInteractions({
    required this.count,
    required this.read,
    required this.submit,
    required this.onDismiss,
    this.failureText,
  });

  final int count;
  final Future<Json> Function() read;
  final Future<Json> Function(Json) submit;
  final VoidCallback onDismiss;
  final String Function(BuildContext, CodedFailure)? failureText;

  Future<void> open(BuildContext context) async {
    await showAgmaSheet<void>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (_) => CodexInteractionsSheet(
        hostWaiting: count == 0,
        read: read,
        submit: submit,
        failureText: failureText,
      ),
    );
    if (context.mounted) onDismiss();
  }
}
