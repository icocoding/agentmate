import 'package:flutter/material.dart';

import '../agentmate_sessions.dart';
import 'language.dart';

String _effortLabel(BuildContext context, String id, [String? fallback]) =>
    switch (id) {
      'off' || 'none' => (context.agmaUsesChinese ? '关' : 'Off'),
      'minimal' => (context.agmaUsesChinese ? '最低' : 'Minimal'),
      'low' => (context.agmaUsesChinese ? '低' : 'Low'),
      'medium' => (context.agmaUsesChinese ? '中' : 'Medium'),
      'high' => (context.agmaUsesChinese ? '高' : 'High'),
      'xhigh' => (context.agmaUsesChinese ? '很高' : 'Very high'),
      'max' => (context.agmaUsesChinese ? '最高' : 'Maximum'),
      'ultra' => (context.agmaUsesChinese ? '超高' : 'Extra high'),
      'default' || 'provider-default' || 'provider_default' =>
        (context.agmaUsesChinese ? '模型默认' : 'Model default'),
      _ => fallback ?? id,
    };

class ReasoningPicker extends StatefulWidget {
  const ReasoningPicker({
    super.key,
    this.current,
    this.iconOnly = false,
    required this.selected,
    required this.load,
    required this.onChanged,
  });

  final String? current;
  final bool iconOnly;
  final String? selected;
  final Future<Json> Function() load;
  final ValueChanged<String?>? onChanged;

  @override
  State<ReasoningPicker> createState() => _ReasoningPickerState();
}

class _ReasoningPickerState extends State<ReasoningPicker> {
  String? loadedCurrent;

  @override
  void initState() {
    super.initState();
    _loadCurrent();
  }

  @override
  void didUpdateWidget(covariant ReasoningPicker oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.current != widget.current) _loadCurrent();
  }

  Future<void> _loadCurrent() async {
    try {
      final data = await widget.load();
      if (!mounted) return;
      setState(() => loadedCurrent = optionalField(data, 'current'));
    } catch (_) {
      // The button keeps the last known effort when the catalog is unavailable.
    }
  }

  Future<void> _open(BuildContext context) async {
    final choice = await showModalBottomSheet<String>(
      context: context,
      showDragHandle: true,
      useSafeArea: true,
      builder: (_) =>
          _ReasoningSheet(load: widget.load, selected: widget.selected),
    );
    if (context.mounted && choice != null) {
      widget.onChanged?.call(choice.isEmpty ? null : choice);
    }
  }

  String _buttonLabel(BuildContext context, String? effort) {
    if (effort == null || effort == 'off' || effort == 'none') {
      return context.agmaText('关', 'Off');
    }
    return _effortLabel(context, effort);
  }

  @override
  Widget build(BuildContext context) {
    final effort = widget.selected ?? widget.current ?? loadedCurrent;
    final colors = Theme.of(context).colorScheme;
    final color = widget.selected == null
        ? colors.onSurfaceVariant
        : colors.primary;
    if (widget.iconOnly) {
      return Semantics(
        value: _buttonLabel(context, effort),
        child: IconButton(
          tooltip: context.agmaText('选择推理强度', 'Select reasoning effort'),
          color: color,
          onPressed: widget.onChanged == null ? null : () => _open(context),
          icon: const Icon(Icons.tune_rounded, size: 19),
        ),
      );
    }
    return Tooltip(
      message: context.agmaText('选择推理强度', 'Select reasoning effort'),
      child: TextButton(
        style: TextButton.styleFrom(
          foregroundColor: color,
          padding: const EdgeInsets.symmetric(horizontal: 4),
          visualDensity: VisualDensity.compact,
          minimumSize: Size.zero,
          tapTargetSize: MaterialTapTargetSize.shrinkWrap,
        ),
        onPressed: widget.onChanged == null ? null : () => _open(context),
        child: Text(
          _buttonLabel(context, effort),
          maxLines: 1,
          softWrap: false,
          overflow: TextOverflow.ellipsis,
        ),
      ),
    );
  }
}

typedef _ReasoningOptions = ({
  String? current,
  List<({String id, String name})> options,
  bool viewOnly,
  bool optionsUnavailable,
});

class _ReasoningSheet extends StatefulWidget {
  const _ReasoningSheet({required this.load, required this.selected});

