import 'package:flutter/material.dart';

import 'chat_style.dart';
import 'glass.dart';
import 'language.dart';

class ConversationSettingsRow extends StatelessWidget {
  const ConversationSettingsRow({
    super.key,
    this.harness = false,
    this.creating = false,
    this.attachment,
    this.permission,
    this.model,
    this.reasoning,
    this.status,
    this.action,
  });

  final bool harness, creating;
  final Widget? attachment, permission, model, reasoning, status, action;

  Widget _controls(BuildContext context, {required bool includeAttachment}) {
    final largeText = MediaQuery.textScalerOf(context).scale(14) >= 20;
    final compact = MediaQuery.sizeOf(context).width < 360;
    final modelControls = Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (model != null) Flexible(child: model!),
        ?reasoning,
        ?status,
      ],
    );
    final leading = [
      if (includeAttachment && attachment != null) attachment!,
      ?permission,
    ];
    if ((largeText || compact) && leading.isNotEmpty && model != null) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(children: leading),
          modelControls,
        ],
      );
    }
    return Row(
      children: [
        ...leading,
        Expanded(
          child: Align(
            alignment: harness
                ? AlignmentDirectional.centerStart
                : AlignmentDirectional.centerEnd,
            child: modelControls,
          ),
        ),
      ],
    );
  }

  Widget toolbar(BuildContext context) {
    if (permission == null &&
        model == null &&
        reasoning == null &&
        status == null) {
      return const SizedBox.shrink();
    }
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 20),
      child: AgmaGlass(
        radius: 22,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 6),
          child: _controls(context, includeAttachment: false),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) =>
      _controls(context, includeAttachment: true);
}

class ConversationComposer extends StatelessWidget {
  const ConversationComposer({
    super.key,
    required this.controller,
    this.focusNode,
    required this.readOnly,
    this.hint,
    required this.onChanged,
    required this.onSubmitted,
    required this.settings,
    this.editing = false,
    this.cancelEdit,
    this.saveEdit,
  });

  final TextEditingController controller;
  final FocusNode? focusNode;
  final bool readOnly, editing;
  final String? hint;
  final ValueChanged<String> onChanged, onSubmitted;
  final Widget settings;
  final VoidCallback? cancelEdit, saveEdit;

  @override
  Widget build(BuildContext context) {
    final row = settings;
    final input = ComposerInput(
      controller: controller,
      focusNode: focusNode,
      readOnly: readOnly,
      action: editing ? TextInputAction.done : TextInputAction.send,
      hint: hint ?? context.agmaText('给智能体发消息', 'Message the agent'),
      onChanged: onChanged,
      onSubmitted: onSubmitted,
    );
    if (!editing && row is ConversationSettingsRow) {
      return Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          row.toolbar(context),
          ComposerFrame(
            children: [
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 5, vertical: 4),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    ?row.attachment,
                    Expanded(child: input),
                    ?row.action,
                  ],
                ),
              ),
            ],
          ),
        ],
      );
    }
    return ComposerFrame(
      children: [
        input,
        Padding(
          padding: const EdgeInsets.fromLTRB(5, 0, 5, 4),
          child: editing
              ? Row(
                  children: [
                    Expanded(
                      child: Padding(
                        padding: const EdgeInsets.only(left: 12),
                        child: Text(
                          context.agmaText('编辑排队消息', 'Edit queued message'),
                        ),
                      ),
                    ),
                    TextButton(
                      onPressed: cancelEdit,
                      child: Text(context.agmaText('取消', 'Cancel')),
                    ),
                    ValueListenableBuilder<TextEditingValue>(
                      valueListenable: controller,
                      builder: (context, value, _) => TextButton(
                        onPressed: value.text.trim().isEmpty ? null : saveEdit,
                        child: Text(context.agmaText('保存编辑', 'Save edits')),
                      ),
                    ),
                  ],
                )
              : settings,
        ),
      ],
    );
  }
}

class StopConversationButton extends StatelessWidget {
  const StopConversationButton({super.key, required this.onPressed});

  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) => IconButton.filledTonal(
    tooltip: context.agmaText('停止执行', 'Stop'),
    onPressed: onPressed,
    icon: const Icon(Icons.stop_rounded, size: 20),
  );
}
