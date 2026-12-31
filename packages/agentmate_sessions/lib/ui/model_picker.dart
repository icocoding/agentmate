import 'package:flutter/material.dart';

import 'overlays.dart';

import '../agentmate_sessions.dart';
import 'language.dart';

String compactModelName(String model) {
  final match = RegExp(r'^gpt-(\d+(?:\.\d+)?)-([a-z]+)$').firstMatch(model);
  if (match == null) return model;
  final name = match[2]!;
  return '${match[1]} ${name[0].toUpperCase()}${name.substring(1)}';
}

/// No change is sent until the user submits a message. The native thread is
/// authoritative on re-entry and after changes made by another client.
class ModelPicker extends StatelessWidget {
  const ModelPicker({
    super.key,
    required this.load,
    required this.selected,
    required this.onChanged,
    this.current,
    this.effort,
    this.openSettings,
    this.creating = false,
    this.compact = false,
    this.steering = false,
    this.formatModel,
    this.defaultLabel = ('跟随 Codex 默认设置', 'Use Codex default'),
    this.naturalWidth = false,
    this.alignment = AlignmentDirectional.centerStart,
  });

  final Future<Json> Function() load;
  final String? selected;
  final String? current;
  final String? effort;
  final VoidCallback? openSettings;
  final ValueChanged<String?>? onChanged;
  final bool creating;
  final bool compact;
  final bool steering;
  final String Function(String)? formatModel;
  final (String, String) defaultLabel;
  final bool naturalWidth;
  final AlignmentDirectional alignment;

  String label(String value) => formatModel?.call(value) ?? value;

  Future<void> _open(BuildContext context) async {
    final choice = await showAgmaSheet<String>(
      context: context,
      showDragHandle: true,
      isScrollControlled: true,
      useSafeArea: true,
      builder: (_) => _ModelSheet(picker: this),
    );
    if (context.mounted && choice != null) {
      onChanged?.call(choice.isEmpty ? null : choice);
    }
  }

  @override
  Widget build(BuildContext context) {
    final model = selected == null ? current : label(selected!);
    final title = steering
        ? context.agmaText('沿用当前模型', 'Keep current model')
        : model ??
              (creating
                  ? context.agmaText('默认模型', 'Default model')
                  : context.agmaText('选择模型', 'Select model'));
    return Align(
      alignment: alignment,
      widthFactor: 1,
      child: Tooltip(
        message: steering
            ? context.agmaText(
                '引导当前执行时沿用本轮模型',
                'Steering uses this turn\'s model',
              )
            : openSettings == null
            ? context.agmaText('选择会话模型', 'Select conversation model')
            : context.agmaText(
                '选择模型和推理强度',
                'Choose model and reasoning effort',
              ),
        child: TextButton(
          style: TextButton.styleFrom(
            foregroundColor: selected != null && !steering
                ? Theme.of(context).colorScheme.primary
                : compact
                ? Theme.of(context).colorScheme.onSurface
                : Theme.of(context).colorScheme.onSurfaceVariant,
            minimumSize: const Size(44, 44),
            padding: compact
                ? EdgeInsets.zero
                : const EdgeInsets.symmetric(horizontal: 8),
            textStyle: compact
                ? Theme.of(context).textTheme.labelLarge
                      ?.copyWith(letterSpacing: 0)
                : null,
            tapTargetSize: MaterialTapTargetSize.padded,
          ),
          onPressed: steering
              ? null
              : openSettings ??
                    (onChanged == null ? null : () => _open(context)),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              if (!compact) ...[
                const Icon(Icons.tune_rounded, size: 17),
                const SizedBox(width: 6),
              ],
              Flexible(
                child: Text(
                  compact && !naturalWidth ? compactModelName(title) : title,
                  maxLines: MediaQuery.textScalerOf(context).scale(14) >= 20
                      ? 2
                      : 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ),
              if (effort case final label?) ...[
                const SizedBox(width: 4),
                Text(
                  label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
              if (!steering && !compact)
                const Icon(Icons.expand_more_rounded, size: 18),
            ],
          ),
        ),
      ),
    );
  }
}

typedef _Option = ({String id, String name, bool isDefault});
typedef _Catalog = ({
  String? current,
  List<_Option> models,
  bool viewOnly,
  bool optionsUnavailable,
});

class _ModelSheet extends StatefulWidget {
  const _ModelSheet({required this.picker});
  final ModelPicker picker;

  @override
  State<_ModelSheet> createState() => _ModelSheetState();
}

class _ModelSheetState extends State<_ModelSheet> {
  late Future<_Catalog> _catalog = _load();

  Future<_Catalog> _load() async {
    final data = await widget.picker.load();
    return (
      current: optionalField(data, 'current'),
      viewOnly: data['view_only'] == true,
      optionsUnavailable: data['options_unavailable'] == true,
      models: rows(
        data,
        'models',
        (row) => (
          id: field(row, 'id'),
          name: field(row, 'name'),
          isDefault: row['default'] == true,
        ),
      ),
    );
  }

