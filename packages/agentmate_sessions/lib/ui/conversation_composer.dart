import 'package:flutter/material.dart';

import 'chat_style.dart';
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

  List<Widget> fields({required bool leading}) => [
    if (leading && attachment != null) attachment!,
    if (leading && permission != null) permission!,
    if (harness) ...[
      if (model != null || reasoning != null)
        Expanded(
          child: Row(
            children: [
              if (model != null) Flexible(child: model!),
              if (reasoning != null) reasoning!,
            ],
          ),
        )
      else
        const Spacer(),
      if (status != null) status!,
    ] else ...[
      if (model != null) Expanded(child: model!),
      if (reasoning != null) reasoning!,
      if (status != null) status!,
    ],
  ];

  @override
  Widget build(BuildContext context) {
    final largeText = MediaQuery.textScalerOf(context).scale(14) >= 20;
    if (largeText) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(children: [?attachment, ?permission, const Spacer(), ?action]),
          Row(children: fields(leading: false)),
        ],
      );
    }
    return Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        Expanded(child: Row(children: fields(leading: true))),
        ?action,
      ],
    );
  }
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
  Widget build(BuildContext context) => ComposerFrame(
    children: [
      ComposerInput(
        controller: controller,
        focusNode: focusNode,
        readOnly: readOnly,
        action: editing ? TextInputAction.done : TextInputAction.send,
        hint: hint ?? context.agmaText('给智能体发消息', 'Message the agent'),
        onChanged: onChanged,
        onSubmitted: onSubmitted,
      ),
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
