import 'dart:convert';

import 'package:flutter/material.dart';

import '../agentmate_sessions.dart';
import 'language.dart';
import 'model_picker.dart' as shared;
import 'overlays.dart';
import 'reasoning_picker.dart' show effortLabel;

typedef _Choice = ({String? model, String? effort});
typedef _Entry = ({String id, String name});
typedef _Options = ({String? current, bool locked, List<_Entry> entries});

/// The model and its effort are one draft setting. Only Done commits the pair.
class ModelPicker extends StatefulWidget {
  const ModelPicker({
    super.key,
    required this.load,
    required this.loadEfforts,
    required this.selected,
    required this.selectedEffort,
    required this.onChanged,
    this.current,
    this.currentEffort,
    this.creating = false,
    this.harness = false,
    this.steering = false,
  });
  final Future<Json> Function() load;
  final Future<Json> Function(String? model) loadEfforts;
  final String? selected, selectedEffort, current, currentEffort;
  final bool creating, harness, steering;
  final void Function(String? model, String? effort)? onChanged;

  String display(String value) {
    if (!harness) return shared.compactModelName(value);
    if (value.startsWith('[')) {
      try {
        if (jsonDecode(value) case [String _, final String model]) return model;
      } on FormatException {
        return value;
      }
    }
    return value;
  }

  @override
  State<ModelPicker> createState() => _PickerState();
}

class _PickerState extends State<ModelPicker> {
  String? loaded;
  int request = 0;

  @override
  void initState() {
    super.initState();
    _refresh();
  }

  @override
  void didUpdateWidget(ModelPicker old) {
    super.didUpdateWidget(old);
    if (old.selected != widget.selected ||
        old.current != widget.current ||
        old.currentEffort != widget.currentEffort ||
        old.selectedEffort != widget.selectedEffort) {
      _refresh();
    }
  }

  Future<void> _refresh() async {
    final key = ++request;
    loaded = null;
    if (widget.selectedEffort != null ||
        (widget.selected == null && widget.currentEffort != null))
      return;
    try {
      final result = await widget.loadEfforts(widget.selected);
      if (mounted && key == request)
        setState(() => loaded = optionalField(result, 'current'));
    } catch (_) {
      // A host can omit the catalog until a model is selected.
    }
  }

  Future<void> _open() async {
    final choice = await showAgmaSheet<_Choice>(
      context: context,
      showDragHandle: true,
      isScrollControlled: true,
      builder: (_) => _Settings(picker: widget),
    );
    if (!mounted || choice == null || widget.steering) return;
    widget.onChanged?.call(choice.model, choice.effort);
  }

  @override
  Widget build(BuildContext context) {
    final effort =
        widget.selectedEffort ??
        (widget.selected == null ? widget.currentEffort : null) ??
        loaded;
    return shared.ModelPicker(
      load: widget.load,
      selected: widget.selected,
      onChanged: null,
      current: widget.current == null ? null : widget.display(widget.current!),
      compact: true,
      naturalWidth: widget.harness,
      formatModel: widget.display,
      steering: widget.steering,
      creating: widget.creating,
      openSettings: widget.onChanged == null ? null : _open,
      effort: effort == null ? null : effortLabel(context, effort),
    );
  }
}

class _Settings extends StatefulWidget {
  const _Settings({required this.picker});
  final ModelPicker picker;
  @override
  State<_Settings> createState() => _SettingsState();
}

class _SettingsState extends State<_Settings> {
  ModelPicker get picker => widget.picker;
  late String? model = picker.selected, effort = picker.selectedEffort;
  late Future<_Options> models = _options(true);
  late Future<_Options> efforts = _options(false);

  Future<_Options> _options(bool isModel) async {
    final data = await (isModel ? picker.load() : picker.loadEfforts(model));
    return (
      current: optionalField(data, 'current'),
      locked: data['view_only'] == true,
      entries: rows(
        data,
        isModel ? 'models' : 'options',
        (row) => (id: field(row, 'id'), name: field(row, 'name')),
      ),
    );
  }

  void _reload(bool isModel) => setState(() {
    if (isModel) {
      models = _options(true);
    } else {
      efforts = _options(false);
    }
  });

  String _name(BuildContext context, _Entry entry, bool isModel) {
    if (!isModel) return effortLabel(context, entry.id, entry.name);
    final title = picker.display(entry.id);
    return !picker.harness && title != entry.id ? title : entry.name;
  }