  void _reload() {
    final retry = _load();
    setState(() {
      _catalog = retry;
    });
  }

  @override
  Widget build(BuildContext context) {
    final picker = widget.picker;
    final theme = Theme.of(context);
    return SafeArea(
      top: false,
      child: ConstrainedBox(
        constraints: BoxConstraints(
          maxHeight: MediaQuery.sizeOf(context).height * .68,
        ),
        child: FutureBuilder<_Catalog>(
          future: _catalog,
          builder: (context, snapshot) {
            final current = snapshot.data?.current ?? picker.current;
            final models = snapshot.data?.models ?? const <_Option>[];
            final error = snapshot.error;
            final locked =
                snapshot.data?.viewOnly == true ||
                error is CodedFailure && error.code == 'MODEL_NOT_LOADED';
            Widget option(String id, String title, String? subtitle) {
              final checked = id == (picker.selected ?? '');
              return ListTile(
                title: Text(title),
                subtitle: subtitle == null ? null : Text(subtitle),
                selected: checked,
                trailing: checked ? const Icon(Icons.check_rounded) : null,
                onTap: locked && (id.isNotEmpty || picker.selected == null)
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
                    locked
                        ? context.agmaText('会话模型', 'Conversation model')
                        : context.agmaText('选择模型', 'Select model'),
                    style: theme.textTheme.titleLarge,
                  ),
                ),
                if (!locked)
                  Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 16),
                    child: Text(
                      picker.creating
                          ? context.agmaText(
                              '发送首条消息时生效。',
                              'Applies when you send the first message.',
                            )
                          : context.agmaText(
                              '发送下一轮消息时切换，后续沿用。',
                              'Applies when you send the next turn and stays selected.',
                            ),
                      style: theme.textTheme.bodySmall,
                    ),
                  ),
                option(
                  '',
                  picker.creating
                      ? context.agmaText(
                          picker.defaultLabel.$1,
                          picker.defaultLabel.$2,
                        )
                      : locked && picker.selected == null
                      ? context.agmaText('当前会话模型', 'Current conversation model')
                      : context.agmaText('沿用会话模型', 'Keep conversation model'),
                  current ??
                      (locked
                          ? context.agmaText(
                              'Codex 未返回模型名称',
                              'Codex did not report a model',
                            )
                          : null),
                ),
                const Divider(),
                if (snapshot.connectionState != ConnectionState.done)
                  Padding(
                    padding: EdgeInsets.all(16),
                    child: Text(
                      context.agmaText(
                        '正在获取可用模型…',
                        'Loading available models…',
                      ),
                    ),
                  )
                else if (locked) ...[
                  Padding(
                    padding: EdgeInsets.all(16),
                    child: Text(
                      context.agmaText(
                        '此会话未载入，请在 Codex 中切换模型。',
                        'This conversation is not loaded. Switch models in Codex.',
                      ),
                    ),
                  ),
                  if (snapshot.data?.optionsUnavailable == true)
                    ListTile(
                      title: Text(
                        context.agmaText(
                          '模型目录暂不可用。',
                          'The model catalog is unavailable.',
                        ),
                      ),
                    ),
                  TextButton(
                    onPressed: _reload,
                    child: Text(context.agmaText('刷新', 'Refresh')),
                  ),
                ] else if (error != null) ...[
                  Padding(
                    padding: const EdgeInsets.all(16),
                    child: Text(
                      error is CodedFailure && error.code != 'BAD_REQUEST'
                          ? agmaFailureText(context, error)
                          : context.agmaText(
                              '当前连接无法提供模型列表，请确认 Proxy 已更新。',
                              'This connection does not report available models. Check that Agma Proxy is up to date.',
                            ),
                    ),
                  ),
                  TextButton(
                    onPressed: _reload,
                    child: Text(context.agmaText('重试', 'Retry')),
                  ),
                ] else if (models.isEmpty)
                  Padding(
                    padding: EdgeInsets.all(16),
                    child: Text(
                      context.agmaText(
                        '当前连接没有可选模型。',
                        'No models are available on this connection.',
                      ),
                    ),
                  ),
                if (snapshot.connectionState == ConnectionState.done &&
                    error == null)
                  for (final model in models)
                    option(
                      model.id,
                      model.name,
                      [
                        if (picker.label(model.id) != model.name)
                          picker.label(model.id),
                        if (model.isDefault) context.agmaText('默认', 'Default'),
                        if (!picker.creating &&
                            picker.label(model.id) == current)
                          context.agmaText(
                            '会话当前模型',
                            'Current conversation model',
                          ),
                      ].join(' · ').nullIfEmpty,
                    ),
              ],
            );
          },
        ),
      ),
    );
  }
}

extension on String {
  String? get nullIfEmpty => isEmpty ? null : this;
}
