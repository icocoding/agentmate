import 'package:flutter/material.dart';

class ConversationTheme extends StatelessWidget {
  const ConversationTheme({super.key, required this.child});
  final Widget child;

  @override
  Widget build(BuildContext context) => child;
}

class ConversationTitle extends StatelessWidget {
  const ConversationTitle(this.title, this.subtitle, {super.key});
  final String title, subtitle;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          title,
          style: theme.textTheme.titleMedium?.copyWith(
            fontWeight: FontWeight.w700,
          ),
          maxLines: MediaQuery.textScalerOf(context).scale(14) >= 20 ? 4 : 2,
          overflow: TextOverflow.ellipsis,
        ),
        Text(
          subtitle,
          style: theme.textTheme.bodySmall?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          ),
          maxLines: MediaQuery.textScalerOf(context).scale(14) >= 20 ? 2 : 1,
          overflow: TextOverflow.ellipsis,
        ),
      ],
    );
  }
}

class ComposerFrame extends StatelessWidget {
  const ComposerFrame({super.key, required this.children});
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.fromLTRB(8, 5, 8, 6),
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: theme.brightness == Brightness.dark
              ? colors.surfaceContainerHigh
              : colors.surfaceContainerLow,
          borderRadius: BorderRadius.circular(24),
          border: Border.all(color: colors.outlineVariant),
        ),
        child: Column(mainAxisSize: MainAxisSize.min, children: children),
      ),
    );
  }
}

class ComposerInput extends StatelessWidget {
  const ComposerInput({
    super.key,
    required this.controller,
    required this.hint,
    this.focusNode,
    this.readOnly = false,
    this.onChanged,
    this.onSubmitted,
    this.action = TextInputAction.send,
    this.maxLength,
  });
  final TextEditingController controller;
  final String hint;
  final FocusNode? focusNode;
  final bool readOnly;
  final ValueChanged<String>? onChanged, onSubmitted;
  final TextInputAction action;
  final int? maxLength;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 4, 16, 0),
      child: TextField(
        controller: controller,
        focusNode: focusNode,
        readOnly: readOnly,
        minLines: 1,
        maxLines: 3,
        maxLength: maxLength,
        textInputAction: action,
        textCapitalization: TextCapitalization.sentences,
        decoration: InputDecoration(
          labelText: hint,
          counterText: '',
          isDense: true,
          filled: false,
          hintStyle: theme.textTheme.bodyLarge?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          ),
          contentPadding: const EdgeInsets.symmetric(vertical: 10),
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
        disabledBackgroundColor: colors.primary.withValues(alpha: .32),
        disabledForegroundColor: colors.onSurface.withValues(alpha: .52),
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
