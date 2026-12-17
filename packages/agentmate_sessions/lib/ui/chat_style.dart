import 'package:flutter/material.dart';

class ConversationTheme extends StatelessWidget {
  const ConversationTheme({super.key, required this.child});
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final base = Theme.of(context);
    final dark = base.brightness == Brightness.dark;
    final palette = base.colorScheme.copyWith(
      surface: dark ? const Color(0xff161618) : null,
      surfaceContainerLow: dark ? const Color(0xff222225) : null,
      surfaceContainerHigh: dark ? const Color(0xff2b2b2e) : null,
      outlineVariant: dark ? const Color(0xff3b3b40) : null,
      primary: dark ? const Color(0xff82afff) : const Color(0xff255bc2),
      onPrimary: dark ? const Color(0xff10274b) : null,
      primaryContainer: dark ? const Color(0xff263a5b) : null,
    );
    return Theme(
      data: base.copyWith(
        colorScheme: palette,
        scaffoldBackgroundColor: palette.surface,
      ),
      child: child,
    );
  }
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
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
        ),
        Text(
          subtitle,
          style: theme.textTheme.bodySmall?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          ),
          maxLines: 1,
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
          hintText: hint,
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
