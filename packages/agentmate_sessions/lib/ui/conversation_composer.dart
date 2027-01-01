import 'package:flutter/material.dart';

import 'chat_style.dart';
import 'language.dart';

class ConversationSettingsRow extends StatelessWidget {
  const ConversationSettingsRow({
    super.key,
    this.harness = false,
    this.creating = false,
    this.attachment,
    this.contextRing,
    this.permission,
    this.model,
    this.reasoning,
    this.status,
    this.action,
  });

  final bool harness, creating;
  final Widget? contextRing,
      attachment,
      permission,
      model,
      reasoning,
      status,
      action;

  ConversationSettingsRow withAction(Widget button, {Widget? ring}) =>
      ConversationSettingsRow(
        harness: harness,
        creating: creating,
        attachment: attachment,
        permission: permission,
        model: model,
        reasoning: reasoning,
        status: status,
        action: button,
        contextRing: ring,
      );

  @override
  Widget build(BuildContext context) {
    final modelControls = Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        ?contextRing,
        if (model != null) Flexible(child: model!),
        ?reasoning,
        if (status != null) Flexible(child: status!),
      ],
    );
    return LayoutBuilder(
      builder: (context, constraints) {
        final largeText = MediaQuery.textScalerOf(context).scale(14) >= 20;
        final buttons = [?attachment, ?permission, ?action];
        // Keep model and effort together when the icon buttons need a separate row.
        if (model != null &&
            buttons.isNotEmpty &&
            (largeText ||
                constraints.maxWidth <
                    (contextRing != null ? 148 : 160) + 48 * buttons.length)) {
          return Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              modelControls,
              Row(
                children: [?attachment, const Spacer(), ?permission, ?action],
              ),
            ],
          );
        }
        return Row(
          children: [
            ?attachment,
            Expanded(
              child: Align(
                alignment: AlignmentDirectional.centerStart,
                child: modelControls,
              ),
            ),
            ?permission,
            ?action,
          ],
        );
      },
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
    this.keyboardVisible = false,
    this.cancelEdit,
    this.saveEdit,
  });

  final TextEditingController controller;
  final FocusNode? focusNode;
  final bool readOnly, editing, keyboardVisible;
  final String? hint;
  final ValueChanged<String> onChanged, onSubmitted;
  final Widget settings;
  final VoidCallback? cancelEdit, saveEdit;

  @override
  Widget build(BuildContext context) {
    final input = ComposerInput(
      key: ValueKey(editing),
      controller: controller,
      focusNode: editing ? null : focusNode,
      autofocus: editing,
      keyboardVisible: keyboardVisible,
      readOnly: readOnly,
      action: editing ? TextInputAction.done : TextInputAction.send,
      hint: hint ?? context.agmaText('给智能体发消息', 'Message the agent'),
      onChanged: onChanged,
      onSubmitted: onSubmitted,
    );
    return ComposerFrame(
      children: [
        input,
        Padding(
          padding: const EdgeInsets.fromLTRB(5, 0, 5, 4),
          child: editing
              ? Row(
                  children: [
                    if (settings case ConversationSettingsRow(
                      :final attachment,
                    ))
                      ?attachment,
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
  Widget build(BuildContext context) => IconButton.filled(
    style: IconButton.styleFrom(
      backgroundColor: const Color(0xffda5c04),
      foregroundColor: Colors.white,
      fixedSize: const Size.square(34),
      minimumSize: const Size.square(34),
      padding: EdgeInsets.zero,
      tapTargetSize: MaterialTapTargetSize.padded,
    ),
    tooltip: context.agmaText('停止执行', 'Stop'),
    onPressed: onPressed,
    icon: const Icon(Icons.stop_rounded, size: 20),
  );
}