  Future<void> _choose(BuildContext anchor, _Options data, bool isModel) async {
    final selected = isModel ? model : effort;
    final current =
        selected ?? data.current ?? (isModel ? picker.current : null);
    final items = data.entries;
    final hasCurrent = items.any((v) => v.id == current);
    final choice = await showAgmaMenu<String>(anchor, [
      for (final (i, v) in items.indexed)
        AgmaAction(
          v.id,
          v.id == current ? Icons.check_rounded : null,
          _name(context, v, isModel),
          section: isModel && !picker.harness && i == 3
              ? context.agmaText('其他模型', 'Other models')
              : null,
        ),
      AgmaAction(
        '',
        !hasCurrent && selected == null ? Icons.check_rounded : null,
        isModel
            ? (picker.creating
                  ? context.agmaText('使用默认模型', 'Use default model')
                  : context.agmaText('沿用会话模型', 'Keep conversation model'))
            : context.agmaText('沿用当前设置', 'Keep current setting'),
        section: '',
      ),
    ]);
    if (!mounted || choice == null) return;
    final next = choice.isEmpty ? null : choice;
    setState(() {
      if (!isModel) {
        effort = next;
      } else if (model != next) {
        model = next;
        effort = model == picker.selected ? picker.selectedEffort : null;
        efforts = _options(false);
      }
    });
  }

  Widget _row(bool isModel) {
    final label = isModel
        ? context.agmaText('模型', 'Model')
        : context.agmaText('智能', 'Reasoning');
    return FutureBuilder<_Options>(
      key: ValueKey(isModel ? 'model' : 'effort:$model'),
      future: isModel ? models : efforts,
      builder: (anchor, snapshot) {
        final data = snapshot.data;
        final error = snapshot.error;
        final busy = snapshot.connectionState != ConnectionState.done;
        final selected = isModel ? model : effort;
        final current =
            selected ??
            data?.current ??
            (isModel
                ? picker.current
                : model == null
                ? picker.currentEffort
                : null);
        final locked =
            data?.locked == true ||
            error is CodedFailure && error.code == 'MODEL_NOT_LOADED';
        final fallback = current == null
            ? context.agmaText('默认', 'Default')
            : isModel
            ? picker.display(current)
            : effortLabel(context, current);
        final canChoose =
            !busy && !locked && data != null && data.entries.isNotEmpty;
        final unavailable =
            !busy && error == null && !locked && data?.entries.isEmpty == true;
        return Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              onTap: canChoose ? () => _choose(anchor, data, isModel) : null,
              title: Row(
                children: [
                  Text(label),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Text(
                      busy ? context.agmaText('读取中…', 'Loading…') : fallback,
                      textAlign: TextAlign.end,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                  if (canChoose)
                    const Icon(Icons.unfold_more_rounded, size: 19),
                  if (locked)
                    const Padding(
                      padding: EdgeInsets.only(left: 6),
                      child: Icon(Icons.lock_outline, size: 17),
                    ),
                ],
              ),
            ),
            if (!busy && (error != null || locked || unavailable))
              Padding(
                padding: const EdgeInsetsDirectional.only(
                  start: 16,
                  end: 6,
                  bottom: 4,
                ),
                child: Row(
                  children: [
                    Expanded(
                      child: Text(
                        locked
                            ? context.agmaText(
                                '会话未载入，仅可查看。',
                                'Not loaded. View only.',
                              )
                            : error is CodedFailure &&
                                  error.code != 'BAD_REQUEST'
                            ? agmaFailureText(context, error)
                            : isModel
                            ? context.agmaText(
                                '当前连接无法提供模型列表。',
                                'Models unavailable.',
                              )
                            : context.agmaText(
                                '当前模型未提供可选的推理档位。',
                                'No reasoning levels available.',
                              ),
                        style: Theme.of(context).textTheme.bodySmall,
                      ),
                    ),
                    TextButton(
                      onPressed: () => _reload(isModel),
                      child: Text(
                        locked
                            ? context.agmaText('刷新', 'Refresh')
                            : context.agmaText('重试', 'Retry'),
                      ),
                    ),
                  ],
                ),
              ),
          ],
        );
      },
    );
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(14, 0, 14, 20),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Row(
            children: [
              TextButton(
                onPressed: () => Navigator.pop(context),
                child: Text(context.agmaText('取消', 'Cancel')),
              ),
              Expanded(
                child: Text(
                  context.agmaText('模型与智能', 'Model & reasoning'),
                  textAlign: TextAlign.center,
                  style: theme.textTheme.titleMedium,
                ),
              ),
              TextButton(
                onPressed: () =>
                    Navigator.pop(context, (model: model, effort: effort)),
                child: Text(context.agmaText('完成', 'Done')),
              ),
            ],
          ),
          const SizedBox(height: 10),
          Material(
            color: theme.colorScheme.onSurface.withValues(alpha: .07),
            borderRadius: BorderRadius.circular(20),
            clipBehavior: Clip.antiAlias,
            child: Column(
              children: [
                _row(true),
                const Divider(indent: 16, endIndent: 16, height: 1),
                _row(false),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
