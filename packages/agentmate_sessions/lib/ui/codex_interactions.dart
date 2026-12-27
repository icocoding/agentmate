import 'package:flutter/material.dart';

import 'overlays.dart';

import '../agentmate_sessions.dart';
import 'language.dart';

String _title(BuildContext context, String kind) => switch (kind) {
  'command' =>
    (context.agmaUsesChinese ? '命令执行授权' : 'Approve command execution'),
  'network' => (context.agmaUsesChinese ? '网络访问授权' : 'Approve network access'),
  'files' => (context.agmaUsesChinese ? '文件改动授权' : 'Approve file changes'),
  'permissions' => (context.agmaUsesChinese ? '权限请求' : 'Permission request'),
  _ => (context.agmaUsesChinese ? 'Codex 问答' : 'Codex questions'),
};

class CodexInteractionsSheet extends StatefulWidget {
  const CodexInteractionsSheet({
    super.key,
    required this.read,
    required this.submit,
    this.failureText,
  });

  final Future<Json> Function() read;
  final Future<Json> Function(Json) submit;
  final String Function(BuildContext, CodedFailure)? failureText;

  @override
  State<CodexInteractionsSheet> createState() => _CodexInteractionsState();
}

class _CodexInteractionsState extends State<CodexInteractionsSheet> {
  late Future<List<Json>> _requests;
  bool _working = false;
  CodedFailure? _error;

  @override
  void initState() {
    super.initState();
    _requests = _read();
  }

  Future<List<Json>> _read() async =>
      rows(await widget.read(), 'interactions', object);

  Future<void> _open(Json request) async {
    final kind = field(request, 'kind');
    final choice = await showAgmaDialog<Json>(
      context: context,
      builder: (_) => kind == 'questions'
          ? _QuestionsDialog(questions: rows(request, 'questions', object))
          : _ApprovalDialog(request: request),
    );
    if (!mounted || choice == null) return;
    setState(() {
      _working = true;
      _error = null;
    });
    try {
      await widget.submit({'interaction_id': field(request, 'id'), ...choice});
      if (mounted) _refresh();
    } on CodedFailure catch (error) {
      if (mounted) {
        setState(() {
          _error = error;
          if (error.code == 'INTERACTION_GONE') _requests = _read();
        });
      }
    } finally {
      if (mounted) setState(() => _working = false);
    }
  }

  void _refresh() {
    final request = _read();
    setState(() {
      _requests = request;
    });
  }

  @override
  Widget build(BuildContext context) => FractionallySizedBox(
    heightFactor: .66,
    child: SafeArea(
      top: false,
      child: Column(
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
          Expanded(
            child: FutureBuilder<List<Json>>(
              future: _requests,
              builder: (context, snapshot) {
                if (snapshot.connectionState != ConnectionState.done) {
                  return const Center(child: CircularProgressIndicator());
                }
                if (snapshot.hasError) {
                  return Center(
                    child: TextButton(
                      onPressed: _refresh,
                      child: Text(
                        context.agmaText('重试读取请求', 'Retry checking request'),
                      ),
                    ),
                  );
                }
                final pending = snapshot.data ?? const [];
                if (pending.isEmpty) {
                  return Center(
                    child: Text(
                      context.agmaText('暂无待处理请求', 'No pending requests'),
                    ),
                  );
                }
                return ListView(
                  padding: const EdgeInsets.symmetric(horizontal: 8),
                  children: [
                    for (final row in pending)
                      ListTile(
                        title: Text(_title(context, field(row, 'kind'))),
                        subtitle: switch (optionalField(row, 'reason')) {
                          final reason? => Text(
                            reason,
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
    return AlertDialog(
      scrollable: true,
      title: Text(_title(context, kind)),
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        spacing: 10,
        children: [
          if (optionalField(request, 'reason') case final reason?) Text(reason),
          if (optionalField(request, 'cwd') case final cwd?) Text(cwd),
          if (optionalField(request, 'detail') case final detail?)
            SelectableText(
              detail,
              style: const TextStyle(fontFamily: 'monospace'),
            ),
          if (options.isEmpty)
            Text(
              context.agmaText(
                '请在电脑上查看此请求。',
                'Check this request on your computer.',
              ),
            ),
        ],
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(context.agmaText('返回', 'Back')),
        ),
        if (options.contains('decline'))
          OutlinedButton(
            onPressed: () => Navigator.of(context).pop({'decision': 'decline'}),
            child: Text(context.agmaText('拒绝', 'Deny')),
          ),
        if (options.contains('cancel'))
          TextButton(
            onPressed: () => Navigator.of(context).pop({'decision': 'cancel'}),
            child: Text(context.agmaText('取消执行', 'Cancel execution')),
          ),
        if (options.contains('accept'))
          FilledButton(
            onPressed: () => Navigator.of(context).pop({'decision': 'accept'}),
            child: Text(
              kind == 'permissions' && request['one_shot'] != true
                  ? context.agmaText('本轮允许', 'Allow for this turn')
                  : context.agmaText('仅本次允许', 'Allow once'),
            ),
          ),
      ],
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
    return AlertDialog(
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

class PendingInteractionsButton extends StatelessWidget {
  const PendingInteractionsButton({
    super.key,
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

  @override
  Widget build(BuildContext context) => TextButton.icon(
    icon: const Icon(Icons.pending_actions_rounded),
    label: Text(
      context.agmaText(
        '待处理的授权与问答 · $count',
        'Pending approvals and questions · $count',
      ),
    ),
    onPressed: () async {
      await showAgmaSheet<void>(
        context: context,
        isScrollControlled: true,
        showDragHandle: true,
        builder: (_) => CodexInteractionsSheet(
          read: read,
          submit: submit,
          failureText: failureText,
        ),
      );
      if (context.mounted) onDismiss();
    },
  );
}
