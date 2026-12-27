import 'package:flutter/material.dart';

import 'glass.dart';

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
            fontWeight: FontWeight.w600,
            letterSpacing: -.25,
          ),
          maxLines: MediaQuery.textScalerOf(context).scale(1) > 1.2 ? 5 : 1,
          overflow: TextOverflow.ellipsis,
        ),
        Text(
          subtitle,
          style: theme.textTheme.bodySmall?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          ),
          maxLines: MediaQuery.textScalerOf(context).scale(1) > 1.2 ? 3 : 1,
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
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
      child: AgmaGlass(
        radius: 28,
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
      padding: const EdgeInsets.symmetric(horizontal: 10),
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
