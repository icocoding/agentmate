import 'dart:ui' show ImageFilter;

import 'package:flutter/material.dart';

/// A single, stationary backdrop for the navigator and its overlays.
Widget agmaBackdrop(BuildContext context, Widget? child) {
  final theme = Theme.of(context);
  final dark = theme.brightness == Brightness.dark;
  return DecoratedBox(
    decoration: BoxDecoration(
      color: theme.colorScheme.surface,
      gradient: MediaQuery.highContrastOf(context)
          ? null
          : LinearGradient(
              begin: Alignment.topLeft,
              end: Alignment.bottomRight,
              colors: dark
                  ? const [
                      Color(0xff193857),
                      Color(0xff101b2b),
                      Color(0xff161c31),
                      Color(0xff2d2850),
                    ]
                  : const [
                      Color(0xffb9dfff),
                      Color(0xffeef6ff),
                      Color(0xfff6f7ff),
                      Color(0xffd5d4ff),
                    ],
              stops: const [0, .34, .65, 1],
            ),
    ),
    child: child,
  );
}

/// Only blur the pixels behind the control. No fill, gradient or shadow.
class ClearGlass extends StatelessWidget {
  const ClearGlass({super.key, required this.child, this.radius = 0});
  final Widget child;
  final double radius;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final solid = MediaQuery.highContrastOf(context);
    final corners = BorderRadius.circular(radius);
    final content = DecoratedBox(
      decoration: BoxDecoration(
        color: solid ? theme.colorScheme.surface : null,
        borderRadius: corners,
        border: radius == 0
            ? null
            : Border.all(
                color: solid
                    ? theme.colorScheme.outline
                    : theme.colorScheme.onSurface.withValues(
                        alpha: theme.brightness == Brightness.dark ? .26 : .16,
                      ),
              ),
      ),
      child: child,
    );
    return ClipRRect(
      borderRadius: corners,
      child: solid
          ? content
          : BackdropFilter(
              filter: ImageFilter.blur(sigmaX: 12, sigmaY: 12),
              child: content,
            ),
    );
  }
}

/// Keep blur bounded to fixed controls. Scrolling rows use tinted cards.
class AgmaGlass extends StatelessWidget {
  const AgmaGlass({
    super.key,
    required this.child,
    this.radius = 26,
    this.subtle = false,
  });

  final Widget child;
  final double radius;
  final bool subtle;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final dark = theme.brightness == Brightness.dark;
    final solid = MediaQuery.highContrastOf(context);
    final corners = BorderRadius.circular(radius);
    final rim = dark ? const Color(0x40ffffff) : const Color(0xfaffffff);
    final surface = DecoratedBox(
      decoration: BoxDecoration(
        borderRadius: corners,
        color: solid ? theme.colorScheme.surfaceContainerLow : null,
        gradient: solid
            ? null
            : LinearGradient(
                begin: Alignment.topCenter,
                end: Alignment.bottomCenter,
                colors: switch ((dark, subtle)) {
                  (true, true) => const [Color(0x904b6384), Color(0x59354965)],
                  (false, true) => const [Color(0xcaffffff), Color(0x80f8fbff)],
                  (true, false) => const [Color(0xd53c4a60), Color(0xc820293b)],
                  (false, false) => const [
                    Color(0xe6ffffff),
                    Color(0x99f8fbff),
                  ],
                },
              ),
        border: Border.all(
          color: solid ? theme.colorScheme.outline : rim,
          width: subtle ? .7 : 1,
        ),
      ),
      child: child,
    );
    return DecoratedBox(
      decoration: BoxDecoration(
        borderRadius: corners,
        boxShadow: [
          BoxShadow(
            color: subtle
                ? const Color(0x16091635)
                : dark
                ? const Color(0x44000000)
                : const Color(0x19344d80),
            offset: const Offset(0, 4),
            blurRadius: 16,
          ),
        ],
      ),
      child: ClipRRect(
        borderRadius: corners,
        child: solid
            ? surface
            : BackdropFilter(
                filter: ImageFilter.blur(sigmaX: 16, sigmaY: 16),
                child: surface,
              ),
      ),
    );
  }
}

class AgmaToolbarSurface extends StatelessWidget {
  const AgmaToolbarSurface({super.key});

  @override
  Widget build(BuildContext context) {
    final surface = Theme.of(context).colorScheme.surface;
    return DecoratedBox(
      decoration: BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          colors: [
            surface,
            surface.withValues(alpha: .92),
            surface.withValues(alpha: 0),
          ],
          stops: const [0, .82, 1],
        ),
      ),
    );
  }
}