  final Future<Json> Function() load;
  final String? selected;

  @override
  State<_ReasoningSheet> createState() => _ReasoningSheetState();
}

class _ReasoningSheetState extends State<_ReasoningSheet> {
  late Future<_ReasoningOptions> _options = _load();

  Future<_ReasoningOptions> _load() async {
    final data = await widget.load();
    return (
      current: optionalField(data, 'current'),
      viewOnly: data['view_only'] == true,
      optionsUnavailable: data['options_unavailable'] == true,
      options: rows(
        data,
        'options',
        (row) => (id: field(row, 'id'), name: field(row, 'name')),
      ),
    );
  }

  void _reload() {
    final retry = _load();
    setState(() {
      _options = retry;
    });
  }

  @override
  Widget build(BuildContext context) {
    return SafeArea(
      top: false,
      child: FutureBuilder<_ReasoningOptions>(
        future: _options,
        builder: (context, snapshot) {
          final data = snapshot.data;
          final error = snapshot.error;
          final loading = snapshot.connectionState != ConnectionState.done;
          Widget option(String id, String label, {String? subtitle}) {
            final selected = (widget.selected ?? '') == id;
            return ListTile(
              title: Text(label),
              subtitle: subtitle == null ? null : Text(subtitle),
              selected: selected,
              trailing: selected ? const Icon(Icons.check_rounded) : null,
              onTap: data?.viewOnly == true && id.isNotEmpty
                  ? null
                  : () => Navigator.pop(context, id),
            );
          }

          return ListView(
            shrinkWrap: true,
            padding: const EdgeInsets.fromLTRB(8, 0, 8, 12),
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
                child: Text(
                  context.agmaText('推理强度', 'Reasoning effort'),
                  style: Theme.of(context).textTheme.titleLarge,
                ),
              ),
              if (loading)
                ListTile(
                  title: Text(
                    context.agmaText(
                      '正在读取模型的推理档位…',
                      'Loading reasoning effort options…',
                    ),
                  ),
                )
              else if (error != null) ...[
                ListTile(
                  title: Text(
                    error is CodedFailure && error.code != 'BAD_REQUEST'
                        ? agmaFailureText(context, error)
                        : context.agmaText(
                            '当前连接无法读取推理强度。',
                            'This connection does not report reasoning effort.',
                          ),
                  ),
                ),
                TextButton(
                  onPressed: _reload,
                  child: Text(context.agmaText('重试', 'Retry')),
                ),
              ] else if (data case (
                viewOnly: true,
                current: final current,
                options: final options,
                optionsUnavailable: final optionsUnavailable,
              )) ...[
                if (current != null)
                  ListTile(
                    title: Text(
                      (context.agmaUsesChinese
                          ? '当前推理强度 · ${_effortLabel(context, current)}'
                          : 'Current reasoning effort · ${_effortLabel(context, current)}'),
                    ),
                  ),
                if (widget.selected != null)
                  option(
                    '',
                    context.agmaText('沿用当前设置', 'Keep current setting'),
                  ),
                ListTile(
                  title: Text(
                    context.agmaText(
                      '此会话未载入，请在 Codex 中调整档位。',
                      'This conversation is not loaded. Change reasoning effort in Codex.',
                    ),
                  ),
                ),
                if (optionsUnavailable)
                  ListTile(
                    title: Text(
                      context.agmaText(
                        '档位列表暂不可用。',
                        'Reasoning levels are unavailable.',
                      ),
                    ),
                  ),
                TextButton(
                  onPressed: _reload,
                  child: Text(context.agmaText('刷新', 'Refresh')),
                ),
                for (final item in options)
                  option(item.id, _effortLabel(context, item.id, item.name)),
              ] else if (data == null || data.options.isEmpty)
                ListTile(
                  title: Text(
                    context.agmaText(
                      '当前模型未提供可选的推理档位。',
                      'This model has no reasoning effort options.',
                    ),
                  ),
                )
              else ...[
                option(
                  '',
                  context.agmaText('沿用当前设置', 'Keep current setting'),
                  subtitle: data.current == null
                      ? null
                      : _effortLabel(context, data.current!),
                ),
                const Divider(),
                for (final item in data.options)
                  option(item.id, _effortLabel(context, item.id, item.name)),
              ],
            ],
          );
        },
      ),
    );
  }
}
