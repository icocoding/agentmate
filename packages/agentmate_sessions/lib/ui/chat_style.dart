import 'package:flutter/material.dart';

import 'glass.dart';
import 'overlays.dart';
import 'language.dart';

class ConversationTheme extends StatelessWidget {
  const ConversationTheme({super.key, required this.child});
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final dark = theme.brightness == Brightness.dark;
    final colors = theme.colorScheme.copyWith(
      surface: dark ? const Color(0xff171819) : const Color(0xfffafafa),
      primaryContainer: dark
          ? const Color(0xff493329)
          : const Color(0xffffeee2),
      onPrimaryContainer: dark
          ? const Color(0xffffc69d)
          : const Color(0xff8c3c16),
    );
    return Theme(
      data: theme.copyWith(
        colorScheme: colors,
        iconTheme: IconThemeData(color: colors.onSurface),
        appBarTheme: theme.appBarTheme.copyWith(
          foregroundColor: colors.onSurface,
          iconTheme: IconThemeData(color: colors.onSurface, size: 23),
        ),
      ),
      child: child,
    );
  }
}

class ConversationTitle extends StatelessWidget {
  const ConversationTitle(
    this.title,
    this.subtitle, {
    super.key,
    this.onTap,
    this.tooltip,
  });
  final VoidCallback? onTap;
  final String? tooltip;
  final String title, subtitle;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final details = context.agmaText('会话信息', 'Conversation details');
    return Tooltip(
      message: tooltip ?? details,
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap:
            onTap ??
            () => showAgmaSheet<void>(
              context: context,
              showDragHandle: true,
              builder: (context) => SafeArea(
                child: SingleChildScrollView(
                  padding: const EdgeInsets.fromLTRB(22, 0, 22, 24),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(details, style: theme.textTheme.labelLarge),
                      const SizedBox(height: 10),
                      SelectableText(title, style: theme.textTheme.titleMedium),
                      const SizedBox(height: 6),
                      SelectableText(
                        subtitle,
                        style: theme.textTheme.bodyMedium,
                      ),
                    ],
                  ),
                ),
              ),
            ),
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 44),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Flexible(
                child: Text(
                  title,
                  style: theme.textTheme.titleMedium?.copyWith(
                    fontWeight: FontWeight.w600,
                    letterSpacing: -.25,
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ),
              const SizedBox(width: 5),
              Icon(
                onTap == null
                    ? Icons.info_outline_rounded
                    : Icons.forum_outlined,
                size: 16,
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class ComposerFrame extends StatelessWidget {
  const ComposerFrame({
    super.key,
    required this.children,
    this.margin = const EdgeInsets.fromLTRB(12, 4, 12, 8),
  });
  final EdgeInsetsGeometry margin;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: margin,
      // The toolbar belongs to the composer. Selectable history uses the
      // default EditableText group and must count as a tap outside it.
      child: TextFieldTapRegion(
        groupId: ComposerFrame,
        child: ClearGlass(
          radius: 24,
          child: Column(mainAxisSize: MainAxisSize.min, children: children),
        ),
      ),
    );
  }
}

Widget composerKeyboardButton(BuildContext context) {
  return IconButton(
    tooltip: context.agmaText('收起键盘', 'Hide keyboard'),
    icon: const Icon(Icons.keyboard_hide_outlined, size: 21),
    onPressed: () => FocusScope.of(context).unfocus(),
  );
}

class ComposerInput extends StatelessWidget {
  const ComposerInput({
    super.key,
    required this.controller,
    required this.hint,
    this.focusNode,
    this.autofocus = false,
    this.keyboardVisible = false,
    this.readOnly = false,
    this.onChanged,
    this.onSubmitted,
    this.action = TextInputAction.send,
    this.maxLength,
  });
  final TextEditingController controller;
  final String hint;
  final FocusNode? focusNode;
  final bool autofocus, keyboardVisible;
  final bool readOnly;
  final ValueChanged<String>? onChanged, onSubmitted;
  final TextInputAction action;
  final int? maxLength;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: EdgeInsetsDirectional.only(
        start: 16,
        end: keyboardVisible ? 5 : 16,
      ),
      child: TextField(
        groupId: ComposerFrame,
        controller: controller,
        focusNode: focusNode,
        autofocus: autofocus,
        onTapOutside: (_) => FocusScope.of(context).unfocus(),
        readOnly: readOnly,
        minLines: 1,
        maxLines: 3,
        maxLength: maxLength,
        textInputAction: action,
        textCapitalization: TextCapitalization.sentences,
        decoration: InputDecoration(
          hintText: hint,
          suffixIcon: keyboardVisible ? composerKeyboardButton(context) : null,
          counterText: '',
          isDense: true,
          filled: false,
          hintStyle: theme.textTheme.bodyLarge?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          ),
          contentPadding: const EdgeInsets.symmetric(vertical: 12),
          border: InputBorder.none,
          enabledBorder: InputBorder.none,
          focusedBorder: InputBorder.none,
        ),
        onChanged: onChanged,
        onSubmitted: onSubmitted,
      ),
    );
  }
}

class SendArrow extends StatelessWidget {
  const SendArrow({
    super.key,
    required this.tooltip,
    required this.working,
    required this.send,
  });
  final String tooltip;
  final bool working;
  final VoidCallback? send;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return IconButton.filled(
      style: IconButton.styleFrom(
        minimumSize: const Size.square(44),
        backgroundColor: colors.onSurface,
        foregroundColor: colors.surface,
        disabledBackgroundColor: colors.onSurface.withValues(alpha: .08),
        disabledForegroundColor: colors.onSurface.withValues(alpha: .46),
      ),
      tooltip: tooltip,
      onPressed: send,
      icon: working
          ? const SizedBox.square(
              dimension: 16,
              child: CircularProgressIndicator(strokeWidth: 2),
            )
          : const Icon(Icons.arrow_upward_rounded, size: 21),
    );
  }
}
